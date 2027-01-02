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

// The pages of an invented shop, with the marks that the templates of website_sale write. Up to version 18 they have microdata;
// 19 has JSON-LD in the page of a product and nothing in a search.
const (
	odooHome = `<html data-website-id="1"><head><meta name="generator" content="Odoo"></head><body><ul>
		<li class="o_wsale_my_cart nav-item"><a href="/shop/cart"><sup class="my_cart_quantity badge d-none">0</sup></a></li></ul>` + menu

	odooDescription = `<div id="product_full_description" itemprop="description" class="oe_structure oe_empty mt16"><h1>Our story</h1></div>`
	odooTerms       = `<div id="o_product_terms_and_share"><p class="text-muted mb-0">30-day money-back guarantee</p></div>`

	// Version 17, in a page in German: two attributes to choose, one with a single value and one that says it without choosing.
	odooSeventeen = odooHome + `<div itemscope="itemscope" itemtype="http://schema.org/Product" id="wrap" class="js_sale o_wsale_product_page"><section id="product_detail" class="container py-4 oe_website_sale discount">
		<ol class="breadcrumb"><li class="breadcrumb-item"><a href="/shop">All Products</a></li><li class="breadcrumb-item active"><span>Desk &amp; lamp</span></li></ol>
		<div id="product_details"><h1 itemprop="name">Desk &amp; lamp</h1><span itemprop="url" style="display:none;">https://shop.test/shop/desk-lamp-9</span>
		<span itemprop="image" style="display:none;">https://shop.test/web/image/product.template/9/image_1920?unique=1a</span>
		<p class="text-muted my-2">Made<br>by hand</p><div class="oe_structure"><p>Long</p></div>
		<form action="/shop/cart/update" method="POST"><input type="hidden" name="csrf_token" value="x"><div class="js_product js_main_product mb-3">
			<div itemprop="offers" itemscope="itemscope" itemtype="http://schema.org/Offer" class="product_price mt-2 mb-3 d-inline-block"><h3 class="css_editable_mode_hidden">
				<span class="oe_price" style="white-space: nowrap;"><span class="oe_currency_value">1.202,50</span>&nbsp;€</span>
				<span itemprop="price" style="display:none;">1202.4999999999998</span><span itemprop="priceCurrency" style="display:none;">EUR</span>
				<span class="text-danger oe_default_price ms-1 h5 " style="text-decoration: line-through;" itemprop="listPrice"><span class="oe_currency_value">1.500,00</span>&nbsp;€</span></h3></div>
			<small class="o_base_unit_price_wrapper d-none"><span class="o_base_unit_price"><span class="oe_currency_value">3,00</span>&nbsp;€</span></small>
			<input type="hidden" class="product_id" name="product_id" value="31"><input type="hidden" class="product_template_id" name="product_template_id" value="9">
			<ul class="list-unstyled js_add_cart_variants mb-0 flex-column" data-attribute_exclusions="{}">
				<li data-attribute_id="1" data-attribute_name="Legs" data-attribute_display_type="radio" class="variant_attribute "><strong class="attribute_name">Legs</strong><ul class="list-inline">
					<li class="js_attribute_value"><label><div class="form-check"><input type="radio" class="js_variant_change always" checked="True" name="ptal-1" value="11" data-value_id="11" data-value_name="Steel" data-attribute_name="Legs">
						<div class="radio_input_value"><span>Steel</span></div></div></label></li>
					<li class="js_attribute_value"><label><div class="form-check"><input type="radio" class="js_variant_change always" name="ptal-1" value="12" data-value_id="12" data-value_name="Oak (solid)" data-attribute_name="Legs">
						<div class="radio_input_value"><span>Oak (solid)</span> <span class="badge"><span class="sign_badge_price_extra">+</span> <span class="variant_price_extra"><span class="oe_currency_value">50,40</span>&nbsp;€</span></span></div></div></label></li></ul></li>
				<li data-attribute_id="2" data-attribute_name="Color" data-attribute_display_type="select" class="variant_attribute "><strong class="attribute_name">Color</strong><select name="ptal-2">
					<option value="21" data-value_id="21" data-value_name="White" data-attribute_name="Color"><span>White</span></option>
					<option value="22" data-value_id="22" data-value_name="Black" data-attribute_name="Color" selected="True"><span>Black</span> <span class="badge"><span class="sign_badge_price_extra">+</span> <span class="variant_price_extra"><span class="oe_currency_value">5,00</span>&nbsp;€</span></span></option></select></li>
				<li data-attribute_id="3" data-attribute_name="Brand" data-attribute_display_type="color" class="variant_attribute d-none"><strong class="attribute_name">Brand</strong><ul><li><label class="css_attribute_color active">
					<input type="radio" checked="True" name="ptal-3" value="33" title="Invented" data-value_id="33" data-value_name="Invented" data-attribute_name="Brand"></label></li></ul></li></ul>
			<div id="o_wsale_cta_wrapper"><div id="add_to_cart_wrap" class="d-inline-flex"><a role="button" id="add_to_cart" class="btn btn-primary js_check_product a-submit" href="#">Add to cart</a></div></div>
			<div id="contact_us_wrapper" class="d-none oe_structure oe_structure_solo ">Contact Us</div></div></form>
		<div id="product_attributes_simple"><table class="table table-sm text-muted "><tr><td><span>Brand</span>: <span>Invented</span></td></tr><tr><td><span>Made in</span>: <span>Here</span>, <span>There</span></td></tr></table></div>` +
		odooTerms + `</div></section>` + odooDescription + `</div>`

	// Version 16 with the list of its variants instead of their attributes, and a price compared in another way.
	odooList = odooHome + `<section id="product_detail"><div id="product_details"><h1 itemprop="name">Shirt</h1><p class="text-muted my-2"></p>
		<div itemprop="offers" class="product_price mt-2 mb-3 d-inline-block"><h3 class="css_editable_mode_hidden"><span class="oe_price">$&nbsp;<span class="oe_currency_value">1,012.00</span></span>
			<span itemprop="price" style="display:none;">1012.0</span><span itemprop="priceCurrency" style="display:none;">USD</span><span class="text-danger oe_default_price ms-1 h5 d-none" itemprop="listPrice">$&nbsp;<span class="oe_currency_value">1,012.00</span></span>
			<del><bdi dir="inherit"><span>$&nbsp;<span class="oe_currency_value">1,200.00</span></span></bdi></del></h3>
			<h3 class="css_non_editable_mode_hidden decimal_precision" data-precision="2"><span>$&nbsp;<span class="oe_currency_value">900.00</span></span><del><bdi dir="inherit">$ 999.00</bdi></del></h3></div>
		<div class="form-check mb-1"><input type="radio" name="product_id" class="form-check-input product_id js_product_change" checked="checked" id="radio_variant_51" value="51" data-price="1012.0" data-combination="[1]">
			<label for="radio_variant_51" class="form-check-label"><span>[S-1] Shirt (S)</span></label></div>
		<div class="form-check mb-1"><input type="radio" name="product_id" class="form-check-input product_id js_product_change" id="radio_variant_52" value="52" data-price="1015.5" data-combination="[2]">
			<label for="radio_variant_52" class="form-check-label"><span>[S-2] Shirt (M, Blue)</span> <span class="badge"><span class="sign_badge_price_extra">+</span><span>$&nbsp;<span class="oe_currency_value">3.50</span></span></span></label></div>
		<div id="add_to_cart_wrap" class="d-inline-flex"><a id="add_to_cart" class="btn btn-primary">ADD TO CART</a></div></div></section>` + odooDescription

	// A shop that sells nothing at zero asks to be called, and says a price of zero in what nobody sees.
	odooOnRequest = odooHome + `<section id="product_detail"><div id="product_details"><h1 itemprop="name">Statue</h1><div class="oe_structure"><p>Of stone</p></div>
		<div itemprop="offers" class="product_price mt-2 mb-3 d-none"><h3 class="css_editable_mode_hidden"><span class="oe_price"><span class="oe_currency_value">0,00</span>&nbsp;€</span><span itemprop="price">0.0</span><span itemprop="priceCurrency">EUR</span></h3></div>
		<input type="hidden" class="product_id" name="product_id" value="77"><ul class="js_add_cart_variants"></ul><div id="add_to_cart_wrap" class="d-none"><a id="add_to_cart">Add to cart</a></div><div id="contact_us_wrapper" class="d-flex oe_structure oe_structure_solo ">Contact Us</div></div></section>`

	odooNineteenTop = `<script type="application/ld+json">{"@context": "http://schema.org", "@type": "Organization", "name": "Shop"}</script>`
	odooNineteen    = odooHome + odooNineteenTop + `<script type="application/ld+json">[{"@context": "https://schema.org/", "@type": "ProductGroup", "name": "Shirt", "image": "https://shop.test/web/image/product.template/5/image_1920/Shirt?unique=5", "url": "https://shop.test/shop/shirt-5",
			"hasVariant": [
				{"@context": "https://schema.org", "@type": "Product", "name": "Shirt (S, White)", "url": "https://shop.test/shop/shirt-5?attribute_values=7,9", "offers": {"@type": "Offer", "price": 1234.5, "priceCurrency": "EUR", "availability": "https://schema.org/InStock"}},
				{"@context": "https://schema.org", "@type": "Product", "name": "Shirt (M, White)", "url": "https://shop.test/shop/shirt-5?attribute_values=8,9", "offers": {"@type": "Offer", "price": 1300.0, "priceCurrency": "EUR", "availability": "https://schema.org/OutOfStock"}}]},
			{"@context": "https://schema.org", "@type": "BreadcrumbList", "itemListElement": [{"@type": "ListItem", "position": 1, "name": "Shirts", "item": "https://shop.test/shop/category/shirts-2"}]}]</script>
		<section id="product_detail" class="oe_website_sale"><ol class="o_wsale_breadcrumb breadcrumb"><li><a href="/shop">All Products</a></li><li><a href="/shop/category/clothes-1"> Clothes</a></li><li><a href="/shop/category/shirts-2"> Shirts</a></li><li class="active"><span>Shirt</span></li>
			<li class="breadcrumb-item d-lg-none"><a href="/shop/category/shirts-2">Shirts</a></li></ol>
		<div id="product_details"><div id="o_wsale_product_details_content"><form><h1 class="h3">Shirt</h1><div class="oe_structure mb-3 text-muted"><p>Cool &amp; light</p></div>
			<div name="product_price" class="product_price d-inline-block"><div name="product_price_container" class="css_editable_mode_hidden d-flex"><span class="oe_price"><span class="oe_currency_value">1.234,50</span>&nbsp;€</span>
				<span class="text-muted oe_default_price mb-0 h6 " name="product_list_price"><span class="oe_currency_value">2.000,00</span>&nbsp;€</span></div></div>
			<input type="hidden" class="o_not_editable product_id" name="product_id" value="41"><ul class="o_wsale_product_page_variants js_add_cart_variants">
			<li name="variant_attribute" data-attribute-id="1" data-attribute-name="Size" class="variant_attribute "><h6 class="attribute_name mb-2"><span>Size</span></h6><select>
				<option value="1" data-attribute-value-id="7" data-value-id="1" data-value-name="S" data-attribute-name="Size" selected="selected"><span>S</span></option>
				<option value="2" data-attribute-value-id="8" data-value-id="2" data-value-name="M" data-attribute-name="Size"><span>M</span> <span class="badge">(<span class="sign_badge_price_extra">+</span> <span class="variant_price_extra"><span class="oe_currency_value">65,50</span>&nbsp;€</span>)</span></option></select></li>
			<li name="variant_attribute" data-attribute-id="2" data-attribute-name="Color" class="variant_attribute d-none"><ul><li><input type="radio" checked="checked" value="3" data-attribute-value-id="9" data-value-id="3" data-value-name="White" data-attribute-name="Color"></li></ul></li></ul>
			<div id="o_wsale_cta_wrapper"><div id="add_to_cart_wrap" class="d-flex"><a id="add_to_cart" role="button">Add to cart</a></div></div></form></div></div></section>`

	// One variant, out of stock, and a currency without decimals whose thousands are easy to take for them.
	odooSingle = odooHome + odooNineteenTop + `<script type="application/ld+json">[{"@context": "https://schema.org", "@type": "Product", "name": "Cup", "url": "https://shop.test/shop/cup-6", "image": "https://shop.test/web/image/product.product/61/image_1920/Cup",
			"offers": {"@type": "Offer", "price": 1200.0, "priceCurrency": "JPY", "availability": "https://schema.org/OutOfStock"}, "description": "For tea"}]</script>
		<section id="product_detail"><div id="product_details"><h1 class="h3">Cup</h1><div class="oe_structure mb-3 text-muted"></div><div class="product_price d-inline-block"><div class="css_editable_mode_hidden d-flex"><span class="oe_price">¥&nbsp;<span class="oe_currency_value">1,200</span></span>
			<span class="text-muted oe_default_price d-none">¥&nbsp;<span class="oe_currency_value">1,200</span></span><del class="oe_compare_list_price"><bdi dir="inherit"><span>¥&nbsp;<span class="oe_currency_value">1,500</span></span></bdi></del></div></div>
			<input type="hidden" name="product_id" value="61"><div id="add_to_cart_wrap" class="d-flex"><a id="add_to_cart">Add to cart</a></div></div></section>`

	odooGone = odooHome + `<section id="product_detail"><div id="product_details"><h1 itemprop="name">Old cup</h1><p class="alert alert-warning">This product is no longer available.</p></div></section>`
)

