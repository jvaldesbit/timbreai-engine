package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// rules are what serves many sites at once: what the tools do and how each platform is read. They change as a whole.
type rules struct {
	spec.Rules
	settings spec.Settings // of the Core they belong to
	written  spec.Rules    // before Ready, to change one and compile it again
	asWas    string        // written, as it was then
	tools    *mapping.Tools
	list     []spec.SiteTool // what every tool is, in the order people see them
	sites    sync.Map        // platform and host → *mapping.Site, prepared the first time somebody asks
}

func compileRules(from spec.Rules, s spec.Settings) (*rules, error) {
	t, err := mapping.CompileToolsFor(s, from.Toolsets)
	if err != nil {
		return nil, err
	}
	r := &rules{Rules: from, settings: s, tools: t, list: s.Tools(context.Background(), from.Toolsets)}
	for i, p := range from.Platforms {
		if p.Name == "" || p.Title == "" || slices.ContainsFunc(p.Matches, func(s string) bool { return len(s) < 8 }) {
			return nil, fmt.Errorf("%s: name and title are needed, and each match has at least 8 letters", p.Name)
		}
		if slices.ContainsFunc(from.Platforms[:i], func(o spec.Platform) bool { return o.Name == p.Name }) {
			return nil, fmt.Errorf("%s: there are two", p.Name)
		}
		if err := p.Learn.Check(); err != nil {
			return nil, fmt.Errorf("%s: %w", p.Name, err)
		}
		x, err := r.at(p, "www.example.com", spec.Recipe{})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p.Name, err)
		}
		if len(t.Offers(x)) == 0 {
			return nil, fmt.Errorf("%s: reads: no tool can work with these alone", p.Name)
		}
	}
	return r, nil
}

// readyRules compiles rules as they are written in their files.
func readyRules(written spec.Rules, s spec.Settings) (*rules, error) {
	x, err := written.Ready()
	if err != nil {
		return nil, err
	}
	r, err := compileRules(x.For(s), s)
	if err != nil {
		return nil, err
	}
	r.written, r.asWas = written, asWritten(written)
	return r, nil
}

// at is how the site of a platform at a host is read. The recipe says its country and its currency, when they are known.
func (r *rules) at(p spec.Platform, host string, x spec.Recipe) (*mapping.Site, error) {
	key := strings.Join([]string{p.Name, host, x.Country, x.Currency}, " ")
	if ready, ok := r.sites.Load(key); ok {
		return ready.(*mapping.Site), nil
	}
	reads, err := p.ReadsWith(host, r.settings)
	if err != nil {
		return nil, err
	}
	site := spec.BareDomain(host)
	out, err := r.tools.Site(site, mapping.Scope{"site": site, "name": site, "home": "https://" + host + "/", "note": "", "near": false, "prices": nil, "country": x.Country, "currency": x.Currency}, reads)
	if err == nil {
		r.sites.Store(key, out)
	}
	return out, err
}

// placeOf is the host that a platform file reads and the path that tells which file. A search that was learned for lack of the one
// of the file can be at another company: then the recipe says the host.
func placeOf(x spec.Recipe) (host, path string, ok bool) {
	host, path, ok = shop.At(x)
	if x.PlatformAt != "" {
		return x.PlatformAt, path, true
	}
	return host, path, ok
}

// named is the platform that a site answers like, or nil.
func (r *rules) named(x spec.Recipe) *spec.Platform {
	_, path, ok := placeOf(x)
	is := func(p spec.Platform) bool { return p.Match(path) }
	if x.Platform != "" {
		is = func(p spec.Platform) bool { return p.Name == x.Platform }
	}
	if i := slices.IndexFunc(r.Platforms, is); ok && i >= 0 {
		return &r.Platforms[i]
	}
	return nil
}

// platform is how the site of a recipe is read, or nil.
func (r *rules) platform(x spec.Recipe) *mapping.Site {
	p := r.named(x)
	if p == nil {
		return nil
	}
	host, _, _ := placeOf(x)
	site, _ := r.at(*p, host, x) // it was already prepared once, for another host
	return site
}

// joined is how the site of a recipe is read with its definition, if it has one: the definition goes first, read by read, and its
// platform gives the others. It is nil when neither says anything.
func (r *rules) joined(d defined, x spec.Recipe) *mapping.Site {
	base := r.platform(d.placed(x))
	if d.site == nil {
		return base
	}
	return d.site.Over(base)
}

