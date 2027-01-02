package browser

import (
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// The pages of an invented shop, written like the ones that Webflow publishes: what its elements show of a product says in
// data-wf-sku-bindings which field of it they show, and the form that adds it to the cart carries its ids and its options.
const (
	webflowHead = `<!DOCTYPE html><html data-wf-domain="shop.test" data-wf-page="p1" data-wf-site="s1"><head><title>Invented shop</title><meta content="Webflow" name="generator"/>`
	webflowCart = `<div data-node-type="commerce-cart-wrapper" data-wf-cart-type="modal" class="w-commerce-commercecartwrapper"><h4>Your Cart</h4><form data-node-type="commerce-cart-form" style="display:none"></form></div>`
	webflowHome = webflowHead + `</head><body>` + webflowCart + `<div class="w-dyn-list"><div role="list" class="w-dyn-items">
			<div role="listitem" class="w-dyn-item"><a href="/category/mugs" class="pic w-inline-block"><img src="https://cdn.prod.website-files.com/s1/mugs.jpg" alt=""/></a><a href="/category/mugs"> Mugs &amp; cups </a></div>
			<div role="listitem" class="w-dyn-item"><a href="/category/wall-art/"></a></div></div></div>
		<a href="https://another.test/category/theirs">Theirs</a><a href="/category/">All</a>` + menu + `</body></html>`

	// A site of the same system without a shop. Its pages also say how a price would be written.
	webflowPlain = webflowHead + `</head><body><h1>We design</h1><div class="w-dyn-list"><div role="list" class="w-dyn-items"><div role="listitem" class="w-dyn-item"><a href="/blog/how">How</a></div></div></div>
		<script type="text/javascript">window.__WEBFLOW_CURRENCY_SETTINGS = {"currencyCode":"USD","symbol":"$","decimal":".","fractionDigits":2,"group":","};</script></body></html>`

	webflowFull = `<div style="display:none" class="w-commerce-commerceaddtocartoutofstock" tabindex="0"><div>This product is out of stock.</div></div>`
	webflowNone = `<div class="w-commerce-commerceaddtocartoutofstock" tabindex="0"><div>This product is out of stock.</div></div>`
)

// webflowShows is an element bound to a field of the product, with the attribute written as the system does.
func webflowShows(tag, field, to, rest string) string {
	return `<` + tag + ` data-wf-sku-bindings="` + url.QueryEscape(`[{"from":"`+field+`","to":"`+to+`"}]`) + `" ` + rest
}

func webflowPrice(field, text string) string {
	return webflowShows("div", field, "innerHTML", `class="price">`+text+`</div>`)
}

func webflowForm(id, style, inside string) string {
	return `<form data-node-type="commerce-add-to-cart-form" data-commerce-sku-id="sku-` + id + `" data-loading-text="Adding to cart..." data-commerce-product-id="` + id + `" class="w-commerce-commerceaddtocartform"` + style + `>` +
		inside + `<label for="quantity-1">Quantity</label><input type="number" name="commerce-add-to-cart-quantity-input" value="1"/><input type="submit" data-node-type="commerce-add-to-cart-button" value="Add to Cart"/></form>`
}

func webflowOptions(chosen, sets string) string {
	return webflowShows("div", "f_sku_values_3dr", "optionValues", `data-commerce-product-sku-values="`+url.QueryEscape(chosen)+`" data-node-type="commerce-add-to-cart-option-list" data-commerce-product-id="mug" data-preselect-default-variant="false" role="group">`+sets+`</div>`)
}

// webflowPage is a page of a shop that writes its amounts with these marks.
func webflowPage(code, decimal, group, head, body string) string {
	return webflowHead + head + `</head><body>` + webflowCart + body + `<script type="text/javascript">window.__WEBFLOW_CURRENCY_SETTINGS = {"currencyCode":"` + code + `","symbol":"$","decimal":"` + decimal + `","fractionDigits":2,"group":"` + group +
		`","template":"{{wf {\"path\":\"symbol\",\"type\":\"PlainText\"} }} {{wf {\"path\":\"amount\",\"type\":\"CommercePrice\"} }}","hideDecimalForWholeNumbers":false};</script></body></html>`
}

func webflowCard(path, inside string) string {
	return `<div role="listitem" class="item w-dyn-item"><a href="` + path + `" class="w-inline-block">` + inside + `</a></div>`
}

var (
	// Its related products come first, as a design can put them, and one has a form of its own.
	webflowMug = webflowPage("USD", ".", ",", `<meta content="Made by &amp; hand" name="description"/><meta content="https://cdn.prod.website-files.com/s1/share.jpg" property="og:image"/>`,
		`<h1>Our mugs</h1><div class="w-dyn-items">`+webflowCard("/product/plate", `<h2>Plate</h2>`+webflowPrice("f_price_", "$&nbsp;7.00&nbsp;USD"))+`<div class="w-dyn-item">`+webflowForm("plate", "", "")+webflowNone+`</div></div>
		<h2>Blue &amp; mug</h2>`+webflowShows("img", "f_main_image_4dr", "src", `src="https://cdn.prod.website-files.com/s1/mug.jpg" alt=""/>`)+
			webflowPrice("f_price_", "$&nbsp;1,202.50&nbsp;USD")+webflowPrice("f_compare_at_price_7dr10dr", "$&nbsp;1,500.00&nbsp;USD")+webflowShows("div", "f_sku_", "innerHTML", `>M-1</div>`)+
			webflowForm("mug", "", webflowOptions(`{"size":"s2","color":"c1"}`, `<div role="group"><label>Size</label><select id="option-set-size" data-node-type="commerce-add-to-cart-option-select" data-commerce-option-set-id="size" class="w-select" required=""><option value="" selected="">Select Size</option><option value="s1">Small</option><option value="s2">Large</option></select></div>
			<div role="group"><label>Color</label><div id="option-set-color" data-node-type="commerce-add-to-cart-pill-group" data-commerce-option-set-id="color" role="radiogroup" aria-label="Color"><div data-node-type="commerce-add-to-cart-pill" role="radio" data-option-id="c1"><div>Blue</div></div><div data-node-type="commerce-add-to-cart-pill" role="radio" data-option-id="c2"><div>Red</div></div></div></div>`))+webflowFull)

	webflowPlate = webflowPage("EUR", ",", ".", "", `<h1></h1><h1>The white plate</h1>`+webflowShows("a", "f_main_image_4dr.url", "style.background-image", `style="background-image:url(&quot;https://cdn.prod.website-files.com/s1/plate.jpg&quot;)"></a>`)+
		webflowPrice("f_price_", "€&nbsp;1.500")+`<div class="w-dyn-bind-empty">`+webflowPrice("f_compare_at_price_7dr10dr", "")+`</div>`+webflowForm("plate", ` style="display:none"`, webflowOptions("{}", ""))+webflowNone)

	webflowStore = webflowPage("USD", ".", ",", "", `<h1>Shop</h1><div class="w-dyn-list"><div role="list" class="w-dyn-items">`+
		webflowCard("/product/blue-mug", webflowShows("img", "f_main_image_4dr", "src", `src="https://cdn.prod.website-files.com/s1/mug.jpg" alt=""/>`)+`<div>New</div><div>Blue mug</div>`+webflowPrice("f_price_", "$&nbsp;1,202.50&nbsp;USD"))+
		webflowCard("/product/plate-2", webflowShows("div", "f_main_image_4dr.url", "style.background-image", `style="background-image:url(&quot;https://cdn.prod.website-files.com/s1/plate.jpg&quot;)"></div>`)+`<div>Sale</div><h3>White <b>plate</b></h3>`+webflowPrice("f_price_", "$&nbsp;20.00&nbsp;USD")+webflowPrice("f_compare_at_price_7dr10dr", "$&nbsp;25.00&nbsp;USD"))+
		webflowCard("/product/ring", webflowShows("img", "f_main_image_4dr", "src", `src="https://cdn.prod.website-files.com/s1/a.jpg"/>`)+`<div>Ring</div>`+webflowPrice("f_price_", "$&nbsp;5.00&nbsp;USD"))+
		webflowCard("/product/ring-3", webflowShows("img", "f_main_image_4dr", "src", `src="https://cdn.prod.website-files.com/s1/b.jpg"/>`)+`<div>Ring</div>`+webflowPrice("f_price_", "$&nbsp;5.00&nbsp;USD"))+
		webflowCard("/product/blue-mug", `<div>Featured</div><div>Blue mug</div>`+webflowPrice("f_price_", "$&nbsp;1,202.50&nbsp;USD"))+
		`<div class="w-dyn-item"><a href="/product/gift/">Gift</a>`+webflowForm("gift", "", "")+webflowFull+`</div>`+
		`<div class="w-dyn-item"><a href="/product/lamp">Lamp</a>`+webflowForm("lamp", ` style="display:none"`, "")+webflowNone+`</div>`+
		webflowCard("/blog/how", `<h3>How we work</h3>`)+webflowCard("https://another.test/product/theirs", `<h3>Theirs</h3>`)+`</div></div>`)
)

func webflowEngine(t *testing.T, home string) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page, ok := map[string]string{
			"/":                  home,
			"/product/blue-mug":  webflowMug,
			"/es/product/plate":  webflowPlate,
			"/product/plain":     webflowHead + `<meta content="Plain thing" property="og:title"/></head><body>` + webflowPrice("f_price_", "Free") + webflowForm("plain", "", "") + `</body></html>`, // without how amounts are written
			"/product/shown":     webflowPage("USD", ".", ",", "", `<h1>Shown</h1>`+webflowPrice("f_price_", "$&nbsp;9.00&nbsp;USD")),
			"/shop":              webflowStore,
			"/category/mugs":     webflowStore,
			"/category/wall-art": webflowPage("USD", ".", ",", "", `<div class="w-dyn-empty"><div>No items found.</div></div>`),
			"/blog/how":          webflowPage("USD", ".", ",", "", `<h1>How we work</h1>`+webflowStore),
		}[r.URL.RequestURI()]
		switch {
		case r.URL.Path == "/product/refused":
			w.WriteHeader(http.StatusForbidden)
		case !ok:
			w.WriteHeader(http.StatusNotFound)
		default:
			fmt.Fprint(w, page)
		}
	})
	l := New("", "")
	l.learner.Fetch = web
	e, err := engine.New(engine.WithSender(web), engine.WithLearner(l), engine.WithSettings(spec.Settings{Country: "US"}))
	if err != nil {
		t.Fatal(err)
	}
	return e, asked
}

