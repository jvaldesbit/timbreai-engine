package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/mcp"
	"github.com/jvaldesbit/timbreai-engine/openapi"
	"github.com/jvaldesbit/timbreai-engine/poppy"
	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	wooAt    = "https://shop.test/wp-json/wc/store/v1/products"
	lampPage = "https://shop.test/product/lamp/"
)

// wooShop is a shop on a known platform, with a page of branches that only its definition knows.
func wooShop() pages {
	return pages{
		wooAt + "?slug=lamp": `[{"id":7,"type":"simple","name":"Lamp","permalink":"` + lampPage + `","is_in_stock":true,
			"prices":{"price":"1250","regular_price":"1250","currency_code":"USD","currency_minor_unit":2}}]`,
		wooAt + "/categories?per_page=100":   `[{"id":3,"name":"Lights","parent":0,"count":2,"permalink":"https://shop.test/c/lights/"}]`,
		wooAt + "?category=3&per_page=40":    `[{"id":7,"name":"Lamp","permalink":"` + lampPage + `","is_in_stock":true}]`,
		"https://shop.test/branches.json":    `{"branches":[{"name":"North","street":"1 Main St"},{"name":"South","street":"2 Main St"}]}`,
		"https://shop.test/own/lamp.json":    `{"name":"Lamp of the definition"}`,
		"https://shop.test/own/find?q=lamp":  `{"found":[{"title":"Found by the definition"}]}`,
		"https://shop.test/own/find?q=other": `{"found":[]}`,
	}
}

var wooRecipe = spec.Recipe{Site: "https://shop.test", Search: spec.Step{Method: "GET", URL: wooAt + "?search={query}"}, Probe: "lamp", Platform: "woocommerce"}

const (
	branches  = `"places":[{"request":{"url":"https://shop.test/branches.json"},"each":["root.branches as b"],"fields":{"name":"b.name","address":"b.street"}}]`
	ownLamp   = `"product":[{"request":{"url":"https://shop.test/own/lamp.json"},"each":["[root] as p"],"fields":{"name":"p.name","variants":"[{id: '70', name: '', price: '1', available: true}]"}}]`
	ownSearch = `"found":[{"request":{"url":"https://shop.test/own/find?q={escape(query)}"},"each":["root.found as x"],"fields":{"title":"x.title"}}]`
)

func shopDefinition(example string, reads ...string) []byte {
	out := `{"site":"shop.test","also":["shop-too.test"],"name":"Shop","category":"home"`
	if example != "" {
		out += `,"example":"` + example + `"`
	}
	if len(reads) > 0 {
		out += `,"home":"https://shop.test/","reads":{` + strings.Join(reads, ",") + `}`
	}
	return []byte(out + "}")
}

// learner counts how many times it is asked, and can fail.
type learner struct {
	r                 spec.Recipe
	err               error
	learned, searched *int
}

func (l learner) Learn(context.Context, string) (spec.Recipe, error) { *l.learned++; return l.r, l.err }

func (l learner) Search(context.Context, string, spec.Recipe, string) (spec.ActionResult, error) {
	*l.searched++
	return spec.ActionResult{Items: []spec.ResultItem{{Title: "Found by the recipe"}}}, nil
}

func learning(r spec.Recipe, err error) learner { return learner{r, err, new(int), new(int)} }

func withShop(t *testing.T, l engine.Learner, defs ...[]byte) *engine.Engine {
	t.Helper()
	o := []engine.Option{engine.WithSender(wooShop())}
	if l != nil {
		o = append(o, engine.WithLearner(l))
	}
	e, err := engine.NewForTest(o...)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON(defs...); err != nil {
		t.Fatal(err)
	}
	return e
}

func namesOf(t *testing.T, e *engine.Engine, site string) (out []string) {
	t.Helper()
	tools, err := e.Tools(t.Context(), site)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range tools {
		out = append(out, x.Name)
	}
	return out
}

var ofTheShop = []string{"search_site", "get_product", "list_categories", "browse_category", "make_cart_link"}

func sorted(list ...string) []string { return slices.Sorted(slices.Values(list)) }