func odooListing(cards ...string) string {
	return odooHome + `<div id="wrap" class="js_sale o_wsale_products_page"><div id="products_grid"><section id="o_wsale_products_grid">` + strings.Join(cards, "") +
		`</section></div></div><div class="s_dynamic"><form class="oe_product_cart"><div class="oe_product_image"><a href="/shop/other-1"></a></div><h6 class="o_wsale_products_item_title"><a href="/shop/other-1">Other</a></h6></form></div>`
}

// odooCard is a product of a listing up to version 18: what is seen, and next to it what only programs read.
func odooCard(at, name, seen, price, code string) string {
	return `<div class="oe_product"><form action="/shop/cart/update" method="post" class="oe_product_cart h-100 d-flex" itemscope="itemscope" itemtype="http://schema.org/Product">
		<div class="oe_product_image"><input type="hidden" name="csrf_token" value="x"><a href="` + at + `" class="oe_product_image_link d-block" itemprop="url"><span class="oe_product_image_img_wrapper"><img src="/web/image/product.template/` + strings.ReplaceAll(name, " ", "%20") + `/image_512?unique=1a" itemprop="image" class="img img-fluid" alt="` + name + `"></span><span class="o_ribbon ">Sale</span></a></div>
		<div class="o_wsale_product_information"><h6 class="o_wsale_products_item_title mb-2"><a class="text-primary" itemprop="name" href="` + at + `" content="` + name + `">` + name + `</a></h6>
			<div class="oe_subdescription mb-2 text-muted small"><div itemprop="description">Made by hand</div></div>
			<div class="product_price" itemprop="offers" itemscope="itemscope" itemtype="http://schema.org/Offer"><del class="text-muted me-1 h6 mb-0"><em class="small">$&nbsp;<span class="oe_currency_value">9,999.00</span></em></del>` + seen +
		`<span itemprop="price" style="display:none;">` + price + `</span><span itemprop="priceCurrency" style="display:none;">` + code + `</span></div></div></form></div>`
}

