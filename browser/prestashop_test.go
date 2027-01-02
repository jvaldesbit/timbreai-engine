package browser

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"reflect"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// The fixtures have the shape that the core of PrestaShop and its two themes, Classic and Hummingbird, give to any visitor.

// prestaHome is a page of the shop: the object that the core leaves in all of them, with the currency of the visitor.
func prestaHome(code string) string {
	return `<html lang="en"><body>` + menu + `<form action="https://shop.test/search"><input type="text" name="s"></form>
		<script type="text/javascript">
		var prestashop = {"cart":{"products":[]},"currency":{"id":1,"name":"x","iso_code":"` + code + `","sign":"$"},"urls":{"base_url":"https:\/\/shop.test\/"}};
		var other = 1;
		</script></body></html>`
}

// prestaFound is one product of the JSON that the search controller answers.
func prestaFound(name, at, price string, amount any) map[string]any {
	return map[string]any{"id_product": "1", "name": name, "url": "https://shop.test" + at, "price": price, "price_amount": amount,
		"description_short": "<p>Made by <b>hand</b></p>", "cover": map[string]any{"large": map[string]any{"url": "https://shop.test/1-large/a.jpg"}}}
}

// prestaSearch is the whole answer. The prices that the shop shows are the ones in its cards.
func prestaSearch(shown string, products ...map[string]any) map[string]any {
	return map[string]any{"rendered_products": `<div class="products">` + shown + `</div>`, "products": products, "pagination": map[string]any{"total_items": len(products)}}
}

func prestaData(more map[string]any) string {
	d := map[string]any{"id_product": 7, "id_product_attribute": 21, "name": "Linen shirt", "description_short": "<p>Cool &amp; light</p>", "category_name": "Shirts",
		"manufacturer_name": "Loom", "price": "€22.94", "price_amount": 22.944, "price_tax_exc": 19.12, "price_without_reduction": 28.68, "rate": 20,
		"availability": "available", "features": []any{map[string]any{"name": "Fabric", "value": "Linen"}, map[string]any{"name": "Fabric", "value": "Cotton"}},
		"attributes": map[string]any{"2": map[string]any{"id_attribute": "8", "id_attribute_group": "2", "name": "White", "group": "Color"},
			"1": map[string]any{"id_attribute": "1", "id_attribute_group": "1", "name": "S", "group": "Size"}}}
	for k, v := range more {
		d[k] = v
	}
	raw, _ := json.Marshal(d)
	return html.EscapeString(string(raw))
}

const (
	prestaMetas = `<meta property="og:title" content="Linen shirt"><meta property="og:type" content="product"><meta property="og:image" content="https://shop.test/7-large/shirt.jpg">`
	prestaPrice = `<meta property="product:price:amount" content="22.944"><meta property="product:price:currency" content="EUR">`
	// A product that the page recommends says nothing of this one.
	prestaMore = `<article class="product-miniature js-product-miniature" data-id-product="9" data-id-product-attribute="0"><span class="price">€1.00</span></article>`
	prestaBuy  = `<button data-button-action="add-to-cart" type="submit">Add to cart</button>`
)

// prestaClassic is a product page of the Classic theme.
func prestaClassic(metas, data, buy string) string {
	return `<html><head>` + prestaMetas + metas + `</head><body><h1>Linen shirt</h1>
		<form id="add-to-cart-or-refresh"><select id="group_1" data-product-attribute="1" name="group[1]"><option value="1" title="S" selected="selected">S</option><option value="2" title="M">M</option></select>
		<ul id="group_2"><li><label><input class="input-color" type="radio" data-product-attribute="2" name="group[2]" value="8" title="White" checked="checked"><span><span class="sr-only">White</span></span></label></li>
		<li><label><input class="input-color" type="radio" data-product-attribute="2" name="group[2]" value="11" title="Black"></label></li></ul>` + buy + `</form>
		<div class="js-product-details" id="product-details" data-product="` + data + `"></div>` + prestaMore + `</body></html>`
}

