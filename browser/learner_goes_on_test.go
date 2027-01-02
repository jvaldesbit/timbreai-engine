package browser

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	shops "github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// A system that does not exist. %s are its matches, its address of search and its read of it.
const pushcart = `{
	"name": "pushcart", "title": "Pushcart",
	"matches": [%s],
	"learn": {"signs": ["pushcart.boot"], "search": ["https://HOST/pushcart/find?text={query}"]},
	"reads": {%s "product": [{
		"request": {"url": "https://HOST/pushcart/item?at={escape(product)}"},
		"each": ["[root] as p"],
		"fields": {"name": "p.name", "variants": "[{id: '1', name: '', price: '45000', available: true}]"}
	}]}
}`

const pushcartFound = `"found": [{
	"request": {"url": "https://HOST/pushcart/find?text={escape(query)}"},
	"each": ["root.hits as h"],
	"fields": {"title": "h.productName", "url": "own('https://HOST' + h.link)"}
}],`

const pushcartHome = `<script>pushcart.boot({})</script>` + menu

// stand is a shop of that system. Its own search is at /live, where only who watches its page finds it.
type stand struct {
	home   string // without it, pushcartHome
	status int    // of the address of the file; 200 when it is zero
	rows   bool   // the address of the file finds things
	trials atomic.Int32
}

func (s *stand) serve(t *testing.T) *fetch.Client {
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/":
			if s.home == "" {
				fmt.Fprint(w, pushcartHome)
				return
			}
			fmt.Fprint(w, s.home)
		case "/pushcart/find":
			s.trials.Add(1)
			if s.status != 0 {
				w.WriteHeader(s.status)
				return
			}
			hits := []map[string]any{}
			if s.rows {
				hits = find(q.Get("text"))
			}
			reply(w, map[string]any{"hits": hits})
		case "/live", "/live/find", "/form":
			reply(w, map[string]any{"products": find(q.Get("q"))})
		case "/pushcart/item":
			reply(w, map[string]any{"name": "Camisa blanca"})
		default:
			t.Error("it asked for", r.URL)
		}
	})
	return web
}

// service is the browser service, with what it learned of the page; without a recipe it could not.
func service(t *testing.T, learned *spec.Recipe) (at string, started *atomic.Int32) {
	started = new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if started.Add(1); learned == nil {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		_ = json.NewEncoder(w).Encode(learned)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, started
}

func live() *spec.Recipe {
	return &spec.Recipe{Site: "https://shop.test", Search: Step{Method: "GET", URL: "https://shop.test/live?q={query}"}, Probe: "camisa"}
}

func pushcartRules(t *testing.T, matches, found string) spec.Rules {
	rules := spec.RuleFiles()
	rules.Platforms = append(slices.Clone(rules.Platforms), platform(t, fmt.Sprintf(pushcart, matches, found)))
	return rules
}

func toolNames(t *testing.T, e *engine.Engine) (out []string) {
	t.Helper()
	tools, err := e.Tools(t.Context(), "shop.test")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range tools {
		out = append(out, x.Name)
	}
	return out
}

func TestTheLearnerGoesOnWhenThePlatformCannotSearch(t *testing.T) {
	const byAddress = `"/pushcart/find"`
	form := pushcartHome + `<form action="/form"><input type="search" name="q"></form>`
	both, product := []string{spec.ToolSearch, spec.ToolProduct}, []string{spec.ToolProduct}
	for name, c := range map[string]struct {
		shop           *stand
		matches, found string
		learned        *spec.Recipe
		search         string // the address of the recipe
		beside         bool   // the search was learned, and the file gives the rest
		browser        int32
		tools          []string
	}{
		"the file searches":                {&stand{rows: true}, ``, pushcartFound, live(), "/pushcart/find?text=", false, 0, both},
		"the file searches, by address":    {&stand{rows: true}, byAddress, pushcartFound, live(), "/pushcart/find?text=", false, 0, both},
		"no rows":                          {&stand{}, ``, pushcartFound, live(), "/live?q=", true, 1, both},
		"no rows, by address":              {&stand{}, byAddress, pushcartFound, live(), "/live?q=", true, 1, both},
		"refused":                          {&stand{status: 403}, ``, pushcartFound, live(), "/live?q=", true, 1, both},
		"refused, by address":              {&stand{status: 403}, byAddress, pushcartFound, live(), "/live?q=", true, 1, both},
		"not there":                        {&stand{status: 404}, ``, pushcartFound, live(), "/live?q=", true, 1, both},
		"not there, so not of it":          {&stand{status: 404}, byAddress, pushcartFound, live(), "/live?q=", false, 1, []string{spec.ToolSearch}},
		"asked to wait":                    {&stand{status: 429}, ``, pushcartFound, live(), "/pushcart/find?text=", false, 0, both},
		"no rows, and a form that does":    {&stand{home: form}, ``, pushcartFound, live(), "/form?q=", true, 0, both},
		"no search by design":              {&stand{}, ``, ``, live(), "/live?q=", true, 1, both},
		"no search by design, nor learned": {&stand{}, ``, ``, nil, "/pushcart/find?text=", false, 1, product},
		"no rows, nor learned":             {&stand{}, ``, pushcartFound, nil, "/pushcart/find?text=", false, 1, both},
	} {
		t.Run(name, func(t *testing.T) {
			web := c.shop.serve(t)
			at, started := service(t, c.learned)
			l := New(at, "")
			l.learner.Fetch = web
			rules := pushcartRules(t, c.matches, c.found)
			r, err := l.WithPlatforms(rules.Platforms).Learn(t.Context(), "shop.test")
			if err != nil || !strings.HasPrefix(r.Search.URL, "https://shop.test"+c.search) || started.Load() != c.browser {
				t.Fatalf("%+v %v, the browser was asked %d times", r, err, started.Load())
			}
			if (r.PlatformAt == "shop.test") != c.beside || c.beside && r.Platform != "pushcart" {
				t.Errorf("%+v", r)
			}
			if got := c.shop.trials.Load(); c.shop.rows && c.matches == "" && got != 1 {
				t.Error("one search with rows is enough, and there were", got)
			}
			if c.found == "" && c.shop.trials.Load() != 0 {
				t.Error("it tried a search that the file does not have")
			}

			e, err := engine.New(engine.WithRules(rules), engine.WithSender(web), engine.WithLearner(l))
			if err != nil {
				t.Fatal(err)
			}
			if got := toolNames(t, e); !slices.Equal(got, c.tools) {
				t.Error(got)
			}
			if c.beside || c.shop.rows {
				before := c.shop.trials.Load()
				res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "camisa"})
				if err != nil || len(res.Data["items"].([]spec.ResultItem)) != 3 {
					t.Error(res, err)
				}
				if c.beside && c.shop.trials.Load() != before {
					t.Error("it asked again the search that does not work")
				}
			}
			if slices.Contains(c.tools, spec.ToolProduct) {
				res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test/x/p"})
				if err != nil || res.Data["product"].(spec.Product).Name != "Camisa blanca" {
					t.Error(res, err)
				}
			}
		})
	}
}

