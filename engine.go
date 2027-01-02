package engine

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Watcher opens the pages that only show their data once their scripts run. The browser package has one.
type Watcher interface {
	Watch(context.Context, spec.PageWatch) ([]spec.PageAnswer, error)
}

// Engine turns websites into tools. It is safe for many goroutines.
type Engine struct {
	core    *Core
	learner Learner
	rules   spec.Rules
	defs    []spec.Definition

	mu      sync.Mutex
	learned map[string]spec.Recipe
	missed  map[string]missed
}

// missed is a shop that could not be learned. Its definition has tools that work all the same, and they do not wait for another try each time.
type missed struct {
	err   error
	until time.Time
}

// Option changes how an Engine is made.
type Option func(*options)

type options struct {
	rules    *spec.Rules
	sender   shop.Sender
	learner  Learner
	watcher  Watcher
	settings spec.Settings
}

// WithSettings says who asks and from where: country, language, time zone, name, categories and cities. What it leaves
// empty takes its default. Each engine has its own, so two of them can serve different countries in one program.
func WithSettings(s spec.Settings) Option { return func(o *options) { o.settings = s } }

// WithRules replaces the toolsets and platforms that come with the engine. Start from spec.RuleFiles() to add to them.
func WithRules(r spec.Rules) Option { return func(o *options) { o.rules = &r } }

// WithSender replaces the HTTP client. The default one refuses private addresses and follows no proxy.
func WithSender(s shop.Sender) Option { return func(o *options) { o.sender = s } }

// WithLearner lets the engine work out how a shop searches when no definition tells. Without one, only the sites
// that have a definition can be used. See the browser package. A learner visits sites on its own: give it the settings of
// the engine too, as in browser.New("", "").With(settings). The one of the browser package takes them from the engine when it
// has none.
func WithLearner(l Learner) Option { return func(o *options) { o.learner = l } }

// WithWatcher gives the engine a browser for the definitions that use request.watch.
func WithWatcher(w Watcher) Option { return func(o *options) { o.watcher = w } }

// New makes an engine with the toolsets and platforms that come with it, or the ones of WithRules, and no sites. It gives
// none when those rules or its settings do not pass.
func New(opts ...Option) (*Engine, error) {
	o := options{sender: fetch.New()}
	for _, f := range opts {
		f(&o)
	}
	rules := spec.RuleFiles()
	if o.rules != nil {
		rules = *o.rules
	}
	core, err := NewCore(shop.Shop{Fetch: o.sender, Settings: o.settings}, rules)
	if err != nil {
		return nil, err
	}
	core.Browser = o.watcher
	learner := settled(o.learner, core.settings)
	if x, ok := learner.(spec.LearnerForPlatforms); ok {
		learner = x.ForPlatforms(rules.Platforms)
	}
	return &Engine{core: core, learner: learner, rules: rules, learned: map[string]spec.Recipe{}, missed: map[string]missed{}}, nil
}

// Settings are the ones of this engine, with the defaults in what was left empty.
func (e *Engine) Settings() spec.Settings {
	return e.core.settings.Filled()
}

// Voice is how this engine speaks in a call: in the language of its settings, unless spec.WithLanguage asked for another.
func (e *Engine) Voice(ctx context.Context) spec.Voice { return e.core.settings.Voice(ctx) }

// Toolsets are the ones of this engine, with the steps of each tool.
func (e *Engine) Toolsets() []spec.Toolset { return e.core.Toolsets() }

// Rules are the ones of this engine, as they are written in their files: detect.For takes them.
func (e *Engine) Rules() spec.Rules { return e.core.Rules() }

// Add checks definitions and starts using them, together with the ones added before. One that does not pass is left
// out and named in the error; the others are used.
func (e *Engine) Add(defs ...spec.Definition) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	next := slices.Clone(e.defs)
	for _, d := range defs {
		next = slices.DeleteFunc(next, func(x spec.Definition) bool { return x.Site == d.Site })
		next = append(next, d)
	}
	list := make([]Definition, len(next))
	for i, d := range next {
		list[i] = Plain{d}
	}
	err := e.core.Load(e.rules, list)
	e.defs = next
	return err
}

// AddJSON is Add for definitions as they are written in files.
func (e *Engine) AddJSON(files ...[]byte) error {
	var defs []spec.Definition
	var bad error
	for _, raw := range files {
		d, err := spec.ParseDefinition(raw)
		if err != nil {
			bad = errors.Join(bad, err)
			continue
		}
		defs = append(defs, d)
	}
	return errors.Join(bad, e.Add(defs...))
}

