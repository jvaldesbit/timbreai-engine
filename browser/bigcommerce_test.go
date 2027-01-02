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

// The pages of an invented shop, written like Cornerstone, the open theme that the others start from, writes them.
const (
	bigcommerceHome = `<link href="https://cdn11.bigcommerce.com/s-0000000000/stencil/theme.css" rel="stylesheet">
		<form action="/search.php"><input type="search" name="search_query"></form>` + menu + `
		<script>function onThemeBundleMain() { window.stencilBootstrap("default", "{}").load(); }</script>`

	bigcommerceCards = `<ul class="productGrid">` +
		// On sale, with a button to add it.
		`<li class="product"><article class="card" data-test="card-77" data-entity-id="77" data-name="Linen &amp; shirt" data-product-price="
			1250.5
			"><figure class="card-figure"><div class="sale-flag-side"><span class="sale-text">On Sale!</span></div><a href="https://shop.test/linen-shirt/" class="card-figure__link"><img src="https://cdn.example/77.jpg" srcset="https://cdn.example/77-small.jpg" class="lazyload card-image"></a>
			<a href="https://shop.test/cart.php?action=add&product_id=77" data-button-type="add-cart" class="button">Add to Cart</a></figure>
			<h3 class="card-title"><a href="https://shop.test/linen-shirt/?sku=x#y">Linen &amp; shirt</a></h3><div class="card-text" data-test-info-type="price">
			<div class="price-section rrp-price--withoutTax"><span data-product-rrp-price-without-tax class="price price--rrp">$2,000.00</span></div>
			<div class="price-section non-sale-price--withoutTax"><span data-product-non-sale-price-without-tax class="price price--non-sale">$1,500.00</span></div>
			<div class="price-section price--withoutTax"><span data-product-price-without-tax class="price">$1,250.50</span></div></div></article></li>` +
		// A range of prices, with and without tax, and nothing left.
		`<li class="product"><article class="card" data-test="card-78" data-entity-id="78" data-product-price="18"><div class="sold-out-flag-side"><span class="sold-out-text">Sold Out</span></div>
			<h3 class="card-title"><a href="/shirts/wool/">Wool</a></h3><span data-product-price-with-tax class="price">$11.00 - $22.00</span><span data-product-price-without-tax class="price">$10.00 - $20.00</span></article></li>` +
		// Only its customers see the price.
		`<li class="product"><article class="card" data-test="card-79" data-entity-id="79" data-product-price="Log in for pricing"><h3 class="card-title"><a href="/hat.html">Hat</a></h3><p translate>Log in for pricing</p></article></li></ul>`

	// The theme can also show a list. This one says its currency.
	bigcommerceList = `<div id="product-listing-container"><ul class="productList"><li class="product"><article class="listItem" data-entity-id="80"><figure class="listItem-figure"><img src="https://cdn.example/loading.svg" data-src="https://cdn.example/80.jpg"></figure>
			<h4 class="listItem-title"><a href="/mug/">Mug</a></h4><span data-product-price-with-tax class="price"></span><span data-product-price-without-tax class="price">€9,50</span></article></li></ul></div>`

	// What the page recommends is not a result.
	bigcommerceMore = `<section class="productCarousel"><article class="card" data-entity-id="90"><h3 class="card-title"><a href="/other/">Another</a></h3><span data-product-price-without-tax class="price">$1.00</span></article></section>`

	bigcommerceOptions = `<div class="productView"><form method="post" action="/cart.php" data-cart-item-add><input type="hidden" name="action" value="add"><input type="hidden" name="product_id" value="77"/><div data-product-option-change style="display:none;">
		<div class="form-field" data-product-attribute="set-select"><label class="form-label form-label--alternate form-label--inlineSmall" for="attribute_select_1">Size: <small>(Required)</small></label>
			<select name="attribute[1]" id="attribute_select_1" required><option value="">Choose Options</option><option data-product-attribute-value="101" value="101">S</option><option data-product-attribute-value="102" value="102">M</option></select></div>
		<div class="form-field" data-product-attribute="set-select"><label class="form-label form-label--alternate form-label--inlineSmall" for="attribute_select_2">Sleeve *: <small>(Required)</small></label>
			<select name="attribute[2]" id="attribute_select_2" required><option value="">Choose Options</option><option data-product-attribute-value="111" value="111">Short</option></select></div>
		<div class="form-field" data-product-attribute="swatch"><label class="form-label form-label--alternate form-label--inlineSmall">Color: <span data-option-value></span> <small>Optional</small></label>
			<input type="radio" name="attribute[3]" value="" id="attribute_swatch_3_none"><label class="form-option form-option-swatch" for="attribute_swatch_3_none"><span class='form-option-variant form-option-variant--none' title="None">None</span></label>
			<input type="radio" name="attribute[3]" value="121"><label class="form-option form-option-swatch" data-product-attribute-value="121"><span class='form-option-variant form-option-variant--color' title="Sea &amp; sand" style="background-color: #00f"></span><span class='form-option-variant form-option-variant--color' title="Sea &amp; sand" style="background-color: #ff0"></span></label>
			<input type="radio" name="attribute[3]" value="122"><label class="form-option form-option-swatch" data-product-attribute-value="122"><span class='form-option-variant form-option-variant--color' title="Red" style="background-color: #f00"></span></label></div>
		<div class="form-field" data-product-attribute="input-text"><label class="form-label form-label--alternate form-label--inlineSmall">Engraving: <small>Optional</small></label><input type="text" name="attribute[4]"></div>
		</div></form></div>`
)

