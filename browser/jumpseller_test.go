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

// The pages of an invented shop, written like the themes of the system write them.
const (
	jumpsellerHome = `<script src="https://files.jumpseller.com/common/packs/js/jumpseller-2.0.0.js"></script>
		<form method="get" action="/search"><input type="search" name="q"></form>` + menu

	// A theme of today: the currency is in the data of the theme, and the price of what has no options in its form.
	jumpsellerResults = `<script type="application/json" id="theme-data">{"template":"searchresults","currency_code":"EUR"}</script>
		<article class="theme-block product-block product-block-product-feed" data-product-id="11">
			<a href="/camisa-blanca" class="product-block__anchor" title="Go to"><div class="product-block__labels"></div></a>
			<img src="https://cdn.example/shirt.jpg" class="product-block__image" alt="Camisa blanca">
			<h2><a href="/camisa-blanca" class="product-block__name" title="Go to Camisa blanca">Camisa &amp; blanca</a></h2>
			<div class="product-block__price-wrapper"><div class="product-block__price product-block__price--text">from</div><div class="product-block__price"> 30,50 € </div></div>
			<div class="product-block__price-wrapper"><div class="product-block__price product-block__price--text">until</div><div class="product-block__price"> 33,00 € </div></div>
		</article>
		<article class="theme-block product-block product-block-product-feed" data-product-id="12">
			<div class="product-block__label product-block__label--status">Out of stock</div>
			<a href="/morral-%C3%B1and%C3%BA?ref=x" class="product-block__name">Morral</a>
			<div class="product-block__price product-block__price--new"> 24,92 € </div><div class="product-block__price product-block__price--old">34,00 €</div>
			<form action="/cart/add/12"><input name="qty" data-price="34.0"></form>
		</article>
		<article class="theme-block product-block product-block-product-feed" data-product-id="13">
			<a href="/gorra" class="product-block__name">Gorra</a><div class="product-block__price">1.250,00 €</div>
			<form action="/cart/add/13"><input name="qty" data-price="1250.0"></form>
		</article>
		<article class="product-block product-block-recommended-products-1" data-product-id="14"><a href="/other" class="product-block__name">Another</a></article>`

	// An old theme: no data, no ids, and the two prices in the same element.
	jumpsellerOldResults = `<div class="col-6 product-block product-block--by5"><a href="/pack" class=product-block__anchor><div class="product-block__status"><span>Agotado</span></div>
			<img class="product-block__image lazyload" src="https://cdn.example/placeholder.png" data-src="https://cdn.example/pack.jpg"></a>
			<a href="/pack" class=product-block__name>Pack</a>
			<div class="product-block__price product-block__price--discount"><span> <small class="product-block__since">Desde</small> $39.015</span> <span>$45.900</span></div></div>
		<div class="col-6 product-block product-block--by5"><a href="/taza" class=product-block__name>Taza</a><div class="product-block__price"> $6.990</div>
			<form action="/cart/add/22" data-price="$6.990"></form></div>`

	jumpsellerVariants = `<script type="application/json" class="product-json" data-productid="11">[
		{"variant":{"id":101,"product_id":11,"stock":0,"stock_unlimited":false},"price":31.5,"discount":0.0,"status":"available","values":[{"value":{"id":1,"name":"White"}},{"value":{"id":3,"name":"S"}}]},
		{"variant":{"id":102,"product_id":11,"stock":0,"stock_unlimited":true},"price":32.0,"discount":2.5,"status":"available","values":[{"value":{"id":1,"name":"White"}},{"value":{"id":4,"name":"M"}}]},
		{"variant":{"id":103,"product_id":11,"stock":4,"stock_unlimited":false},"price":33.0,"discount":0.0,"status":"not-available","values":[{"value":{"id":2,"name":"Black"}},{"value":{"id":4,"name":"M"}}]}]</script>
		<script type="application/json" class="product-form-json">{"info":{"product":{"id":11,"options":[
			{"id":7,"name":"Color","values":[{"id":1,"name":"White"},{"id":2,"name":"Black"}]},{"id":8,"name":"Size","values":[{"id":3,"name":"S"},{"id":4,"name":"M"}]},
			{"id":9,"name":"Your message","type":"text","values":[]}]}}}</script>`
)

