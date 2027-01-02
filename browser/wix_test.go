package browser

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// The pages of an invented shop, with the data that the server of Wix writes in them for their own scripts.
const (
	wixHome = `<link rel="preconnect" href="https://static.parastorage.com/"><img src="https://static.wixstatic.com/media/logo.png">
		<script type="application/json" id="wix-viewer-model">{"apps":[{"appDefinitionName":"Wix Stores","appDefinitionId":"215238eb-22a5-4c36-9e7b-e7c08025e04e"}]}</script>` + menu

	// What a text of its editor looks like: pieces inside pieces.
	wixRich = `"{\"nodes\":[{\"type\":\"PARAGRAPH\",\"nodes\":[{\"type\":\"TEXT\",\"textData\":{\"text\":\"Made by \\\"hand\\\"\"}},{\"type\":\"TEXT\",\"textData\":{\"text\":\"with care &amp; time\"}}]}]}"`

	wixMug = `{"id":"p-1","name":"Blue &amp; mug","brand":"Invented","currency":"USD","price":40,"comparePrice":0,"isInStock":true,"description":` + wixRich + `,
		"breadcrumbs":[{"name":"Home"},{"name":"Kitchen"}],"media":[{"fullUrl":"https://static.wixstatic.com/media/mug.jpg/v1/fit/w_500,h_500,q_90/file.jpg"}],
		"options":[{"title":"Color","selections":[{"id":1,"value":"#0000ff","description":"Blue"},{"id":2,"value":"#ff0000","description":"Red"}]},
			{"title":"Size","selections":[{"id":3,"value":"Small","description":"Small"}]}],
		"productItems":[
			{"id":"v-1","price":40,"comparePrice":0,"optionsSelections":[1,3],"isVisible":true,"inventory":{"status":"in_stock","quantity":0}},
			{"id":"v-2","price":50,"comparePrice":37.5,"optionsSelections":[2,3],"isVisible":true,"inventory":{"status":"out_of_stock","quantity":0}},
			{"id":"v-3","price":60,"comparePrice":0,"optionsSelections":[2],"isVisible":false,"inventory":{"status":"in_stock","quantity":9}}],
		"additionalInfo":[{"title":"Care","description":"<p>Wash <b>by hand</b></p>"},{"title":"Origin","description":` + wixRich + `}]}`

	// With options to choose whose prices are all the same, it lists no variants.
	wixCollar = `{"id":"p-2","name":"Collar","currency":"JPY","price":2350,"comparePrice":0,"isInStock":false,"description":"<p>Soft</p>","productItems":[],
		"options":[{"title":"Size","selections":[{"id":1,"description":"S"},{"id":2,"description":"M"}]}]}`

	wixOther = `{"id":"p-9","name":"Other","currency":"USD","price":1,"isInStock":true}`
)

// wixPage is a page with the data of some of its apps.
func wixPage(apps string) string {
	return wixHome + `<script type="application/json" id="wix-warmup-data">{"platform":{},"appsWarmupData":{` + apps + `}}</script>`
}

// wixStore is what the one of the shop leaves: the product of the page, when it is of one, and the ones that the page shows besides.
func wixStore(product string) string {
	page := `"initialData_default_gallery":{"catalog":{"category":{"name":"More"},"product":` + wixOther + `}}`
	if product != "" {
		page += `,"productPage_USD_it":{"catalog":{"product":` + product + `}}`
	}
	return wixPage(`"1380b703-ce81-ff05-f115-39571d94dfcd":{` + page + `}`)
}

func wixFound(name, price, currency, more string) string {
	return `{"documentType":"public/stores/products","id":"x","title":"` + name + `","description":"For <mark>coffee</mark> &amp; tea","relativeUrl":"/product-page/` + strings.ToLower(name) + `",
		"url":"https://www.shop.test/product-page/` + strings.ToLower(name) + `","price":"` + price + `","currency":"` + currency + `"` + more + `}`
}

func wixSearch(answers string) string {
	return wixPage(`"1484cb44-49cd-5b39-9681-75188ab429de":{"search:LocationParams":{"documentType":"public/stores/products","page":1}` + answers + `}`)
}

func wixSamples(products string) string {
	return `,"search:SamplesResponse":{"results":[{"documentType":"public/stores/products","documents":[` + products + `],"total":5},
		{"documentType":"public/site/pages","documents":[{"documentType":"public/site/pages","title":"About our <mark>mugs</mark>","relativeUrl":"/about"}],"total":1}]}`
}

