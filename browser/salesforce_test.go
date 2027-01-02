package browser

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// The pages of an invented shop, with the marks that server-rendered shops of Commerce Cloud share: tiles and products with
// data-pid, prices with their number in content, choices with data-attr, and schema.org data.
const (
	salesforceHome = `<form role="search" action="/s/en_US/find" method="get"><input type="search" name="q" placeholder="Search"></form>
		<form action="/on/demandware.store/Sites-Invented-Site/en_US/EmailSubscribe-Subscribe"><input name="email"></form>` + menu

	salesforceList = `<div class="search-results"><div class="row product-grid">
		<div class="col-6"><div class="product" data-pid="A1"><div class="product-tile">
			<div class="image-container"><a href="/mugs/blue-mug/A1.html"><img class="tile-image" src="/on/demandware.static/blue.jpg"></a></div>
			<div class="tile-body"><div class="pdp-link"><a class="link" href="/mugs/blue-mug/A1.html?lang=en_US">Blue &amp; mug</a></div>
			<div class="price"><span><del><span class="strike-through list"><span class="value" content="1500.00">US$1,500.00</span></span></del>
				<span class="sales"><span class="value" content="1202.50">US$1,202.50</span></span></span></div></div></div></div></div>
		<div class="col-6"><div class="product" data-pid="B2"><div class="product-tile">
			<div class="tile-body"><div class="pdp-link"><a class="link" href="https://shop.test/on/demandware.store/Sites-Invented-Site/en_US/Product-Show?pid=B2&amp;x=1">Plate</a></div>
			<div class="price"><span class="range"><span class="sales"><span class="value" content="8.95">€8.95</span></span> - <span class="sales"><span class="value" content="24.95">€24.95</span></span></span></div></div></div></div></div>
		<div class="product" data-pid="D4"><div class="product-tile"><a class="tile-link" href="/p/cup-D4"><img class="tile-image" src="https://img.shop.test/cup.jpg"><div class="tile-name"><span class="link">Cup</span></div>
			<div class="price"><span class="was"><span class="value" content="9.00">&pound;9.00</span></span><span class="sales "><span class="value" content="4.50"></span> &pound;4.50 or US$6 </span></div></a>
			<a href="/on/demandware.store/Sites-Invented-Site/en_US/Wishlist-AddProduct" title="Wishlist">+</a></div></div>
		<div class="col-6"><div class="product" data-pid="C3"><div class="product-tile"><div class="tile-body"><div class="pdp-link"><a class="link" href="/mugs/visit/C3.html">Visit</a></div></div></div></div></div>
		</div></div>
		<div class="recommendations"><div class="product" data-pid="Z9"><div class="pdp-link"><a href="/other/Z9.html">Other</a></div><div class="price"><span class="sales"><span class="value" content="3">US$3</span></span></div></div></div>`

	salesforceMug = `<div class="product-detail product-wrapper" data-pid="A1"><h1 class="product-name">Blue &amp; mug</h1>
		<div data-attr="color"><span class="color non-input-label">Color</span>
			<button><span data-attr-value="BL" title="Blue" class="color-value swatch-circle"></span></button><button aria-label="Select Color Dark Red"><span data-attr-value="RD" class="color-value swatch-circle"></span></button></div>
		<div data-attr="size"><label class="size non-input-label">Size: <b>Small</b></label><select><option value="">Select Size</option>
			<option value="/x" data-attr-value="S">Small</option><option value="/y" data-attr-value="L">Large</option></select></div>
		<div class="prices"><div class="price"><span><del><span class="strike-through list"><span class="value" content="1500.00">US$1,500.00</span></span></del>
			<span class="sales"><span class="value" content="1202.50">$1,202.50</span></span></span></div></div></div>
		<div class="product" data-pid="Z9"><div class="price"><span class="sales"><span class="value" content="3">$3</span></span></div></div>`
	salesforceMugThing = `<script type="application/ld+json">{"@context":"http://schema.org/","@type":"Product","name":"Blue &amp; mug","description":"<p>Made by hand</p>","sku":"A1",
		"brand":{"@type":"Thing","name":"Invented"},"image":["https://shop.test/on/demandware.static/blue.jpg","https://shop.test/back.jpg"],
		"offers":{"@type":"Offer","priceCurrency":"USD","price":"1202.50","availability":"http://schema.org/InStock"}}</script>`
	salesforcePlate = `<script type="application/ld+json">{"@type":"Product","name":"Plate","sku":"B2","offers":{"@type":"Offer","priceCurrency":"EUR","price":"8.95","availability":"http://schema.org/OutOfStock"}}</script>`

	// A shop of the older kind, without the marks of the newer one, that describes each variant.
	salesforceBelt = `<div id="pdpMain"><h1 class="product-name">Invented Belt</h1></div><script type="application/ld+json">[{"@type":"ProductGroup","name":"Belt","productGroupID":"G1",
		"brand":{"@type":"Brand","name":"Invented"},"variesBy":["https://schema.org/color","https://schema.org/size"],"hasVariant":[
		{"@type":"Product","sku":"11","size":"80","color":"Tan","offers":{"@type":"Offer","priceCurrency":"EUR","price":"195.00","availability":"https://schema.org/InStock"}},
		{"@type":"Product","sku":"12","size":"90","color":"Tan","offers":[{"@type":"Offer","priceCurrency":"EUR","price":"205.50","availability":"https://schema.org/OutOfStock"}]}]}]</script>`
)

