package browser

import (
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// A system that does not exist, as somebody would write it: a platform file and a signature.
const (
	stallkit = `{
	"name": "stall_kit", "title": "Stall Kit",
	"matches": [%s],
	"learn": {"signs": ["Stallkit.Boot"], "search": ["https://HOST/stallkit/find?text={query}"]},
	"reads": {"found": [{
		"request": {"url": "https://HOST/stallkit/find?text={escape(query)}"},
		"each": ["root.hits as h"],
		"fields": {"title": "cut(h.productName, 200)", "url": "own('https://HOST' + h.link)", "price": "priced(h.priceRange.sellingPrice.lowPrice)"}
	}], "product": [{
		"request": {"url": "https://HOST/stallkit/item?at={escape(product)}"},
		"each": ["[root] as p"],
		"fields": {"name": "p.name", "variants": "[{id: '1', name: '', price: '45000', available: true}]"}
	}]}
}`
	stallkitSignature = `[{"id": "stall-kit", "name": "Stall Kit", "kind": "commerce", "html": ["stallkit.boot"]}]`
	stallkitHome      = `<script>stallkit.boot({})</script>` + menu
)

func platform(t *testing.T, raw string) spec.Platform {
	t.Helper()
	p, err := spec.ParsePlatform([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A new platform is two JSON files: with them the learner knows its sites, the engine reads them and detect says so.
func TestANewPlatformIsOnlyData(t *testing.T) {
	parallel(t)
	sigs, err := detect.ParseSignatures([]byte(stallkitSignature))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ matches, named string }{
		"its address tells":    {`"/stallkit/find"`, ""},
		"only its page tells":  {``, "stall_kit"},
		"another address does": {`"/stallkit/v2/find"`, "stall_kit"},
	} {
		t.Run(name, func(t *testing.T) {
			_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/":
					fmt.Fprint(w, stallkitHome)
				case "/stallkit/find":
					reply(w, map[string]any{"hits": find(r.URL.Query().Get("text"))})
				default:
					t.Error("it asked for", r.URL)
				}
			})
			rules := spec.RuleFiles()
			rules.Platforms = append(slices.Clone(rules.Platforms), platform(t, fmt.Sprintf(stallkit, c.matches)))
			l := New("", "")
			l.learner.Fetch = web
			if _, err := l.Learn(t.Context(), "shop.test"); err == nil {
				t.Error("nobody told the learner of this platform")
			}
			e, err := engine.New(engine.WithRules(rules), engine.WithSender(web), engine.WithLearner(l))
			if err != nil {
				t.Fatal(err)
			}
			res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "camisa"})
			if err != nil {
				t.Fatal(err)
			}
			if items := res.Data["items"].([]spec.ResultItem); len(items) != 3 || items[0].Price != "45000" || !strings.HasPrefix(items[0].URL, "https://shop.test/") {
				t.Errorf("%+v", items)
			}
			r, err := l.WithPlatforms(e.Rules().Platforms).Learn(t.Context(), "shop.test")
			if err != nil || r.Platform != c.named || r.Search.URL != "https://shop.test/stallkit/find?text={query}" {
				t.Errorf("%+v %v", r, err)
			}
			got, err := detect.For(e.Rules(), sigs...).Site(t.Context(), web, "shop.test")
			if err != nil || len(got) != 1 || got[0].ID != "stall-kit" || !got[0].Readable {
				t.Errorf("%+v %v", got, err)
			}
			if got := detect.Page(nil, []byte(stallkitHome), sigs); len(got) != 1 || got[0].Readable {
				t.Errorf("the engine as it comes does not read it: %+v", got)
			}
		})
	}
}

// A site on a platform that is only data adds what its definition reads, and both work together.
func TestANewPlatformWithADefinition(t *testing.T) {
	parallel(t)
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, stallkitHome)
		case "/stallkit/find":
			reply(w, map[string]any{"hits": find(r.URL.Query().Get("text"))})
		case "/stallkit/item":
			reply(w, map[string]any{"name": "Camisa blanca"})
		case "/branches.json":
			reply(w, map[string]any{"branches": []any{map[string]any{"name": "North", "street": "1 Main St"}}})
		default:
			t.Error("it asked for", r.URL)
		}
	})
	sigs, err := detect.ParseSignatures([]byte(stallkitSignature))
	if err != nil {
		t.Fatal(err)
	}
	for name, matches := range map[string]string{"its address tells": `"/stallkit/find"`, "only its page tells": ``} {
		t.Run(name, func(t *testing.T) {
			rules := spec.RuleFiles()
			rules.Platforms = append(slices.Clone(rules.Platforms), platform(t, fmt.Sprintf(stallkit, matches)))
			l := New("", "")
			l.learner.Fetch = web
			e, err := engine.New(engine.WithRules(rules), engine.WithSender(web), engine.WithLearner(l))
			if err != nil {
				t.Fatal(err)
			}
			if err := e.AddJSON([]byte(`{"site": "shop.test", "name": "Shop", "category": "home", "example": "camisa", "home": "https://shop.test/", "reads": {
				"places": [{"request": {"url": "https://shop.test/branches.json"}, "each": ["root.branches as b"], "fields": {"name": "b.name", "address": "b.street"}}]}}`)); err != nil {
				t.Fatal(err)
			}
			tools, err := e.Tools(t.Context(), "shop.test")
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, x := range tools {
				names = append(names, x.Name)
			}
			if slices.Sort(names); !slices.Equal(names, []string{"find_offices", spec.ToolProduct, spec.ToolSearch}) {
				t.Error(names)
			}
			for tool, c := range map[string]struct {
				in   map[string]string
				want string
			}{
				spec.ToolSearch:  {map[string]string{"query": "camisa"}, "Camisa azul manga larga"},
				spec.ToolProduct: {map[string]string{"product": "https://shop.test/Camisa-blanca/p"}, "Camisa blanca"},
				"find_offices":   {nil, "1 Main St"},
			} {
				res, err := e.Use(t.Context(), "shop.test", tool, c.in)
				if err != nil || !strings.Contains(fmt.Sprint(res.Data), c.want) {
					t.Error(tool, res, err)
				}
			}
			got, err := detect.For(e.Rules(), sigs...).Site(t.Context(), web, "shop.test")
			if err != nil || len(got) != 1 || got[0].ID != "stall-kit" || !got[0].Readable {
				t.Errorf("%+v %v", got, err)
			}
		})
	}
}