func TestAPlatformWithoutReadsOfItsOwn(t *testing.T) {
	t.Parallel()
	for name, defs := range map[string][][]byte{"no definition": nil, "only listed": {shopDefinition("lamp")}} {
		l := learning(wooRecipe, nil)
		if got := namesOf(t, withShop(t, l, defs...), "shop.test"); !slices.Equal(sorted(got...), sorted(ofTheShop...)) || *l.learned != 1 {
			t.Error(name, got, *l.learned)
		}
	}
}

// Nobody learns a site whose definition has no search to learn: it says all there is.
func TestADefinitionWithoutAPlatform(t *testing.T) {
	t.Parallel()
	l := learning(wooRecipe, nil)
	e := withShop(t, l, shopDefinition("", branches))
	if got := namesOf(t, e, "shop.test"); !slices.Equal(got, []string{"find_offices"}) {
		t.Error(got)
	}
	if _, err := e.Use(t.Context(), "shop.test", "get_product", map[string]string{"product": lampPage}); !errors.Is(err, spec.ErrNotFound) {
		t.Error(err)
	}
	if *l.learned != 0 {
		t.Error("it was learned")
	}
}

func TestADefinitionAddsToThePlatform(t *testing.T) {
	t.Parallel()
	l := learning(wooRecipe, nil)
	e := withShop(t, l, shopDefinition("lamp", branches))
	for _, site := range []string{"shop.test", "https://www.shop.test/", "shop-too.test"} {
		if got := namesOf(t, e, site); !slices.Equal(sorted(got...), sorted(append([]string{"find_offices"}, ofTheShop...)...)) {
			t.Error(site, got)
		}
	}
	use := func(tool string, in map[string]string) map[string]any {
		t.Helper()
		res, err := e.Use(t.Context(), "shop.test", tool, in)
		if err != nil {
			t.Fatal(tool, err)
		}
		return res.Data
	}
	if got := use("find_offices", nil)["offices"].([]any); len(got) != 2 {
		t.Error(got)
	}
	if p := use("get_product", map[string]string{"product": lampPage})["product"].(spec.Product); p.Name != "Lamp" || p.Variants[0].Price != "12.5" {
		t.Errorf("%+v", p)
	}
	if got := use("list_categories", nil)["categories"].([]spec.SiteCategory); len(got) != 1 {
		t.Error(got)
	}
	if got, _ := use("make_cart_link", map[string]string{"product": lampPage})["cart_url"].(string); !strings.Contains(got, "shop.test") || !strings.Contains(got, "7") {
		t.Error(got)
	}
	if got := use("search_site", map[string]string{"query": "lamp"})["items"].([]spec.ResultItem); len(got) != 1 || *l.searched != 1 {
		t.Error(got, *l.searched)
	}
	if *l.learned != 1 {
		t.Error("learned:", *l.learned)
	}
}

func TestTheDefinitionWinsReadByRead(t *testing.T) {
	t.Parallel()
	l := learning(wooRecipe, nil)
	e := withShop(t, l, shopDefinition("lamp", ownLamp, ownSearch))
	if got := namesOf(t, e, "shop.test"); !slices.Equal(sorted(got...), sorted(ofTheShop...)) {
		t.Error("each tool once:", got)
	}
	res, err := e.Use(t.Context(), "shop.test", "get_product", map[string]string{"product": lampPage})
	if err != nil {
		t.Fatal(err)
	}
	if p := res.Data["product"].(spec.Product); p.Name != "Lamp of the definition" {
		t.Errorf("%+v", p)
	}
	if res, err = e.Use(t.Context(), "shop.test", "list_categories", nil); err != nil || len(res.Data["categories"].([]spec.SiteCategory)) != 1 {
		t.Error("what it does not name is of the platform:", res, err)
	}
	for q, want := range map[string]int{"lamp": 1, "other": 0} {
		res, err = e.Use(t.Context(), "shop.test", "search_site", map[string]string{"query": q})
		if err != nil || len(res.Data["items"].([]spec.ResultItem)) != want {
			t.Error(q, res, err)
		}
	}
	if *l.searched != 0 {
		t.Error("the search of the definition is the answer, also when it finds nothing")
	}
}