// Most sites of this system sell nothing: only what its shops write in a page tells one.
func TestWebflowIsAShopOnlyWithItsMarks(t *testing.T) {
	parallel(t)
	e, asked := webflowEngine(t, webflowHome)
	tools, err := e.Tools(t.Context(), "shop.test")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, x := range tools {
		names = append(names, x.Name)
	}
	if slices.Sort(names); !slices.Equal(names, []string{spec.ToolBrowse, spec.ToolProduct, "list_categories"}) || len(*asked) != 1 {
		t.Error(names, *asked)
	}
	e, _ = webflowEngine(t, webflowPlain)
	if tools, err := e.Tools(t.Context(), "shop.test"); err == nil {
		t.Errorf("a site without a shop was taken for one: %+v", tools)
	}
	for page, shop := range map[string]bool{webflowHome: true, webflowPlain: false} {
		if got := detect.Page(nil, []byte(page), nil); len(got) != 1 || got[0].ID != "webflow" || !got[0].Supported || got[0].Readable != shop {
			t.Errorf("a shop %v: %+v", shop, got)
		}
	}
}

func TestWebflowProduct(t *testing.T) {
	parallel(t)
	for at, want := range map[string]spec.Product{
		"/product/blue-mug?utm=x": {Name: "Blue & mug", URL: "https://shop.test/product/blue-mug", Description: "Made by & hand", Image: "https://cdn.prod.website-files.com/s1/mug.jpg", Currency: "USD",
			Variants:   []spec.Variant{{ID: "sku-mug", Name: "Large / Blue", Price: "1202.5", ListPrice: "1500", Available: new(true)}}, // the others are not in the page
			Attributes: []spec.Attribute{{Name: "SKU", Value: "M-1"}, {Name: "Size", Value: "Small | Large"}, {Name: "Color", Value: "Blue | Red"}}},
		"/es/product/plate": {Name: "The white plate", URL: "https://shop.test/es/product/plate", Image: "https://cdn.prod.website-files.com/s1/plate.jpg", Currency: "EUR",
			Variants: []spec.Variant{{ID: "sku-plate", Price: "1500", Available: new(false)}}, Attributes: []spec.Attribute{}},
		"/product/plain": {Name: "Plain thing", URL: "https://shop.test/product/plain", Variants: []spec.Variant{{ID: "sku-plain", Available: new(true)}}, Attributes: []spec.Attribute{}},
		"/product/shown": {Name: "Shown", URL: "https://shop.test/product/shown", Currency: "USD", Variants: []spec.Variant{{Price: "9"}}, Attributes: []spec.Attribute{}}, // without a form nobody tells whether there is any
	} {
		e, asked := webflowEngine(t, webflowHome)
		res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at})
		if err != nil {
			t.Error(at, err, *asked)
			continue
		}
		if got := res.Data["product"].(spec.Product); !reflect.DeepEqual(got, want) {
			t.Errorf("%+v", got)
		}
		if len(*asked) != 2 { // its home page, to know it, and the product
			t.Error("one product is one request:", *asked)
		}
	}
	for at, want := range map[string]*spec.Error{"/blog/how": spec.ErrNotFound, "/product/gone": spec.ErrNotFound, "/product/refused": spec.ErrSiteRefused} {
		e, asked := webflowEngine(t, webflowHome)
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at}); !want.Is(err) || len(*asked) != 2 {
			t.Error(at, err, *asked)
		}
	}
}

