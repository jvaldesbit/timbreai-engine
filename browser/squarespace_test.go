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

// The pages of an invented shop, written like the ones of the system: what its own scripts read, in Static.SQUARESPACE_CONTEXT, and what
// search engines are told. Money is a decimal with its currency, next to the same amount in its minor unit.
const (
	squarespaceHome = `<script data-name="static-context">Static = window.Static || {}; Static.SQUARESPACE_CONTEXT = {"website":{"siteTitle":"Invented"}};</script>` + menu

	squarespaceSite = `<script type="application/ld+json">{"url":"https://shop.test","name":"Invented","@context":"http://schema.org","@type":"WebSite"}</script>`

	squarespaceMug = `{"variantAttributeNames":["Size","Color"],"subscribable":false,"productType":1,"variants":[
		{"id":"v1","sku":"M-S","price":{"currencyCode":"USD","value":120250,"decimalValue":"1202.50","fractionalDigits":2},"salePrice":{"currencyCode":"USD","value":500,"decimalValue":"5.00","fractionalDigits":2},
			"onSale":false,"stock":{"unlimited":false,"quantity":3},"attributes":{"Color":"Blue","Size":"Small"}},
		{"id":"v2","sku":"M-L","price":{"currencyCode":"USD","value":2000,"decimalValue":"20.00"},"salePrice":{"currencyCode":"USD","value":1550,"decimalValue":"15.50"},
			"onSale":true,"stock":{"unlimited":true,"quantity":0},"attributes":{"Color":"Blue","Size":"Large"}},
		{"id":"v3","sku":"M-R","price":{"currencyCode":"USD","value":2000,"decimalValue":"20.00"},"onSale":false,"stock":{"unlimited":false,"quantity":0},"attributes":{"Color":"Red","Size":"Large"}}]}`
	squarespaceMugThing = `{"name":"Blue &amp; mug \u2014 Invented","image":"http://static1.squarespace.com/static/mug.jpg?format=1500w","description":"Made by &amp;amp; hand","brand":"Invented",
		"offers":{"lowPrice":15.50,"highPrice":1202.50,"priceCurrency":"USD","offerCount":3,"availability":"InStock","@type":"AggregateOffer"},"@context":"http://schema.org","@type":"Product"}`
	squarespacePlate = `{"variantAttributeNames":[],"subscribable":false,"productType":1,"variants":[{"id":"v4","price":{"currencyCode":"JPY","value":3000,"decimalValue":"3000","fractionalDigits":0},
		"onSale":false,"stock":{"unlimited":false,"quantity":0},"attributes":{}}]}`
	squarespaceBox = `{"variantAttributeNames":[],"subscribable":true,"productType":1,"variants":[{"id":"v7","price":{"currencyCode":"EUR","value":1800,"decimalValue":"18.00"},
		"onSale":false,"stock":{"unlimited":true,"quantity":0},"attributes":{}}]}`
	squarespacePattern      = `{"variantAttributeNames":[],"subscribable":false,"productType":2,"variants":[]}`
	squarespacePatternThing = `{"name":"Pattern \u2014 Invented","description":"","offers":{"price":9.90,"priceCurrency":"EUR","availability":"InStock","@type":"Offer"},"@type":"Product"}`

	// A shop page of version 7.1 and one of 7.0.
	squarespaceStore = `<div class="product-list-item tag-clay" data-product-id="a1"><a class="product-list-item-link" href=/store/p/blue-mug aria-label="Blue">
			<figure class="product-list-item-image"><img data-src="https://images.squarespace-cdn.com/content/mug.jpg" class="grid-item-image grid-image-cover"><img data-src="https://images.squarespace-cdn.com/content/back.jpg"></figure>
			<section class="product-list-item-meta"><div class="product-list-title-price"><div class="product-list-item-title"> Blue &amp; mug </div><div class="product-list-item-price"> from $1,202.50 </div></div></section></a></div>
		<div class="product-list-item sold-out" data-product-id="a2"><a class="product-list-item-link" href=/store/p/plate><div class="product-list-item-title">Plate</div><div class="product-list-item-price">$20.00</div>
			<div class="product-list-item-status"><div class="product-mark sold-out">Sold out</div></div></a></div>
		<div class="product-list-item" data-product-id="a3"><a class="product-list-item-link" href=/store/p/visit><div class="product-list-item-title">Visit</div><div class="product-list-item-price"></div></a></div>`
	squarespaceOld = `<div class="ProductList-grid"><div class="ProductList-item hentry on-sale clear" data-item-id="b1"><a href="/old/set" class="ProductList-item-link"></a>
			<figure><img data-src="https://images.squarespace-cdn.com/content/set.png" class="ProductList-image ProductList-image--primary"></figure>
			<h1 class="ProductList-title">Gift set</h1><div class="product-price"><span class="visually-hidden">Sale Price:</span>$21.00 <span class="visually-hidden">Original Price:</span><span class="original-price">$24.97</span></div></div>
		<div class="ProductList-item hentry sold-out clear" data-item-id="b2"><a href="/old/cup" class="ProductList-item-link"></a><h1 class="ProductList-title">Cup</h1><div class="product-price">$8.00</div></div></div>`
)

