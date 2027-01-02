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

// The pages and the answers of an invented shop, in the shapes of the two storefronts of the system: the Accelerator, which
// writes its pages on the server, and the Composable Storefront, which reads the OCC API.
const (
	sapHome = `<html><head><link rel="stylesheet" href="/_ui/responsive/theme-alpha/css/style.css"></head><body>
		<form name="newsletter" action="/en/newsletter"><input type="text" name="email"></form>
		<form name="search_form_SearchBox" method="get" action="/en/search/"><input type="text" name="text" maxlength="100"></form>` + menu + `
		<script>/*<![CDATA[*/ var ACC = { config: {} }; ACC.config.contextPath = ''; /*]]>*/</script></body></html>`

	sapCoins = `<form id="currency-form" action="/en/_s/currency" method="post"><select name="code" id="currency-selector">
		<option value="EUR">€ EUR</option><option value="USD" selected="selected">$ USD</option></select></form>`

	sapResults = sapCoins + `<ul class="product__listing product__list">
		<li class="product__list--item"><a class="product__list--thumb" href="/en/Kitchen/Blue-mug/p/M-1" title="Blue mug"><img src="/medias/mug.jpg" alt="Blue mug"></a>
			<a class="product__list--name" href="/en/Kitchen/Blue-mug/p/M-1">Blue <em>mug</em></a>
			<div class="product__list--price-panel"><div class="product__listing--price">$1,202.50</div></div><div class="product__listing--description">For coffee</div></li>
		<li class="product__list--item"><a class="product__list--thumb" href="/en/Kitchen/Set/p/M-2"><img src="https://media.test/set.jpg"></a>
			<a class="product__list--name" href="/en/Kitchen/Set/p/M-2">Set of mugs</a><div class="product__listing--price">$8.00 - $12.00</div></li></ul>`

	// Another page of the same theme: a grid.
	sapGrid = `<div class="product__listing product__grid"><div class="product-item"><a class="thumb" href="/en/p/L-1" title="Lamp"><img src="/medias/lamp.jpg"></a>
		<div class="details"><a class="name" href="/en/p/L-1">Lamp</a><div class="price">40,00 €</div></div></div></div>`

	sapTrail = `<ol class="breadcrumb"><li><a href="/en/">Home</a></li><li><a href="/en/Kitchen/c/kitchen">Kitchen</a></li><li class="active">Blue mug</li></ol>`

	// One product without variants.
	sapMug = sapCoins + sapTrail + `<div class="product-details page-title"><div class="name">Blue &amp; mug<span class="sku">ID</span><span class="code">M-1</span></div></div>
		<div class="image-gallery js-gallery"><div class="carousel image-gallery__image js-gallery-image"><div class="item"><img class="lazyOwl" data-src="/medias/mug-big.jpg" alt="x"></div></div></div>
		<div class="product-main-info"><div class="product-details"><p class="price">$1,202.50</p><div class="description">For <b>coffee</b></div></div>
		<div class="addtocart-component"><input type="text" value="1" data-max="7" data-min="1" name="pdpAddtoCartInput" id="pdpAddtoCartInput">
			<form id="addToCartForm"><input type="hidden" name="productCodePost" value="M-1"><button id="addToCartButton" type="submit" class="btn js-add-to-cart js-enable-btn" disabled="disabled">Add to bag</button></form></div></div>
		<div class="product-classifications"><div class="headline">Body</div><table class="table"><tbody><tr><td class="attrib">Material</td><td>Clay<br>Glaze</td></tr></tbody></table></div>
		<div class="carousel__item"><a href="/en/p/M-9"><div class="carousel__item--name">Another</div><div class="carousel__item--price">$1.00</div></a></div>`

	// A shirt with colors and sizes: the page opens one size. A £ is of several countries, and nothing else says the currency.
	sapShirt = `<div class="product-details page-title"><div class="name">Shirt<span class="sku">ID</span><span class="code">S-BLUE-M</span></div></div>
		<div class="product-details"><p class="price">£12.00</p></div>
		<div class="variant-section"><div class="variant-selector"><div class="variant-name">Color:<span class="variant-selected styleName"></span></div><ul class="variant-list">
			<li class="active"><a href="/en/p/S-BLUE" class="colorVariant" name="/p/S-BLUE"><img src="b.jpg" title="blue" alt="blue"></a></li>
			<li><a href="/en/p/S-RED" class="colorVariant" name="/p/S-RED"><span class="swatch_colour_a" title="red"></span></a></li></ul></div>
		<div class="variant-selector"><div class="variant-name"><label for="Size">Size:<span class="variant-selected sizeName"></span></label></div>
			<select id="Size" class="form-control variant-select" disabled="disabled"><option value="/en/p/S-BLUE">Please select a size</option>
			<option value="/en/p/S-BLUE-S">&nbsp;Size&nbsp;S, &nbsp;£11.00&nbsp;&nbsp;0</option>
			<option value="/en/p/S-BLUE-M" selected="selected">&nbsp;Size&nbsp;M, &nbsp;£12.00&nbsp;&nbsp;5</option>
			<option value="/en/p/S-BLUE-L">&nbsp;Size&nbsp;L, &nbsp;£1,012.00&nbsp;&nbsp;</option></select></div></div>
		<input type="hidden" name="productCodePost" value="S-BLUE-M"><button id="addToCartButton" type="submit" class="btn js-add-to-cart">Add to bag</button>`

	// Another theme, which only says what it sells to search engines.
	sapVase = `<h1>Vase</h1><script type="application/ld+json">{"@context":"http://schema.org","@type":"Product","sku":"V-1","name":"Vase","image":["/medias/vase.jpg"],"brand":{"@type":"Brand","name":"Invented"},
		"offers":{"@type":"Offer","price":"1980","priceCurrency":"JPY","availability":"https://schema.org/InStock"}}</script>`

	sapShell = `<!doctype html><html><head><meta name="occ-backend-base-url" content="%s"><meta name="media-backend-base-url" content="https://media.test"></head>
		<body><app-root>%s</app-root></body></html>`
	sapSites = `{"baseSites":[{"uid":"other-spa","urlPatterns":["(?i)^https?://other\\.test(/.*)?$"]},{"uid":"shop-spa","urlPatterns":["(?i)^https?://[^/]+\\.shop\\.test(/.*)?$","(?i)^https?://shop\\.test(/.*)?$"]}]}`

	sapSizes = `"baseProduct":"S","baseOptions":[{"variantType":"ApparelSizeVariantProduct","selected":{"code":"S-BLUE-M"},"options":[
			{"code":"S-BLUE-S","priceData":{"currencyIso":"GBP","value":11.0},"stock":{"stockLevel":0,"stockLevelStatus":"outOfStock"},"variantOptionQualifiers":[{"name":"Size","qualifier":"size","value":"S"},{"name":"Style","qualifier":"style","value":"blue"},{"qualifier":"thumbnail","value":"/medias/t.jpg"},{"qualifier":"rollupProperty","value":"style"}]},
			{"code":"S-BLUE-M","stock":{"stockLevelStatus":"lowStock","stockLevel":2},"variantOptionQualifiers":[{"name":"Size","qualifier":"size","value":"M"},{"name":"Style","qualifier":"style","value":"blue"}]}]},
		{"variantType":"ApparelStyleVariantProduct","options":[{"code":"S-BLUE"},{"code":"S-RED"}]}]`
	sapOccShirt = `{"code":"S-BLUE-M","name":"Shirt","summary":"Cotton","description":"<p>Made of <b>cotton</b></p>","manufacturer":"Invented","price":{"currencyIso":"GBP","value":12.5,"formattedValue":"£12.50"},
		"stock":{"stockLevel":2,"stockLevelStatus":"lowStock"},"images":[{"format":"thumbnail","imageType":"PRIMARY","url":"/medias/s.jpg"},{"format":"zoom","imageType":"PRIMARY","url":"/medias/z.jpg"}],
		"categories":[{"code":"c1","name":"Shirts"}],"classifications":[{"name":"Body","features":[{"name":"Weight","featureUnit":{"symbol":"g"},"featureValues":[{"value":"120"}]}]}],` + sapSizes + `}`
	sapOccHits = `{"products":[{"code":"S BLUE/M","name":"Blue <em>shirt</em>, 100% cotton","summary":"Cotton","price":{"currencyIso":"GBP","value":12.5},"stock":{"stockLevelStatus":"outOfStock"},"images":[{"format":"product","imageType":"PRIMARY","url":"/medias/s.jpg"}]},
		{"code":"77","name":"Camisa azul","priceRange":{"minPrice":{"currencyIso":"GBP","value":3}}}],"pagination":{"totalResults":2}}`

	// What the server of the storefront leaves in its page for the browser.
	sapState = `<script id="ng-state" type="application/json">{"cx-state":{"product":{"search":{"results":%s},"details":{"entities":{%s}}}}}</script>`
	sapKept  = `"9":{"list":{"value":{"code":"9","name":"Another"}}},"S-BLUE-M":{
		"list":{"success":true,"value":{"code":"S-BLUE-M","name":"Shirt","price":{"formattedValue":"£12.50"}}},
		"variants":{"value":{"name":"Shirt",` + sapSizes + `}},
		"details":{"value":{"code":"S-BLUE-M","description":"<p>Made of cotton</p>","price":{"currencyIso":"GBP","value":12.5},"stock":{"stockLevelStatus":"lowStock"},
			"images":{"PRIMARY":{"zoom":{"url":"https://media.test/z.jpg"}},"GALLERY":[]},"categories":[{"name":"Shirts"}]}}}`
)