// jumpsellerPage is a product page. What it tells social networks and search engines is the same in every theme.
func jumpsellerPage(id, name, now, was, code, stock, more string) string {
	return `<head><meta property="og:id" content="` + id + `"><meta property="og:title" content="` + name + `"><meta property="og:type" content="product">
		<meta property="og:image" content="https://cdn.example/` + id + `.jpg"><meta property="og:description" content="Short">
		<meta property="product:original_price:amount" content="` + was + `"><meta property="product:price:amount" content="` + now + `">
		<meta property="product:availability" content="` + stock + `"><meta property="product:price:currency" content="` + code + `">
		<script type="application/ld+json">[{"@context":"https://schema.org","@type":"BreadcrumbList","itemListElement":[]},
			{"@context":"https://schema.org/","@type":"Product","name":"` + name + `","description":"Made by hand &amp;amp; with&amp;nbsp;care","brand":{"@type":"Brand","name":"Invented"},"category":"Shirts",
			"offers":{"@type":"Offer","price":"` + now + `","priceCurrency":"` + code + `"}}]</script></head>` + more +
		`<article class="product-block product-block-recommended-products-1" data-product-id="14"><a href="/other" class="product-block__name">Another</a></article>`
}

// jumpsellerEngine is for a shop without the entrance for agents: everything is read in its pages.
func jumpsellerEngine(t *testing.T, country string) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path + "?" + r.URL.Query().Get("q") {
		case "/?":
			fmt.Fprint(w, jumpsellerHome)
		case "/search?camisa & café":
			fmt.Fprint(w, jumpsellerResults)
		case "/search?taza":
			fmt.Fprint(w, jumpsellerOldResults)
		case "/search?nada":
			fmt.Fprint(w, `<h1>Search</h1><p>No products were found.</p>`)
		case "/search?refused", "/refused?":
			w.WriteHeader(http.StatusForbidden)
		case "/camisa-blanca?":
			fmt.Fprint(w, jumpsellerPage("11", "Camisa blanca", "30.0", "30.0", "EUR", "instock", jumpsellerVariants))
		case "/morral-ñandú?":
			fmt.Fprint(w, jumpsellerPage("12", "Morral", "45000.0", "60000.0", "CLP", "instock", `<script type="application/json" class="product-json" data-productid="12">[]</script>`))
		case "/pack?":
			fmt.Fprint(w, jumpsellerPage("21", "Pack", "39015.0", "39015.0", "CLP", "oos", ``))
		case "/contact?":
			fmt.Fprint(w, `<meta property="og:title" content="Contact"><meta property="og:type" content="website">`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	l := New("", "")
	l.learner.Fetch = web
	e, err := engine.New(engine.WithSender(web), engine.WithLearner(l), engine.WithSettings(spec.Settings{Country: country}))
	if err != nil {
		t.Fatal(err)
	}
	return e, asked
}

// Its file is all there is of it: the learner names it by the home page, without a search, and detect says that it is read.
func TestJumpsellerIsOnlyData(t *testing.T) {
	parallel(t)
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Error("it asked for", r.URL)
		}
		fmt.Fprint(w, jumpsellerHome)
	})
	l := New("", "")
	l.learner.Fetch = web
	r, err := l.Learn(t.Context(), "shop.test")
	if err != nil || r.Platform != "jumpseller" || r.Search.URL != "https://shop.test/search?q={query}" {
		t.Errorf("%+v %v", r, err)
	}
	got, err := detect.Site(t.Context(), web, "shop.test")
	if err != nil || len(got) != 1 || got[0].ID != "jumpseller" || !got[0].Readable {
		t.Errorf("%+v %v", got, err)
	}
}

