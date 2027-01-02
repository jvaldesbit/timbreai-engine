package engine

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

type tool func(ctx context.Context, g *Core, in map[string]string) (spec.ToolResult, error)

type guide struct {
	home  string
	names []string // in the order people see them
	tools map[string]tool
}

const (
	keep     = 10 * time.Minute
	maxPages = 100
	maxKept  = maxPages * fetch.MaxBody // bytes of all of them: a few large pages take the place of many
)

type page struct {
	body  []byte
	until time.Time
}

// Core is what an Engine is built on: the sites with a definition, and the shops of the platforms, whose recipes the
// program keeps. Engine is enough for most programs. Take a Core to embed it in a type of yours that does more, to load
// definitions that say more, or to change the rules while it runs. See Definition. It is safe for many goroutines.
type Core struct {
	shop.Shop
	// Browser is for the pages that only show their data once they run. Nil when there is none. Set it before using the Core.
	Browser Watcher
	// Now is the clock of the tools. A test sets it before using the Core.
	Now func() time.Time

	mu    sync.Mutex
	pages map[string]page
	held  int    // bytes in pages
	base  *rules // the ones it was made with

	settings spec.Settings

	state atomic.Pointer[state]
}

// state changes all at once, so a tool never runs with the steps of one version and the reads of another.
type state struct {
	rules   *rules
	defined map[string]defined // every site with a definition, and the other names people type for it
}

// NewCore makes one with the shops of s and these rules, and no sites. When other rules do not pass, it goes back to these.
//
// The settings of the Core are the ones of s. It fills what is empty in them now and works with that copy: a Core shares
// nothing with another one, and changing Settings afterwards has no effect on how its sites are read.
func NewCore(s shop.Shop, from spec.Rules) (*Core, error) {
	s.Settings = s.Settings.Filled()
	if err := s.Settings.Check(); err != nil {
		return nil, fmt.Errorf("settings: %w", err)
	}
	if x, ok := s.Fetch.(named); ok { // the shops of another Core, which has its own name
		s.Fetch = x.Sender
	}
	if s.Settings.UserAgent != "" && s.Fetch != nil {
		s.Fetch = named{s.Fetch, s.Settings.UserAgent}
	}
	base, err := readyRules(from, s.Settings)
	if err != nil {
		return nil, fmt.Errorf("rules: %w", err)
	}
	g := &Core{Shop: s, pages: map[string]page{}, Now: time.Now, base: base, settings: s.Settings}
	g.Product = g.product
	return g, g.Load(from, nil)
}

func (g *Core) guide(site string) (guide, bool) {
	x := g.state.Load().defined[site]
	return x.guide, len(x.names) > 0
}

func (g *Core) Known(site string) (spec.Recipe, bool) {
	x, ok := g.guide(spec.BareDomain(site))
	return spec.Recipe{Site: x.home}, ok
}

func (g *Core) of(r spec.Recipe) (guide, bool) {
	u, err := url.Parse(r.Site)
	if err != nil || r.Search.URL != "" {
		return guide{}, false
	}
	return g.guide(spec.BareDomain(u.Hostname()))
}

// placed gives the recipe of a shop what its definition says of where it is.
func (d defined) placed(r spec.Recipe) spec.Recipe {
	r.Country, r.Currency, r.Channel = cmp.Or(d.def.Country, r.Country), cmp.Or(d.def.Currency, r.Currency), cmp.Or(d.def.Channel, r.Channel)
	return r
}

func (g *Core) placed(r spec.Recipe) spec.Recipe {
	u, err := url.Parse(r.Site)
	if err != nil {
		return r
	}
	return g.state.Load().defined[spec.BareDomain(u.Hostname())].placed(r)
}

// Find is the one of Shop, in the country and the sales channel that the definition of the shop says.
func (g *Core) Find(ctx context.Context, r spec.Recipe, list []spec.CartItem) ([]shop.Line, []spec.MissingLine, error) {
	return g.Shop.Find(ctx, g.placed(r), list)
}