// sap answers what is in pages, by path and words, and notes what it was asked.
func sap(t *testing.T, pages map[string]string) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "shop.test" {
			t.Error("it asked another host:", r.Host)
		}
		q := r.URL.Query()
		key := strings.TrimSpace(r.URL.EscapedPath() + " " + q.Get("text") + q.Get("q") + q.Get("query"))
		*asked = append(*asked, key)
		page, ok := pages[key]
		switch {
		case page == "refused":
			w.WriteHeader(http.StatusForbidden)
		case !ok:
			w.WriteHeader(http.StatusNotFound)
		default:
			w.Header().Set("Content-Type", map[bool]string{true: "application/json", false: "text/html; charset=utf-8"}[strings.HasPrefix(page, "{")])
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

func sapFound(t *testing.T, pages map[string]string, query string) ([]spec.ResultItem, []string, error) {
	t.Helper()
	e, asked := sap(t, pages)
	res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": query})
	if err != nil {
		return nil, *asked, err
	}
	return res.Data["items"].([]spec.ResultItem), *asked, nil
}

func TestSAPIsOnlyData(t *testing.T) {
	for name, home := range map[string]string{"accelerator": sapHome, "composable": fmt.Sprintf(sapShell, "https://api.shop.test", "")} {
		_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				t.Error("it asked for", r.URL)
			}
			fmt.Fprint(w, home)
		})
		l := New("", "")
		l.learner.Fetch = web
		r, err := l.Learn(t.Context(), "shop.test")
		if err != nil || r.Platform != "sap_commerce" {
			t.Errorf("%s: %+v %v", name, r, err)
		}
		got, err := detect.Site(t.Context(), web, "shop.test")
		if err != nil || len(got) == 0 || got[0].ID != "sap-commerce" || !got[0].Readable {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
}