// prestaHummingbird is the same page in Hummingbird, where the names of the options are in their labels.
func prestaHummingbird() string {
	radio := func(id, name string) string {
		return `<input type="radio" id="input_2_` + id + `_7" data-product-attribute="2" name="group[2]" value="` + id + `" aria-labelledby="label_2_` + id + `_7">
			<label for="input_2_` + id + `_7"><span id="label_2_` + id + `_7"><span class="visually-hidden">Color - </span>` + name + `</span></label>`
	}
	return `<html><head>` + prestaMetas + prestaPrice + `</head><body><h1>Linen shirt</h1><form id="add-to-cart-or-refresh">
		<select id="input_1_7" data-product-attribute="1" name="group[1]"><option value="1" selected="selected">S</option><option value="2">M</option></select>` + radio("8", "White") + radio("11", "Black") + prestaBuy + `</form>
		<div class="js-product-details" data-product="` + prestaData(nil) + `"></div>` + prestaMore + `</body></html>`
}

// presta is an engine as it comes, with a learner, in front of an invented shop.
func presta(t *testing.T, currency string, search map[string]any, products map[string]string) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.URL.String())
		page, ok := products[r.URL.Path]
		switch {
		case r.URL.Path == "/":
			fmt.Fprint(w, prestaHome(currency))
		case r.URL.Path == "/index.php" && r.URL.Query().Get("controller") == "search" && r.URL.Query().Get("ajax") == "1":
			if search[r.URL.Query().Get("s")] == nil {
				reply(w, prestaSearch(""))
				return
			}
			reply(w, search[r.URL.Query().Get("s")])
		case ok:
			fmt.Fprint(w, page)
		default:
			http.NotFound(w, r)
		}
	})
	l := New("", "")
	l.learner.Fetch = web
	e, err := engine.New(engine.WithSender(web), engine.WithLearner(l))
	if err != nil {
		t.Fatal(err)
	}
	got, err := detect.For(e.Rules()).Site(t.Context(), web, "shop.test")
	if err != nil || len(got) != 1 || got[0].ID != "prestashop" || !got[0].Readable {
		t.Fatalf("%+v %v", got, err)
	}
	r, err := l.Learn(t.Context(), "shop.test")
	if err != nil || r.Platform != "prestashop" || r.Check("shop.test") != nil {
		t.Fatalf("%+v %v", r, err)
	}
	return e, asked
}

func TestPrestaShopSearch(t *testing.T) {
	parallel(t)
	const image = "https://shop.test/1-large/a.jpg"
	for name, c := range map[string]struct {
		currency string
		answer   map[string]any
		want     []spec.ResultItem
		home     bool // it had to ask a page for the currency
	}{
		"the price says its currency": {"EUR", prestaSearch(`<span class="price">22,94&nbsp;€</span><span class="price">5,00 €</span>`,
			prestaFound("Linen shirt &amp; tie", "/shirts/7-21-linen-shirt.html#/1-size-s/8-color-white", "22,94\u00a0€", 22.944), prestaFound("Mug", "/3-mug.html", "5,00\u00a0€", "5")),
			[]spec.ResultItem{{Title: "Linen shirt & tie", URL: "https://shop.test/shirts/7-21-linen-shirt.html", Price: "22.94", Currency: "EUR", Description: "Made by hand", Image: image},
				{Title: "Mug", URL: "https://shop.test/3-mug.html", Price: "5", Currency: "EUR", Description: "Made by hand", Image: image}}, false},
		"a plain sign does not": {"MXN", prestaSearch(`<span class="price">$1,250.50</span>`, prestaFound("Mug", "/3-mug.html", "$1,250.50", 1250.5)),
			[]spec.ResultItem{{Title: "Mug", URL: "https://shop.test/3-mug.html", Price: "1250.5", Currency: "MXN", Description: "Made by hand", Image: image}}, true},
		"a price that the shop does not show": {"EUR", prestaSearch(`<h2>Mug</h2>`, prestaFound("Mug", "/3-mug.html", "€5.00", 5)),
			[]spec.ResultItem{{Title: "Mug", URL: "https://shop.test/3-mug.html", Currency: "EUR", Description: "Made by hand", Image: image}}, false},
		"nothing found": {"EUR", prestaSearch(""), []spec.ResultItem{}, false},
	} {
		t.Run(name, func(t *testing.T) {
			e, asked := presta(t, c.currency, map[string]any{"café & té": c.answer}, nil)
			*asked = nil
			res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "café & té"})
			if err != nil {
				t.Fatal(err)
			}
			if got := res.Data["items"].([]spec.ResultItem); !reflect.DeepEqual(got, c.want) {
				t.Errorf("%+v", got)
			}
			homes := 0
			for _, at := range *asked {
				if at == "/" {
					homes++
				}
			}
			if homes--; homes > 1 || (homes == 1) != c.home { // the learner looks at the home page once
				t.Error(*asked)
			}
		})
	}
}