// odooTile is the same in version 19, which only says the price as people read it.
func odooTile(at, name, seen string) string {
	return `<div class="oe_product"><form class="oe_product_cart h-100 d-flex" role="article"><div class="oe_product_image"><a href="` + at + `" class="oe_product_image_link d-block" title="` + name + `"><span><img src="https://cdn.shop.test/` + name + `.webp" class="oe_product_image_img"></span></a></div>
		<h2 class="o_wsale_products_item_title text-break"><a class="text-decoration-none" href="` + at + `"><span>` + name + `</span></a></h2><div class="oe_subdescription text-muted small"><div></div></div>
		<div class="product_price" aria-label="Price information"><span class="mb-0 fw-bold" aria-label="Sale price">` + seen + `</span><del class="text-muted me-1 mb-0"><small><span class="oe_currency_value">9.999,00</span>&nbsp;€</small></del></div></form></div>`
}

// odooThemed is a card of a theme of its own, which keeps the marks and writes the price as people read it, also where programs look.
const odooThemed = `<form class="oe_product_cart d-flex"><div class="card"><div><span itemprop="name">Who sells it</span></div><a class="oe_product_image_link d-block" itemprop="url" href="/shop/themed-5"><span><img src="/web/image/5" itemprop="image"></span></a>
	<div class="product_price text-center" itemprop="offers"><span class="h3">$</span> <span class="h3 mb-0">2,468</span> <span itemprop="price" style="display:none;">2,468</span><p class="small mb-0" itemprop="priceCurrency">SGD</p></div>
	<a itemprop="name" href="/shop/category/all-1">All</a><h5 class="o_wsale_products_item_title mb-2"><a itemprop="name" href="/shop/themed-5">Themed</a></h5></div></form>`