// CartLink is the one of Shop, in the country and the sales channel that the definition of the shop says.
func (g *Core) CartLink(ctx context.Context, r spec.Recipe, list []spec.CartItem) (spec.ToolResult, error) {
	return g.Shop.CartLink(ctx, g.placed(r), list)
}

// Cart is the one of Shop, in the country and the sales channel that the definition of the shop says.
func (g *Core) Cart(ctx context.Context, r spec.Recipe, list []spec.CartItem) (spec.ShopCart, error) {
	return g.Shop.Cart(ctx, g.placed(r), list)
}

// shop is the site of a definition that has reads and also a search to learn, so both its recipe and its definition tell how to
// read it.
func (g *Core) shop(name string) (site string, ok bool) {
	d := g.state.Load().defined[spec.BareDomain(name)]
	return d.def.Site, d.site != nil && d.def.Example != ""
}

// reading is how the site of a recipe is read when the recipe says how it searches: what its platform gives and, over it, what
// its definition does. The site is nil when neither says anything. It also gives the recipe with its place.
func (g *Core) reading(r spec.Recipe) (*rules, defined, *mapping.Site, spec.Recipe) {
	now := g.state.Load()
	var d defined
	if u, err := url.Parse(r.Site); err == nil {
		d = now.defined[spec.BareDomain(u.Hostname())]
	}
	return now.rules, d, now.rules.joined(d, r), d.placed(r)
}

// Offers are the names of the tools of a site. With the recipe that Known gives, they are the ones of its definition alone. With one
// that says how the site searches, they are the ones of its platform and the ones of its definition together, without its
// search, which is for Searcher.
func (g *Core) Offers(r spec.Recipe) []string {
	if x, ok := g.of(r); ok {
		return slices.Clone(x.names)
	}
	now, _, site, r := g.reading(r)
	return now.inOrder(append(now.offers(site), g.Shop.Offers(r)...))
}

// Use runs one of the tools that Offers names for the same recipe.
func (g *Core) Use(ctx context.Context, r spec.Recipe, name string, in map[string]string) (spec.ToolResult, error) {
	res, err := g.use(ctx, r, name, in)
	return res, g.explain(ctx, err)
}

// say is a sentence of this Core in the language of a call.
func (g *Core) say(ctx context.Context, p spec.Phrase) string { return g.settings.Voice(ctx).Say(p) }

func (g *Core) explain(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	return g.settings.Voice(ctx).Explain(err)
}

func (g *Core) use(ctx context.Context, r spec.Recipe, name string, in map[string]string) (spec.ToolResult, error) {
	x, ok := g.of(r)
	if !ok {
		now, _, site, r := g.reading(r)
		switch {
		case !slices.Contains(now.offers(site), name):
			return g.Shop.Use(ctx, r, name, in)
		case !slices.Contains(now.offers(now.platform(r)), name): // only the definition gives it: its answer is as it says
			return now.tools.Run(ctx, world{g}, site, name, in, g.Now())
		}
		return g.usePlatform(ctx, now, site, name, in)
	}
	if x.tools[name] == nil {
		return spec.ToolResult{}, spec.ErrNotFound
	}
	return x.tools[name](ctx, g, in)
}

// Toolsets are the ones in use, with the steps of every tool written out.
func (g *Core) Toolsets() []spec.Toolset { return slices.Clone(g.state.Load().rules.Toolsets) }

// SiteTools are all the tools a site can have in this Core, in the order people see them and in its language.
func (g *Core) SiteTools() []spec.SiteTool { return slices.Clone(g.state.Load().rules.list) }

// ToolsFor are the tools of one site, as Offers names them, with what its definition says of their inputs: the cities to
// choose, the limits, the units and an example.
//
// They are in the language of the call: see spec.WithLanguage.
func (g *Core) ToolsFor(ctx context.Context, r spec.Recipe) []spec.SiteTool {
	return g.toolsOf(ctx, r, g.Offers(r))
}