func (r *rules) offers(s *mapping.Site) []string {
	if s == nil {
		return nil
	}
	return slices.DeleteFunc(r.tools.Offers(s), func(name string) bool { return name == spec.ToolSearch })
}

// inOrder puts the tools as people see them, each one once.
func (r *rules) inOrder(names []string) (out []string) {
	for _, t := range r.list {
		if slices.Contains(names, t.Name) {
			out = append(out, t.Name)
		}
	}
	return out
}

// typed gives what a shop answers the types that carts, protocols and the daily check work with.
func typed(res spec.ToolResult) (spec.ToolResult, error) {
	var err error
	take := func(key string, out any) bool {
		v, ok := res.Data[key]
		if !ok {
			return false
		}
		raw, bad := json.Marshal(v)
		err = errors.Join(err, bad, json.Unmarshal(raw, out))
		return true
	}
	items := []spec.ResultItem{}
	if take("items", &items) {
		for i := range items {
			items[i].Image = picture(items[i].Image)
		}
		res.Data["items"] = items
	}
	categories := []spec.SiteCategory{}
	if take("categories", &categories) {
		res.Data["categories"] = categories
	}
	var product struct {
		spec.Product
		Variants []struct {
			spec.Variant
			Seller string `json:"seller"`
		} `json:"variants"`
	}
	if take("product", &product) {
		p := product.Product
		p.Image, p.Variants, p.Attributes = picture(p.Image), []spec.Variant{}, slices.DeleteFunc(append([]spec.Attribute{}, p.Attributes...), func(a spec.Attribute) bool { return a.Value == "" })
		for _, v := range product.Variants {
			v.Variant.Seller = v.Seller
			p.Variants = append(p.Variants, v.Variant)
		}
		res.Data["product"] = p
	}
	if err != nil {
		return spec.ToolResult{}, spec.ErrActionFailed
	}
	return res, nil
}

func picture(s string) string {
	if strings.HasPrefix(s, "//") {
		s = "https:" + s
	}
	if !strings.HasPrefix(s, "https://") {
		return ""
	}
	return s
}

func (g *Core) usePlatform(ctx context.Context, r *rules, site *mapping.Site, tool string, in map[string]string) (spec.ToolResult, error) {
	res, err := r.tools.Run(ctx, world{g}, site, tool, in, g.Now())
	if err != nil {
		return res, err
	}
	if v, ok := res.Data["product"]; tool == spec.ToolProduct && (!ok || v == nil) {
		return spec.ToolResult{}, spec.ErrNotFound
	}
	return typed(res)
}

// product is for what still needs code: a cart, or what a delivery costs.
func (g *Core) product(ctx context.Context, r spec.Recipe, at string) (spec.Product, error) {
	res, err := g.Use(ctx, r, spec.ToolProduct, map[string]string{"product": at})
	if err != nil {
		return spec.Product{}, err
	}
	p, ok := res.Data["product"].(spec.Product)
	if !ok {
		return p, spec.ErrNotFound
	}
	return p, nil
}

// Rules are the ones in use, as they are written in their files.
func (g *Core) Rules() spec.Rules { return g.state.Load().rules.written }

// Learner works out how a site searches when nothing else tells. One that also has the method For of spec.LearnerFor gets
// the settings of the engine.
type Learner = spec.Learner

// settled gives a learner the settings of an engine, if it takes them and nobody gave it others.
func settled(l Learner, s spec.Settings) Learner {
	if x, ok := l.(spec.LearnerFor); ok {
		return x.For(s)
	}
	return l
}

// silent tells that nobody can search a site: it is known by its page alone, so its address of search was never tried, and neither
// the file of its platform nor its definition reads one.
func (g *Core) silent(r spec.Recipe) bool {
	now, _, site, r := g.reading(r)
	p := now.named(r)
	if p == nil || r.PlatformAt != "" { // its search was learned
		return false
	}
	_, path, _ := shop.At(r)
	return !p.Match(path) && (site == nil || !slices.Contains(now.tools.Offers(site), spec.ToolSearch))
}

// Searcher searches a site the way its platform prefers, and by what was learned otherwise.
type Searcher struct {
	Learner
	Core *Core
}

func (s Searcher) Search(ctx context.Context, host string, r spec.Recipe, word string) (spec.ActionResult, error) {
	res, err := s.search(ctx, host, r, word)
	return res, s.Core.explain(ctx, err)
}