func TestSAPSearch(t *testing.T) {
	own := fmt.Sprintf(sapShell, "https://shop.test", "")
	away := fmt.Sprintf(sapShell, "https://api.shop.test", "")
	shirts := []spec.ResultItem{
		{Title: "Blue shirt , 100% cotton", URL: "https://shop.test/product/S%20BLUE%2FM/blue-shirt-100-cotton", Price: "12.5", Currency: "GBP", Description: "Cotton", Image: "https://media.test/medias/s.jpg", Available: new(false)},
		{Title: "Camisa azul", URL: "https://shop.test/product/77/camisa-azul", Price: "3", Currency: "GBP"},
	}
	kept := strings.Replace(sapOccHits, `[{"format":"product","imageType":"PRIMARY","url":"/medias/s.jpg"}]`, `{"PRIMARY":{"product":{"url":"https://media.test/medias/s.jpg"}}}`, 1)
	for name, c := range map[string]struct {
		pages map[string]string
		query string
		want  []spec.ResultItem
		asked []string
	}{
		"data of the accelerator": {map[string]string{"/": sapHome, "/en/search/results blue  mug": `{"results":[
				{"code":"M-1","name":"Blue &amp; mug","url":"/Kitchen/Blue-mug/p/M-1","summary":"For coffee","price":{"currencyIso":"USD","value":1202.5,"formattedValue":"$1,202.50"},"stock":{"stockLevelStatus":{"code":"inStock","type":"StockLevelStatus"}},"images":[{"format":"product","imageType":"PRIMARY","url":"/medias/mug.jpg"}]},
				{"code":"M-2","name":"Set","url":"/p/M-2","price":null,"images":null}],"pagination":{"totalNumberOfResults":2}}`}, "blue: mug",
			[]spec.ResultItem{{Title: "Blue & mug", URL: "https://shop.test/Kitchen/Blue-mug/p/M-1", Price: "1202.5", Currency: "USD", Description: "For coffee", Image: "https://shop.test/medias/mug.jpg", Available: new(true)}, {Title: "Set", URL: "https://shop.test/p/M-2"}},
			[]string{"/", "/", "/robots.txt", "/en/search/results blue  mug"}},
		"nothing": {map[string]string{"/": sapHome, "/en/search/results x": `{"results":[],"pagination":{"totalNumberOfResults":0}}`}, "x", []spec.ResultItem{}, nil},
		// Some shops close that data to programs, and not the page of the search.
		"its page": {map[string]string{"/": sapHome, "/en/search mug": sapResults, "/en/search/results mug": `{"results":[]}`, "/robots.txt": "User-agent: *\nAllow: /\nDisallow: /cart\nDisallow: /en/search/\n"}, "mug", []spec.ResultItem{
			{Title: "Blue mug", URL: "https://shop.test/en/Kitchen/Blue-mug/p/M-1", Price: "1202.5", Currency: "USD", Description: "For coffee", Image: "https://shop.test/medias/mug.jpg"},
			{Title: "Set of mugs", URL: "https://shop.test/en/Kitchen/Set/p/M-2", Price: "8", Currency: "USD", Image: "https://media.test/set.jpg"}}, []string{"/", "/", "/robots.txt", "/en/search mug"}},
		"its page in a grid": {map[string]string{"/": sapHome, "/en/search lamp": sapGrid}, "lamp", []spec.ResultItem{{Title: "Lamp", URL: "https://shop.test/en/p/L-1", Price: "40", Currency: "EUR", Image: "https://shop.test/medias/lamp.jpg"}}, nil},
		"its empty page":     {map[string]string{"/": sapHome, "/en/search x": `<div class="search-empty"><div class="headline">0 items found</div></div>`}, "x", []spec.ResultItem{}, nil},
		"the API of the shop": {map[string]string{"/": own, "/occ/v2/basesites": sapSites, "/occ/v2/shop-spa/products/search shirt": sapOccHits}, "shirt", shirts,
			[]string{"/", "/", "/occ/v2/basesites", "/occ/v2/shop-spa/products/search shirt"}},
		"an API elsewhere, and pages written on the server": {map[string]string{"/": away, "/search/shirt shirt": fmt.Sprintf(sapShell, "https://api.shop.test", "") + fmt.Sprintf(sapState, kept, "")}, "shirt", shirts,
			[]string{"/", "/", "/search/shirt shirt"}},
		"nothing in the page of the server": {map[string]string{"/": away, "/search/x x": fmt.Sprintf(sapState, `{"pagination":{"totalResults":0}}`, "")}, "x", []spec.ResultItem{}, nil},
	} {
		got, asked, err := sapFound(t, c.pages, c.query)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v %v %q", name, got, err, asked)
		}
		if c.asked != nil && !reflect.DeepEqual(asked, c.asked) {
			t.Errorf("%s asked %q", name, asked)
		}
	}
	// What cannot be read is said, and is not an empty search.
	for name, pages := range map[string]map[string]string{
		"an API elsewhere, and pages written in the browser": {"/": away, "/search/x x": away},
		"a theme with other marks":                           {"/": sapHome, "/en/search x": `<div class="tile"><a href="/en/p/1">One</a></div>`},
		"no site of the API is this shop":                    {"/": own, "/occ/v2/basesites": `{"baseSites":[{"uid":"a","urlPatterns":["^https://a.test"]},{"uid":"b"}]}`, "/search/x x": own},
	} {
		if got, asked, err := sapFound(t, pages, "x"); err == nil {
			t.Errorf("%s: %+v %q", name, got, asked)
		}
	}
	if _, asked, err := sapFound(t, map[string]string{"/": sapHome, "/en/search/results x": "refused", "/en/search x": "refused"}, "x"); !spec.ErrSiteRefused.Is(err) {
		t.Error(asked, err)
	}
}