func TestWebflowLists(t *testing.T) {
	parallel(t)
	store := []spec.ResultItem{
		{Title: "Blue mug", URL: "https://shop.test/product/blue-mug", Price: "1202.5", Currency: "USD", Image: "https://cdn.prod.website-files.com/s1/mug.jpg"},
		{Title: "White plate", URL: "https://shop.test/product/plate-2", Price: "20", Currency: "USD", Image: "https://cdn.prod.website-files.com/s1/plate.jpg"},
		{Title: "Ring", URL: "https://shop.test/product/ring", Price: "5", Currency: "USD"}, // two cards that say the same: nobody can tell their photos apart
		{Title: "Ring", URL: "https://shop.test/product/ring-3", Price: "5", Currency: "USD"},
		{Title: "Gift", URL: "https://shop.test/product/gift/", Available: new(true)},
		{Title: "Lamp", URL: "https://shop.test/product/lamp", Available: new(false)},
	}
	for at, want := range map[string][]spec.ResultItem{"category/mugs": store, "/shop": store, "https://shop.test/shop": store, "category/wall-art": {}} {
		e, asked := webflowEngine(t, webflowHome)
		res, err := e.Use(t.Context(), "shop.test", spec.ToolBrowse, map[string]string{"category": at})
		if err != nil {
			t.Error(at, err)
			continue
		}
		if got := res.Data["items"].([]spec.ResultItem); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", at, got)
		}
		if len(*asked) != 2 {
			t.Error("one list is one request:", *asked)
		}
	}
	e, _ := webflowEngine(t, webflowHome)
	res, err := e.Use(t.Context(), "shop.test", "list_categories", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(res.Data); !strings.Contains(got, "category/mugs") || !strings.Contains(got, "Mugs & cups") || !strings.Contains(got, "wall art") || strings.Contains(got, "heirs") || strings.Contains(got, "All") {
		t.Error(got)
	}
}