func (s Searcher) search(ctx context.Context, host string, r spec.Recipe, word string) (spec.ActionResult, error) {
	now, d, site, r := s.Core.reading(r)
	if s.Core.silent(r) {
		return spec.ActionResult{}, spec.ErrNotFound
	}
	own := d.site != nil && slices.Contains(now.tools.Offers(d.site), spec.ToolSearch) // its definition says how it searches
	if site != nil && (own || r.PlatformAt == "" && r.CheckWith(host, s.Core.settings.SearchHosts) == nil) && slices.Contains(now.tools.Offers(site), spec.ToolSearch) {
		res, err := s.Core.usePlatform(ctx, now, site, spec.ToolSearch, map[string]string{"query": word})
		if items, ok := res.Data["items"].([]spec.ResultItem); err == nil && ok && len(items) > 0 {
			return spec.ActionResult{Message: cmp.Or(res.Message, s.Core.say(ctx, spec.Phrase{Key: "search.results", Args: spec.Args{"n": len(items)}})), Items: items}, nil
		}
		if ctx.Err() != nil {
			return spec.ActionResult{}, spec.ErrActionFailed
		}
		if own || r.Platform != "" { // nobody else knows how to read it: what the file says is the answer, also a refusal
			if err != nil {
				return spec.ActionResult{}, err
			}
			return spec.ActionResult{Message: s.Core.say(ctx, spec.Phrase{Key: "search.none"}), Items: []spec.ResultItem{}}, nil
		}
	}
	return settled(s.Learner, s.Core.settings).Search(ctx, host, r, word)
}

// change compiles the rules in use with one changed, and checks every site with them. Its error says where it is wrong.
func (g *Core) change(f *spec.RuleFile) (*rules, error) {
	now := g.state.Load()
	wrong := func(err error) error { return spec.Invalid(map[string]string{"rule": err.Error()}) }
	written, err := now.rules.written.With(f)
	if err != nil {
		return nil, wrong(err)
	}
	next, err := readyRules(written, g.settings)
	if err != nil {
		return nil, wrong(err)
	}
	for _, site := range slices.Sorted(maps.Keys(now.defined)) {
		if x := now.defined[site]; x.def.Site == site {
			if _, err := next.prepare(x.from); err != nil {
				return nil, wrong(fmt.Errorf("%s would stop working: %w", site, err))
			}
		}
	}
	return next, nil
}

// uses are the listed sites that one of the rules serves.
func (g *Core) uses(r *rules, kind spec.RuleKind, name string, recipes map[string]spec.Recipe) (out []string) {
	var tools []string
	for _, t := range r.Toolsets {
		if kind == spec.RuleTools && t.Kind == name {
			for _, p := range t.Tools {
				tools = append(tools, p.Name)
			}
		}
	}
	mine := func(s *mapping.Site) bool {
		return s != nil && slices.ContainsFunc(append(r.tools.Offers(s), r.tools.OwnOffers(s)...), func(n string) bool { return slices.Contains(tools, n) })
	}
	defs := g.state.Load().defined
	for _, s := range g.Sites() {
		d, x := defs[s.Domain], recipes[s.Domain] // without a recipe no platform is known
		if p := r.named(x); kind == spec.RulePlatform && p != nil && p.Name == name || mine(r.joined(d, x)) {
			out = append(out, s.Domain)
		}
	}
	return out
}

// RuleSites tells the listed sites that one of the rules in use serves.
func (g *Core) RuleSites(kind spec.RuleKind, name string, recipes map[string]spec.Recipe) []string {
	return g.uses(g.state.Load().rules, kind, name, recipes)
}

// CheckRule tells what a change would touch: the sites it serves now or would serve, and what agents would miss.
func (g *Core) CheckRule(f *spec.RuleFile, recipes map[string]spec.Recipe) (sites, breaks []string, err error) {
	next, err := g.change(f)
	if err != nil {
		return nil, nil, g.explain(context.Background(), err)
	}
	now := g.state.Load().rules
	sites = append(g.uses(now, f.Kind, f.Name, recipes), g.uses(next, f.Kind, f.Name, recipes)...)
	slices.Sort(sites)
	return slices.Compact(sites), spec.Breaks(now.Toolsets, next.Toolsets), nil
}