func odooEngine(t *testing.T, country string) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page, ok := map[string]string{
			"/": odooHome,
			"/shop mug & café": odooListing(odooCard("/shop/blue-mug-12?search=mug", "Blue mug", `<span class="h6 mb-0"><span class="oe_currency_value">1.202,50</span>&nbsp;€</span>`, "1202.4999999999998", "EUR"),
				odooCard("/shop/red-mug-13?search=mug#attribute_values=4", "Red mug", `<span class="h6 mb-0">Not Available For Sale</span>`, "0.0", "EUR")),
			"/shop tile": odooListing(odooTile("/shop/tile-1?search=tile", "One", `<span class="oe_currency_value">1.202,50</span>&nbsp;€`), odooTile("/de/shop/tile-2", "Two", `<span class="oe_currency_value">1&#8239;202,50</span>&nbsp;zł`),
				odooTile("/shop/tile-3", "Three", `¥&nbsp;<span class="oe_currency_value">1,500</span>`), odooTile("/shop/tile-4", "Four", `$&nbsp;<span class="oe_currency_value">1,202.50</span>`)),
			"/shop theme":               odooListing(odooThemed),
			"/shop nothing":             odooListing(`<div class="text-center text-muted"><h3 class="mt8">No results</h3></div>`),
			"/shop/desk-lamp-9":         odooSeventeen,
			"/de/shop/desk-lamp-9":      odooSeventeen,
			"/shop/shirt-4":             odooList,
			"/shop/statue-7":            odooOnRequest,
			"/shop/shirt-5":             odooNineteen,
			"/pt_BR/shop/shirt-5":       odooNineteen,
			"/shop/cup-6":               odooSingle,
			"/shop/old-cup-8":           odooGone,
			"/shop/caf%C3%A9-t%C3%A9-3": odooOnRequest,
			"/shop/cart":                odooHome,
		}[strings.TrimSpace(r.URL.EscapedPath()+" "+r.URL.Query().Get("search"))]
		switch {
		case strings.HasSuffix(r.URL.RequestURI(), "refused-1") || r.URL.Query().Get("search") == "refused":
			w.WriteHeader(http.StatusForbidden)
		case !ok:
			w.WriteHeader(http.StatusNotFound)
		default:
			fmt.Fprint(w, page)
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

// odooEngines are two of different countries that already know the shop, and what each one asks.
func odooEngines(t *testing.T) (map[string]*engine.Engine, map[string]*[]string) {
	t.Helper()
	engines, asks := map[string]*engine.Engine{}, map[string]*[]string{}
	for _, country := range []string{"US", "DE"} {
		engines[country], asks[country] = odooEngine(t, country)
		knows(t, engines[country], asks[country])
	}
	return engines, asks
}

// Its file is all there is of it: the learner names it by the home page, without a search, and detect says that it is read.
func TestOdooIsOnlyData(t *testing.T) {
	parallel(t)
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Error("it asked for", r.URL)
		}
		fmt.Fprint(w, odooHome)
	})
	l := New("", "")
	l.learner.Fetch = web
	r, err := l.Learn(t.Context(), "shop.test")
	if err != nil || r.Platform != "odoo" || r.Search.URL != "https://shop.test/shop?search={query}" {
		t.Errorf("%+v %v", r, err)
	}
	got, err := detect.Site(t.Context(), web, "shop.test")
	if err != nil || len(got) != 1 || got[0].ID != "odoo" || !got[0].Readable {
		t.Errorf("%+v %v", got, err)
	}
}

