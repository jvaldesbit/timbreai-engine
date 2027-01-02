package engine_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

func coach(more string) string {
	return `{"site":"coach.example","name":"Coach","category":"travel","home":"https://coach.example",` + more + `"reads":{"trips":[{"request":{"url":"https://coach.example/trips"},
		"each":["root as x"],"fields":{"id":"x.id","day":"date","departs":"ampm(x.at)","price":"amount(x.price)","free":"9"}}]}}`
}

// A price keeps its cents and says its currency: the one of the site, or the one of the country of the engine.
func TestEverySiteHasItsCurrencyAndItsNumbers(t *testing.T) {
	t.Parallel()
	for _, x := range []struct {
		country, says, price              string
		want, total, currency, hour, side string
	}{
		{"US", ``, "$12.99", "12.99", "25.98", "USD", "7:30 PM", "$ 25.98"},
		{"DE", ``, "12,99 €", "12.99", "25.98", "EUR", "19:30", "€ 25,98"},
		{"DE", `"country":"US",`, "1,234.56", "1234.56", "2469.12", "USD", "19:30", "USD 2.469,12"},
		{"DE", `"country":"US",`, "12.50", "12.5", "25", "USD", "19:30", "USD 25"},
		{"DE", `"country":"US",`, "$1,234", "1234", "2468", "USD", "19:30", "USD 2.468"},
		{"CO", ``, "$ 82.000", "82000", "164000", "COP", "7:30 PM", "$ 164.000"},
		{"CO", `"currency":"USD",`, "US$ 12,99", "12.99", "25.98", "USD", "7:30 PM", "USD 25,98"},
		{"JP", ``, "1,980円", "1980", "3960", "JPY", "19:30", "￥ 3,960"},
		{"KW", ``, "1.500 KWD", "1.5", "3", "KWD", "7:30 PM", ""},
		{"US", `"country":"KW",`, "KD 1.125", "1.125", "2.25", "KWD", "7:30 PM", "KWD 2.250"},
		{"BR", ``, "R$ 1.234,50", "1234.5", "2469", "BRL", "19:30", "R$ 2.469"},
	} {
		e, err := engine.NewForTest(engine.WithSettings(spec.Settings{Country: x.country}), engine.WithSender(pages{"https://coach.example/trips": `[{"id":"1","at":"19:30:00","price":"` + x.price + `"}]`}))
		if err != nil {
			t.Fatal(err)
		}
		if err := e.AddJSON([]byte(coach(x.says))); err != nil {
			t.Fatal(err)
		}
		res, err := e.Use(t.Context(), "coach.example", "search_trips", map[string]string{"from": "a", "to": "b", "date": "2099-01-01", "after": "19h30", "passengers": "2"})
		if err != nil {
			t.Fatal(x, err)
		}
		trips, _ := res.Data["trips"].([]any)
		if len(trips) != 1 {
			t.Fatal(x, res.Data)
		}
		if one := trips[0].(map[string]any); one["price"] != x.want || one["total"] != x.total || one["departs"] != x.hour || res.Data["currency"] != x.currency {
			t.Error(x, one, res.Data["currency"])
		}
		if side := res.Lines["en"][0].Side; x.side != "" && side != x.side {
			t.Errorf("%v is shown as %q", x, side)
		}
	}
}

func TestAPlaceThatDoesNotExist(t *testing.T) {
	t.Parallel()
	e, err := engine.NewForTest()
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{`"country":"Kuwait",`, `"country":"us",`, `"currency":"euro",`, `"currency":"QQQ",`, `"channel":"a b",`} {
		if err := e.AddJSON([]byte(coach(x))); err == nil {
			t.Error("it took", x)
		}
	}
}

const ucpAt = "https://shop.example/api/ucp/mcp"