func (g *Core) toolsOf(ctx context.Context, r spec.Recipe, names []string) (out []spec.SiteTool) {
	now, d, site, _ := g.reading(r)
	var read []string // the ones that a definition can say something of
	if d.site != nil {
		read = now.tools.Offers(site)
	}
	for _, t := range g.SiteToolsFor(ctx) {
		if !slices.Contains(names, t.Name) {
			continue
		}
		if slices.Contains(read, t.Name) {
			asks := now.tools.Asks(site, t.Name)
			for i, f := range t.Input { // the same ones, in the words of the call
				asks[i].Label, asks[i].Description = f.Label, f.Description
			}
			t.Input = asks
		}
		out = append(out, t)
	}
	return out
}

// SiteToolsFor is SiteTools in the language that spec.WithLanguage asked for.
func (g *Core) SiteToolsFor(ctx context.Context) []spec.SiteTool {
	if spec.LanguageOf(ctx) == "" {
		return g.SiteTools()
	}
	return g.settings.Tools(ctx, g.state.Load().rules.Toolsets)
}

// named says who asks in every request, whichever client sends them: two engines can share one.
type named struct {
	shop.Sender
	agent string
}

func (n named) Send(ctx context.Context, r fetch.Request, jar http.CookieJar) (*fetch.Response, error) {
	headers := map[string]string{}
	maps.Copy(headers, r.Headers)
	headers["User-Agent"], r.Headers = n.agent, headers
	return n.Sender.Send(ctx, r, jar)
}

// askFor keeps each answer a while, so many people asking do not become many visits.
func (g *Core) askFor(ctx context.Context, r fetch.Request, h mapping.Header, keep time.Duration) ([]byte, error) {
	address, key := r.URL, r.URL+" "+string(r.Body)
	if h.Name != "" { // one host can have several shops, each with its value, and what is kept does not name it
		key += fmt.Sprintf(" %s %x", h.Name, sha256.Sum256([]byte(h.Value())))
	}
	if body, ok := g.kept(key); ok {
		return body, nil
	}

	res, err := g.Fetch.Send(ctx, r, nil)
	if err != nil && ctx.Err() == nil { // small sites drop a connection now and then, and reading twice is harmless
		res, err = g.Fetch.Send(ctx, r, nil)
	}
	if err != nil {
		return nil, spec.ErrActionFailed
	}
	asked, err := url.Parse(address)
	switch {
	case err != nil || !spec.OwnHost(spec.BareDomain(asked.Hostname()), res.URL.Hostname()):
		return nil, spec.ErrActionFailed
	case h.Name != "" && !strings.EqualFold(res.URL.Host, asked.Host):
		return nil, spec.ErrActionFailed
	case res.Status == 404:
		return nil, spec.ErrNotFound
	case res.Status == 429:
		busy := *spec.ErrSiteRefused
		busy.Wait = true
		return nil, &busy
	case res.Status == 401 || res.Status == 403:
		return nil, spec.ErrSiteRefused
	case res.Status != 200 && res.Status != 206 || res.Truncated:
		return nil, spec.ErrActionFailed
	}
	body, failed := res.Body, false
	if r.Body != nil {
		if body, failed, err = rpcAnswer(res.Header.Get("Content-Type"), body); err != nil {
			return nil, spec.ErrActionFailed
		}
	}
	if len(res.Received()) <= min(max(r.Max, fetch.MaxBody), fetch.MaxPage) && !failed {
		g.put(key, body, keep)
	}
	return body, nil
}

func (g *Core) kept(key string) ([]byte, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	p, ok := g.pages[key]
	return p.body, ok && time.Now().Before(p.until)
}

func (g *Core) put(key string, body []byte, keep time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.pages) >= maxPages || g.held+len(body) > maxKept {
		clear(g.pages)
		g.held = 0
	}
	g.held += len(body) - len(g.pages[key].body)
	g.pages[key] = page{body, time.Now().Add(keep)}
}
