package browser

import (
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// The pages of an invented shop, written like the ones that an Instant Site prints before its scripts draw the store again. The older sites
// have their products at /Blue-mug-p1000001, and the newer ones at /products/blue-mug.
const (
	ecwidHead = `<meta name="generator" content="ec-instant-site"/><script src="https://app.ecwid.com/script.js?1000&data_platform=startersite_v2"></script>`

	ecwidHome = ecwidHead + `<ul class="cat-row"><li class="cat-name"><a href="https://shop.test/Mugs-c2001">Mugs</a></li><li class="cat-name"><a href="https://shop.test/Cups-&amp;-more-c2002">Cups &amp; more</a></li></ul>
		<div class="grid-category"><a href="https://shop.test/Mugs-c2001" class="grid-category__image" data-category-id="2001"></a>
		<a href="https://shop.test/Mugs-c2001" class="grid-category__title" data-category-id="2001"><div class="grid-category__title-inner">Mugs</div></a></div>
		<div class="grid-category"><a href="https://shop.test/Men%27s-t%C3%A9-c2003" class="grid-category__title" data-category-id="2003"><div class="grid-category__title-inner">Men&#39;s té</div></a></div>
		<a href="https://elsewhere.test/x" class="grid-category__title">Elsewhere</a>`
	ecwidNewHome  = ecwidHead + `<a href="https://shop.test/products/blue-mug">Blue mug</a><a href="/products/mugs">See them</a>`
	ecwidNewStore = ecwidHead + `<a href="https://shop.test/products/mugs" class="grid-category__title" data-category-id="2001"><div class="grid-category__title-inner">Mugs</div></a>`

	ecwidMug = ecwidHead + `<script type="application/ld+json" data-hid="script:json-ld">{"@context":"http://schema.org/","@type":"Product","name":"Blue &amp; mug","image":[
		{"@type":"ImageObject","url":"https://shop.test/Blue-mug-p1000001","contentUrl":"https://images.test/mug.jpg","thumbnailUrl":"https://images.test/small.jpg"},{"@type":"ImageObject","contentUrl":"https://images.test/back.jpg"}],
		"description":"Made by hand, and cut sh","sku":"M1","offers":{"@type":"Offer","priceCurrency":"USD","price":"1202.50","availability":"http://schema.org/InStock","seller":{"@type":"Organization","name":"Invented"}}}</script>
		<div class="ec-store ec-store__product-page ec-store__product-page--1000001 ec-store__product-page--c0"><div class="ec-breadcrumbs"><a href="https://shop.test/" class="breadcrumbs__link breadcrumbs__link--last">Back to catalog</a></div>
		<div class="details-product-option details-product-option--Size details-product-option--select"><div class="details-product-option__title"><div class="marker-required"></div>Size</div>
			<input class="form-control__text" readonly type="text" name="Size" value="Medium"><select><option label="Please choose" selected>Please choose</option>
			<option value="Small">Small</option><option value="Medium" selected>Medium</option></select></div>
		<input type="number" name="ec-qty" value="1"><div id="productDescription" itemprop="description"><p>Made by hand,</p><p>and cut short nowhere.</p></div></div>`
	ecwidSweater = ecwidHead + `<script type="application/ld+json">{"@type":"Product","name":"Sweater","description":"Warm","brand":{"@type":"Brand","name":"Invented"},
		"offers":{"@type":"Offer","priceCurrency":"EUR","price":"99.9","availability":"http://schema.org/InStock"}}</script>
		<div class="ec-store ec-store__product-page ec-store__product-page--1000002"><a href="https://shop.test/products/" class="breadcrumbs__link" data-category-id="0">Store</a>
		<a href="https://shop.test/products/clothes" class="breadcrumbs__link breadcrumbs__link--last" data-category-id="2004">Clothes</a>
		<div class="details-product-option details-product-option--radio"><div class="details-product-option__title">Size</div>
			<input class="form-control__radio" type="radio" name="Size" value="XS" disabled><label>XS</label><input class="form-control__radio" type="radio" name="Size" value="S"><label>S</label>
			<input class="form-control__radio" type="radio" name="Size" value="M"><label>M</label></div>
		<div class="details-product-option details-product-option--radio"><div class="details-product-option__title">Color</div>
			<input class="form-control__radio" type="radio" name="Color" value="Red" checked><label>Red</label></div></div>`
	ecwidTold = ecwidHead + `<script type="application/ld+json">{"@type":"Product","name":"Plate","offers":{"@type":"Offer","priceCurrency":"JPY","price":"3000","availability":"http://schema.org/OutOfStock"}}</script>`
)

func ecwidCard(id, at, title, price string) string {
	return `<div class="grid-product grid-product--id-` + id + ` grid-product--has-shadow"><a href="https://shop.test` + at + `" class="grid-product__image" title="` + title + `"><img src="https://images.test/` + id + `.jpg" class="grid-product__picture">
		<img src="https://images.test/back.jpg" class="grid-product__picture-additional"></a><a href="https://shop.test` + at + `" class="grid-product__title" title="` + title + `"><div class="grid-product__title-inner">` + title + `</div></a>
		<div class="grid-product__price"><div class="grid-product__price-amount"><div class="grid-product__price-value ec-price-item">` + price + `</div></div></div></div>`
}

// What its robots.txt closes to every program, of what a shop could be asked for.
var ecwidClosed = regexp.MustCompile(`^(/products)?/(search|cart|checkout|account|api|signIn)\b`)

func ecwidEngine(t *testing.T, home string) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.URL.RequestURI())
		page, ok := map[string]string{
			"/":                  home,
			"/products/":         ecwidNewStore,
			"/Blue-mug-p1000001": ecwidMug,
			"/products/sweater":  ecwidSweater,
			"/products/plate":    ecwidTold,
			"/Mugs-c2001":        ecwidHead + ecwidCard("1000001", "/Blue-mug-p1000001", "Blue &amp; mug", "$1,202.50") + ecwidCard("1000003", "/Cup-p1000003", "Cup", "$8.00") + ecwidCard("1000004", "/Visit-p1000004", "Visit", ""),
			"/products/clothes":  ecwidHead + ecwidCard("1000002", "/products/sweater", "Sweater", "€99.90"),
			"/Men's-té-c2003":    ecwidHead + `<div class="grid__products"></div>`,
			"/about":             ecwidHead + `<h1>About us</h1>`,
		}[r.URL.Path]
		switch {
		case r.URL.RawQuery != "" || ecwidClosed.MatchString(r.URL.Path):
			t.Error("its robots.txt closes", r.URL)
		case r.URL.Path == "/products/refused":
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

// Its home page names it, without a search, and its file offers none: the robots.txt of these sites closes it.
func TestEcwidIsOnlyData(t *testing.T) {
	parallel(t)
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Error("it asked for", r.URL)
		}
		fmt.Fprint(w, ecwidHome)
	})
	l := New("", "")
	l.learner.Fetch = web
	r, err := l.Learn(t.Context(), "shop.test")
	if err != nil || r.Platform != "ecwid" {
		t.Errorf("%+v %v", r, err)
	}
	got, err := detect.Site(t.Context(), web, "shop.test")
	if err != nil || len(got) != 1 || got[0].ID != "ecwid" || !got[0].Readable {
		t.Errorf("%+v %v", got, err)
	}
	e, _ := ecwidEngine(t, ecwidHome)
	tools, err := e.Tools(t.Context(), "shop.test")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, x := range tools {
		names = append(names, x.Name)
	}
	if slices.Sort(names); !slices.Equal(names, []string{spec.ToolBrowse, spec.ToolProduct, "list_categories"}) {
		t.Error(names)
	}
}