func TestOdooSearch(t *testing.T) {
	parallel(t)
	engines, asks := odooEngines(t)
	for q, want := range map[string][]spec.ResultItem{
		"mug & café": {
			{Title: "Blue mug", URL: "https://shop.test/shop/blue-mug-12", Price: "1202.5", Currency: "EUR", Description: "Made by hand", Image: "https://shop.test/web/image/product.template/Blue%20mug/image_512?unique=1a"},
			{Title: "Red mug", URL: "https://shop.test/shop/red-mug-13", Currency: "EUR", Description: "Made by hand", Image: "https://shop.test/web/image/product.template/Red%20mug/image_512?unique=1a"},
		},
		"tile": {
			{Title: "One", URL: "https://shop.test/shop/tile-1", Price: "1202.5", Currency: "EUR", Image: "https://cdn.shop.test/One.webp"},
			{Title: "Two", URL: "https://shop.test/de/shop/tile-2", Price: "1202.5", Currency: "PLN", Image: "https://cdn.shop.test/Two.webp"},
			{Title: "Three", URL: "https://shop.test/shop/tile-3", Price: "1500", Image: "https://cdn.shop.test/Three.webp"},
			{Title: "Four", URL: "https://shop.test/shop/tile-4", Price: "1202.5", Image: "https://cdn.shop.test/Four.webp"}, // a plain $ is of many
		},
		"theme":   {{Title: "Themed", URL: "https://shop.test/shop/themed-5", Price: "2468", Currency: "SGD", Image: "https://shop.test/web/image/5"}},
		"nothing": {},
	} {
		for _, country := range []string{"US", "DE"} {
			e, asked := engines[country], asks[country]
			*asked = nil
			res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": q})
			if err != nil {
				t.Error(q, err)
				continue
			}
			if got := res.Data["items"].([]spec.ResultItem); !reflect.DeepEqual(got, want) {
				t.Errorf("%s in %s: %+v", q, country, got)
			}
			if len(*asked) != 1 {
				t.Error("one search is one request:", *asked)
			}
		}
	}
	e := engines["US"]
	if _, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "refused"}); !spec.ErrSiteRefused.Is(err) {
		t.Error(err)
	}
}