func wixThing(offers string) string {
	return `<script type="application/ld+json">{"@context":"http://schema.org","@type":"Product","name":"Lamp","sku":"L-1","description":"It lights","brand":{"@type":"Brand","name":"Invented"},
		"image":[{"@type":"ImageObject","contentUrl":"https://static.wixstatic.com/media/lamp.jpg"}],` + offers + `}</script>`
}

func wixEngine(t *testing.T) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	image := `,"inStock":true,"image":{"name":"abc~mv2.jpg","width":10,"height":10}`
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page, ok := map[string]string{
			"/": wixHome,
			"/search?q=mug%20%26%20caf%C3%A9&type=products": wixSearch(wixSamples(wixFound("Mug", "$1,202.50", "USD", image)+","+wixFound("Cup", "", "USD", `,"inStock":false`)) +
				`,"search:SearchResponse":{"documents":[],"totalResults":0}`),
			"/search?q=lamp&type=products": wixSearch(wixSamples(wixFound("Lamp", "€40.00", "EUR", "")) +
				`,"search:SearchResponse":{"documents":[` + wixFound("Lamp", "€40.00", "EUR", "") + `,` + wixFound("Shade", "€9.00", "EUR", "") + `],"totalResults":2}`),
			"/search?q=nothing&type=products":   wixSearch(`,"search:SamplesResponse":{"results":[]}`),
			"/search?q=broken&type=products":    wixSearch(""),
			"/search?q=something&type=products": wixPage(""), // a page of its own at that address
			"/product-page/mug":                 wixStore(wixMug),
			"/collar":                           wixStore(wixCollar),
			"/product-page/long":                "<style>" + strings.Repeat(" ", fetch.MaxBody) + "</style>" + wixStore(wixCollar),
			"/es/product-page/lamp":             wixStore("") + wixThing(`"offers":{"@type":"Offer","priceCurrency":"EUR","price":"40.00","availability":"https://schema.org/InStock"}`),
			"/product-page/old":                 wixPage("") + wixThing(`"Offers":{"@type":"Offer","priceCurrency":"EUR","price":"40.00","Availability":"https://schema.org/OutOfStock"}`),
			"/about":                            wixStore(""),
			"/category/all":                     wixStore("") + `<script type="application/ld+json">{"@type":"ItemList","itemListElement":[{"@type":"ListItem","item":{"@type":"Product","name":"Other"}}]}</script>`,
		}[r.URL.RequestURI()]
		switch {
		case strings.HasSuffix(r.URL.RequestURI(), "refused") || r.URL.Query().Get("q") == "refused":
			w.WriteHeader(http.StatusForbidden)
		case !ok:
			w.WriteHeader(http.StatusNotFound)
		default:
			fmt.Fprint(w, page)
		}
	})
	web.Max = 2 * fetch.MaxBody // many of these pages are longer than what a client reads on its own
	l := New("", "")
	l.learner.Fetch = web
	e, err := engine.New(engine.WithSender(web), engine.WithLearner(l), engine.WithSettings(spec.Settings{Country: "US"}))
	if err != nil {
		t.Fatal(err)
	}
	return e, asked
}

// Its file is all there is of it: the learner names it by the home page, without a search, and detect says that it is read.
func TestWixIsOnlyData(t *testing.T) {
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Error("it asked for", r.URL)
		}
		fmt.Fprint(w, wixHome)
	})
	l := New("", "")
	l.learner.Fetch = web
	r, err := l.Learn(t.Context(), "shop.test")
	if err != nil || r.Platform != "wix" || r.Search.URL != "https://shop.test/search?q={query}&type=products" {
		t.Errorf("%+v %v", r, err)
	}
	got, err := detect.Site(t.Context(), web, "shop.test")
	if err != nil || len(got) != 1 || got[0].ID != "wix" || !got[0].Readable {
		t.Errorf("%+v %v", got, err)
	}
}

