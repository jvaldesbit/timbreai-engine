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

// The pages of an invented shop, as JSON in the shape that the public template compiler of Squarespace reads: money is a decimal in
// priceMoney, and price is the same by a hundred, whatever the currency.
const (
	squarespaceHome = `<script data-name="static-context">Static = window.Static || {}; Static.SQUARESPACE_CONTEXT = {"website":{"siteTitle":"Invented"}};</script>` + menu

	squarespaceMug = `{"id": "m1", "title": "Blue &amp; mug", "fullUrl": "/store/p/blue-mug", "assetUrl": "https://images.squarespace-cdn.com/content/mug.jpg",
		"excerpt": "<p>Made by <b>hand</b></p><p>with care</p>", "body": null, "structuredContent": {"productType": 1, "variantOptionOrdering": ["Size", "Color"], "variants": [
			{"id": "v1", "sku": "M-S", "price": 120250, "priceMoney": {"currency": "USD", "value": "1202.50"}, "onSale": false, "salePrice": 0, "salePriceMoney": {"currency": "USD", "value": "0.00"},
				"unlimited": false, "qtyInStock": 3, "attributes": {"Color": "Blue", "Size": "Small"}},
			{"id": "v2", "sku": "M-L", "price": 2000, "priceMoney": {"currency": "USD", "value": "20.00"}, "onSale": true, "salePrice": 1550, "salePriceMoney": {"currency": "USD", "value": "15.50"},
				"unlimited": true, "qtyInStock": 0, "attributes": {"Color": "Blue", "Size": "Large"}},
			{"id": "v3", "sku": "M-R", "price": 2000, "priceMoney": {"currency": "USD", "value": "20.00"}, "onSale": false,
				"unlimited": false, "qtyInStock": 0, "attributes": {"Color": "Red", "Size": "Large"}}]}}`
	squarespacePlate = `{"id": "p1", "title": "Plate", "fullUrl": "/store/plate", "body": "<div>For bread</div>", "structuredContent": {"productType": 1, "variantOptionOrdering": [],
		"variants": [{"id": "v4", "price": 300000, "priceMoney": {"currency": "JPY", "value": "3000"}, "onSale": false, "unlimited": false, "qtyInStock": 0, "attributes": {}}]}}`
	squarespacePattern = `{"id": "d1", "title": "Pattern", "fullUrl": "/store/p/pattern", "structuredContent": {"productType": 2, "priceMoney": {"currency": "EUR", "value": "9.90"}, "onSale": true,
		"salePriceMoney": {"currency": "EUR", "value": "5.00"}, "variants": []}}`
	squarespaceGift = `{"id": "g1", "title": "Gift card", "fullUrl": "/store/p/gift", "structuredContent": {"productType": 4, "variantOptionOrdering": ["Value"], "variants": [
		{"id": "v5", "priceMoney": {"currency": "EUR", "value": "25.00"}, "attributes": {"Value": "25"}}, {"id": "v6", "priceMoney": {"currency": "EUR", "value": "50.00"}, "attributes": {"Value": "50"}}]}}`
	squarespaceBox = `{"id": "s1", "title": "Tea box", "fullUrl": "/store/p/box", "structuredContent": {"productType": 1, "isSubscribable": true, "subscriptionPlan": {"billingPeriod": {"value": 2, "unit": "MONTH"}},
		"variantOptionOrdering": [], "variants": [{"id": "v7", "unlimited": true, "attributes": {}, "priceMoney": {"currency": "USD", "value": "18.00"},
			"onSale": true, "salePriceMoney": {"currency": "USD", "value": "16.00"}}]}}`
	squarespacePost = `{"id": "b1", "title": "How we work", "fullUrl": "/blog/how", "body": "<p>Slowly</p>"}`

	// A page whose JSON is not served still tells search engines what it sells.
	squarespacePage = `<script type="application/ld+json">{"url": "https://shop.test", "name": "Invented", "@context": "http://schema.org", "@type": "WebSite"}</script>
		<script type="application/ld+json">{"name": "Tea &amp; towel \u2014 Invented", "image": "http://static1.squarespace.com/static/towel.jpg?format=1500w", "description": "Dries &amp;amp; shines", "brand": "Invented",
			"offers": {"lowPrice": 12.50, "highPrice": 15.00, "priceCurrency": "GBP", "offerCount": 2, "availability": "InStock", "@type": "AggregateOffer"}, "@context": "http://schema.org", "@type": "Product"}</script>`
)