// squarespacePage is a page with what it leaves for its scripts.
func squarespacePage(context, body string) string {
	return `<script data-name="static-context">Static = window.Static || {}; Static.SQUARESPACE_CONTEXT = {"website":{"siteTitle":"Invented"},
		"websiteSettings":{"storeSettings":{"selectedCurrency":"USD"}}` + context + `};</script>` + squarespaceSite + body
}

func squarespaceProduct(title, product, thing string) string {
	return squarespacePage(`,"item":{"title":"`+title+`","recordType":11},"product":`+product, `<script type="application/ld+json">`+thing+`</script><div class="product-list-item" data-product-id="z"></div>`)
}

func squarespaceEngine(t *testing.T) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.URL.RequestURI())
		page, ok := map[string]string{
			"/":                 squarespaceHome,
			"/store":            squarespacePage("", squarespaceStore),
			"/store/clay":       squarespacePage("", squarespaceStore),
			"/old":              squarespacePage("", squarespaceOld),
			"/blog":             squarespacePage("", `<a href="/blog/how">How we work</a>`),
			"/blog/how":         squarespacePage(`,"item":{"title":"How we work","recordType":1}`, ""),
			"/store/p/blue-mug": squarespaceProduct("Blue & mug", squarespaceMug, squarespaceMugThing),
			"/store/plate/":     squarespaceProduct("Plate", squarespacePlate, `{}`),
			"/store/p/box":      squarespaceProduct("Tea box", squarespaceBox, `{}`),
			"/store/p/pattern":  squarespaceProduct("Pattern", squarespacePattern, squarespacePatternThing),
			"/store/p/told":     squarespaceSite + `<script type="application/ld+json">` + squarespaceMugThing + `</script>`, // without what its scripts read
		}[r.URL.Path]
		switch {
		case r.URL.RawQuery != "" || strings.HasPrefix(r.URL.Path, "/search") || strings.HasPrefix(r.URL.Path, "/api"):
			t.Error("its robots.txt closes", r.URL)
		case r.URL.Path == "/store/refused":
			w.WriteHeader(http.StatusForbidden)
		case !ok:
			w.WriteHeader(http.StatusNotFound)
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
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

// Its file is all there is of it: the learner names it by the home page, without a search, and detect says that it is read.
func TestSquarespaceIsOnlyData(t *testing.T) {
	parallel(t)
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Error("it asked for", r.URL)
		}
		fmt.Fprint(w, squarespaceHome)
	})
	l := New("", "")
	l.learner.Fetch = web
	r, err := l.Learn(t.Context(), "shop.test")
	if err != nil || r.Platform != "squarespace" {
		t.Errorf("%+v %v", r, err)
	}
	got, err := detect.Site(t.Context(), web, "shop.test")
	if err != nil || len(got) != 1 || got[0].ID != "squarespace" || !got[0].Readable {
		t.Errorf("%+v %v", got, err)
	}
}

