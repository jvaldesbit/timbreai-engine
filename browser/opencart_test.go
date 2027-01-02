package browser

import (
	"fmt"
	"net/http"
	"reflect"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// The pages of an invented shop, written like the default theme writes them: version 3, with names in its addresses, and version 4.
const (
	opencartHome = `<script src="catalog/view/javascript/common.js"></script><div id="search"><input type="text" name="search"></div>` + menu

	opencartCoins3 = `<form id="form-currency"><button class="btn btn-link dropdown-toggle"><strong>$</strong> Currency</button>
		<button class="currency-select btn btn-link btn-block" type="button" name="EUR">€ Euro</button>
		<button class="currency-select btn btn-link btn-block" type="button" name="USD">$ US Dollar</button></form>`
	opencartCoins4 = `<form id="form-currency"><a href="#" class="dropdown-toggle"><strong>$</strong> Currency</a>
		<a href="EUR" class="dropdown-item">€ Euro</a> <a href="USD" class="dropdown-item">$ US Dollar</a></form>`

	opencartResults3 = opencartCoins3 + `<div id="content"><div class="row">
		<div class="product-layout product-list col-xs-12"><div class="product-thumb">
			<div class="image"><a href="https://shop.test/blue-mug?search=mug"><img src="https://shop.test/image/cache/mug.jpg" alt="Blue &amp; mug"></a></div>
			<div><div class="caption"><h4><a href="https://shop.test/blue-mug?search=mug">Blue &amp; mug</a></h4><p>For coffee..</p>
				<p class="price"> $1,202.00 <span class="price-tax">Ex Tax: $1,000.00</span></p></div>
			<div class="button-group"><button type="button" onclick="cart.add('42', '1');">Add to Cart</button></div></div></div></div>
		<div class="product-layout product-list col-xs-12"><div class="product-thumb">
			<div class="image"><a href="https://shop.test/index.php?route=product/product&amp;product_id=43&amp;search=mug"><img src="https://shop.test/image/cache/red.jpg"></a></div>
			<div><div class="caption"><h4><a href="https://shop.test/index.php?route=product/product&amp;product_id=43&amp;search=mug">Red mug</a></h4><p>For tea..</p>
				<p class="price"><span class="price-new">$8.50</span> <span class="price-old">$10.00</span> <span class="price-tax">Ex Tax: $7.00</span></p></div></div></div></div>
		</div>
		<div class="row"><div class="product-layout col-lg-3"><div class="product-thumb transition"><div class="image"><a href="https://shop.test/other"></a></div>
			<div class="caption"><h4><a href="https://shop.test/other">Featured</a></h4></div></div></div></div></div>`

	opencartResults4 = opencartCoins4 + `<div id="content"><div id="product-list" class="row"><div class="col mb-3"><div class="product-thumb">
			<div class="image"><a href="https://shop.test/en-gb/product/lamp?search=lamp"><img src="https://shop.test/image/cache/lamp.jpg"></a></div>
			<div class="content"><div class="description"><h4><a href="https://shop.test/en-gb/product/lamp?search=lamp">Lamp</a></h4><p>It lights..</p>
				<div class="price"><span class="price-new">40.00€</span> <span class="price-tax">Ex Tax: 33.00€</span></div></div></div></div></div>
		<div class="col mb-3"><div class="product-thumb"><div class="image"><a href="https://shop.test/en-gb/product/shade"></a></div>
			<div class="content"><div class="description"><h4><a href="https://shop.test/en-gb/product/shade">Shade</a></h4><p></p></div></div></div></div></div></div>`

	opencartRelated = `<h3>Related Products</h3><div class="product-thumb transition"><div class="image"><a href="https://shop.test/other" title="x"></a></div>
		<div class="caption"><h4><a href="https://shop.test/other">Another</a></h4><p class="price"><span class="price-new">$1.00</span></p></div></div>`

	// Two options, a price before the discount, and a category in the address.
	opencartProduct3 = opencartCoins3 + `<div id="product-product" class="container"><ul class="breadcrumb"><li><a href="https://shop.test/"><i class="fa fa-home"></i></a></li>
			<li><a href="https://shop.test/kitchen">Kitchen</a></li><li><a href="https://shop.test/kitchen/blue-mug">Blue &amp; mug</a></li></ul>
		<div id="content"><ul class="thumbnails"><li><a class="thumbnail" href="https://shop.test/image/cache/mug-big.jpg" title="Blue &amp; mug"><img src="a.jpg"></a></li>
			<li class="image-additional"><a class="thumbnail" href="https://shop.test/image/cache/back.jpg" title="Blue &amp; mug"></a></li></ul>
		<div class="tab-content"><div class="tab-pane active" id="tab-description"><p>Made by <b>hand</b></p><p>with care</p></div>
			<div class="tab-pane" id="tab-specification"><table><thead><tr><td colspan="2"><strong>Body</strong></td></tr></thead>
				<tbody><tr><td>Material</td><td>Clay<br>Glaze</td></tr></tbody></table></div></div>
		<h1>Blue &amp; mug</h1>
		<ul class="list-unstyled"><li>Brand: <a href="https://shop.test/invented">Invented</a></li><li>Product Code: M-1</li><li>Availability: In Stock</li></ul>
		<ul class="list-unstyled"><li><span style="text-decoration: line-through;">$1,202.00</span></li><li><h2>$1,000.50</h2></li><li>Ex Tax: $900.00</li><li><hr></li><li>10 or more $800.00</li></ul>
		<div id="product"><h3>Available Options</h3>
			<div class="form-group required "><label class="control-label" for="input-option217">Size</label><select name="option[217]" id="input-option217">
				<option value=""> --- Please Select --- </option><option value="1">Small </option><option value="2">Large
				(+$5.00) </option></select></div>
			<div class="form-group"><label class="control-label">Extras</label><div id="input-option218">
				<div class="checkbox"><label><input type="checkbox" name="option[218][]" value="7"> Lid (+$2.00)</label></div>
				<div class="checkbox"><label><input type="checkbox" name="option[218][]" value="8"> Spoon</label></div></div></div>
			<div class="form-group"><label class="control-label" for="input-option219">Engraving</label><input type="text" name="option[219]" value="" id="input-option219"></div>
			<div class="form-group required"><select name="recurring_id"><option value="">Select</option><option value="3">Monthly</option></select></div>
			<div class="form-group"><label class="control-label" for="input-quantity">Qty</label><input name="quantity" value="1" id="input-quantity"><input type="hidden" name="product_id" value="42"></div></div>` +
		opencartRelated + `</div></div>`

	opencartRadios3 = `<div id="content"><h1>Red mug</h1><ul class="list-unstyled"><li>Product Code: M-2</li><li>Availability: 2-3 Days</li></ul>
		<ul class="list-unstyled"><li><h2>10,00 €</h2></li></ul><div id="product"><div class="form-group required "><label class="control-label">Finish</label><div id="input-option5">
			<div class="radio"><label><input type="radio" name="option[5]" value="51"> Matte (-2,50 €)</label></div>
			<div class="radio"><label><input type="radio" name="option[5]" value="52"> <img src="g.jpg" alt="Gloss"> Gloss</label></div></div></div>
		<input type="hidden" name="product_id" value="43"></div></div>`

	opencartProduct4 = opencartCoins4 + `<div id="product-info"><ul class="breadcrumb"><li class="breadcrumb-item"><a href="https://shop.test/en-gb"><i></i></a></li>
			<li class="breadcrumb-item"><a href="https://shop.test/en-gb/product/lamp">Lamp</a></li></ul>
		<div id="content" class="col"><div class="image magnific-popup"><a href="https://shop.test/image/cache/lamp-big.jpg" title="Lamp"><img src="b.jpg"></a></div>
		<h1>Lamp</h1><ul class="list-unstyled"><li>Brand: <a href="https://shop.test/en-gb/brand/invented">Invented</a></li><li>Product Code: L-1</li><li>Availability: 12</li></ul>
		<div class="rating"><p><a href="#">0 reviews</a></p></div>
		<ul class="list-unstyled"><li><span class="price-old">$50.00</span></li><li><h2><span class="price-new">$40.00</span></h2></li><li>Ex Tax: $33.00</li></ul>
		<form method="post"><input type="hidden" name="product_id" value="60"></form>
		<div id="product"><form id="form-product"><div><div class="mb-3 required"><label class="form-label">Color</label><div id="input-option-9">
			<div class="form-check"><input type="radio" name="option[9]" value="91" id="input-option-value-91" class="form-check-input"> <label for="input-option-value-91" class="form-check-label">White</label></div>
			<div class="form-check"><input type="radio" name="option[9]" value="92" id="input-option-value-92" class="form-check-input"> <label for="input-option-value-92" class="form-check-label">Brass (+$9.99)</label></div>
			</div><div id="error-option-9" class="invalid-feedback"></div></div></div>
			<div class="mb-3"><div class="input-group"><input name="quantity" value="1" id="input-quantity"></div><input type="hidden" name="product_id" value="60" id="input-product-id"></div></form></div>
		<div class="tab-content"><div id="tab-description" class="tab-pane">It lights</div>
			<div id="tab-specification" class="tab-pane"><table><thead><tr><td colspan="2"><strong>Body</strong></td></tr></thead><tbody><tr><td>Height</td><td>40 cm</td></tr></tbody></table></div></div>` + opencartRelated + `</div></div>`

	// Another theme: the same shop, its own marks, and what the product is told to search engines.
	opencartOtherResults = `<div id="content"><div class="main-products product-grid"><div class="product-layout"><div class="product-thumb">
			<div class="image"><a href="https://shop.test/vase" class="product-img"><img src="https://shop.test/image/blank.png" data-src="https://shop.test/image/cache/vase.jpg"></a></div>
			<div class="caption"><div class="name"><a href="https://shop.test/vase">Vase</a></div><div class="price"><div><span class="price-normal">12.50€</span></div><span class="price-tax">Ex Tax:10.00€</span></div></div></div></div></div></div>`
	opencartOther = `<script type="application/ld+json">{"@context":"http://schema.org/","@type":"Product","name":"Vase","image":"https://shop.test/image/cache/vase-big.jpg","description":"For flowers",
			"offers":{"@type":"Offer","priceCurrency":"EUR","price":"12.50","availability":"http://schema.org/InStock"},"brand":{"@type":"Thing","name":"Invented"}}</script>
		<h1><span>Vase</span></h1><div id="content"><div id="product"><div class="product-price">12.50€</div><ul class="list-unstyled"><li class="product-stock"><b>Availability:</b> <span>Yes</span></li></ul>
			<input type="hidden" name="product_id" value="70"></div></div>`

	// A price that only customers see, and nothing to choose.
	opencartHidden = `<div id="content"><h1>Shade</h1><ul class="list-unstyled"><li>Product Code: S-1</li><li>Availability: Out Of Stock</li></ul>
		<div id="product"><input type="hidden" name="product_id" value="61"></div></div>`
)

func opencartEngine(t *testing.T) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		q := r.URL.Query()
		page, ok := map[string]string{
			"/ ":                                            opencartHome,
			"/index.php product/search mug & café":          opencartResults3,
			"/index.php product/search lamp":                opencartResults4,
			"/index.php product/search nothing":             `<div id="content"><p>There is no product that matches the search criteria.</p></div>`,
			"/index.php product/product kitchen/blue-mug":   opencartProduct3,
			"/index.php product/product 43":                 opencartRadios3,
			"/index.php product/product en-gb/product/lamp": opencartProduct4,
			"/index.php product/product 61":                 opencartHidden,
			"/index.php product/search vase":                opencartOtherResults,
			"/index.php product/product vase":               opencartOther,
			"/index.php product/product about":              `<div id="content"><h1>About us</h1></div>`,
		}[r.URL.Path+" "+q.Get("route")+map[bool]string{true: " "}[q.Has("route")]+q.Get("search")+q.Get("product_id")+q.Get("_route_")]
		switch {
		case q.Get("search")+q.Get("_route_") == "refused":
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

// Its file is all there is of it: the learner names it by the home page, without a search, and detect says that it is read.
func TestOpenCartIsOnlyData(t *testing.T) {
	parallel(t)
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Error("it asked for", r.URL)
		}
		fmt.Fprint(w, opencartHome)
	})
	l := New("", "")
	l.learner.Fetch = web
	r, err := l.Learn(t.Context(), "shop.test")
	if err != nil || r.Platform != "opencart" || r.Search.URL != "https://shop.test/index.php?route=product/search&search={query}" {
		t.Errorf("%+v %v", r, err)
	}
	got, err := detect.Site(t.Context(), web, "shop.test")
	if err != nil || len(got) != 1 || got[0].ID != "opencart" || !got[0].Readable {
		t.Errorf("%+v %v", got, err)
	}
}

