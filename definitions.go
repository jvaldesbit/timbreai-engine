package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

type defined struct {
	guide // empty when it is only listed
	site  *mapping.Site
	def   spec.Definition
}

var brandColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// checkListing looks at how the site is shown and at its official pages.
func checkListing(d spec.Definition) error {
	if d.Site == "" || d.Site != spec.BareDomain(d.Site) || !strings.Contains(d.Site, ".") {
		return errors.New("site: write the bare domain, such as example.com")
	}
	if d.Name == "" || d.Name != spec.CleanLine(d.Name) || utf8.RuneCountInString(d.Name) > 80 {
		return errors.New("name: from 1 to 80 letters")
	}
	if !slices.Contains(spec.CatalogCategories, d.Category) {
		return fmt.Errorf("category: there is no %q", d.Category)
	}
	if d.Address != "" && (!spec.OwnHost(d.Site, d.Address) || spec.OfficialPage("https://"+d.Address) != nil || strings.Contains(d.Address, "/")) {
		return errors.New("address: it must be a host of the site, such as www.example.com")
	}
	for _, x := range d.Also {
		if x != spec.BareDomain(x) || !strings.Contains(x, ".") || x == d.Site || len(d.Also) > 5 {
			return errors.New("also: up to 5 bare domains")
		}
	}
	if len(d.Example) > 100 || len(d.Sells) > 400 || len(d.Note) > 600 {
		return errors.New("example, sells or note: too long")
	}
	for _, x := range d.Login {
		if !slices.Contains([]spec.LoginMethod{spec.LoginCode, spec.LoginPassword, spec.LoginTwoSteps, spec.LoginGoogle, spec.LoginFacebook}, x) {
			return fmt.Errorf("login: there is no %q", x)
		}
	}
	if d.Color != "" && !brandColor.MatchString(d.Color) {
		return errors.New("color: write it as #dc0000")
	}
	if d.Logo != "" && !spec.IsLogoPath(d.Logo) {
		return errors.New("logo: upload it, or use one of the website")
	}
	if d.AccountPage != "" && mapping.OwnAddress(d.Site, d.AccountPage) != nil {
		return errors.New("account_page: it must be an https address of the site")
	}
	if len(d.Procedures) > 40 {
		return errors.New("procedures: up to 40")
	}
	for i, p := range d.Procedures {
		if p.Name == "" || len(p.Name) > 200 || len(p.Summary) > 800 {
			return fmt.Errorf("procedures[%d]: it needs a name, and a summary of up to 800 letters", i)
		}
		for _, x := range []string{p.URL, p.Source, p.Booking} {
			if x != "" && spec.OfficialPage(x) != nil || p.URL == "" {
				return fmt.Errorf("procedures[%d]: its pages must be whole https addresses", i)
			}
		}
	}
	return nil
}

// prepare checks a whole definition and leaves its site ready to use. Its error says where the mistake is.
func (r *rules) prepare(d spec.Definition) (out defined, err error) {
	if err = checkListing(d); err != nil {
		return out, err
	}
	read := len(d.Reads) > 0 || d.Near || d.Prices != "" || d.Note != ""
	switch {
	case (read || len(d.Procedures) > 0) != (d.Example == ""):
		return out, errors.New("example: a shop needs a search that works, and a site with tools of its own has none")
	case !read && len(d.Procedures) == 0:
		return defined{def: d}, nil
	}
	if u, e := url.Parse(d.Home); e != nil || mapping.OwnAddress(d.Site, d.Home) != nil || u.RawQuery != "" {
		return out, errors.New("home: it must be an https address of the site")
	}
	if d.Prices != "" && mapping.OwnAddress(d.Site, d.Prices) != nil {
		return out, errors.New("prices: it must be an https address of the site")
	}
	facts := mapping.Scope{"site": d.Site, "name": d.Name, "home": d.Home, "note": d.Note, "near": d.Near, "prices": nil}
	if d.Prices != "" {
		facts["prices"] = d.Prices
	}
	site, err := r.tools.Site(d.Site, facts, d.Reads)
	if err != nil {
		return out, err
	}
	if len(d.Procedures) > 0 {
		site = official(site, d.Procedures)
	}
	names := r.tools.Offers(site)
	for tool, list := range d.Tries {
		if !slices.Contains(names, tool) || len(list) == 0 || len(list) > 4 {
			return out, fmt.Errorf("tries: this site has no %s, or it does not have from 1 to 4 tries", tool)
		}
		if err := mapping.CheckTries(list); err != nil {
			return out, fmt.Errorf("tries: %w", err)
		}
	}
	if len(names) == 0 {
		return out, errors.New("reads: no tool can work with these alone")
	}
	out = defined{guide{d.Home, names, map[string]tool{}}, site, d}
	for _, name := range names {
		out.tools[name] = func(ctx context.Context, g *Core, in map[string]string) (spec.ToolResult, error) {
			return r.tools.Run(ctx, world{g}, site, name, in, g.now())
		}
	}
	return out, nil
}