// salesforceEngine is an engine in front of that shop. friendly tells whether it answers at /search, or only where its form says.
func salesforceEngine(t *testing.T, friendly bool) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.URL.RequestURI())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		search := "/s/en_US/find"
		if friendly {
			search = "/search"
		}
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, salesforceHome)
		case search:
			switch r.URL.Query().Get("q") {
			case "mug & plate":
				fmt.Fprint(w, salesforceList)
			case "changed":
				fmt.Fprint(w, `<div class="product-grid"><div class="tile"><a class="product-name" href="/a.html">Lamp</a></div></div>`)
			default:
				fmt.Fprint(w, `<div class="no-results">Nothing</div>`)
			}
		case "/mugs/blue-mug/A1.html":
			fmt.Fprint(w, salesforceMug+salesforceMugThing)
		case "/on/demandware.store/Sites-Invented-Site/en_US/Product-Show":
			if r.URL.RawQuery != "pid=B2" {
				t.Error("it asked for", r.URL)
			}
			fmt.Fprint(w, salesforcePlate)
		case "/belts/G1.html":
			fmt.Fprint(w, salesforceBelt)
		case "/about.html":
			fmt.Fprint(w, `<h1 class="product-name">About us</h1>`)
		case "/refused.html":
			w.WriteHeader(http.StatusForbidden)
		default:
			w.WriteHeader(http.StatusNotFound)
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

// Its file is all there is of it: the learner names it by the home page, without a search, and detect says that it is read.
func TestSalesforceIsOnlyData(t *testing.T) {
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Error("it asked for", r.URL)
		}
		fmt.Fprint(w, salesforceHome)
	})
	l := New("", "")
	l.learner.Fetch = web
	r, err := l.Learn(t.Context(), "shop.test")
	if err != nil || r.Platform != "salesforce_commerce" {
		t.Errorf("%+v %v", r, err)
	}
	got, err := detect.Site(t.Context(), web, "shop.test")
	if err != nil || len(got) != 1 || got[0].ID != "salesforce-commerce" || !got[0].Readable {
		t.Errorf("%+v %v", got, err)
	}
}

// The address of a search changes from shop to shop: the common one goes first, and then the one of the form of the home page.
func TestSalesforceSearch(t *testing.T) {
	want := []spec.ResultItem{
		{Title: "Blue & mug", URL: "https://shop.test/mugs/blue-mug/A1.html", Price: "1202.5", Currency: "USD", Image: "https://shop.test/on/demandware.static/blue.jpg"},
		{Title: "Plate", URL: "https://shop.test/on/demandware.store/Sites-Invented-Site/en_US/Product-Show?pid=B2", Price: "8.95", Currency: "EUR"},
		{Title: "Cup", URL: "https://shop.test/p/cup-D4", Price: "4.5", Image: "https://img.shop.test/cup.jpg"}, // two currencies are none
		{Title: "Visit", URL: "https://shop.test/mugs/visit/C3.html"},
	}
	for friendly, last := range map[bool]string{true: "/search?q=mug%20%26%20plate", false: "/s/en_US/find?q=mug%20%26%20plate"} {
		e, asked := salesforceEngine(t, friendly)
		res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "mug & plate"})
		if err != nil {
			t.Error(err, *asked)
			continue
		}
		if got := res.Data["items"].([]spec.ResultItem); !reflect.DeepEqual(got, want) {
			t.Errorf("%+v", got)
		}
		if (*asked)[len(*asked)-1] != last {
			t.Error(*asked)
		}
		if res, err = e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "nothing"}); err != nil || len(res.Data["items"].([]spec.ResultItem)) != 0 {
			t.Errorf("%+v %v", res, err)
		}
		// A page without the marks of a search is not an empty one.
		if _, err = e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "changed"}); err == nil {
			t.Error("it took a page that it cannot read as one without results")
		}
	}
}

func TestSalesforceProduct(t *testing.T) {
	for at, want := range map[string]spec.Product{
		"/mugs/blue-mug/A1.html?dwvar_A1_color=BL": {Name: "Blue & mug", URL: "https://shop.test/mugs/blue-mug/A1.html", Brand: "Invented", Description: "Made by hand",
			Image: "https://shop.test/on/demandware.static/blue.jpg", Currency: "USD", Variants: []spec.Variant{{ID: "A1", Price: "1202.5", ListPrice: "1500", Available: true}},
			Attributes: []spec.Attribute{{Name: "Color", Value: "Blue | Dark Red"}, {Name: "Size", Value: "Small | Large"}}},
		"/on/demandware.store/Sites-Invented-Site/en_US/Product-Show?x=1&pid=B2": {Name: "Plate", URL: "https://shop.test/on/demandware.store/Sites-Invented-Site/en_US/Product-Show?pid=B2",
			Currency: "EUR", Variants: []spec.Variant{{ID: "B2", Price: "8.95"}}, Attributes: []spec.Attribute{}},
		"/belts/G1.html": {Name: "Belt", URL: "https://shop.test/belts/G1.html", Brand: "Invented", Currency: "EUR",
			Variants:   []spec.Variant{{ID: "11", Name: "Tan / 80", Price: "195", Available: true}, {ID: "12", Name: "Tan / 90", Price: "205.5"}},
			Attributes: []spec.Attribute{{Name: "Color", Value: "Tan"}, {Name: "Size", Value: "80 | 90"}}},
	} {
		e, asked := salesforceEngine(t, true)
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
	for at, want := range map[string]*spec.Error{"/about.html": spec.ErrNotFound, "/gone.html": spec.ErrNotFound, "/refused.html": spec.ErrSiteRefused} {
		e, asked := salesforceEngine(t, true)
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at}); !want.Is(err) {
			t.Error(at, err, strings.Join(*asked, " "))
		}
	}
}