// What the learner asks of a shop on each platform that comes with the engine, and what it takes as its sign.
func TestThePlatformsKnownAtSight(t *testing.T) {
	parallel(t)
	type known struct {
		signs, search []string
		named         bool
	}
	want := map[string]known{
		"vtex": {[]string{"vtex"}, []string{"https://shop.test/api/io/_v/api/intelligent-search/product_search/?query={query}&count=10&page=1",
			"https://shop.test/api/catalog_system/pub/products/search?ft={query}&_from=0&_to=9"}, false},
		"shopify":     {[]string{"cdn.shopify.com"}, []string{"https://shop.test/search/suggest.json?q={query}&resources[type]=product&resources[limit]=10"}, false},
		"woocommerce": {[]string{"woocommerce"}, []string{"https://shop.test/wp-json/wc/store/v1/products?search={query}&per_page=20"}, false},
		"prestashop":  {[]string{"var prestashop ="}, []string{"https://shop.test/index.php?controller=search&s={query}&ajax=1&resultsPerPage=20"}, true},
		"jumpseller":  {[]string{"files.jumpseller.com/"}, []string{"https://shop.test/search?q={query}"}, true},
		"bigcommerce": {[]string{"bigcommerce.stencil", "stencilbootstrap("}, []string{"https://shop.test/search.php?search_query={query}"}, true},
		"opencart":    {[]string{"catalog/view/javascript/", "catalog/view/theme/"}, []string{"https://shop.test/index.php?route=product/search&search={query}"}, true},
		"shopware":    {[]string{"window.saleschannelid", "frontend.cart.offcanvas"}, []string{"https://shop.test/search?search={query}"}, true},
		"ecwid":       {[]string{"ec-instant-site"}, []string{"https://shop.test/search?keyword={query}"}, true},
		"squarespace": {[]string{"static.squarespace_context"}, []string{"https://shop.test/search?q={query}"}, true},
		"webflow":     {[]string{`data-node-type="commerce-`, "data-wf-sku-bindings=", "data-commerce-product-id="}, []string{"https://shop.test/search?query={query}"}, true},
		"wix":         {[]string{"215238eb-22a5-4c36-9e7b-e7c08025e04e", "1380b703-ce81-ff05-f115-39571d94dfcd", "wixstores-client-"}, []string{"https://shop.test/search?q={query}&type=products"}, true},
		"odoo":        {[]string{"o_wsale_my_cart"}, []string{"https://shop.test/shop?search={query}"}, true},
		"tiendanube":  {[]string{"ls.store = {"}, []string{"https://shop.test/search/?q={query}"}, true},
		"magento":     {[]string{"text/x-magento-init", "data-mage-init", "mage-cache-sessid"}, []string{"https://shop.test/catalogsearch/result/?q={query}"}, false},
	}
	got := map[string]known{}
	for _, p := range (&Learner{}).platforms() {
		k := known{search: p.Learn.SearchAt("shop.test"), named: len(p.Matches) == 0}
		for _, s := range p.Learn.Signs {
			k.signs = append(k.signs, strings.ToLower(s))
		}
		got[p.Name] = k
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}

func TestTheLearnerKnowsThePlatformsOfItsEngine(t *testing.T) {
	parallel(t)
	written := platform(t, `{"name": "vtex", "title": "Mine", "matches": [], "reads": {}}`) // before there was a learn
	silent := platform(t, `{"name": "shopify", "title": "Mine", "matches": [], "learn": {}, "reads": {}}`)
	l := New("", "").ForPlatforms([]spec.Platform{written, silent}).(*Engine)
	list := l.learner.platforms()
	if len(list) != 2 || !list[0].Learn.In([]byte("VTEX")) || list[1].Learn.In([]byte("cdn.shopify.com")) || written.Learn != nil {
		t.Errorf("%+v", list)
	}
	if again := l.ForPlatforms(nil).(*Engine); len(again.learner.platforms()) != 2 {
		t.Error("the ones it was given are gone")
	}
	if none := New("", "").ForPlatforms(nil).(*Engine); len(none.learner.platforms()) != 0 {
		t.Error("an engine without platforms has a learner that knows some")
	}
}