// Load changes the definitions in use, all at once and without stopping. One that does not pass is left out and told
// in the error, and its site stays with the definition of its file.
func (g *Core) Load(from spec.Rules, list []spec.Definition) error {
	now, failed := g.rulesFor(from)
	next := map[string]defined{}
	for _, d := range list {
		x, err := now.prepare(d)
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", d.Site, err))
			continue
		}
		next[d.Site] = x
	}
	for _, x := range slices.Collect(maps.Values(next)) {
		for _, name := range x.def.Also {
			if _, taken := next[name]; !taken {
				next[name] = x
			}
		}
	}
	spec.UseToolsets(now.Toolsets)
	g.state.Store(&state{now, next})
	return failed
}

// rulesFor prepares the rules. When they do not pass, the ones of the program stay and the error tells.
func (g *Core) rulesFor(from spec.Rules) (*rules, error) {
	if reflect.DeepEqual(from, spec.RuleFiles()) {
		return original(), nil
	}
	x, err := from.Ready()
	var r *rules
	if err == nil {
		r, err = compileRules(x)
	}
	if err == nil {
		r.written = from
		return r, nil
	}
	return original(), fmt.Errorf("rules: %w", err)
}

// original are the rules that come with the program, and originalSites its files read with them.
var original = sync.OnceValue(func() *rules {
	x, bad := spec.RuleFiles().Ready()
	r, bad2 := compileRules(x)
	if bad = errors.Join(bad, bad2); bad != nil {
		panic(bad) // embedded: a test reads them
	}
	r.written = spec.RuleFiles()
	return r
})

// Tries are inputs worth trying with a tool of the engine, given what the others answered. site is a domain or an address.
func (g *Core) Tries(site, tool string, answers map[string]map[string]any) []map[string]string {
	if u, err := url.Parse(site); err == nil && u.Host != "" {
		site = u.Hostname()
	}
	now := g.state.Load()
	return now.rules.tools.Tries(tool, now.defined[spec.BareDomain(site)].def.Tries[tool], answers, g.now())
}

// Sites are the ones to list, by domain, as the definitions in use say.
func (g *Core) Sites() (out []spec.CatalogSite) {
	all := g.state.Load().defined
	for _, name := range slices.Sorted(maps.Keys(all)) {
		if x := all[name]; name == x.def.Site && !x.def.Hidden {
			out = append(out, x.def.Listing())
		}
	}
	return out
}

func (g *Core) Check(d spec.Definition) error {
	if _, err := g.state.Load().rules.prepare(d); err != nil {
		return spec.Invalid(map[string]string{"definition": err.Error()})
	}
	return nil
}

// Try uses the real site with a definition that is not in use yet: its official pages, or every tool it gives.
func (g *Core) Try(ctx context.Context, d spec.Definition) (out spec.DefinitionTrial, err error) {
	return g.try(ctx, g.state.Load().rules, d)
}

func (g *Core) try(ctx context.Context, r *rules, d spec.Definition) (out spec.DefinitionTrial, err error) {
	out.Answers = []spec.ToolTrial{}
	x, err := r.prepare(d)
	if err != nil {
		return out, spec.Invalid(map[string]string{"definition": err.Error()})
	}
	begin := time.Now()
	if len(d.Procedures) > 0 {
		out.Tried, out.Pages, out.Procedures = true, len(d.Procedures), g.open(ctx, d.Procedures)
		if out.TookMs = time.Since(begin).Milliseconds(); out.Procedures == 0 {
			return out, spec.Invalid(map[string]string{"definition": "procedures: none of its pages opened"})
		}
	}
	if x.site == nil {
		return out, nil // the daily check searches it
	}
	out.Tried = true
	names := r.tools.Offers(x.site)
	why := map[string]error{}
	good := spec.TryTools(names, func(tool string, answers map[string]map[string]any) []map[string]string {
		return r.tools.Tries(tool, d.Tries[tool], answers, g.now())
	}, func(tool string, in map[string]string) (map[string]any, error) {
		res, err := x.tools[tool](ctx, g, in)
		if why[tool] = err; err == nil && spec.EmptyAnswer(res.Data) {
			err = spec.ErrNotFound
		}
		return res.Data, err
	})
	for _, name := range names {
		if good[name] == nil {
			reason := "the site gave nothing for it"
			if why[name] != nil {
				reason = why[name].Error()
			}
			return out, spec.Invalid(map[string]string{"definition": name + ": " + reason})
		}
		out.Answers = append(out.Answers, spec.ToolTrial{Tool: name, Rows: spec.AnswerRows(good[name])})
	}
	out.TookMs = time.Since(begin).Milliseconds()
	return out, nil
}