// A store that scripts draw inside another site has nothing that the file could read, so the learner does not take it for one.
func TestEcwidInsideAnotherSite(t *testing.T) {
	parallel(t)
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<div id="my-store-1000"></div><script src="https://app.ecwid.com/script.js?1000&data_platform=code"></script><script>xProductBrowser("id=my-store-1000");</script>`)
	})
	l := New("", "")
	l.learner.Fetch = web
	if o, err := l.learner.Shortcut(t.Context(), "https://shop.test/", nil); err == nil {
		t.Errorf("%+v", o)
	}
}

func TestEcwidProduct(t *testing.T) {
	parallel(t)
	for at, want := range map[string]spec.Product{
		"/Blue-mug-p1000001?utm=x": {Name: "Blue & mug", URL: "https://shop.test/Blue-mug-p1000001", Description: "Made by hand, and cut short nowhere.", Image: "https://images.test/mug.jpg", Currency: "USD",
			Variants: []spec.Variant{{ID: "1000001", Name: "Medium", Price: "1202.5", Available: new(true)}}, Attributes: []spec.Attribute{{Name: "Size", Value: "Small | Medium"}}},
		"/products/sweater": {Name: "Sweater", URL: "https://shop.test/products/sweater", Brand: "Invented", Description: "Warm", Category: "Clothes", Currency: "EUR",
			Variants:   []spec.Variant{{ID: "1000002", Name: "Red", Price: "99.9", Available: new(true)}},
			Attributes: []spec.Attribute{{Name: "Size", Value: "S | M"}, {Name: "Size (unavailable)", Value: "XS"}, {Name: "Color", Value: "Red"}}},
		"/products/plate": {Name: "Plate", URL: "https://shop.test/products/plate", Currency: "JPY", Variants: []spec.Variant{{Price: "3000", Available: new(false)}}, Attributes: []spec.Attribute{}}, // without the page of the store
	} {
		e, asked := ecwidEngine(t, ecwidHome)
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
	for at, want := range map[string]*spec.Error{"/about": spec.ErrNotFound, "/products/gone": spec.ErrNotFound, "/products/refused": spec.ErrSiteRefused} {
		e, asked := ecwidEngine(t, ecwidHome)
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at}); !want.Is(err) || len(*asked) != 2 {
			t.Error(at, err, *asked)
		}
	}
}

func TestEcwidCategories(t *testing.T) {
	parallel(t)
	for _, c := range []struct {
		home string
		want []spec.SiteCategory
		asks int
	}{
		// One with a & in its address is left out: browse_category takes no such id.
		{ecwidHome, []spec.SiteCategory{{ID: "Mugs-c2001", Name: "Mugs", URL: "https://shop.test/Mugs-c2001"}, {ID: "Men's-té-c2003", Name: "Men's té", URL: "https://shop.test/Men's-té-c2003"}}, 2},
		{ecwidNewHome, []spec.SiteCategory{{ID: "products/mugs", Name: "Mugs", URL: "https://shop.test/products/mugs"}}, 3}, // the home page of a newer site does not tell them
	} {
		e, asked := ecwidEngine(t, c.home)
		res, err := e.Use(t.Context(), "shop.test", "list_categories", nil)
		if err != nil {
			t.Error(err, *asked)
			continue
		}
		if got := res.Data["categories"].([]spec.SiteCategory); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v", got)
		}
		if len(*asked) != c.asks {
			t.Error(*asked)
		}
	}
}

func TestEcwidCategoryPage(t *testing.T) {
	parallel(t)
	for at, c := range map[string]struct {
		want []spec.ResultItem
		asks int
	}{
		"Mugs-c2001": {[]spec.ResultItem{ // a plain $ does not say whose, so one product tells it
			{Title: "Blue & mug", URL: "https://shop.test/Blue-mug-p1000001", Price: "1202.5", Currency: "USD", Image: "https://images.test/1000001.jpg"},
			{Title: "Cup", URL: "https://shop.test/Cup-p1000003", Price: "8", Currency: "USD", Image: "https://images.test/1000003.jpg"},
			{Title: "Visit", URL: "https://shop.test/Visit-p1000004", Image: "https://images.test/1000004.jpg"},
		}, 3},
		"products/clothes": {[]spec.ResultItem{{Title: "Sweater", URL: "https://shop.test/products/sweater", Price: "99.9", Currency: "EUR", Image: "https://images.test/1000002.jpg"}}, 2},
		"Men's-té-c2003":   {[]spec.ResultItem{}, 2},
	} {
		e, asked := ecwidEngine(t, ecwidHome)
		res, err := e.Use(t.Context(), "shop.test", spec.ToolBrowse, map[string]string{"category": at})
		if err != nil {
			t.Error(at, err, *asked)
			continue
		}
		if got := res.Data["items"].([]spec.ResultItem); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v", at, got)
		}
		if len(*asked) != c.asks {
			t.Error(at, *asked)
		}
	}
}