// Shopify counts in the minor unit of each currency: 1980 yens are not 19.8, and 1500 fils are one dinar and a half.
func TestProductsSayTheirCurrency(t *testing.T) {
	t.Parallel()
	ucp := func(amount, code string) string {
		one := `{"amount":` + amount + `,"currency":"` + code + `"}`
		return `{"result":{"structuredContent":{"products":[{"title":"Tea cup","handle":"tea-cup","variants":[{"id":"gid://a/1","title":"Default Title","price":` + one + `,"availability":{"available":true}}]}]}}}`
	}
	woo := `[{"id":4,"name":"Tea cup","type":"simple","permalink":"https://shop.example/tea-cup/","is_in_stock":true,"prices":{"price":"1500","regular_price":"1500","currency_code":"KWD","currency_minor_unit":3}}]`
	vtex := `[{"productName":"Tea cup","linkText":"tea-cup","items":[{"itemId":"1","name":"One","sellers":[{"sellerId":"1","sellerDefault":true,"commertialOffer":{"Price":12.99,"AvailableQuantity":3}}]}]}]`
	nube := nubePage("Tea cup", "tiendanube", "44.9", "R$44,90", `[{"id":1,"price_number":44.9,"price_long":"R$44,90","available":true}]`)
	const onShopify, onWoo, onVTEX = "/search/suggest.json?q={query}", "/wp-json/wc/store/v1/products?search={query}", "/api/catalog_system/pub/products/search?ft={query}"
	for _, x := range []struct {
		name, search, platform, product string
		site                            pages
		country, says                   string
		price, currency                 string
	}{
		{"yens", onShopify, "", "/products/tea-cup", pages{ucpAt: ucp("1980", "JPY")}, "JP", ``, "1980", "JPY"},
		{"dinars", onShopify, "", "/products/tea-cup", pages{ucpAt: ucp("1500", "KWD")}, "US", ``, "1.5", "KWD"},
		{"pesos", onShopify, "", "/products/tea-cup", pages{ucpAt: ucp("8200000", "COP")}, "CO", ``, "82000", "COP"},
		{"euros", onShopify, "", "/products/tea-cup", pages{ucpAt: ucp("1299", "EUR")}, "DE", ``, "12.99", "EUR"},
		{"woocommerce", onWoo, "", "/tea-cup/", pages{"https://shop.example/wp-json/wc/store/v1/products?slug=tea-cup": woo}, "US", ``, "1.5", "KWD"},
		{"vtex", onVTEX, "", "/tea-cup/p", pages{"https://shop.example/api/catalog_system/pub/products/search/tea-cup/p": vtex}, "BR", ``, "12.99", "BRL"},
		{"vtex elsewhere", onVTEX, "", "/tea-cup/p", pages{"https://shop.example/api/catalog_system/pub/products/search/tea-cup/p": vtex}, "BR", `,"country":"DE"`, "12.99", "EUR"},
		{"tiendanube", "/search/?q={query}", "tiendanube", "/produtos/tea-cup/", pages{"https://shop.example/produtos/tea-cup/": nube}, "US", ``, "44.9", "BRL"},
	} {
		r := spec.Recipe{Site: "https://shop.example", Search: spec.Step{Method: "GET", URL: "https://shop.example" + x.search}, Probe: "x", Platform: x.platform}
		e, err := engine.NewForTest(engine.WithSettings(spec.Settings{Country: x.country}), engine.WithSender(x.site), engine.WithLearner(known{r, new(int)}))
		if err != nil {
			t.Fatal(err)
		}
		if err := e.AddJSON([]byte(`{"site":"shop.example","name":"Shop","category":"home","example":"cup"` + x.says + `}`)); err != nil {
			t.Fatal(err)
		}
		res, err := e.Use(t.Context(), "shop.example", spec.ToolProduct, map[string]string{"product": "https://shop.example" + x.product})
		if err != nil {
			t.Error(x.name, err)
			continue
		}
		if p := res.Data["product"].(spec.Product); p.Currency != x.currency || p.Variants[0].Price != x.price {
			t.Errorf("%s: %+v", x.name, p)
		}
	}
}

// The definition of a shop says its sales channel, for the Core and for its carts.
func TestTheChannelOfAShop(t *testing.T) {
	t.Parallel()
	ears := &ear{}
	g, err := engine.NewCoreForTest(shop.Shop{Fetch: ears})
	if err != nil {
		t.Fatal(err)
	}
	d := spec.Definition{Site: "vtex.example", Name: "V", Category: "home", Example: "cup", Currency: "EUR", Channel: "7"}
	if err := g.Load(spec.RuleFiles(), []engine.Definition{engine.Plain{Definition: d}}); err != nil {
		t.Fatal(err)
	}
	r := spec.Recipe{Site: "https://vtex.example", Search: spec.Step{Method: "GET", URL: "https://vtex.example/api/catalog_system/pub/products/search?ft={query}"}}
	g.Product = func(context.Context, spec.Recipe, string) (spec.Product, error) {
		return spec.Product{Name: "Cup", Currency: "EUR", Variants: []spec.Variant{{ID: "1", Price: "1.10", Seller: "1", Available: new(true)}}}, nil
	}
	cart, err := g.Cart(t.Context(), r, []spec.CartItem{{URL: "https://vtex.example/cup/p", Quantity: 3}})
	if err != nil || !strings.Contains(cart.URL, "sc=7") || cart.Total != "3.3" || !strings.Contains(ears.all("", "Accept-Language"), "simulation?sc=7 en-US,en") {
		t.Error(cart, err, ears.all("", "Accept-Language"))
	}
}

