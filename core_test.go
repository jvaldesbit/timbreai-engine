package engine_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// member is a definition of a program that keeps more than the engine reads: what a site has for one person.
type member struct {
	spec.Definition
	Level string                 `json:"level"`
	Own   map[string][]spec.Read `json:"own"`
}

// prepared is of the whole package, so the tests that load a member do not run in parallel.
var prepared []string

func (m member) Reading() spec.Definition { return m.Definition }

func (m member) Check() error {
	if m.Level == "" {
		return errors.New("level: it is missing")
	}
	return nil
}

func (m member) Extend(t *mapping.Tools, s *mapping.Site) (*mapping.Site, any, error) {
	prepared = append(prepared, m.Site)
	if s == nil {
		if m.Own != nil {
			return nil, nil, errors.New("own: it needs the reads of the site")
		}
		return nil, m.Level, nil
	}
	s, err := t.Own(s, m.Own, nil)
	return s, m.Level, err
}

// signedIn is the world of that program, which has the session of the person.
type signedIn struct {
	mapping.World
	asked []string
}

func (w *signedIn) Ask(ctx context.Context, r mapping.Request) ([]byte, error) {
	if !r.Own {
		return w.World.Ask(ctx, r)
	}
	w.asked = append(w.asked, r.URL)
	return []byte(`{"points":"7"}`), nil
}

