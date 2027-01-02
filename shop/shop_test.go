package shop_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// shops answers from memory as a shop of each platform would.
type shops struct{ old bool } // old: a WooCommerce shop before version 10, which has no cart links

func (s shops) Send(_ context.Context, r fetch.Request, _ http.CookieJar) (*fetch.Response, error) {
	u, _ := url.Parse(r.URL)
	at, status, body := u, 200, ""
	const cup = `{"id":4,"name":"Cup &amp; plate","type":"simple","permalink":"https://woo.example/cup/","is_in_stock":true,"prices":{"price":"1050","currency_minor_unit":2}}`
	const shirt = `{"id":5,"name":"Shirt","type":"variable","permalink":"https://woo.example/shirt/","variations":[{"id":6,"attributes":[{"name":"Size","value":""}]}]}`
	switch q := u.Query(); {
	case u.Path == "/api/checkout/pub/orderForms/simulation" && q.Has("sc"): // dearer than its search says
		body = `{"items":[{"id":"table","sellingPrice":12000}],"totals":[{"id":"Items","value":24000},{"id":"Discounts","value":-1000},{"id":"Shipping","value":99}]}`
	case q.Get("slug") == "cup":
		body = "[" + cup + "]"
	case q.Get("slug") == "broken":
		body = strings.NewReplacer(`"id":4`, `"id":9`, "Cup &amp; plate", "Broken").Replace("[" + cup + "]")
	case q.Get("slug") == "shirt":
		body = "[" + shirt + "]"
	case q.Get("parent") == "5":
		body = `[{"id":6,"type":"variation","permalink":"https://woo.example/shirt/","is_in_stock":true,"prices":{"price":"20"}}]`
	case u.Path == "/wp-json/wc/store/v1/products":
		body = "[]"
	case u.Path == "/checkout-link/":
		if !s.old && !strings.Contains(u.RawQuery, "9:") {
			at, _ = url.Parse("https://woo.example/checkout/?session=1")
		}
	case u.Path == "/away":
		at, _ = url.Parse("https://elsewhere.example/")
	default:
		status = 404
	}
	return &fetch.Response{URL: at, Status: status, Header: http.Header{}, Body: []byte(body)}, nil
}

func recipe(host, path string) spec.Recipe {
	return spec.Recipe{Site: "https://" + host, Search: spec.Step{Method: "GET", URL: "https://" + host + path}}
}

var (
	onVTEX        = recipe("vtex.example", "/api/catalog_system/pub/products/search?ft={query}")
	onShopify     = recipe("shopify.example", "/search/suggest.json?q={query}")
	onWooCommerce = recipe("woo.example", "/wp-json/wc/store/v1/products?search={query}")
	onNothing     = recipe("other.example", "/find?q={query}")
)

// open sells a table, a chair that is sold out, and nothing else.
func open(s shops) shop.Shop {
	return shop.Shop{Fetch: s, Settings: spec.Settings{Country: "CO"}, Product: func(_ context.Context, _ spec.Recipe, at string) (spec.Product, error) {
		name := at[strings.LastIndex(at, "/")+1:]
		if name != "table" && name != "chair" {
			return spec.Product{}, spec.ErrNotFound
		}
		return spec.Product{Name: name, Variants: []spec.Variant{{ID: name, Name: "Red", Price: "100", Seller: "1", Available: new(name == "table")}}}, nil
	}}
}

func TestPlatforms(t *testing.T) {
	for want, x := range map[shop.Platform]struct {
		r     spec.Recipe
		tools string
	}{
		shop.VTEX:        {onVTEX, "find_stores estimate_delivery make_cart_link"},
		shop.Shopify:     {onShopify, "make_cart_link"},
		shop.WooCommerce: {onWooCommerce, "make_cart_link"},
		"":               {onNothing, ""},
	} {
		if got := shop.PlatformOf(x.r); got != want {
			t.Errorf("%q instead of %q", got, want)
		}
		if got := strings.Join(open(shops{}).Offers(x.r), " "); got != x.tools {
			t.Errorf("%s offers %s", want, got)
		}
	}
	nowhere := open(shops{})
	nowhere.Settings.Cities = []spec.City{}
	if got := nowhere.Offers(onVTEX); strings.Join(got, " ") != "estimate_delivery make_cart_link" {
		t.Error("without cities it looks for stores near one:", got)
	}
	away := onShopify
	away.Site = "https://another.example"
	if got := shop.PlatformOf(away); got != "" {
		t.Error("a search that lives in another site is not of this one:", got)
	}
}

func items(host string, names ...string) (out []spec.CartItem) {
	for _, n := range names {
		out = append(out, spec.CartItem{URL: "https://" + host + "/" + n, Quantity: 2})
	}
	return out
}

func TestCartLinks(t *testing.T) {
	for _, x := range []struct {
		name    string
		r       spec.Recipe
		list    []spec.CartItem
		want    string
		total   string
		missing string
	}{
		{"vtex", onVTEX, items("vtex.example", "table", "chair", "lamp"), "https://vtex.example/checkout/cart/add?qty=2&redirect=true&sc=1&seller=1&sku=table", "230", "sold out, not found"},
		{"shopify", onShopify, items("shopify.example", "table"), "https://shopify.example/cart/add?id=table&quantity=2&return_to=/cart", "200", ""},
		{"shopify, two", onShopify, items("shopify.example", "table", "table"), "https://shopify.example/cart/table:2,table:2?storefront=true", "400", ""},
		{"woocommerce", onWooCommerce, items("woo.example", "cup", "shirt", "broken"), "https://woo.example/checkout-link/?products=4:2", "21", "the person has to choose its options on its page, the shop did not add it"},
	} {
		cart, err := open(shops{}).Cart(t.Context(), x.r, x.list)
		var why []string
		for _, m := range cart.Missing {
			why = append(why, m.Reason)
		}
		if err != nil || cart.URL != x.want || cart.Total != x.total || strings.Join(why, ", ") != x.missing {
			t.Errorf("%s: %+v %v", x.name, cart, err)
		}
	}
	if _, err := open(shops{}).Cart(t.Context(), onNothing, items("other.example", "table")); !spec.ErrToolMissing.Is(err) {
		t.Error(err)
	}
	if _, err := open(shops{}).Cart(t.Context(), onVTEX, items("vtex.example", "chair")); !spec.ErrSoldOut.Is(err) {
		t.Error(err)
	}
}