// bigcommercePage is a product page: what the theme describes of it, and what the system leaves for the theme in BCData.
func bigcommercePage(name, offer, attributes, more string) string {
	return bigcommerceHome + more + bigcommerceMore + `<script type="application/ld+json">
		{"@context": "https://schema.org/", "@type": "Product", "name": "` + name + `", "sku": "X", "url": "https://shop.test/x/", "brand": {"@type": "Brand", "url": "https://shop.test/loom/", "name": "Loom"},
		"description": "Cool &amp;amp; light", "image": "https://cdn.example/big.jpg", "offers": {"@type": "Offer", ` + offer + `, "url": "https://shop.test/x/"}}</script>
		<script type="text/javascript">var BCData = {"product_attributes":` + attributes + `};</script>`
}

func bigcommerceEngine(t *testing.T) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		results := func(code, cards string) {
			fmt.Fprint(w, `<div class="body" data-currency-code="`+code+`">`+bigcommerceMore+`<div id="product-listing-container"><div data-list-name="Search Results">`+cards+`</div></div></div>`+bigcommerceMore)
		}
		switch r.URL.Path + "?" + r.URL.Query().Get("search_query") {
		case "/?":
			fmt.Fprint(w, bigcommerceHome)
		case "/search.php?linen & café":
			results("USD", bigcommerceCards)
		case "/search.php?canada":
			results("CAD", bigcommerceCards)
		case "/search.php?mug":
			fmt.Fprint(w, bigcommerceList+bigcommerceMore)
		case "/search.php?nothing":
			results("USD", "")
		case "/search.php?refused", "/refused?":
			w.WriteHeader(http.StatusForbidden)
		case "/linen-shirt?", "/shirts/wool?", "/a/b/gone?": // the address of a page ends in a slash
			http.Redirect(w, r, r.URL.Path+"/", http.StatusMovedPermanently)
		case "/linen-shirt/?":
			fmt.Fprint(w, bigcommercePage("Linen shirt", `"priceCurrency": "USD", "price": "1250.5", "availability": "https://schema.org/InStock"`,
				`{"sku":"X","instock":true,"purchasable":true,"stock":null,"out_of_stock_behavior":"hide_option","in_stock_attributes":[101,102,111,121],"price":{"without_tax":{"formatted":"$1,250.50","value":1250.5,"currency":"USD"},"non_sale_price_without_tax":{"formatted":"$1,500.00","value":1500,"currency":"USD"},"rrp_without_tax":{"formatted":"$2,000.00","value":2000,"currency":"USD"}}}`, bigcommerceOptions))
		case "/shirts/wool/?":
			fmt.Fprint(w, bigcommercePage("Wool", `"priceCurrency": "CAD", "minPrice": "11", "maxPrice": "22", "availability": "https://schema.org/InStock"`,
				`{"instock":true,"purchasable":false,"price":{"with_tax":{"value":18,"currency":"CAD"},"without_tax":{"value":16,"currency":"CAD"},"non_sale_price_with_tax":{"value":30,"currency":"CAD"},"price_range":{"min":{"with_tax":{"value":11},"without_tax":{"value":10}},"max":{"with_tax":{"value":22},"without_tax":{"value":20}}}}}`, ""))
		case "/hat.html?": // a theme that describes nothing: what the system writes in the head, and in BCData
			fmt.Fprint(w, `<meta property="og:type" content="product"><meta property="og:title" content="Hat"><meta property="og:image" content="https://cdn.example/79.jpg"><meta property="og:description" content="Warm">
				<div class="body" data-currency-code="JPY"><div class="productView"><h2 class="productView-brand"><a href="/felt/"><span>Felt</span></a></h2></div></div>
				<script>var BCData = {"product_attributes":{"instock":false,"purchasable":true,"price":{"without_tax":{"formatted":"¥1,980","value":1980}}}};</script>`)
		case "/a/b/gone/?":
			fmt.Fprint(w, bigcommercePage("Gone", `"priceCurrency": "USD", "price": "5", "availability": "https://schema.org/OutOfStock"`, `{"sku":null}`, ""))
		case "/contact/?":
			fmt.Fprint(w, `<meta property="og:title" content="Contact"><script>var BCData = {"csrf_token":"x"};</script>`+bigcommerceMore)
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
func TestBigCommerceIsOnlyData(t *testing.T) {
	parallel(t)
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Error("it asked for", r.URL)
		}
		fmt.Fprint(w, bigcommerceHome)
	})
	l := New("", "")
	l.learner.Fetch = web
	r, err := l.Learn(t.Context(), "shop.test")
	if err != nil || r.Platform != "bigcommerce" || r.Search.URL != "https://shop.test/search.php?search_query={query}" {
		t.Errorf("%+v %v", r, err)
	}
	got, err := detect.Site(t.Context(), web, "shop.test")
	if err != nil || len(got) != 1 || got[0].ID != "bigcommerce" || !got[0].Readable {
		t.Errorf("%+v %v", got, err)
	}
}