// A cart that is filled with what get_product reads takes it from the definition too.
func TestACartWithTheProductOfTheDefinition(t *testing.T) {
	t.Parallel()
	r := spec.Recipe{Site: "https://shop.test", Search: spec.Step{Method: "GET", URL: "https://shop.test/search/suggest.json?q={query}"}, Probe: "-", Platform: "shopify"}
	res, err := withShop(t, learning(r, nil), shopDefinition("lamp", ownLamp)).Use(t.Context(), "shop.test", "make_cart_link", map[string]string{"product": lampPage})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := res.Data["cart_url"].(string); !strings.Contains(got, "id=70&") {
		t.Error(got)
	}
}

// What the definition has works while the shop cannot be learned, and nobody tries to learn it each time.
func TestAShopThatCannotBeLearnedKeepsItsDefinition(t *testing.T) {
	t.Parallel()
	l := learning(spec.Recipe{}, spec.ErrSiteRefused)
	e := withShop(t, l, shopDefinition("lamp", branches))
	for range 2 {
		if got := namesOf(t, e, "shop.test"); !slices.Equal(got, []string{"find_offices"}) {
			t.Error(got)
		}
		if _, err := e.Use(t.Context(), "shop.test", "find_offices", nil); err != nil {
			t.Error(err)
		}
		if _, err := e.Use(t.Context(), "shop.test", "search_site", map[string]string{"query": "lamp"}); !errors.Is(err, spec.ErrSiteRefused) {
			t.Error("it says why:", err)
		}
	}
	if *l.learned != 1 {
		t.Error("learned:", *l.learned)
	}
	if got := namesOf(t, withShop(t, nil, shopDefinition("lamp", branches)), "shop.test"); !slices.Equal(got, []string{"find_offices"}) {
		t.Error("without a learner:", got)
	}
}

// A program with its own recipes gives the one of the shop, and its definition adds to it.
func TestACoreJoinsARecipeAndADefinition(t *testing.T) {
	t.Parallel()
	g, err := engine.NewCoreForTest(shop.Shop{Fetch: wooShop()})
	if err != nil {
		t.Fatal(err)
	}
	d, err := spec.ParseDefinition(shopDefinition("lamp", branches))
	if err != nil {
		t.Fatal(err)
	}
	d.Inputs = map[string]map[string]spec.DefinitionInput{"find_offices": {"area": {Example: "North"}}}
	if err := g.Load(spec.RuleFiles(), []engine.Definition{engine.Plain{Definition: d}}); err != nil {
		t.Fatal(err)
	}
	own, ok := g.Known("shop.test")
	if !ok || !slices.Equal(g.Offers(own), []string{"find_offices"}) {
		t.Error("what Known gives is the definition alone:", own, g.Offers(own))
	}
	if got := g.Offers(wooRecipe); !slices.Equal(sorted(got...), sorted("find_offices", "get_product", "list_categories", "browse_category", "make_cart_link")) {
		t.Error(got)
	}
	for _, x := range g.ToolsFor(t.Context(), wooRecipe) {
		if x.Name == "find_offices" && x.Input[0].Example != "North" {
			t.Errorf("%+v", x.Input)
		}
	}
	recipes := map[string]spec.Recipe{"shop.test": wooRecipe}
	for _, x := range []struct {
		kind spec.RuleKind
		name string
		want int
	}{{spec.RulePlatform, "woocommerce", 1}, {spec.RulePlatform, "vtex", 0}, {spec.RuleTools, "shop", 1}, {spec.RuleTools, "places", 1}} {
		if got := g.RuleSites(x.kind, x.name, recipes); len(got) != x.want {
			t.Error(x, got)
		}
	}
	platforms := spec.PlatformFiles()
	woo := platforms[slices.IndexFunc(platforms, func(p spec.Platform) bool { return p.Name == "woocommerce" })]
	woo.Title = "Another title"
	raw, err := json.Marshal(woo)
	if err != nil {
		t.Fatal(err)
	}
	trial, err := g.TryRule(t.Context(), spec.RuleFile{Kind: spec.RulePlatform, Name: woo.Name, Body: raw}, d.Listing(), wooRecipe)
	var tried []string
	for _, x := range trial.Answers {
		tried = append(tried, x.Tool)
	}
	if err != nil || !trial.OK || !slices.Equal(tried, []string{"browse_category", "find_offices", "get_product", "list_categories"}) {
		t.Errorf("%+v %v", trial, err)
	}
}

