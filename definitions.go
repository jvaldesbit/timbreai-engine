package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

type defined struct {
	guide // empty when it is only listed
	site  *mapping.Site
	extra any
	def   spec.Definition
	from  Definition // the one that was loaded, of which def is a part
	asWas string     // from, as it was when it was prepared
}

var brandColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// checkListing looks at how the site is shown and at its official pages.
func checkListing(d spec.Definition, s spec.Settings) error {
	example := s.Voice(context.Background()).Say(spec.Phrase{Key: "example.site"})
	if d.Site == "" || d.Site != spec.BareDomain(d.Site) || !strings.Contains(d.Site, ".") {
		return errors.New("site: write the bare domain, such as " + example)
	}
	if d.Name == "" || d.Name != spec.CleanLine(d.Name) || utf8.RuneCountInString(d.Name) > 80 {
		return errors.New("name: from 1 to 80 letters")
	}
	if !slices.Contains(s.Categories, d.Category) {
		return fmt.Errorf("category: there is no %q", d.Category)
	}
	if d.Address != "" && (!spec.OwnHost(d.Site, d.Address) || spec.OfficialPage("https://"+d.Address) != nil || strings.Contains(d.Address, "/")) {
		return errors.New("address: it must be a host of the site, such as www." + example)
	}
	for _, x := range d.Also {
		if x != spec.BareDomain(x) || !strings.Contains(x, ".") || x == d.Site || len(d.Also) > 5 {
			return errors.New("also: up to 5 bare domains")
		}
	}
	if err := spec.CheckPlace(d.Country, d.Currency, d.Channel); err != nil {
		return err
	}
	if err := spec.CheckServes(d.Serves); err != nil {
		return err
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

// citiesOf are the names of the only city that a site serves, and of the one to take when nobody says any: that one, or the
// one of the engine if the site can serve it. They are empty when there is none.
func citiesOf(d spec.Definition, s spec.Settings) (only, usual string) {
	if len(d.Serves) == 1 && d.Serves[0] != spec.Everywhere {
		only = s.CityName(d.Serves[0])
		return only, only
	}
	if len(d.Serves) == 0 || d.Listing().ServesCity(s.DefaultCity) {
		usual = s.CityName(s.DefaultCity)
	}
	return "", usual
}

// prepare checks a whole definition and leaves its site ready to use. Its error says where the mistake is.
func (r *rules) prepare(from Definition) (out defined, err error) {
	d := from.Reading()
	if err = checkListing(d, r.settings); err == nil {
		err = from.Check()
	}
	if err != nil {
		return out, err
	}
	read := len(d.Reads) > 0 || d.Near || d.Prices != "" || d.Note != ""
	switch {
	case !read && len(d.Procedures) == 0 && d.Example == "":
		return out, errors.New("example: a shop needs a search that works, and any other site needs reads or procedures")
	case !read && len(d.Procedures) == 0:
		if len(d.Inputs) > 0 {
			return out, errors.New("inputs: they are of the tools of a site with reads or procedures")
		}
		_, extra, err := from.Extend(r.tools, nil)
		return defined{extra: extra, def: d, from: from}, err
	}
	if u, e := url.Parse(d.Home); e != nil || mapping.OwnAddress(d.Site, d.Home) != nil || u.RawQuery != "" {
		return out, errors.New("home: it must be an https address of the site")
	}
	if d.Prices != "" && mapping.OwnAddress(d.Site, d.Prices) != nil {
		return out, errors.New("prices: it must be an https address of the site")
	}
	facts := mapping.Scope{"site": d.Site, "name": d.Name, "home": d.Home, "note": d.Note, "near": d.Near, "prices": nil, "country": d.Country, "currency": d.Currency}
	facts["city"], facts["default_city"] = citiesOf(d, r.settings)
	if d.Prices != "" {
		facts["prices"] = d.Prices
	}
	site, err := r.tools.Site(d.Site, facts, d.Reads)
	if err != nil {
		return out, err
	}
	if site, err = r.tools.WithInputs(site, d.Inputs); err != nil {
		return out, err
	}
	site, extra, err := from.Extend(r.tools, site)
	if err != nil {
		return out, err
	}
	if len(d.Procedures) > 0 {
		site = official(r.tools, site, d.Procedures)
	}
	names := r.tools.Offers(site)
	for tool, list := range d.Tries {
		if !slices.Contains(names, tool) || len(list) == 0 || len(list) > 4 {
			return out, fmt.Errorf("tries: this site has no %s, or it does not have from 1 to 4 tries", tool)
		}
		if err := r.tools.CheckTries(list); err != nil {
			return out, fmt.Errorf("tries: %w", err)
		}
	}
	if len(names) == 0 {
		return out, errors.New("reads: no tool can work with these alone")
	}
	out = defined{guide: guide{d.Home, names, map[string]tool{}}, site: site, extra: extra, def: d, from: from}
	for _, name := range names {
		out.tools[name] = func(ctx context.Context, g *Core, in map[string]string) (spec.ToolResult, error) {
			return r.tools.Run(ctx, world{g}, site, name, in, g.Now())
		}
	}
	return out, nil
}

// Load changes the rules and the definitions in use, all at once and without stopping. The definitions replace the ones
// that were loaded before. When a site comes twice the last one stays, unless it does not pass: then the one before it
// does, and the error tells. So a program can put the definitions it trusts first. Those that did not change since the
// last Load are not prepared again. When the rules do not pass, the ones the Core was made with are used.
func (g *Core) Load(from spec.Rules, list []Definition) error {
	before := g.state.Load()
	now, failed := g.rulesFor(from)
	next := map[string]defined{}
	for _, d := range list {
		site, written := d.Reading().Site, asWritten(d)
		var x defined
		if before != nil && before.rules == now {
			x = before.defined[site]
		}
		var err error
		if written == "" || x.asWas != written {
			x, err = now.prepare(d)
			x.asWas = written
		}
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", site, err))
			continue
		}
		next[site] = x
	}
	for _, x := range slices.Collect(maps.Values(next)) {
		for _, name := range x.def.Also {
			if _, taken := next[name]; !taken {
				next[name] = x
			}
		}
	}
	g.state.Store(&state{now, next})
	return failed
}

// asWritten tells whether two are the same even when somebody changes one after giving it to us. It is empty for what
// cannot be written, which is never the same as anything.
func asWritten(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(raw)
}

// rulesFor prepares the rules, unless they are the ones in use or the ones it was made with, which are ready.
func (g *Core) rulesFor(from spec.Rules) (*rules, error) {
	ready := []*rules{g.base}
	if now := g.state.Load(); now != nil {
		ready = append(ready, now.rules)
	}
	written := asWritten(from)
	for _, r := range ready {
		if written != "" && r.asWas == written {
			return r, nil
		}
	}
	r, err := readyRules(from, g.settings)
	if err != nil {
		return g.base, fmt.Errorf("rules: %w", err)
	}
	return r, nil
}

// Tries are inputs worth trying with a tool of the engine, given what the others answered. site is a domain or an address.
func (g *Core) Tries(site, tool string, answers map[string]map[string]any) []map[string]string {
	if u, err := url.Parse(site); err == nil && u.Host != "" {
		site = u.Hostname()
	}
	now := g.state.Load()
	return now.rules.tools.Tries(tool, now.defined[spec.BareDomain(site)].def.Tries[tool], answers, g.Now())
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

// Check tells whether a definition passes with the rules in use, without using it.
func (g *Core) Check(d Definition) error {
	if _, err := g.state.Load().rules.prepare(d); err != nil {
		return g.explain(context.Background(), spec.Invalid(map[string]string{"definition": err.Error()}))
	}
	return nil
}

// Try uses the real site with a definition that is not in use yet: its official pages, or every tool it gives.
func (g *Core) Try(ctx context.Context, d Definition) (out spec.DefinitionTrial, err error) {
	out, err = g.try(ctx, g.state.Load().rules, d)
	return out, g.explain(ctx, err)
}

func (g *Core) try(ctx context.Context, r *rules, from Definition) (out spec.DefinitionTrial, err error) {
	out.Answers = []spec.ToolTrial{}
	x, err := r.prepare(from)
	if err != nil {
		return out, spec.Invalid(map[string]string{"definition": err.Error()})
	}
	d := x.def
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
		return r.tools.Tries(tool, d.Tries[tool], answers, g.Now())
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