func TestOpenCartSearch(t *testing.T) {
	parallel(t)
	for q, want := range map[string][]spec.ResultItem{
		"mug & café": {
			{Title: "Blue & mug", URL: "https://shop.test/blue-mug", Price: "1202", Currency: "USD", Description: "For coffee..", Image: "https://shop.test/image/cache/mug.jpg"},
			{Title: "Red mug", URL: "https://shop.test/index.php?route=product/product&product_id=43", Price: "8.5", Currency: "USD", Description: "For tea..", Image: "https://shop.test/image/cache/red.jpg"},
		},
		"lamp": {
			{Title: "Lamp", URL: "https://shop.test/en-gb/product/lamp", Price: "40", Currency: "EUR", Description: "It lights..", Image: "https://shop.test/image/cache/lamp.jpg"},
			{Title: "Shade", URL: "https://shop.test/en-gb/product/shade"},
		},
		"vase":    {{Title: "Vase", URL: "https://shop.test/vase", Price: "12.5", Currency: "EUR", Image: "https://shop.test/image/cache/vase.jpg"}},
		"nothing": {},
	} {
		e, asked := opencartEngine(t)
		res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": q})
		if err != nil {
			t.Error(q, err)
			continue
		}
		if got := res.Data["items"].([]spec.ResultItem); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", q, got)
		}
		if len(*asked) != 2 { // its home page, to know it, and the search
			t.Error("one search is one request:", *asked)
		}
	}
	e, _ := opencartEngine(t)
	if _, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "refused"}); !spec.ErrSiteRefused.Is(err) {
		t.Error(err)
	}
}