// The reads of a tool can come from both: here each side has one of the two that it needs.
func TestAToolWithReadsOfBoth(t *testing.T) {
	t.Parallel()
	set, err := spec.ParseToolset([]byte(`{"kind":"pairs","reads":{"left":{"fields":["v"],"need":["v"]},"right":{"fields":["v"],"need":["v"]}},"tools":[
		{"name":"get_left","title":"Left","description":"One.","effect":"read","input":[],"output":[{"name":"v","type":"text"}],"ways":[{"steps":[{"as":"l","read":"left"}],"return":{"v":"l[0].v"}}]},
		{"name":"get_right","title":"Right","description":"The other.","effect":"read","input":[],"output":[{"name":"v","type":"text"}],"ways":[{"steps":[{"as":"r","read":"right"}],"return":{"v":"r[0].v"}}]},
		{"name":"get_pair","title":"Pair","description":"Both.","effect":"read","input":[],"output":[{"name":"items","type":"list"}],
		 "ways":[{"steps":[{"as":"l","read":"left"},{"as":"r","read":"right"}],"return":{"items":"[l[0].v, r[0].v]"}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	p, err := spec.ParsePlatform([]byte(`{"name":"pairs","title":"Pairs","matches":[],"reads":{"left":[{"request":{"url":"https://HOST/left"},"each":["[root] as x"],"fields":{"v":"x.v"}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	rules := spec.RuleFiles()
	rules.Toolsets, rules.Platforms = append(slices.Clone(rules.Toolsets), set), append(slices.Clone(rules.Platforms), p)
	r := spec.Recipe{Site: "https://shop.test", Search: spec.Step{Method: "GET", URL: "https://shop.test/?q={query}"}, Probe: "x", Platform: "pairs"}
	e, err := engine.New(engine.WithRules(rules), engine.WithLearner(learning(r, nil)),
		engine.WithSender(pages{"https://shop.test/left": `{"v":"a"}`, "https://shop.test/right": `{"v":"b"}`}))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON(shopDefinition("x", `"right":[{"request":{"url":"https://shop.test/right"},"each":["[root] as x"],"fields":{"v":"x.v"}}]`)); err != nil {
		t.Fatal(err)
	}
	res, err := e.Use(t.Context(), "shop.test", "get_pair", nil)
	if err != nil || !reflect.DeepEqual(res.Data["items"], []any{"a", "b"}) {
		t.Error(res, err)
	}
}

// Each protocol tells what both give. The document of Poppy names no tools: it says where the other two are.
func TestEveryProtocolTellsTheUnion(t *testing.T) {
	t.Parallel()
	e := withShop(t, learning(wooRecipe, nil), shopDefinition("lamp", branches))
	all := append([]string{"find_offices"}, ofTheShop...)
	type listed struct {
		Actions []struct{ Action string }
	}
	check := func(where string, l listed) {
		t.Helper()
		var got []string
		for _, a := range l.Actions {
			got = append(got, a.Action)
		}
		if !slices.Equal(sorted(got...), sorted(all...)) {
			t.Error(where, got)
		}
	}
	doc, err := poppy.New(poppy.Options{Name: "Shop", Domain: "agents.test", APIs: []poppy.API{
		poppy.MCPFor(e.Voice(t.Context()), "https://agents.test/mcp"), poppy.OpenAPIFor(e.Voice(t.Context()), "https://agents.test/v1/openapi.json")}})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	poppy.Handler(doc).ServeHTTP(w, httptest.NewRequest("GET", poppy.Path, nil))
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil || len(doc.APIs) != 2 {
		t.Fatal(doc, err)
	}
	for _, api := range doc.APIs {
		var got listed
		w := httptest.NewRecorder()
		if api.Type == "openapi" {
			openapi.Handler(e, openapi.Options{}).ServeHTTP(w, httptest.NewRequest("GET", "/sites/shop.test/actions", nil))
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			check(api.Type, got)
			continue
		}
		q := httptest.NewRequest("POST", "https://agents.test/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"explore_site","arguments":{"site":"shop.test"}}}`))
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("Accept", "application/json, text/event-stream")
		mcp.Handler(e, mcp.Options{}).ServeHTTP(w, q)
		var answer struct {
			Result struct{ StructuredContent listed }
		}
		if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil {
			t.Fatal(w.Body.String(), err)
		}
		check(api.Type, answer.Result.StructuredContent)
	}
}