func squarespaceEngine(t *testing.T) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.URL.RequestURI())
		if r.URL.Path == "/" {
			fmt.Fprint(w, squarespaceHome)
			return
		}
		if r.URL.RawQuery == "" && (r.URL.Path == "/store/towel" || r.URL.Path == "/store/p/towel") {
			fmt.Fprint(w, squarespacePage)
			return
		}
		page, ok := map[string]string{
			"/store":            `{"collection": {"typeName": "products"}, "items": [` + squarespaceMug + `,` + squarespacePlate + `,` + squarespacePattern + `,` + squarespaceBox + `]}`,
			"/blog":             `{"collection": {"typeName": "blog"}, "items": [` + squarespacePost + `]}`,
			"/store/p/blue-mug": `{"item": ` + squarespaceMug + `}`,
			"/store/plate":      `{"item": ` + squarespacePlate + `}`,
			"/store/p/pattern":  `{"item": ` + squarespacePattern + `}`,
			"/store/p/gift":     `{"item": ` + squarespaceGift + `}`,
			"/store/p/box":      `{"item": ` + squarespaceBox + `}`,
			"/blog/how":         `{"item": ` + squarespacePost + `}`,
		}[r.URL.Path]
		ok = ok && r.URL.RawQuery == "format=json"
		switch {
		case r.URL.Path == "/store/refused":
			w.WriteHeader(http.StatusForbidden)
		case !ok:
			w.WriteHeader(http.StatusNotFound)
		default:
			w.Header().Set("Content-Type", "application/json")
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
	for at, want := range map[string]spec.Product{
		"/store/p/blue-mug?utm=x": {Name: "Blue & mug", URL: "https://shop.test/store/p/blue-mug", Description: "Made by hand with care", Image: "https://images.squarespace-cdn.com/content/mug.jpg", Currency: "USD",
			Variants: []spec.Variant{{ID: "v1", Name: "Small / Blue", Price: "1202.5", Available: true}, {ID: "v2", Name: "Large / Blue", Price: "15.5", ListPrice: "20", Available: true},
				{ID: "v3", Name: "Large / Red", Price: "20"}},
			Attributes: []spec.Attribute{{Name: "Size", Value: "Small | Large"}, {Name: "Color", Value: "Blue | Red"}}},
		"/store/plate/": {Name: "Plate", URL: "https://shop.test/store/plate", Description: "For bread", Currency: "JPY",
			Variants: []spec.Variant{{ID: "v4", Price: "3000"}}, Attributes: []spec.Attribute{}},
		"/store/p/pattern": {Name: "Pattern", URL: "https://shop.test/store/p/pattern", Currency: "EUR",
			Variants: []spec.Variant{{ID: "d1", Price: "5", ListPrice: "9.9", Available: true}}, Attributes: []spec.Attribute{}},
		"/store/p/gift": {Name: "Gift card", URL: "https://shop.test/store/p/gift", Currency: "EUR",
			Variants:   []spec.Variant{{ID: "v5", Name: "25", Price: "25", Available: true}, {ID: "v6", Name: "50", Price: "50", Available: true}},
			Attributes: []spec.Attribute{{Name: "Value", Value: "25 | 50"}}},
		"/store/p/box": {Name: "Tea box", URL: "https://shop.test/store/p/box", Currency: "USD", // what is paid each time, and how often
			Variants: []spec.Variant{{ID: "v7", Price: "16", ListPrice: "18", Available: true}}, Attributes: []spec.Attribute{{Name: "Subscription", Value: "every 2 month"}}},
		"/store/towel": {Name: "Tea & towel", URL: "https://shop.test/store/towel", Description: "Dries & shines", Image: "https://static1.squarespace.com/static/towel.jpg?format=1500w", Currency: "GBP",
			Variants: []spec.Variant{{Price: "12.5", Available: true}}, Attributes: []spec.Attribute{}},
		"/store/p/towel": {Name: "Tea & towel", URL: "https://shop.test/store/p/towel", Description: "Dries & shines", Image: "https://static1.squarespace.com/static/towel.jpg?format=1500w", Currency: "GBP",
			Variants: []spec.Variant{{Price: "12.5", Available: true}}, Attributes: []spec.Attribute{}},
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
		if n := 2 + strings.Count(at, "towel"); len(*asked) != n { // its home page, to know it, the product, and its page when there is no JSON
			t.Error(at, "took", *asked)
		}
	}
	e, _ := squarespaceEngine(t)
	for at, want := range map[string]*spec.Error{"/blog/how": spec.ErrNotFound, "/store/gone": spec.ErrNotFound, "/store/refused": spec.ErrSiteRefused} {
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at}); !want.Is(err) {
			t.Error(at, err)
		}
	}
}

func TestSquarespaceShopPage(t *testing.T) {
	e, _ := squarespaceEngine(t)
	for at, want := range map[string][]spec.ResultItem{
		"store": {
			{Title: "Blue & mug", URL: "https://shop.test/store/p/blue-mug", Price: "15.5", Currency: "USD", Description: "Made by hand with care", Image: "https://images.squarespace-cdn.com/content/mug.jpg", Available: new(true)},
			{Title: "Plate", URL: "https://shop.test/store/plate", Price: "3000", Currency: "JPY", Available: new(false)},
			{Title: "Pattern", URL: "https://shop.test/store/p/pattern", Price: "5", Currency: "EUR", Available: new(true)},
			{Title: "Tea box", URL: "https://shop.test/store/p/box", Price: "16", Currency: "USD", Available: new(true)},
		},
		"blog": {},
	} {
		res, err := e.Use(t.Context(), "shop.test", "browse_category", map[string]string{"category": at})
		if err != nil {
			t.Error(at, err)
			continue
		}
		if got := res.Data["items"].([]spec.ResultItem); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", at, got)
		}
	}
	// Its search is drawn by scripts: nothing is made up of it.
	if res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "mug"}); err == nil {
		t.Errorf("%+v", res)
	}
}