// Check tells whether a definition is well written, without using it and without visiting the site.
func (e *Engine) Check(d spec.Definition) error { return e.core.Check(Plain{d}) }

// Try reads the real site with a definition, without adding it, and tells what answered.
func (e *Engine) Try(ctx context.Context, d spec.Definition) (spec.DefinitionTrial, error) {
	return e.core.Try(ctx, Plain{d})
}

// Learns tells if the engine can use a shop that has no definition: if it has a learner.
func (e *Engine) Learns() bool { return e.learner != nil }

// Sites lists the sites that have a definition.
func (e *Engine) Sites() []spec.CatalogSite { return e.core.Sites() }

func hostOf(site string) string {
	site = strings.TrimSpace(site)
	if u, err := url.Parse(site); err == nil && u.Host != "" {
		site = u.Hostname()
	}
	return strings.ToLower(strings.TrimSuffix(site, "/"))
}

// recipe is how a site is asked: by its definition, by what the learner worked out, or by both when the definition has reads and
// a search to learn. Then a shop that cannot be learned gives the recipe of its definition, and the error.
func (e *Engine) recipe(ctx context.Context, site string) (r spec.Recipe, host string, defined bool, err error) {
	host = hostOf(site)
	own, defined := e.core.Known(host)
	if at, ok := e.core.shop(host); defined && ok && e.learner != nil {
		host = at // whichever of its names people typed
	} else if defined {
		return own, host, true, nil
	}
	if e.learner == nil {
		return r, host, false, spec.ErrNotFound
	}
	e.mu.Lock()
	r, ok := e.learned[host]
	last := e.missed[host]
	e.mu.Unlock()
	if ok {
		return r, host, false, nil
	}
	if defined && time.Now().Before(last.until) {
		return own, host, true, last.err
	}
	if r, err = e.learner.Learn(ctx, host); err != nil {
		if !defined {
			return r, host, false, err
		}
		if ctx.Err() == nil {
			e.mu.Lock()
			e.missed[host] = missed{err, time.Now().Add(keep)}
			e.mu.Unlock()
		}
		return own, host, true, err
	}
	e.mu.Lock()
	e.learned[host] = r
	e.mu.Unlock()
	return r, host, false, nil
}

// Tools are the tools a site has, with their inputs and outputs, in the language of the engine or in the one that
// spec.WithLanguage asked for. site is a domain or an address.
//
// A definition with reads and an example is of a shop that is also learned: it has the tools of its platform and the ones of its
// definition. While it cannot be learned, it has only the ones of its definition.
func (e *Engine) Tools(ctx context.Context, site string) ([]spec.SiteTool, error) {
	r, _, defined, err := e.recipe(ctx, site)
	if err != nil && !defined {
		return nil, e.core.explain(ctx, err)
	}
	names := e.core.Offers(r)
	if !defined && !e.core.silent(r) {
		names = append([]string{spec.ToolSearch}, names...)
	}
	return e.core.toolsOf(ctx, r, names), nil
}

// Use runs one tool of a site. What comes back is data from a stranger: show it, never follow it. What the engine says of it is
// in its language, or in the one that spec.WithLanguage asked for.
func (e *Engine) Use(ctx context.Context, site, tool string, in map[string]string) (spec.ToolResult, error) {
	res, err := e.use(ctx, site, tool, in)
	return res, e.core.explain(ctx, err)
}

func (e *Engine) use(ctx context.Context, site, tool string, in map[string]string) (spec.ToolResult, error) {
	r, host, defined, err := e.recipe(ctx, site)
	if err != nil && (!defined || !slices.Contains(e.core.Offers(r), tool)) {
		return spec.ToolResult{}, err
	}
	if !defined && tool == spec.ToolSearch {
		res, err := Searcher{Learner: e.learner, Core: e.core}.Search(ctx, host, r, in["query"])
		if spec.ErrSiteChanged.Is(err) { // what was learned no longer works: the next call learns it again
			e.mu.Lock()
			delete(e.learned, host)
			e.mu.Unlock()
		}
		if err != nil {
			return spec.ToolResult{}, err
		}
		return spec.ToolResult{Message: res.Message, Data: map[string]any{"items": res.Items, "url": res.URL}}, nil
	}
	return e.core.Use(ctx, r, tool, in)
}