func club(t *testing.T) (spec.Rules, member) {
	t.Helper()
	set, err := spec.ParseToolset([]byte(`{"kind":"club",
		"reads":{"welcome":{"fields":["text"],"need":["text"]},"points":{"fields":["points"],"need":["points"]}},
		"tools":[
			{"name":"get_welcome","title":"Welcome","description":"What the club says.","effect":"read","input":[],"output":[{"name":"text","type":"text"}],
			 "ways":[{"steps":[{"as":"w","read":"welcome"}],"return":{"text":"w[0].text"}}]},
			{"name":"get_points","title":"Points","description":"The points of the person.","effect":"read","login":true,"input":[],"output":[{"name":"points","type":"text"}],
			 "ways":[{"steps":[{"as":"p","read":"points"}],"return":{"points":"p[0].points"}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	rules := spec.RuleFiles()
	rules.Toolsets = append(slices.Clone(rules.Toolsets), set)
	read := func(kind, field string) map[string][]spec.Read {
		return map[string][]spec.Read{kind: {{Request: spec.DefinitionRequest{URL: "https://club.example/" + kind},
			Each: []string{"[root] as x"}, Fields: map[string]string{field: "x." + field}}}}
	}
	return rules, member{Level: "gold", Own: read("points", "points"), Definition: spec.Definition{Site: "club.example", Name: "Club", Category: "sports",
		Home: "https://club.example/", Also: []string{"clubs.example"}, Reads: read("welcome", "text")}}
}

func clubCore(t *testing.T) (*engine.Core, spec.Rules, member) {
	t.Helper()
	rules, m := club(t)
	g, err := engine.NewCore(shop.Shop{Fetch: pages{"https://club.example/welcome": `{"text":"Hello"}`}}, rules)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Load(rules, []engine.Definition{m}); err != nil {
		t.Fatal(err)
	}
	return g, rules, m
}

func TestAProgramAddsWhatASiteHasForOnePerson(t *testing.T) {
	g, _, _ := clubCore(t)
	r, ok := g.Known("clubs.example")
	if !ok || !slices.Equal(g.Offers(r), []string{"get_welcome"}) {
		t.Fatal("the engine offers only what is public:", g.Offers(r))
	}
	if res, err := g.Use(t.Context(), r, "get_welcome", nil); err != nil || res.Data["text"] != "Hello" {
		t.Error(res, err)
	}
	if _, err := g.Use(t.Context(), r, "get_points", nil); !errors.Is(err, spec.ErrNotFound) {
		t.Error("a tool of the inside worked from outside:", err)
	}
	x, ok := g.Loaded("clubs.example")
	if !ok || x.Extra != "gold" || x.Definition.(member).Level != "gold" || !slices.Equal(x.Tools.OwnOffers(x.Site), []string{"get_points"}) {
		t.Fatalf("%+v", x)
	}
	w := &signedIn{World: g.World()}
	res, err := x.Tools.Run(t.Context(), w, x.Site.Inside(), "get_points", nil, time.Now())
	if err != nil || res.Data["points"] != "7" || !slices.Equal(w.asked, []string{"https://club.example/points"}) {
		t.Error(res, err, w.asked)
	}
	if _, err := x.Tools.Run(t.Context(), g.World(), x.Site.Inside(), "get_points", nil, time.Now()); err == nil {
		t.Error("the world of the engine asked for one person")
	}
	if sites := g.RuleSites(spec.RuleTools, "club", nil); !slices.Equal(sites, []string{"club.example"}) {
		t.Error(sites)
	}
	if _, ok := g.Loaded("nobody.example"); ok {
		t.Error("it knows a site that nobody loaded")
	}
}

func TestWhatAProgramAddsIsChecked(t *testing.T) {
	g, _, m := clubCore(t)
	told := func(d engine.Definition) string {
		var e *spec.Error
		if !errors.As(g.Check(d), &e) {
			return ""
		}
		return e.Fields["definition"]
	}
	m.Level = ""
	if got := told(m); !strings.HasPrefix(got, "level:") {
		t.Error(got)
	}
	m.Name = "" // the listing goes first
	if got := told(m); !strings.HasPrefix(got, "name:") {
		t.Error(got)
	}
	m.Name, m.Level, m.Home, m.Example, m.Reads = "Club", "gold", "", "ball", nil
	if got := told(m); !strings.HasPrefix(got, "own:") {
		t.Error(got)
	}
	m.Own = nil
	if got := told(m); got != "" {
		t.Error(got)
	}
	m.Site = "www.club.example"
	if got := told(m); !strings.HasSuffix(got, "such as "+"example.com") {
		t.Error(got)
	}
}

func TestLoadPreparesOnlyWhatChanged(t *testing.T) {
	g, rules, m := clubCore(t)
	load := func(list ...engine.Definition) (int, error) {
		prepared = nil
		err := g.Load(rules, list)
		return len(prepared), err
	}
	if n, err := load(m); n != 0 || err != nil {
		t.Error(n, err)
	}
	m.Reads["welcome"][0].Fields["text"] = "upper(x.text)" // the same map that is loaded
	if n, err := load(m); n != 1 || err != nil {
		t.Error("it did not see the change", n, err)
	}
	r, _ := g.Known("club.example")
	if res, err := g.Use(t.Context(), r, "get_welcome", nil); err != nil || res.Data["text"] != "HELLO" {
		t.Error(res, err)
	}
	// One that does not pass leaves the one before it.
	bad := m
	bad.Level = ""
	if _, err := load(m, bad); err == nil || !strings.HasPrefix(err.Error(), "club.example: level:") {
		t.Error(err)
	}
	if _, ok := g.Known("club.example"); !ok {
		t.Error("the good one is gone")
	}
	if _, err := load(); err != nil {
		t.Error(err)
	}
	if _, ok := g.Known("club.example"); ok {
		t.Error("it is still there")
	}
}

func TestRulesThatDoNotPass(t *testing.T) {
	g, rules, m := clubCore(t)
	twice := rules
	twice.Platforms = append(slices.Clone(rules.Platforms), rules.Platforms[0])
	if err := g.Load(twice, []engine.Definition{m}); err == nil || !strings.HasPrefix(err.Error(), "rules: ") {
		t.Error(err)
	}
	if !slices.ContainsFunc(g.SiteTools(), func(x spec.SiteTool) bool { return x.Name == "get_points" }) || len(g.Rules().Platforms) != len(rules.Platforms) {
		t.Error("the rules it was made with are not in use")
	}
	if c, err := engine.NewCore(shop.Shop{}, twice); c != nil || err == nil {
		t.Error(c, err)
	}
	if e, err := engine.New(engine.WithRules(twice)); e != nil || err == nil {
		t.Error(e, err)
	}
}