func TestJumpsellerSearch(t *testing.T) {
	parallel(t)
	yes, no := true, false
	for q, c := range map[string]struct {
		country string
		want    []spec.ResultItem
	}{
		"camisa & café": {"CL", []spec.ResultItem{
			{Title: "Camisa & blanca", URL: "https://shop.test/camisa-blanca", Price: "30.5", Currency: "EUR", Image: "https://cdn.example/shirt.jpg", Available: &yes},
			{Title: "Morral", URL: "https://shop.test/morral-%C3%B1and%C3%BA", Price: "24.92", Currency: "EUR", Available: &no},
			{Title: "Gorra", URL: "https://shop.test/gorra", Price: "1250", Currency: "EUR", Available: &yes},
		}},
		"taza": {"US", []spec.ResultItem{
			{Title: "Pack", URL: "https://shop.test/pack", Price: "39015", Image: "https://cdn.example/pack.jpg", Available: &no},
			{Title: "Taza", URL: "https://shop.test/taza", Price: "6990", Available: &yes},
		}},
		"nada": {"US", []spec.ResultItem{}},
	} {
		e, asked := jumpsellerEngine(t, c.country)
		res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": q})
		if err != nil {
			t.Error(q, err)
			continue
		}
		if got := res.Data["items"].([]spec.ResultItem); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v", q, got)
		}
		if got := strings.Join(*asked, ", "); len(*asked) != 3 || !strings.HasPrefix(got, "GET /, POST /api/mcp, GET /search?") {
			t.Error("its home page, to know it, the entrance, that is not there, and the page:", got)
		}
	}
	e, _ := jumpsellerEngine(t, "CL")
	if _, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "refused"}); !spec.ErrSiteRefused.Is(err) {
		t.Error(err)
	}
}

func TestJumpsellerProduct(t *testing.T) {
	parallel(t)
	const made = "Made by hand & with care"
	for at, want := range map[string]spec.Product{
		"/camisa-blanca?utm_source=x": {Name: "Camisa blanca", URL: "https://shop.test/camisa-blanca", Brand: "Invented", Description: made, Category: "Shirts",
			Image: "https://cdn.example/11.jpg", Currency: "EUR",
			Variants: []spec.Variant{{ID: "101", Name: "White / S", Price: "31.5", Available: new(false)}, {ID: "102", Name: "White / M", Price: "29.5", ListPrice: "32", Available: new(true)},
				{ID: "103", Name: "Black / M", Price: "33", Available: new(false)}},
			Attributes: []spec.Attribute{{Name: "Color", Value: "White | Black"}, {Name: "Size", Value: "S | M"}}},
		"/es/morral-%C3%B1and%C3%BA/": {Name: "Morral", URL: "https://shop.test/morral-%C3%B1and%C3%BA", Brand: "Invented", Description: made, Category: "Shirts",
			Image: "https://cdn.example/12.jpg", Currency: "CLP", Variants: []spec.Variant{{ID: "12", Price: "45000", ListPrice: "60000", Available: new(true)}}, Attributes: []spec.Attribute{}},
		"/pack": {Name: "Pack", URL: "https://shop.test/pack", Brand: "Invented", Description: made, Category: "Shirts",
			Image: "https://cdn.example/21.jpg", Currency: "CLP", Variants: []spec.Variant{{ID: "21", Price: "39015", Available: new(false)}}, Attributes: []spec.Attribute{}},
	} {
		e, asked := jumpsellerEngine(t, "CL")
		res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at})
		if err != nil {
			t.Error(at, err)
			continue
		}
		if got := res.Data["product"].(spec.Product); !reflect.DeepEqual(got, want) {
			t.Errorf("%+v", got)
		}
		if got := strings.Join(*asked, ", "); strings.Count(got, "GET") != 2 {
			t.Error("one product is one request:", got)
		}
	}
	e, _ := jumpsellerEngine(t, "CL")
	for at, want := range map[string]*spec.Error{"/contact": spec.ErrNotFound, "/nothing": spec.ErrNotFound, "/refused": spec.ErrSiteRefused} {
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at}); !want.Is(err) {
			t.Error(at, err)
		}
	}
	if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test/"}); err == nil {
		t.Error("the home page is not a product")
	}
}
