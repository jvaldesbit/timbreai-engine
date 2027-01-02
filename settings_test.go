package engine_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/browser"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// ear answers the same to everybody and remembers what each one said of itself.
type ear struct {
	mu    sync.Mutex
	heard map[string][]fetch.Request // by the name of who asks
}

func (e *ear) Send(_ context.Context, r fetch.Request, _ http.CookieJar) (*fetch.Response, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.heard == nil {
		e.heard = map[string][]fetch.Request{}
	}
	e.heard[r.Headers["User-Agent"]] = append(e.heard[r.Headers["User-Agent"]], r)
	u, _ := url.Parse(r.URL)
	return &fetch.Response{URL: u, Status: 200, Header: http.Header{}, Body: []byte(`<p id="when">2026-03-01T03:30:00Z</p><p id="cost">$ 1.234</p>`)}, nil
}

func (e *ear) all(name, what string) (out string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, r := range e.heard[name] {
		out += fmt.Sprint(r.URL, " ", r.Headers[what], " ", string(r.Body), "\n")
	}
	return out
}

func diary(t *testing.T, tool string) (spec.Rules, spec.Definition) {
	t.Helper()
	set, err := spec.ParseToolset([]byte(`{"kind":"diary","reads":{"note":{"fields":["when","cost"],"need":["when"]}},
		"tools":[{"name":"` + tool + `","title":"Read a note","description":"What a page says.","effect":"read","input":[],
			"output":[{"name":"day","type":"text"},{"name":"hour","type":"text"},{"name":"cost","type":"number"},{"name":"written","type":"text"},{"name":"today","type":"text"}],
			"ways":[{"steps":[{"as":"n","read":"note"}],"return":{"day":"day(n[0].when)","hour":"hour(n[0].when)","cost":"amount(n[0].cost)","written":"money(1234567)","today":"today"}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	rules := spec.RuleFiles()
	rules.Toolsets = append(slices.Clone(rules.Toolsets), set)
	return rules, spec.Definition{Site: "notes.example", Name: "Notes", Home: "https://notes.example/", Reads: map[string][]spec.Read{"note": {{
		Request: spec.DefinitionRequest{URL: "https://notes.example/", Format: "html", Marks: []string{"when = #when", "cost = #cost"}},
		Each:    []string{"root.rows as r"}, Fields: map[string]string{"when": "r.when.text", "cost": "r.cost.text"}}}}}
}

// taught is a learner that already knows how the shops of the test search.
type taught struct{ at map[string]string }

func (k taught) Learn(_ context.Context, host string) (spec.Recipe, error) {
	return spec.Recipe{Site: "https://" + host, Probe: "x", Search: spec.Step{Method: "GET", URL: "https://" + host + k.at[host]}}, nil
}

func (taught) Search(context.Context, string, spec.Recipe, string) (spec.ActionResult, error) {
	return spec.ActionResult{}, spec.ErrActionFailed
}

// Two engines of different countries work at the same time, with the same client, and nothing of one shows in the other.
func TestEnginesDoNotShareTheirSettings(t *testing.T) {
	t.Parallel()
	ears := &ear{}
	learner := taught{map[string]string{"vtex.example": "/api/catalog_system/pub/products/search?ft={query}", "shopify.example": "/search/suggest.json?q={query}"}}
	type want struct {
		settings                      spec.Settings
		tool, category, other         string
		day, hour, written, today, by string
		cost                          float64
		cities                        []string
	}
	both := []want{
		{settings: spec.Settings{Country: "CO", Language: "es", Zone: time.FixedZone("west", -5*3600), UserAgent: "one/1", AgentProfile: "https://one.example/ucp", Categories: []string{"plants"}},
			tool: "read_one", category: "plants", other: "minerals", day: "2026-02-28", hour: "10:30 PM", written: "$ 1.234.567", today: "2026-06-30", by: "es-CO,es", cost: 1234, cities: []string{"bogota"}},
		{settings: spec.Settings{Country: "gb", Language: "en", UserAgent: "two/2", AgentProfile: "https://two.example/ucp", Categories: []string{"minerals"}, Cities: []spec.City{{Key: "leeds", Name: "Leeds", Code: "LS1"}}},
			tool: "read_two", category: "minerals", other: "plants", day: "2026-03-01", hour: "03:30", written: "£ 1,234,567", today: "2026-07-01", by: "en-GB,en", cost: 1.234, cities: []string{"leeds"}},
	}
	cores := make([]*engine.Core, len(both))
	engines := make([]*engine.Engine, len(both))
	defs := make([]spec.Definition, len(both))
	for i, x := range both { // both exist before either is used
		rules, d := diary(t, x.tool)
		var err error
		if engines[i], err = engine.New(engine.WithSender(ears), engine.WithRules(rules), engine.WithSettings(x.settings), engine.WithLearner(learner)); err != nil {
			t.Fatal(err)
		}
		if cores[i], err = engine.NewCore(shop.Shop{Fetch: ears, Settings: x.settings}, rules); err != nil {
			t.Fatal(err)
		}
		cores[i].Now = func() time.Time { return time.Date(2026, 7, 1, 2, 0, 0, 0, time.UTC) }
		d.Category = x.category
		defs[i] = d
	}
	var wg sync.WaitGroup
	for i, x := range both {
		wg.Go(func() {
			e, g, d := engines[i], cores[i], defs[i]
			wrong := d
			if wrong.Category = x.other; e.Check(wrong) == nil {
				t.Error("it took a category of the other:", x.other)
			}
			if err := e.Add(d); err != nil {
				t.Error(err)
			}
			if err := g.Load(g.Rules(), []engine.Definition{engine.Plain{Definition: d}}); err != nil {
				t.Error(err)
			}
			tools, err := e.Tools(t.Context(), d.Site)
			if err != nil || len(tools) != 1 || tools[0].Name != x.tool {
				t.Error(x.tool, "is not what it offers:", tools, err)
			}
			r, _ := g.Known(d.Site)
			res, err := g.Use(t.Context(), r, x.tool, nil)
			if got := res.Data; err != nil || got["day"] != x.day || got["hour"] != x.hour || got["cost"] != x.cost || got["written"] != x.written || got["today"] != x.today {
				t.Error(x.tool, got, err)
			}
			// The cities of each one, in what it offers and in what it asks the shop.
			tools, err = e.Tools(t.Context(), "vtex.example")
			at := slices.IndexFunc(tools, func(s spec.SiteTool) bool { return s.Name == spec.ToolStores })
			if err != nil || at < 0 || tools[at].Input[0].Options[0].Value != x.cities[0] {
				t.Error(x.tool, tools, err)
			}
			if _, err := e.Tools(t.Context(), "shopify.example"); err != nil {
				t.Error(err)
			}
			_, _ = e.Use(t.Context(), "shopify.example", spec.ToolSearch, map[string]string{"query": "tea"}) // only what it asks matters
		})
	}
	wg.Wait()
	for _, x := range both {
		s := x.settings.Filled()
		name := s.UserAgent
		if got := ears.all(name, "Accept-Language"); !strings.Contains(got, x.by) {
			t.Error(name, "did not ask in its language:", got)
		}
		if got := ears.all(name, "Accept"); !strings.Contains(got, s.AgentProfile) || !strings.Contains(got, `"`+s.Country+`"`) {
			t.Error(name, "did not say who it is to the shop:", got)
		}
	}
	if len(ears.heard) != 2 {
		t.Error("somebody asked with another name:", len(ears.heard))
	}
	if slices.ContainsFunc(spec.SiteTools(), func(s spec.SiteTool) bool { return strings.HasPrefix(s.Name, "read_") }) { //nolint:staticcheck // the old one, which must stay as it is
		t.Error("an engine changed the tools of the whole program")
	}
}

// The variables of the package are what an engine copies when it is made, and nothing after that.
func TestAnEngineKeepsTheDefaultsItWasMadeWith(t *testing.T) { // not in parallel: it changes variables of spec
	country, categories, profile := spec.Country, spec.CatalogCategories, spec.AgentProfile
	defer func() { spec.Country, spec.CatalogCategories, spec.AgentProfile = country, categories, profile }()
	spec.Country = "BR"
	ears := &ear{}
	e, err := engine.New(engine.WithSender(ears), engine.WithLearner(taught{map[string]string{"shopify.example": "/search/suggest.json?q={query}"}}))
	if err != nil {
		t.Fatal(err)
	}
	spec.Country, spec.CatalogCategories, spec.AgentProfile = "JP", []string{"nothing"}, "https://late.example/ucp"
	_, _ = e.Use(t.Context(), "shopify.example", spec.ToolSearch, map[string]string{"query": "tea"})
	if got := ears.all("", ""); !strings.Contains(got, `"BR"`) || strings.Contains(got, "late.example") {
		t.Error("it asked with what changed later:", got)
	}
	if s := e.Settings(); s.AgentProfile != "" || s.Country != "BR" || !slices.Equal(s.Categories, categories) || s.Zone != time.UTC || len(s.Cities) == 0 || s.Cities[0].Region == "" {
		t.Errorf("%+v", s)
	}
	mine := e.Settings()
	mine.Categories[0] = "changed"
	if e.Settings().Categories[0] == "changed" {
		t.Error("who reads the settings can change them")
	}
}

func TestSettingsThatDoNotPass(t *testing.T) {
	for want, s := range map[string]spec.Settings{
		"country":    {Country: "Colombia"},
		"language":   {Language: "es-CO"},
		"user agent": {UserAgent: "a\r\nb: c"},
		"categories": {Categories: []string{"a", "a"}},
		"cities":     {Cities: []spec.City{{Name: "No key"}}},
	} {
		if e, err := engine.New(engine.WithSettings(s)); e != nil || err == nil || !strings.HasPrefix(err.Error(), "settings: "+want) {
			t.Error(want, err)
		}
	}
}

// A Core made with the shops of another one asks with its own name.
func TestTheNameIsOfTheLastCore(t *testing.T) {
	t.Parallel()
	ears := &ear{}
	rules, d := diary(t, "read_note")
	d.Category = "books"
	a, err := engine.NewCore(shop.Shop{Fetch: ears, Settings: spec.Settings{UserAgent: "first"}}, rules)
	if err != nil {
		t.Fatal(err)
	}
	again := a.Shop
	again.Settings.UserAgent = "second"
	b, err := engine.NewCore(again, rules)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.World().Ask(t.Context(), mapping.Request{URL: d.Home}); err != nil || ears.all("second", "") == "" || ears.all("first", "") != "" {
		t.Error(err, ears.heard)
	}
}

var _ engine.Learner = browser.New("", "").With(spec.Settings{})