func TestBigCommerceSearch(t *testing.T) {
	parallel(t)
	yes, no := true, false
	cards := func(code string) []spec.ResultItem {
		return []spec.ResultItem{
			{Title: "Linen & shirt", URL: "https://shop.test/linen-shirt/", Price: "1250.5", Currency: code, Image: "https://cdn.example/77.jpg", Available: &yes},
			{Title: "Wool", URL: "https://shop.test/shirts/wool/", Price: "11", Currency: code, Available: &no},
			{Title: "Hat", URL: "https://shop.test/hat.html", Currency: code},
		}
	}
	for q, c := range map[string]struct {
		asks string // after its home page, to know it
		want []spec.ResultItem
	}{
		// A plain $ is of many: the page says which.
		"linen & café": {"GET /search.php?search_query=linen%20%26%20caf%C3%A9", cards("USD")},
		"canada":       {"GET /search.php?search_query=canada", cards("CAD")},
		"mug":          {"GET /search.php?search_query=mug", []spec.ResultItem{{Title: "Mug", URL: "https://shop.test/mug/", Price: "9.5", Currency: "EUR", Image: "https://cdn.example/80.jpg"}}},
		"nothing":      {"GET /search.php?search_query=nothing", []spec.ResultItem{}},
	} {
		e, asked := bigcommerceEngine(t)
		res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": q})
		if err != nil {
			t.Error(q, err)
			continue
		}
		if got := res.Data["items"].([]spec.ResultItem); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v", q, got)
		}
		if got := strings.Join(*asked, ", "); got != "GET /, "+c.asks {
			t.Error(q, got)
		}
	}
	e, _ := bigcommerceEngine(t)
	if _, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "refused"}); !spec.ErrSiteRefused.Is(err) {
		t.Error(err)
	}
}

func TestBigCommerceProduct(t *testing.T) {
	parallel(t)
	for at, want := range map[string]spec.Product{
		"/linen-shirt/?utm_source=x": {Name: "Linen shirt", URL: "https://shop.test/linen-shirt/", Brand: "Loom", Description: "Cool & light", Image: "https://cdn.example/big.jpg", Currency: "USD",
			Variants:   []spec.Variant{{ID: "77", Price: "1250.5", ListPrice: "1500", Available: new(true)}},
			Attributes: []spec.Attribute{{Name: "Size", Value: "S | M"}, {Name: "Sleeve", Value: "Short"}, {Name: "Color", Value: "Sea & sand"}}},
		"/shirts/wool/": {Name: "Wool", URL: "https://shop.test/shirts/wool/", Brand: "Loom", Description: "Cool & light", Image: "https://cdn.example/big.jpg", Currency: "CAD",
			Variants: []spec.Variant{{Price: "11", Available: new(false)}}, Attributes: []spec.Attribute{}},
		"/hat.html": {Name: "Hat", URL: "https://shop.test/hat.html", Brand: "Felt", Description: "Warm", Image: "https://cdn.example/79.jpg", Currency: "JPY",
			Variants: []spec.Variant{{Price: "1980", Available: new(false)}}, Attributes: []spec.Attribute{}},
		"/a/b/gone/": {Name: "Gone", URL: "https://shop.test/a/b/gone/", Brand: "Loom", Description: "Cool & light", Image: "https://cdn.example/big.jpg", Currency: "USD",
			Variants: []spec.Variant{{Price: "5", Available: new(false)}}, Attributes: []spec.Attribute{}},
	} {
		e, _ := bigcommerceEngine(t)
		res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at})
		if err != nil {
			t.Error(at, err)
			continue
		}
		if got := res.Data["product"].(spec.Product); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", at, got)
		}
	}
	e, _ := bigcommerceEngine(t)
	for at, want := range map[string]*spec.Error{"/contact/": spec.ErrNotFound, "/nothing/": spec.ErrNotFound, "/refused": spec.ErrSiteRefused} {
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at}); !want.Is(err) {
			t.Error(at, err)
		}
	}
	if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test/"}); err == nil {
		t.Error("the home page is not a product")
	}
}