// Without a browser and without a form there is nothing else to try, so the shop is asked nothing.
func TestNoTrialWhenNothingElseCouldBeLearned(t *testing.T) {
	s := &stand{}
	l := New("", "")
	l.learner.Fetch = s.serve(t)
	r, err := l.WithPlatforms(pushcartRules(t, ``, pushcartFound).Platforms).Learn(t.Context(), "shop.test")
	if err != nil || r.Platform != "pushcart" || r.PlatformAt != "" || s.trials.Load() != 0 {
		t.Errorf("%+v %v %d", r, err, s.trials.Load())
	}
}

// What a program stored before there was a file for the system keeps searching as it did, and is not learned again.
func TestAStoredRecipeOutlivesANewPlatformFile(t *testing.T) {
	for name, c := range map[string]struct{ matches, path string }{
		"its address tells nothing":        {``, "/live"},
		"its address is the one of a file": {`"/live/find"`, "/live/find"},
	} {
		t.Run(name, func(t *testing.T) {
			s := &stand{}
			web := s.serve(t)
			at, started := service(t, nil)
			l := New(at, "")
			l.learner.Fetch = web
			core, err := engine.NewCore(shops.Shop{Fetch: web}, pushcartRules(t, c.matches, pushcartFound))
			if err != nil {
				t.Fatal(err)
			}
			stored := *live()
			stored.Search.URL = "https://shop.test" + c.path + "?q={query}"
			res, err := engine.Searcher{Learner: l, Core: core}.Search(t.Context(), "shop.test", stored, "camisa")
			if err != nil || len(res.Items) != 3 || started.Load() != 0 {
				t.Error(res, err, started.Load())
			}
		})
	}
}

// A search that lives with another company does not take the file of the platform there.
func TestTheFileReadsTheShopAndNotItsSearchCompany(t *testing.T) {
	s := &stand{}
	web := s.serve(t)
	core, err := engine.NewCore(shops.Shop{Fetch: web}, pushcartRules(t, ``, pushcartFound))
	if err != nil {
		t.Fatal(err)
	}
	k := &known{Platform: platform(t, fmt.Sprintf(pushcart, ``, pushcartFound)), host: "www.shop.test"}
	r := k.beside(spec.Recipe{Site: "https://shop.test", Search: Step{Method: "GET", URL: "https://x.algolia.net/1?q={query}"}, Probe: "camisa"})
	if r.PlatformAt != "www.shop.test" || r.Check("shop.test") != nil {
		t.Fatalf("%+v %v", r, r.Check("shop.test"))
	}
	if got := core.Offers(r); !slices.Equal(got, []string{spec.ToolProduct}) {
		t.Error(got)
	}
	if res, err := core.Use(t.Context(), r, spec.ToolProduct, map[string]string{"product": "https://shop.test/x/p"}); err != nil {
		t.Error(res, err)
	}
	// A change of the file is not judged by a search that it does not do there.
	body, err := json.Marshal(platform(t, fmt.Sprintf(pushcart, ``, pushcartFound)))
	if err != nil {
		t.Fatal(err)
	}
	asked := s.trials.Load()
	if _, err := core.TryRule(t.Context(), spec.RuleFile{Kind: spec.RulePlatform, Name: "pushcart", Body: body}, spec.CatalogSite{Domain: "shop.test", Example: "camisa"}, r); err != nil || s.trials.Load() != asked {
		t.Error(err, s.trials.Load()-asked)
	}
	for _, bad := range []string{"other.test", "shop.test/x", "a@shop.test", "shop.test:80", "x.algolia.net"} {
		if r.PlatformAt = bad; r.Check("shop.test") == nil {
			t.Error("it took", bad)
		}
	}
	if r.Platform, r.PlatformAt = "", "shop.test"; r.Check("shop.test") == nil {
		t.Error("a host of no platform")
	}
}