func TestWixSearch(t *testing.T) {
	yes, no := true, false
	for q, want := range map[string][]spec.ResultItem{
		// Only the first ones of each kind come with the page, and the ones that are not products are left out.
		"mug & café": {
			{Title: "Mug", URL: "https://shop.test/product-page/mug", Price: "1202.5", Currency: "USD", Description: "For coffee & tea", Image: "https://static.wixstatic.com/media/abc~mv2.jpg", Available: &yes},
			{Title: "Cup", URL: "https://shop.test/product-page/cup", Currency: "USD", Description: "For coffee & tea", Available: &no},
		},
		// Some sites write the whole list too.
		"lamp": {
			{Title: "Lamp", URL: "https://shop.test/product-page/lamp", Price: "40", Currency: "EUR", Description: "For coffee & tea"},
			{Title: "Shade", URL: "https://shop.test/product-page/shade", Price: "9", Currency: "EUR", Description: "For coffee & tea"},
		},
		"nothing": {},
	} {
		e, asked := wixEngine(t)
		res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": q})
		if err != nil {
			t.Error(q, err, *asked)
			continue
		}
		if got := res.Data["items"].([]spec.ResultItem); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", q, got)
		}
		if len(*asked) != 2 { // its home page, to know it, and the search
			t.Error("one search is one request:", *asked)
		}
	}
	// A site without the search app has no such page, and no results is not the same as no answer.
	e, _ := wixEngine(t)
	for q, want := range map[string]*spec.Error{"refused": spec.ErrSiteRefused, "missing": spec.ErrNotFound, "broken": spec.ErrActionFailed, "something": spec.ErrActionFailed} {
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": q}); !want.Is(err) {
			t.Error(q, err)
		}
	}
}

func TestWixProduct(t *testing.T) {
	for at, want := range map[string]spec.Product{
		"/product-page/mug?from=search": {Name: "Blue & mug", URL: "https://shop.test/product-page/mug", Brand: "Invented", Description: `Made by "hand" with care & time`, Category: "Kitchen",
			Image: "https://static.wixstatic.com/media/mug.jpg/v1/fit/w_500,h_500,q_90/file.jpg", Currency: "USD",
			Variants:   []spec.Variant{{ID: "v-1", Name: "Blue / Small", Price: "40", Available: new(true)}, {ID: "v-2", Name: "Red / Small", Price: "37.5", ListPrice: "50", Available: new(false)}},
			Attributes: []spec.Attribute{{Name: "Color", Value: "Blue | Red"}, {Name: "Size", Value: "Small"}, {Name: "Care", Value: "Wash by hand"}, {Name: "Origin", Value: `Made by "hand" with care & time`}}},
		"/collar": {Name: "Collar", URL: "https://shop.test/collar", Description: "Soft", Currency: "JPY",
			Variants: []spec.Variant{{ID: "p-2", Price: "2350", Available: new(false)}}, Attributes: []spec.Attribute{{Name: "Size", Value: "S | M"}}},
		"/product-page/long": {Name: "Collar", URL: "https://shop.test/product-page/long", Description: "Soft", Currency: "JPY",
			Variants: []spec.Variant{{ID: "p-2", Price: "2350", Available: new(false)}}, Attributes: []spec.Attribute{{Name: "Size", Value: "S | M"}}},
		// Without that data, what the page tells search engines: its price, and no options.
		"/es/product-page/lamp": {Name: "Lamp", URL: "https://shop.test/es/product-page/lamp", Brand: "Invented", Description: "It lights", Image: "https://static.wixstatic.com/media/lamp.jpg",
			Currency: "EUR", Variants: []spec.Variant{{ID: "L-1", Price: "40", Available: new(true)}}, Attributes: []spec.Attribute{}},
		"/product-page/old": {Name: "Lamp", URL: "https://shop.test/product-page/old", Brand: "Invented", Description: "It lights", Image: "https://static.wixstatic.com/media/lamp.jpg",
			Currency: "EUR", Variants: []spec.Variant{{ID: "L-1", Price: "40", Available: new(false)}}, Attributes: []spec.Attribute{}},
	} {
		e, asked := wixEngine(t)
		res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at})
		if err != nil {
			t.Error(at, err, *asked)
			continue
		}
		if got := res.Data["product"].(spec.Product); !reflect.DeepEqual(got, want) {
			t.Errorf("%+v", got)
		}
		if len(*asked) != 2 {
			t.Error("one product is one request:", *asked)
		}
	}
	// A product that a page shows besides is not the one of that page.
	e, _ := wixEngine(t)
	for at, want := range map[string]*spec.Error{"/about": spec.ErrNotFound, "/category/all": spec.ErrNotFound, "/gone": spec.ErrNotFound, "/refused": spec.ErrSiteRefused} {
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at}); !want.Is(err) {
			t.Error(at, err)
		}
	}
}