func TestOdooProduct(t *testing.T) {
	parallel(t)
	// Up to version 18 a page says nothing of its stock, so its variants leave Available empty.
	desk := spec.Product{Name: "Desk & lamp", URL: "https://shop.test/shop/desk-lamp-9", Description: "Made by hand", Image: "https://shop.test/web/image/product.template/9/image_1920?unique=1a", Currency: "EUR",
		Variants:   []spec.Variant{{ID: "31", Name: "Steel / Black", Price: "1202.5", ListPrice: "1500"}},
		Attributes: []spec.Attribute{{Name: "Legs", Value: "Steel | Oak (solid) (+ 50,40 €)"}, {Name: "Color", Value: "White | Black (+ 5,00 €)"}, {Name: "Brand", Value: "Invented"}, {Name: "Made in", Value: "Here, There"}}}
	german := desk
	german.URL = "https://shop.test/de/shop/desk-lamp-9"
	shirt := spec.Product{Name: "Shirt", URL: "https://shop.test/shop/shirt-5", Description: "Cool & light", Category: "Shirts", Image: "https://shop.test/web/image/product.template/5/image_1920/Shirt?unique=5", Currency: "EUR",
		Variants:   []spec.Variant{{ID: "7,9", Name: "S, White", Price: "1234.5", ListPrice: "2000", Available: new(true)}, {ID: "8,9", Name: "M, White", Price: "1300", Available: new(false)}},
		Attributes: []spec.Attribute{{Name: "Size", Value: "S | M (+ 65,50 €)"}, {Name: "Color", Value: "White"}}}
	brazilian := shirt
	brazilian.URL = "https://shop.test/pt_BR/shop/shirt-5"
	statue := spec.Product{Name: "Statue", URL: "https://shop.test/shop/statue-7", Description: "Of stone", Currency: "EUR", Variants: []spec.Variant{{ID: "77", Available: new(false)}}, Attributes: []spec.Attribute{}}
	accents := statue
	accents.URL = "https://shop.test/shop/caf%C3%A9-t%C3%A9-3"
	engines, asks := odooEngines(t)
	for at, want := range map[string]spec.Product{
		"/shop/desk-lamp-9?search=desk#attribute_values=4": desk,
		"/de/shop/desk-lamp-9":                             german,
		"/shop/shirt-5?attribute_values=8,9":               shirt,
		"/pt_BR/shop/shirt-5":                              brazilian,
		"/shop/statue-7":                                   statue,
		"/shop/café-té-3":                                  accents,
		"/shop/shirt-4": {Name: "Shirt", URL: "https://shop.test/shop/shirt-4", Description: "Our story", Currency: "USD", Attributes: []spec.Attribute{},
			Variants: []spec.Variant{{ID: "51", Name: "S", Price: "1012", ListPrice: "1200"}, {ID: "52", Name: "M, Blue", Price: "1015.5"}}},
		"/shop/cup-6": {Name: "Cup", URL: "https://shop.test/shop/cup-6", Description: "For tea", Image: "https://shop.test/web/image/product.product/61/image_1920/Cup", Currency: "JPY",
			Variants: []spec.Variant{{ID: "61", Price: "1200", ListPrice: "1500", Available: new(false)}}, Attributes: []spec.Attribute{}},
		"/shop/old-cup-8": {Name: "Old cup", URL: "https://shop.test/shop/old-cup-8", Variants: []spec.Variant{{Available: new(false)}}, Attributes: []spec.Attribute{}},
	} {
		for _, country := range []string{"US", "DE"} {
			e, asked := engines[country], asks[country]
			*asked = nil
			res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at})
			if err != nil {
				t.Error(at, err, *asked)
				continue
			}
			if got := res.Data["product"].(spec.Product); !reflect.DeepEqual(got, want) {
				t.Errorf("%s in %s: %+v", at, country, got)
			}
			if len(*asked) != 1 {
				t.Error("one product is one request:", *asked)
			}
		}
	}
	e := engines["US"]
	for at, want := range map[string]*spec.Error{"/shop/cart": spec.ErrNotFound, "/shop/gone-1": spec.ErrNotFound, "/shop/refused-1": spec.ErrSiteRefused, "/blog/news-1": spec.ErrNotFound} {
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at}); !want.Is(err) {
			t.Error(at, err)
		}
	}
}