// TryRule uses every tool of a real site with a change. What fails is tried again without it, to know whose fault it is.
func (g *Core) TryRule(ctx context.Context, f spec.RuleFile, s spec.CatalogSite, x spec.Recipe) (out spec.RuleTrial, err error) {
	defer func() { err = g.explain(ctx, err) }()
	begin := time.Now()
	out = spec.RuleTrial{Site: s.Domain, Answers: []spec.ToolTrial{}}
	next, err := g.change(&f)
	if err != nil {
		return out, err
	}
	good, why, err := g.answers(ctx, next, s, x)
	if err != nil {
		return out, err
	}
	out.OK = true
	for _, t := range good {
		out.Answers = append(out.Answers, t)
	}
	slices.SortFunc(out.Answers, func(a, b spec.ToolTrial) int { return strings.Compare(a.Tool, b.Tool) })
	before := g.state.Load().rules
	now, _, err := g.offered(before, s, x)
	if err != nil {
		return out, err
	}
	lost := slices.DeleteFunc(slices.Clone(now), func(n string) bool { _, ok := good[n]; return ok })
	if len(lost) > 0 || len(why) > 0 {
		old, _, err := g.answers(ctx, before, s, x)
		if err != nil {
			return out, err
		}
		told := func(a, b string) int { // the one that says why goes first: the others only lacked what it gives
			quiet := func(n string) int {
				if why[n] == "" || why[n] == nothingFound {
					return 1
				}
				return 0
			}
			return cmp.Or(quiet(a)-quiet(b), strings.Compare(a, b))
		}
		slices.SortFunc(lost, told)
		for _, n := range slices.SortedFunc(maps.Keys(why), told) {
			out.Problem = cmp.Or(out.Problem, n+": "+why[n])
			if !slices.Contains(now, n) {
				out.OK = false // a tool that it promises and never answered
			}
		}
		for _, n := range lost {
			if _, worked := old[n]; worked {
				out.OK, out.Problem = false, n+": "+cmp.Or(why[n], "this site would no longer have it")
				break
			}
		}
		out.Already = out.OK
	}
	if ctx.Err() != nil {
		return out, spec.ErrActionFailed
	}
	out.TookMs = time.Since(begin).Milliseconds()
	return out, nil
}

func (g *Core) offered(r *rules, s spec.CatalogSite, x spec.Recipe) ([]string, *mapping.Site, error) {
	d := g.state.Load().defined[s.Domain]
	if d.site != nil {
		p, err := r.prepare(d.from)
		if err != nil {
			return nil, nil, spec.Invalid(map[string]string{"rule": err.Error()})
		}
		d = p
	}
	site := r.joined(d, x)
	if site == nil {
		return nil, nil, nil
	}
	names := r.tools.Offers(site)
	if x.PlatformAt != "" && (d.site == nil || !slices.Contains(r.tools.Offers(d.site), spec.ToolSearch)) { // it is not the file that searches there
		names = slices.DeleteFunc(names, func(n string) bool { return n == spec.ToolSearch })
	}
	return names, site, nil
}

const nothingFound = "the site gave nothing for it"

func (g *Core) answers(ctx context.Context, r *rules, s spec.CatalogSite, x spec.Recipe) (good map[string]spec.ToolTrial, why map[string]string, err error) {
	names, site, err := g.offered(r, s, x)
	if err != nil {
		return nil, nil, err
	}
	own := g.state.Load().defined[s.Domain].def.Tries
	failed := map[string]string{}
	data := spec.TryTools(names, func(tool string, answers map[string]map[string]any) []map[string]string {
		if tool == spec.ToolSearch {
			return []map[string]string{{"query": s.Example}}
		}
		return r.tools.Tries(tool, own[tool], answers, g.Now())
	}, func(tool string, in map[string]string) (map[string]any, error) {
		res, err := r.tools.Run(ctx, world{g}, site, tool, in, g.Now())
		if err == nil && spec.EmptyAnswer(res.Data) {
			err = spec.ErrNotFound
		}
		if err != nil {
			failed[tool] = err.Error()
		}
		return res.Data, err
	})
	good, why = map[string]spec.ToolTrial{}, map[string]string{}
	for _, n := range names {
		if data[n] != nil {
			good[n] = spec.ToolTrial{Tool: n, Rows: spec.AnswerRows(data[n])}
		} else {
			why[n] = cmp.Or(failed[n], nothingFound)
		}
	}
	return good, why, nil
}
