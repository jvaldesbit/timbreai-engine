package engine_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// byHost is a learner that already knows how each of these shops is asked.
type byHost map[string]spec.Recipe

func (b byHost) Learn(_ context.Context, site string) (spec.Recipe, error) {
	return b[strings.TrimPrefix(site, "https://")], nil
}

func (b byHost) Search(context.Context, string, spec.Recipe, string) (spec.ActionResult, error) {
	return spec.ActionResult{}, errors.New("its platform reads it")
}

// On every platform, a shop that says nothing of its stock has neither a yes nor a no: a no is only for what it says is sold out.
func TestEveryPlatformTellsSilenceFromSoldOut(t *testing.T) {
	thing := func(name string) string {
		return `<script type="application/ld+json">{"@type":"Product","name":"Cup","` + name + `":{"@type":"Offer","price":"5","priceCurrency":"USD"STOCK}}</script>`
	}
	ld := [3]string{`,"availability":"https://schema.org/InStock"`, `,"availability":"http://schema.org/OutOfStock"`, ``}
	flag := func(key string) [3]string { return [3]string{`,"` + key + `":true`, `,"` + key + `":false`, ``} }
	warmup := func(product string) string {
		return `<script type="application/json" id="wix-warmup-data">{"appsWarmupData":{"1380b703-ce81-ff05-f115-39571d94dfcd":{"productPage_USD_cup":{"catalog":{"product":` + product + `}}}}}</script>`
	}
	magento := `{"data":{"products":{"items":[{"name":"Cup","sku":"c","url_key":"cup","price_range":{"minimum_price":{"final_price":{"value":5,"currency":"USD"}}}STOCK}]}}}`
	magentoStock := [3]string{`,"stock_status":"IN_STOCK"`, `,"stock_status":"OUT_OF_STOCK"`, ``}
	vtex := `[{"productName":"Cup","linkText":"cup","items":[{"itemId":"1","name":"One","sellers":[{"sellerId":"1","sellerDefault":true,"commertialOffer":{"Price":5STOCK}}]}]}]`
	vtexStock := [3]string{`,"AvailableQuantity":2`, `,"AvailableQuantity":0`, ``}
	rpc := func(data string) string {
		text, _ := json.Marshal(data)
		return `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":` + string(text) + `}]}}`
	}
	jumpseller := func(more string) string {
		return `<meta property="og:type" content="product"><meta property="og:title" content="Cup"><meta property="og:id" content="1"><meta property="product:price:amount" content="5">` + more
	}
	opencart := `<div id="content"><h1>Cup</h1><ul class="list-unstyled"><li>Product Code: C</li>STOCK</ul><ul class="list-unstyled"><li><h2>$5</h2></li></ul><div id="product"><input type="hidden" name="product_id" value="1"></div></div>`
	nube := `<meta property="og:title" content="Cup"><div id="single-product" data-variants='[{"id":1,"price_number":5STOCK}]'></div>`
	shops, learned := pages{}, byHost{}
	e, err := engine.New(engine.WithSender(shops), engine.WithLearner(learned))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for name, c := range map[string]struct {
		platform, tool, given, asked, answer string
		stock                                [3]string // in stock, sold out, and nothing
	}{
		"bigcommerce data": {"bigcommerce", spec.ToolProduct, "/cup/", "/cup/", `<meta property="og:title" content="Cup"><script>var BCData = {"product_attributes":{"sku":"c"STOCK}};</script>`, flag("instock")},
		"bigcommerce page": {"bigcommerce", spec.ToolProduct, "/cup/", "/cup/", `<meta property="og:type" content="product">` + thing("offers"), ld},
		"ecwid":            {"ecwid", spec.ToolProduct, "/products/cup", "/products/cup", thing("offers"), ld},
		"squarespace data": {"squarespace", spec.ToolProduct, "/p/cup", "/p/cup", `<script type="application/ld+json">{"@type":"Product","name":"Cup"}</script><script>Static.SQUARESPACE_CONTEXT = {"product":{"productType":1,"variants":[{"id":"v","price":{"decimalValue":"5","currencyCode":"USD"}STOCK}]}};</script>`, [3]string{`,"stock":{"quantity":2}`, `,"stock":{"quantity":0}`, ``}},
		"squarespace page": {"squarespace", spec.ToolProduct, "/p/cup", "/p/cup", thing("offers"), ld},
		"wix":              {"wix", spec.ToolProduct, "/product-page/cup", "/product-page/cup", warmup(`{"id":"p","name":"Cup","currency":"USD","price":5STOCK}`), flag("isInStock")},
		"wix variants": {"wix", spec.ToolProduct, "/product-page/cup", "/product-page/cup", warmup(`{"id":"p","name":"Cup","currency":"USD","isInStock":true,"price":5,"productItems":[{"id":"v","price":5,"optionsSelections":[1]STOCK}]}`),
			[3]string{`,"inventory":{"status":"in_stock"}`, `,"inventory":{"status":"out_of_stock"}`, ``}},
		"wix page":           {"wix", spec.ToolProduct, "/product-page/cup", "/product-page/cup", `<script type="application/json" id="wix-warmup-data">{"appsWarmupData":{}}</script>` + thing("Offers"), [3]string{`,"Availability":"https://schema.org/InStock"`, `,"Availability":"https://schema.org/OutOfStock"`, ``}},
		"magento":            {"magento", spec.ToolProduct, "/cup.html", "/graphql", magento, magentoStock},
		"magento variants":   {"magento", spec.ToolProduct, "/cup.html", "/graphql", `{"data":{"products":{"items":[{"name":"Cup","url_key":"cup","variants":[{"attributes":[],"product":{"sku":"v"STOCK}}]}]}}}`, magentoStock},
		"magento category":   {"magento", spec.ToolBrowse, "3", "/graphql", magento, magentoStock},
		"shopify":            {"shopify", spec.ToolProduct, "/products/cup", "/api/ucp/mcp", `{"result":{"structuredContent":{"products":[{"title":"Cup","handle":"cup","variants":[{"id":"a/1","title":"One","price":{"amount":500,"currency":"USD"}STOCK}]}]}}}`, [3]string{`,"availability":{"available":true}`, `,"availability":{"available":false}`, ``}},
		"shopify collection": {"shopify", spec.ToolBrowse, "cups", "/collections/cups/products.json?limit=20", `{"products":[{"title":"Cup","handle":"cup","variants":[{"price":"5","available":false},{"price":"5"STOCK}]}]}`, flag("available")},
		"tiendanube":         {"tiendanube", spec.ToolProduct, "/productos/cup/", "/productos/cup/", nube, flag("available")},
		"tiendanube search": {"tiendanube", spec.ToolSearch, "cup", "/search/?q=cup", `<div data-product-type="list" data-product-id="1"><div data-variants='[{"id":1,"price_number":5STOCK}]'></div><a href="https://quiet.example/productos/cup/" title="Cup">Cup</a></div>`,
			flag("available")},
		"jumpseller":        {"jumpseller", spec.ToolProduct, "/cup", "/api/mcp", rpc(`{"product":{"id":"a/1","name":"Cup","permalink":"cup","price":5,"currency":"USD"STOCK}}`), flag("stock_available")},
		"jumpseller search": {"jumpseller", spec.ToolSearch, "cup", "/api/mcp", rpc(`[{"product":{"id":"a/1","name":"Cup","permalink":"cup","price":5,"currency":"USD"STOCK}}]`), flag("stock_available")},
		"jumpseller page":   {"jumpseller", spec.ToolProduct, "/cup", "/cup", jumpseller(`STOCK`), [3]string{`<meta property="product:availability" content="instock">`, `<meta property="product:availability" content="oos">`, ``}},
		"jumpseller kinds": {"jumpseller", spec.ToolProduct, "/cup", "/cup", jumpseller(`<script type="application/json" class="product-json">[{"variant":{"id":7,"product_id":1STOCK},"price":5,"status":"available"}]</script>`),
			[3]string{`,"stock":3`, `,"stock":0`, ``}},
		"prestashop":       {"prestashop", spec.ToolProduct, "/1-cup.html", "/1-cup.html", `<meta property="og:title" content="Cup"><div data-product='{"id_product":1,"name":"Cup"STOCK}'></div>`, [3]string{`,"availability":"available"`, `,"availability":"unavailable"`, `,"availability":null`}},
		"prestashop page":  {"prestashop", spec.ToolProduct, "/1-cup.html", "/1-cup.html", `<div data-product='{"id_product":1,"name":"Cup"}'></div><form id="add-to-cart-or-refresh">STOCK</form>`, [3]string{`<button data-button-action="add-to-cart">`, `<button data-button-action="add-to-cart" disabled>`, ``}},
		"opencart":         {"opencart", spec.ToolProduct, "/cup", "/index.php?route=product/product&_route_=cup", opencart, [3]string{`<li>Availability: In Stock</li>`, `<li>Availability: Out Of Stock</li>`, ``}},
		"opencart number":  {"opencart", spec.ToolProduct, "/cup", "/index.php?route=product/product&_route_=cup", opencart, [3]string{`<li>Availability: 4</li>`, `<li>Availability: 0</li>`, `<li>Availability: Pre-Order</li>`}},
		"opencart Spanish": {"opencart", spec.ToolProduct, "/cup", "/index.php?route=product/product&_route_=cup", opencart, [3]string{`<li>Disponibilidad: Disponible</li>`, `<li>Disponibilidad: No disponible</li>`, `<li>Disponibilidad: Uno disponible pronto</li>`}},
		"opencart Turkish": {"opencart", spec.ToolProduct, "/cup", "/index.php?route=product/product&_route_=cup", opencart, [3]string{`<li>Stok: Stokta var</li>`, `<li>Stok: Stokta yok</li>`, `<li>Stok: 3 gün</li>`}},
		"vtex":             {"vtex", spec.ToolProduct, "/cup/p", "/api/catalog_system/pub/products/search/cup/p", vtex, vtexStock},
		"vtex category":    {"vtex", spec.ToolBrowse, "9", "/api/catalog_system/pub/products/search?fq=C%3A%2F9%2F&_from=0&_to=11", vtex, vtexStock},
		"woocommerce":      {"woocommerce", spec.ToolProduct, "/product/cup/", "/wp-json/wc/store/v1/products?slug=cup", `[{"id":1,"type":"simple","name":"Cup","permalink":"https://quiet.example/product/cup/","prices":{"price":"500","regular_price":"500","currency_code":"USD","currency_minor_unit":2}STOCK}]`, flag("is_in_stock")},
	} {
		for i, want := range []string{"true", "false", "null"} {
			stock := c.stock[i]
			if strings.Contains(c.answer, `\"name\"`) { // it is a text with JSON
				stock = strings.ReplaceAll(stock, `"`, `\"`)
			}
			n++
			host := fmt.Sprintf("quiet%d.example", n) // one each, so that no answer is remembered
			at := "https://" + host
			learned[host] = spec.Recipe{Site: at, Search: spec.Step{Method: "GET", URL: at + "/search/?q={query}"}, Probe: "-", Platform: c.platform}
			shops[at+c.asked] = strings.ReplaceAll(strings.Replace(c.answer, "STOCK", stock, 1), "https://quiet.example", at)
			in := map[string]string{"query": c.given}
			switch c.tool {
			case spec.ToolProduct:
				in = map[string]string{"product": at + c.given}
			case spec.ToolBrowse:
				in = map[string]string{"category": c.given}
			}
			res, err := e.Use(t.Context(), host, c.tool, in)
			if err != nil {
				t.Errorf("%s, %s: %v", name, want, err)
				continue
			}
			raw, _ := json.Marshal(res.Data)
			var got struct {
				Items   []struct{ Available json.RawMessage }
				Product struct {
					Variants []struct{ Available json.RawMessage }
				}
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			list := append(got.Items, got.Product.Variants...)
			if len(list) != 1 || cmp.Or(string(list[0].Available), "null") != want { // an item that is not told leaves it out
				t.Errorf("%s: it says %s where the shop says %s", name, raw, want)
			}
		}
	}
}