func TestPrestaShopProduct(t *testing.T) {
	parallel(t)
	sold := prestaBuy[:len("<button ")] + "disabled " + prestaBuy[len("<button "):]
	e, _ := presta(t, "EUR", nil, map[string]string{
		"/shirts/7-21-linen-shirt.html":    prestaClassic(prestaPrice, prestaData(nil), prestaBuy),
		"/en/shirts/7-21-linen-shirt.html": prestaHummingbird(),
		"/7-simple.html": prestaClassic(prestaPrice, prestaData(map[string]any{"id_product_attribute": 0, "attributes": []any{}, "features": false,
			"availability": "unavailable", "price_without_reduction": 22.944}), sold),
		"/7-no-stock-kept.html": prestaClassic(prestaPrice, prestaData(map[string]any{"availability": nil}), prestaBuy),
		"/7-catalog-only.html":  prestaClassic("", prestaData(map[string]any{"availability": nil}), ""),
		"/content/4-about-us":   `<html><head><meta property="og:title" content="About us"><meta property="og:type" content="website"></head></html>`,
	})
	attributes := []spec.Attribute{{Name: "Size", Value: "S | M"}, {Name: "Color", Value: "White | Black"}, {Name: "Fabric", Value: "Linen | Cotton"}}
	chosen := spec.Variant{ID: "21", Name: "S / White", Price: "22.94", ListPrice: "28.68", Available: new(true)}
	hidden := chosen
	hidden.Price, hidden.ListPrice, hidden.Available = "", "", nil // neither a stock nor a button
	for at, want := range map[string]struct {
		v          spec.Variant
		attributes []spec.Attribute
	}{
		"/shirts/7-21-linen-shirt.html?a=1#/1-size-s": {chosen, attributes},
		"/en/shirts/7-21-linen-shirt.html":            {chosen, attributes},
		"/7-simple.html":                              {spec.Variant{ID: "7", Price: "22.94", Available: new(false)}, nil},
		"/7-no-stock-kept.html":                       {chosen, attributes},
		"/7-catalog-only.html":                        {hidden, attributes},
	} {
		res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at})
		if err != nil {
			t.Error(at, err)
			continue
		}
		p := res.Data["product"].(spec.Product)
		path, _, _ := strings.Cut(at, "?")
		if p.Name != "Linen shirt" || p.URL != "https://shop.test"+path || p.Brand != "Loom" || p.Category != "Shirts" || p.Currency != "EUR" ||
			p.Description != "Cool & light" || p.Image != "https://shop.test/7-large/shirt.jpg" || !reflect.DeepEqual(p.Variants, []spec.Variant{want.v}) {
			t.Errorf("%s: %+v", at, p)
		}
		if at != "/7-simple.html" && !reflect.DeepEqual(p.Attributes, want.attributes) {
			t.Errorf("%s: %+v", at, p.Attributes)
		}
	}
	for _, at := range []string{"/content/4-about-us", "/9-gone.html", "/", "/a/b/c/d/7-deep.html"} {
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at}); err == nil {
			t.Error("it is not a product that can be read:", at)
		}
	}
}