// A shop without cart links still takes one product, at an address of its own page; CartLink tells that it has none.
func TestCartOfAnOldShop(t *testing.T) {
	s, list := open(shops{old: true}), items("woo.example", "cup")
	cart, err := s.Cart(t.Context(), onWooCommerce, list)
	if err != nil || cart.URL != "https://woo.example/cup/?add-to-cart=4&quantity=2" || cart.Total != "21" || cart.Lines[0].Name != "Cup & plate" {
		t.Errorf("%+v %v", cart, err)
	}
	if _, err := s.CartLink(t.Context(), onWooCommerce, list); !spec.ErrActionFailed.Is(err) {
		t.Error(err)
	}
}

// What a program needs to fill a cart its own way.
func TestFindAndHost(t *testing.T) {
	found, missing, err := open(shops{}).Find(t.Context(), onVTEX, items("vtex.example", "table", "chair"))
	if err != nil || len(found) != 1 || found[0].ID != "table" || found[0].Seller != "1" || found[0].Quantity != 2 || found[0].URL != "https://vtex.example/table" || len(missing) != 1 {
		t.Errorf("%+v %+v %v", found, missing, err)
	}
	if _, _, err := open(shops{}).Find(t.Context(), onNothing, nil); !spec.ErrToolMissing.Is(err) {
		t.Error(err)
	}
	name, _, _ := shop.At(onVTEX)
	h := shop.Host{Fetch: shops{}, Name: name}
	if res, err := h.Send(t.Context(), fetch.Request{Method: "GET", URL: h.At("/nothing")}, nil); err != nil || res.Status != 404 {
		t.Error(res, err)
	}
	if _, err := h.Send(t.Context(), fetch.Request{Method: "GET", URL: h.At("/away")}, nil); !spec.ErrActionFailed.Is(err) {
		t.Error("it took the answer of another site", err)
	}
}

// Three times 1.10 is 3.3, in the currency that the product says.
func TestTotalsHaveTheDecimalsOfTheirCurrency(t *testing.T) {
	for _, x := range []struct{ price, currency, country, want string }{
		{"1.10", "EUR", "DE", "3.3"}, {"1.10", "", "US", "3.3"}, {"0.335", "KWD", "US", "1.005"}, {"0.335", "", "KW", "1.005"}, {"1980", "JPY", "JP", "5940"}, {"82000", "COP", "CO", "246000"}, {"14.90", "BRL", "BR", "44.7"},
	} {
		s := shop.Shop{Fetch: shops{}, Settings: spec.Settings{Country: x.country}, Product: func(context.Context, spec.Recipe, string) (spec.Product, error) {
			return spec.Product{Name: "Cup", Currency: x.currency, Variants: []spec.Variant{{ID: "1", Price: x.price, Available: new(true)}}}, nil
		}}
		cart, err := s.Cart(t.Context(), onShopify, []spec.CartItem{{URL: "https://shopify.example/cup", Quantity: 1}, {URL: "https://shopify.example/cup", Quantity: 1}, {URL: "https://shopify.example/cup", Quantity: 1}})
		if err != nil || cart.Total != x.want || cart.Currency != x.currency {
			t.Errorf("%v: %+v %v", x, cart, err)
		}
	}
}

// The recipe of a shop can say its sales channel.
func TestSalesChannel(t *testing.T) {
	r := onVTEX
	r.Channel = "3"
	cart, err := open(shops{}).Cart(t.Context(), r, items("vtex.example", "table"))
	if err != nil || !strings.Contains(cart.URL, "&sc=3&") {
		t.Error(cart, err)
	}
}

// What the engine says of a cart is in the language of its settings, or of the call, with the plural of each one.
func TestCartsAreExplainedInTheLanguageOfTheEngine(t *testing.T) {
	s := open(shops{})
	s.Settings.Language = "es"
	for lang, want := range map[string][2]string{
		"":   {"1 producto quedó por fuera: mira missing.", "agotado"},
		"pt": {"1 produto ficou de fora: veja missing.", "esgotado"},
		"en": {"1 product was left out: see missing.", "sold out"},
	} {
		ctx := spec.WithLanguage(t.Context(), lang)
		_, missing, err := s.Find(ctx, onVTEX, items("vtex.example", "table", "chair"))
		if err != nil || len(missing) != 1 || missing[0].Reason != want[1] {
			t.Error(lang, missing, err)
		}
		res, err := s.CartLink(ctx, onVTEX, items("vtex.example", "table", "chair"))
		if err != nil || !strings.HasSuffix(res.Message, want[0]) {
			t.Error(lang, res.Message, err)
		}
	}
	_, err := s.Cart(t.Context(), onVTEX, items("vtex.example", "chair"))
	if !spec.ErrSoldOut.Is(err) || !strings.Contains(err.Error(), "Ese producto está agotado.") {
		t.Error(err)
	}
}