func TestOpenCartProduct(t *testing.T) {
	parallel(t)
	for at, want := range map[string]spec.Product{
		// What several options add is said, and not combined.
		"/kitchen/blue-mug/?search=mug": {Name: "Blue & mug", URL: "https://shop.test/kitchen/blue-mug/", Brand: "Invented", Description: "Made by hand with care", Category: "Kitchen",
			Image: "https://shop.test/image/cache/mug-big.jpg", Currency: "USD", Variants: []spec.Variant{{ID: "42", Price: "1000.5", ListPrice: "1202", Available: new(true)}},
			Attributes: []spec.Attribute{{Name: "Size", Value: "Small | Large (+$5.00)"}, {Name: "Extras", Value: "Lid (+$2.00) | Spoon"},
				{Name: "Product Code", Value: "M-1"}, {Name: "Availability", Value: "In Stock"}, {Name: "Material", Value: "Clay Glaze"}}},
		"/index.php?route=product/product&product_id=43&search=mug": {Name: "Red mug", URL: "https://shop.test/index.php?route=product/product&product_id=43", Currency: "EUR",
			Variants:   []spec.Variant{{ID: "51", Name: "Matte", Price: "7.5", Available: new(false)}, {ID: "52", Name: "Gloss", Price: "10", Available: new(false)}},
			Attributes: []spec.Attribute{{Name: "Finish", Value: "Matte (-2,50 €) | Gloss"}, {Name: "Product Code", Value: "M-2"}, {Name: "Availability", Value: "2-3 Days"}}},
		"/en-gb/product/lamp": {Name: "Lamp", URL: "https://shop.test/en-gb/product/lamp", Brand: "Invented", Description: "It lights", Image: "https://shop.test/image/cache/lamp-big.jpg", Currency: "USD",
			Variants:   []spec.Variant{{ID: "91", Name: "White", Price: "40", ListPrice: "50", Available: new(true)}, {ID: "92", Name: "Brass", Price: "49.99", ListPrice: "59.99", Available: new(true)}},
			Attributes: []spec.Attribute{{Name: "Color", Value: "White | Brass (+$9.99)"}, {Name: "Product Code", Value: "L-1"}, {Name: "Availability", Value: "12"}, {Name: "Height", Value: "40 cm"}}},
		"/vase": {Name: "Vase", URL: "https://shop.test/vase", Brand: "Invented", Description: "For flowers", Image: "https://shop.test/image/cache/vase-big.jpg", Currency: "EUR",
			Variants: []spec.Variant{{ID: "70", Price: "12.5", Available: new(true)}}, Attributes: []spec.Attribute{}},
		"/?route=product/product&language=en-gb&product_id=61": {Name: "Shade", URL: "https://shop.test/index.php?route=product/product&product_id=61", Variants: []spec.Variant{{ID: "61", Available: new(false)}},
			Attributes: []spec.Attribute{{Name: "Product Code", Value: "S-1"}, {Name: "Availability", Value: "Out Of Stock"}}},
	} {
		e, asked := opencartEngine(t)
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
	e, _ := opencartEngine(t)
	for at, want := range map[string]*spec.Error{"/about": spec.ErrNotFound, "/gone": spec.ErrNotFound, "/refused": spec.ErrSiteRefused} {
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at}); !want.Is(err) {
			t.Error(at, err)
		}
	}
	if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test/"}); err == nil {
		t.Error("the home page is not a product")
	}
}