// Every request says the language of the people, also the ones for data.
func TestDataIsAskedInTheirLanguage(t *testing.T) {
	t.Parallel()
	ears := &ear{}
	e, err := engine.NewForTest(engine.WithSender(ears), engine.WithSettings(spec.Settings{Country: "BR", Language: "pt"}))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON([]byte(coach(``))); err != nil {
		t.Fatal(err)
	}
	_, _ = e.Use(t.Context(), "coach.example", "search_trips", map[string]string{"from": "a", "to": "b", "date": "2099-01-01"})
	if got := ears.heard[""]; len(got) == 0 || slices.ContainsFunc(got, func(r fetch.Request) bool { return r.Headers["Accept-Language"] != "pt-BR,pt" }) {
		t.Error(got)
	}
}

// The list of a category on Shopify has no currency: the shop says it apart, and without it there are prices all the same.
func TestCategoryOfShopifyWithItsCurrency(t *testing.T) {
	t.Parallel()
	const goods = "https://shop.example/collections/cups/products.json?limit=20"
	r := spec.Recipe{Site: "https://shop.example", Search: spec.Step{Method: "GET", URL: "https://shop.example/search/suggest.json?q={query}"}, Probe: "x"}
	for want, site := range map[string]pages{"EUR": {"https://shop.example/meta.json": `{"currency":"EUR"}`}, "": {}} {
		site[goods] = `{"products":[{"title":"Tea cup","handle":"tea-cup","variants":[{"available":true,"price":"12.99"}]}]}`
		e, err := engine.NewForTest(engine.WithSender(site), engine.WithLearner(known{r, new(int)}))
		if err != nil {
			t.Fatal(err)
		}
		res, err := e.Use(t.Context(), "shop.example", spec.ToolBrowse, map[string]string{"category": "cups"})
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Data["items"].([]spec.ResultItem); len(got) != 1 || got[0].Price != "12.99" || got[0].Currency != want {
			t.Errorf("%q: %+v", want, got)
		}
	}
}

// The id of a seller is for the calls to the shop. A name is only given when the shop says one, and it is not the shop itself.
func TestWhoSells(t *testing.T) {
	t.Parallel()
	item := func(id, seller, name string) string {
		return `{"itemId":"` + id + `","name":"` + id + `","sellers":[{"sellerId":"` + seller + `","sellerName":` + name + `,"sellerDefault":true,"commertialOffer":{"Price":12,"AvailableQuantity":3}}]}`
	}
	at := "https://shop.example/api/catalog_system/pub/products/search"
	asked := []fetch.Request{}
	g := coreIn(t, spec.Settings{}, town{map[string]string{at: `[{"productName":"Tea cup","linkText":"tea-cup","items":[` +
		strings.Join([]string{item("a", "1", `"Shop Inc"`), item("b", "leaf", `"Leaf & Co"`), item("c", "leaf", `"leaf"`), item("d", "20", `"4021"`), item("e", "20", `null`)}, ",") + `]}]`}, &asked})
	res, err := g.Use(t.Context(), spec.Recipe{Site: "https://shop.example", Search: spec.Step{Method: "GET", URL: at + "?ft={query}"}, Probe: "x"}, spec.ToolProduct, map[string]string{"product": "https://shop.example/tea-cup/p"})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := res.Data["product"].(spec.Product)
	got := []string{}
	for _, v := range p.Variants {
		got = append(got, v.Seller+":"+v.SellerName)
	}
	if want := []string{"1:", "leaf:Leaf & Co", "leaf:", "20:", "20:"}; !slices.Equal(got, want) {
		t.Error(got)
	}
}