func TestSAPProduct(t *testing.T) {
	sizes := []spec.Variant{{ID: "S-BLUE-S", Name: "S / blue", Price: "11", Available: new(false)}, {ID: "S-BLUE-M", Name: "M / blue", Price: "12.5", Available: new(true)}}
	shell := fmt.Sprintf(sapShell, "https://shop.test/", "")
	for name, c := range map[string]struct {
		at    string
		pages map[string]string
		want  spec.Product
		asked int
	}{
		"one": {"/en/Kitchen/Blue-mug/p/M-1?q=x", map[string]string{"/": sapHome, "/en/Kitchen/Blue-mug/p/M-1": sapMug}, spec.Product{Name: "Blue & mug", URL: "https://shop.test/en/Kitchen/Blue-mug/p/M-1",
			Description: "For coffee", Category: "Kitchen", Image: "https://shop.test/medias/mug-big.jpg", Currency: "USD", Variants: []spec.Variant{{ID: "M-1", Price: "1202.5", Available: new(true)}},
			Attributes: []spec.Attribute{{Name: "Material", Value: "Clay Glaze"}}}, 2},
		"sizes": {"/en/p/S-BLUE-M", map[string]string{"/": sapHome, "/en/p/S-BLUE-M": sapShirt}, spec.Product{Name: "Shirt", URL: "https://shop.test/en/p/S-BLUE-M",
			Variants:   []spec.Variant{{ID: "S-BLUE-S", Name: "Size S", Price: "11", Available: new(false)}, {ID: "S-BLUE-M", Name: "Size M", Price: "12", Available: new(true)}, {ID: "S-BLUE-L", Name: "Size L", Price: "1012"}},
			Attributes: []spec.Attribute{{Name: "Color", Value: "blue | red"}}}, 2},
		"another theme": {"/p/V-1", map[string]string{"/": sapHome, "/p/V-1": sapVase}, spec.Product{Name: "Vase", URL: "https://shop.test/p/V-1", Brand: "Invented", Image: "https://shop.test/medias/vase.jpg", Currency: "JPY",
			Variants: []spec.Variant{{ID: "V-1", Price: "1980", Available: new(true)}}, Attributes: []spec.Attribute{}}, 2},
		"sold out": {"/p/V-2", map[string]string{"/": sapHome, "/p/V-2": `<div class="product-details"><div class="name">Pot<span class="sku">ID</span><span class="code">V-2</span></div><p class="price">5,00 €</p></div>
			<button type="button" class="btn js-add-to-cart outOfStock" disabled="disabled">Out of stock</button>`}, spec.Product{Name: "Pot", URL: "https://shop.test/p/V-2", Currency: "EUR",
			Variants: []spec.Variant{{ID: "V-2", Price: "5", Available: new(false)}}, Attributes: []spec.Attribute{}}, 2},
		"a page that does not say whether there is any": {"/p/V-3", map[string]string{"/": sapHome, "/p/V-3": `<script type="application/ld+json">{"@type":"Product","name":"Jar","offers":{"price":"7","priceCurrency":"EUR"}}</script>`},
			spec.Product{Name: "Jar", URL: "https://shop.test/p/V-3", Currency: "EUR", Variants: []spec.Variant{{ID: "V-3", Price: "7"}}, Attributes: []spec.Attribute{}}, 2},
		"the API of the shop": {"/product/S-BLUE-M/shirt", map[string]string{"/": shell, "/product/S-BLUE-M/shirt": shell, "/occ/v2/basesites": sapSites, "/occ/v2/shop-spa/products/S-BLUE-M": sapOccShirt},
			spec.Product{Name: "Shirt", URL: "https://shop.test/product/S-BLUE-M/shirt", Brand: "Invented", Description: "Made of cotton", Category: "Shirts", Image: "https://media.test/medias/z.jpg", Currency: "GBP",
				Variants: sizes, Attributes: []spec.Attribute{{Name: "Weight", Value: "120 g"}}}, 4},
		"the page of the server": {"/product/S-BLUE-M/shirt", map[string]string{"/": shell, "/product/S-BLUE-M/shirt": fmt.Sprintf(sapShell, "https://api.shop.test", "<h1>Shirt</h1>") + fmt.Sprintf(sapState, "{}", sapKept)},
			spec.Product{Name: "Shirt", URL: "https://shop.test/product/S-BLUE-M/shirt", Description: "Made of cotton", Category: "Shirts", Image: "https://media.test/z.jpg", Currency: "GBP", Variants: sizes, Attributes: []spec.Attribute{}}, 2},
	} {
		e, asked := sap(t, c.pages)
		res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + c.at})
		if err != nil {
			t.Error(name, err, *asked)
			continue
		}
		if got := res.Data["product"].(spec.Product); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v", name, got)
		}
		if len(*asked) != c.asked {
			t.Errorf("%s asked %q", name, *asked)
		}
	}
	e, _ := sap(t, map[string]string{"/": sapHome, "/about": sapCoins + sapTrail + `<h1>About us</h1>`, "/p/refused": "refused"})
	for at, want := range map[string]*spec.Error{"/about": spec.ErrNotFound, "/p/gone": spec.ErrNotFound, "/p/refused": spec.ErrSiteRefused} {
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at}); !want.Is(err) {
			t.Error(at, err)
		}
	}
	away := fmt.Sprintf(sapShell, "https://api.shop.test", "")
	e, asked := sap(t, map[string]string{"/": away, "/product/1/x": away})
	if res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test/product/1/x"}); err == nil {
		t.Error("nothing of it can be read:", res, *asked)
	}
}