func TestSquarespaceProduct(t *testing.T) {
	parallel(t)
	const image = "https://static1.squarespace.com/static/mug.jpg?format=1500w"
	for at, want := range map[string]spec.Product{
		"/store/p/blue-mug?utm=x": {Name: "Blue & mug", URL: "https://shop.test/store/p/blue-mug", Description: "Made by & hand", Image: image, Currency: "USD",
			Variants: []spec.Variant{{ID: "v1", Name: "Small / Blue", Price: "1202.5", Available: new(true)}, {ID: "v2", Name: "Large / Blue", Price: "15.5", ListPrice: "20", Available: new(true)},
				{ID: "v3", Name: "Large / Red", Price: "20", Available: new(false)}},
			Attributes: []spec.Attribute{{Name: "Size", Value: "Small | Large"}, {Name: "Color", Value: "Blue | Red"}}},
		"/store/plate/": {Name: "Plate", URL: "https://shop.test/store/plate/", Currency: "JPY", Variants: []spec.Variant{{ID: "v4", Price: "3000", Available: new(false)}}, Attributes: []spec.Attribute{}},
		"/store/p/box": {Name: "Tea box", URL: "https://shop.test/store/p/box", Currency: "EUR", // its price is paid each time
			Variants: []spec.Variant{{ID: "v7", Price: "18", Available: new(true)}}, Attributes: []spec.Attribute{{Name: "Subscription", Value: "yes"}}},
		"/store/p/pattern": {Name: "Pattern", URL: "https://shop.test/store/p/pattern", Currency: "EUR", Variants: []spec.Variant{{Price: "9.9", Available: new(true)}}, Attributes: []spec.Attribute{}},
		"/store/p/told": {Name: "Blue & mug", URL: "https://shop.test/store/p/told", Description: "Made by & hand", Image: image, Currency: "USD",
			Variants: []spec.Variant{{Price: "15.5", Available: new(true)}}, Attributes: []spec.Attribute{}},
	} {
		e, asked := squarespaceEngine(t)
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
	for at, want := range map[string]*spec.Error{"/blog/how": spec.ErrNotFound, "/store/gone": spec.ErrNotFound, "/store/refused": spec.ErrSiteRefused} {
		e, asked := squarespaceEngine(t)
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at}); !want.Is(err) || len(*asked) != 2 {
			t.Error(at, err, *asked)
		}
	}
}

func TestSquarespaceShopPage(t *testing.T) {
	parallel(t)
	store := []spec.ResultItem{
		{Title: "Blue & mug", URL: "https://shop.test/store/p/blue-mug", Price: "1202.5", Currency: "USD", Image: "https://images.squarespace-cdn.com/content/mug.jpg", Available: new(true)},
		{Title: "Plate", URL: "https://shop.test/store/p/plate", Price: "20", Currency: "USD", Available: new(false)},
		{Title: "Visit", URL: "https://shop.test/store/p/visit", Available: new(true)},
	}
	for at, want := range map[string][]spec.ResultItem{
		"store": store, "store/clay": store, "https://shop.test/store": store,
		"old": {
			{Title: "Gift set", URL: "https://shop.test/old/set", Price: "21", Currency: "USD", Image: "https://images.squarespace-cdn.com/content/set.png", Available: new(true)},
			{Title: "Cup", URL: "https://shop.test/old/cup", Price: "8", Currency: "USD", Available: new(false)},
		},
		"blog": {},
	} {
		e, asked := squarespaceEngine(t)
		res, err := e.Use(t.Context(), "shop.test", spec.ToolBrowse, map[string]string{"category": at})
		if err != nil {
			t.Error(at, err)
			continue
		}
		if got := res.Data["items"].([]spec.ResultItem); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", at, got)
		}
		if len(*asked) != 2 {
			t.Error("one shop page is one request:", *asked)
		}
	}
}

// A platform whose file reads no search gives none, and asks the site nothing for it.
func TestAPlatformWithoutSearch(t *testing.T) {
	parallel(t)
	e, asked := squarespaceEngine(t)
	tools, err := e.Tools(t.Context(), "shop.test")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, x := range tools {
		names = append(names, x.Name)
	}
	if !slices.Equal(names, []string{spec.ToolProduct, spec.ToolBrowse}) {
		t.Error(names)
	}
	if _, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "mug"}); !spec.ErrNotFound.Is(err) {
		t.Error(err)
	}
	if len(*asked) != 1 {
		t.Error("it asked for", *asked)
	}
}
