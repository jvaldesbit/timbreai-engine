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

// The pages of an invented shop, with the marks that the default storefront of Shopware 6 writes.
const (
	shopwareHome = `<link rel="stylesheet" href="https://shop.test/theme/0a1b/css/all.css"><script src="https://shop.test/bundles/storefront/x.js"></script>
		<script>window.router = {'frontend.cart.offcanvas': '/checkout/offcanvas'}; window.salesChannelId = '0198';</script>
		<form action="/search" method="get"><input type="search" name="search"></form>` + menu

	// What the page recommends says nothing of what was asked.
	shopwareSlider = `<div class="product-slider-item"><div class="card product-box box-standard"><a href="https://shop.test/Other/SW9" class="product-name">Other</a>
		<span class="product-price">1,00 €</span><form class="buy-widget"><button class="btn btn-buy">Add</button></form></div></div>`
)

// shopwareCard is a product of a listing. Since 6.6 a card says its id; before, it says nothing of itself.
func shopwareCard(id, at, name, options, prices string) string {
	data := ""
	if id != "" {
		data = ` data-product-information="{&quot;id&quot;:&quot;` + id + `&quot;}"`
	}
	return `<div class="cms-listing-col"><div class="card product-box box-minimal"` + data + `><div class="card-body">
		<a href="` + at + `" class="product-image-link is-standard"><img src="https://shop.test/media/` + name + `.jpg" class="product-image is-standard"></a>
		<a href="` + at + `" title="` + name + `" class="product-name stretched-link"> ` + name + ` </a>
		<div class="product-variant-characteristics"><div class="product-variant-characteristics-text">` + options + `</div></div>
		<div class="product-description">Made by hand</div>
		<div class="product-price-info"><p class="product-price-unit"><span class="price-unit-reference">(99,00 €* / 1 kg)</span></p><div class="product-price-wrapper">
		<div class="product-cheapest-price"></div>` + prices + `</div></div></div></div></div>`
}

func shopwareListing(cards ...string) string {
	return shopwareHome + `<meta property="og:type" content="website"><div class="cms-page search-page"><div class="cms-element-product-listing"><div class="row cms-listing-row">` +
		strings.Join(cards, "") + `</div></div></div>` + shopwareSlider
}

func shopwareMetas(amount, code string) string {
	return shopwareHome + `<meta property="og:type" content="product"><meta property="og:url" content="https://shop.test/Linen-shirt/SW10.1"><meta property="og:title" content="Linen shirt | Shop">
		<meta property="og:description" content="Cool"><meta property="og:image" content="https://shop.test/media/shirt.jpg"><meta property="product:brand" content="Loom">
		<meta property="product:price:amount" content="` + amount + `"><meta property="product:price:currency" content="` + code + `">
		<ol class="breadcrumb"><li><a class="breadcrumb-link"><span class="breadcrumb-title">Clothes</span></a></li><li><a class="breadcrumb-link is-active"><span class="breadcrumb-title">Shirts</span></a></li></ol>
		<h1 class="product-detail-name"> Linen shirt </h1>`
}

const (
	shopwareForm = `<form id="productDetailPageBuyProductForm" class="buy-widget"><input type="hidden" name="lineItems[0a11][id]" value="0a11"><input type="hidden" name="lineItems[0a11][referencedId]" value="0a11">
		<button class="btn btn-primary btn-buy">Add</button></form>`
	shopwareMore = `<div class="product-detail-description-text"><p>Cool &amp; <b>light</b></p></div><table class="product-detail-properties-table"><tr class="properties-row"><th class="properties-label">Fabric:</th>
		<td class="properties-value"><span>Linen, Cotton</span></td></tr></table>` + shopwareSlider
)

// shopwareRadio is an option to choose with a button, and the one that is chosen.
func shopwareRadio(id, name, more string) string {
	return `<input type="radio" name="c" value="` + id + `" class="product-detail-configurator-option-input btn-check" id="c-` + id + `"` + more + `>
		<label class="product-detail-configurator-option-label is-display-text" title="` + name + `" for="c-` + id + `">` + name + `</label>`
}

// shopwareNew is a product page of 6.7: with the microdata, or without it when the shop turned JSON-LD on.
func shopwareNew(microdata bool) string {
	price := ""
	if microdata {
		price = `<meta itemprop="price" content="1234.56">`
	}
	return shopwareMetas("1234.56", "EUR") + `<div class="product-detail-buy js-magnifier-zoom-image-container">` + price + `<p class="product-detail-price with-list-price with-regulation-price">1.234,56 €</p>
		<span class="list-price-badge">&#37;</span><span class="product-detail-list-price-wrapper">RRP <span>1.500,00 €</span><span class="list-price-percentage">(18% saved)</span></span>
		<span class="product-detail-list-price-wrapper"><span class="regulation-price">previously 1.400,00 €</span></span>
		<fieldset class="product-detail-configurator-group mb-3"><legend class="product-detail-configurator-group-title fs-5"><span class="visually-hidden">Select&nbsp;</span>Color</legend>` +
		shopwareRadio("1", "White", ` checked="checked"`) + shopwareRadio("2", "Black", "") + `</fieldset>
		<div class="product-detail-configurator-group mb-3"><label class="product-detail-configurator-group-title" for="s">Size<span class="visually-hidden">&nbsp;auswählen</span></label>
		<select id="s" name="s" class="form-select"><option value="3">S</option><option value="4" selected="selected">M</option><option value="5" title="Cannot be combined">L (Not available)</option></select></div>` +
		shopwareForm + `<span class="product-detail-ordernumber">SW10.1</span></div>` + shopwareMore
}

// shopwareTiers is a page whose price depends on how many are bought. Its metas say the last one, which nobody pays for a single unit.
func shopwareTiers(microdata string) string {
	return shopwareMetas("8", "EUR") + `<div class="product-detail-buy"><table class="table product-block-prices-grid"><tbody class="product-block-prices-body">
		<tr class="product-block-prices-row"><th class="product-block-prices-cell product-block-prices-cell-thin">` + microdata + `To 9</th><td class="product-block-prices-cell"><div> 1.010,50 €* </div></td>
		<td class="product-block-prices-cell product-block-prices-cell-thin">5,00 €* / 1 l</td></tr>
		<tr class="product-block-prices-row"><th class="product-block-prices-cell">From 10</th><td class="product-block-prices-cell"><div>8,00 €*</div></td></tr></tbody></table>` +
		shopwareForm + `</div>` + shopwareSlider
}

func shopwareEngine(t *testing.T, country string, found map[string]string, products map[string]string) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.URL.RequestURI())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page, ok := products[r.URL.Path]
		switch {
		case r.URL.Path == "/":
			fmt.Fprint(w, shopwareHome)
		case r.URL.Path == "/search" && found[r.URL.Query().Get("search")] == "moved":
			http.Redirect(w, r, "/Linen-shirt/SW10.1", http.StatusFound)
		case r.URL.Path == "/search":
			fmt.Fprint(w, found[r.URL.Query().Get("search")])
		case r.URL.Path == "/refused/1":
			w.WriteHeader(http.StatusForbidden)
		case ok:
			fmt.Fprint(w, page)
		default:
			http.NotFound(w, r)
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
func TestShopwareIsOnlyData(t *testing.T) {
	parallel(t)
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Error("it asked for", r.URL)
		}
		fmt.Fprint(w, shopwareHome)
	})
	l := New("", "")
	l.learner.Fetch = web
	r, err := l.Learn(t.Context(), "shop.test")
	if err != nil || r.Platform != "shopware" || r.Search.URL != "https://shop.test/search?search={query}" {
		t.Errorf("%+v %v", r, err)
	}
	got, err := detect.Site(t.Context(), web, "shop.test")
	if err != nil || len(got) != 1 || got[0].ID != "shopware" || !got[0].Readable {
		t.Errorf("%+v %v", got, err)
	}
}

func TestShopwareSearch(t *testing.T) {
	parallel(t)
	const image = "https://shop.test/media/Shirt.jpg"
	item := func(at, price, code string) spec.ResultItem {
		return spec.ResultItem{Title: "Shirt", URL: "https://shop.test" + at, Price: price, Currency: code, Description: "Made by hand", Image: image}
	}
	card := func(at, price string) string {
		return shopwareCard("", "https://shop.test"+at, "Shirt", "", `<span class="product-price"> `+price+` </span>`)
	}
	// A theme can make a link of the whole card.
	linked := `<a href="https://shop.test/Shirt/SW9" class="card product-box box-image"><img src="https://shop.test/media/Shirt.jpg" class="product-image"><div class="product-name">Shirt</div>
		<p class="product-description">Made by hand</p><span class="product-price with-list-price"> 19,50 € <span class="list-price"><span class="list-price-price">39,00 €</span></span></span></a>`
	white := item("/Shirt/SW1.1", "1234.56", "EUR")
	white.Description = "Color: White Made by hand"
	black := item("/Shirt/SW1.2", "1234.56", "EUR")
	black.Description = "Color: Black Made by hand"
	found := map[string]string{
		"hemd & café": shopwareListing(
			shopwareCard("1", "https://shop.test/Shirt/SW1.1?search=hemd", "Shirt", `Color: <span class="product-variant-characteristics-option">White</span>`, `<span class="visually-hidden product-price-label">Sale price:</span>
				<span class="product-price with-list-price">1.234,56 €* <span class="list-price"><span class="visually-hidden list-price-label">Regular price:</span><span class="list-price-price">1.500,00 €*</span><span class="list-price-percentage">(18% saved)</span></span></span>
				<span class="product-price with-regulation-price"><br><span class="regulation-price">previously 1.400,00 €*</span></span>`),
			shopwareCard("2", "https://shop.test/Shirt/SW1.2", "Shirt", `Color: <span class="product-variant-characteristics-option">Black</span>`, `From <span class="product-price"> 1.234,56&nbsp;€* </span>`)),
		"old": shopwareListing(card("/Shirt/SW1", "12,90 €*"), card("/Shirt/SW2", "CHF 1’234.50"), card("/Shirt/SW3", "£1,234.50"), card("/Shirt/SW4", "1.500 €"),
			card("/Shirt/SW5", "$1,234.50"), card("/Shirt/SW6", "1 234,50 zł"), card("/Shirt/SW7", "Price on request"), card("/Shirt/SW8", `<span class="visually-hidden">Unit price</span> 1.999,00 €`), card("/Shirt/SW9", "2 for 5,00 €")),
		"linked":  shopwareListing(linked),
		"nothing": shopwareListing(`<div class="cms-listing-col col-12"><div class="alert">No products found.</div></div>`),
		"SW10.1":  "moved",
	}
	for q, want := range map[string][]spec.ResultItem{
		"hemd & café": {white, black},
		"old": {item("/Shirt/SW1", "12.9", "EUR"), item("/Shirt/SW2", "1234.5", "CHF"), item("/Shirt/SW3", "1234.5", ""), item("/Shirt/SW4", "1500", "EUR"),
			item("/Shirt/SW5", "1234.5", ""), item("/Shirt/SW6", "1234.5", "PLN"), item("/Shirt/SW7", "", ""), item("/Shirt/SW8", "1999", "EUR"), item("/Shirt/SW9", "", "")},
		"linked":  {item("/Shirt/SW9", "19.5", "EUR")},
		"nothing": {},
		// The number of a product opens its page, and the ones that it recommends are not results.
		"SW10.1": {{Title: "Linen shirt | Shop", URL: "https://shop.test/Linen-shirt/SW10.1", Price: "1234.56", Currency: "EUR", Description: "Cool", Image: "https://shop.test/media/shirt.jpg"}},
	} {
		for _, country := range []string{"US", "DE"} {
			e, asked := shopwareEngine(t, country, found, map[string]string{"/Linen-shirt/SW10.1": shopwareNew(true)})
			res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": q})
			if err != nil {
				t.Error(q, err)
				continue
			}
			if got := res.Data["items"].([]spec.ResultItem); !reflect.DeepEqual(got, want) {
				t.Errorf("%s in %s: %+v", q, country, got)
			}
			if q != "SW10.1" && len(*asked) != 2 { // its home page, to know it, and the search
				t.Error("one search is one request:", *asked)
			}
		}
	}
}

func TestShopwareProduct(t *testing.T) {
	parallel(t)
	sold := strings.Replace(shopwareForm, `<button class="btn btn-primary btn-buy">Add</button>`, "", 1)
	pages := map[string]string{
		"/Linen-shirt/SW10.1":    shopwareNew(true),
		"/de/Linen-shirt/SW10.1": shopwareNew(false),
		// A shop can end its addresses with a slash. Before 6.7, the name of a group is alone in its title.
		"/fr/Linen-shirt/SW10.1/": strings.NewReplacer(`<span class="visually-hidden">Select&nbsp;</span>`, "", `<span class="visually-hidden">&nbsp;auswählen</span>`, "").Replace(shopwareNew(true)),
		"/detail/0a11":            shopwareTiers(`<meta itemprop="priceCurrency" content="EUR"><meta itemprop="price" content="1010.5">`),
		"/tiers":                  shopwareTiers(""),
		"/Plain/SW11": shopwareMetas("9.9", "CHF") + `<div class="product-detail-buy"><meta itemprop="price" content="9.9"><meta itemprop="productID" content="0b22"><p class="product-detail-price">CHF 9.90</p>` +
			strings.ReplaceAll(sold, "input", "i") + `<span class="product-detail-ordernumber" itemprop="sku">SW11</span></div>` + shopwareSlider,
		"/Contact": shopwareHome + `<meta property="og:type" content="website"><meta property="og:title" content="Contact">`,
	}
	full := spec.Product{Name: "Linen shirt", URL: "https://shop.test/Linen-shirt/SW10.1", Brand: "Loom", Description: "Cool & light", Category: "Shirts", Image: "https://shop.test/media/shirt.jpg", Currency: "EUR",
		Variants:   []spec.Variant{{ID: "0a11", Name: "White / M", Price: "1234.56", ListPrice: "1500", Available: new(true)}},
		Attributes: []spec.Attribute{{Name: "Color", Value: "White | Black"}, {Name: "Size", Value: "S | M | L"}, {Name: "Fabric", Value: "Linen, Cotton"}}}
	tiers, plain := full, full
	tiers.Description, tiers.Attributes, tiers.Variants = "Cool", []spec.Attribute{}, []spec.Variant{{ID: "0a11", Price: "1010.5", Available: new(true)}}
	plain.Description, plain.Attributes, plain.Currency, plain.Variants = "Cool", []spec.Attribute{}, "CHF", []spec.Variant{{ID: "0b22", Price: "9.9", Available: new(false)}}
	e, asked := shopwareEngine(t, "US", nil, pages)
	for at, want := range map[string]spec.Product{
		"/Linen-shirt/SW10.1?utm_source=x#top": full, "/de/Linen-shirt/SW10.1": full, "/detail/0a11": tiers, "/tiers": tiers, "/fr/Linen-shirt/SW10.1/": full, "/Plain/SW11": plain,
	} {
		*asked = nil
		res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at})
		if err != nil {
			t.Error(at, err)
			continue
		}
		if got := res.Data["product"].(spec.Product); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", at, got)
		}
		if n := strings.Count(strings.Join(*asked, " ")+" ", "/ "); len(*asked)-n > 1 {
			t.Error("one product is one request:", *asked)
		}
	}
	for at, want := range map[string]*spec.Error{"/Contact": spec.ErrNotFound, "/gone/1": spec.ErrNotFound, "/refused/1": spec.ErrSiteRefused} {
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at}); !want.Is(err) {
			t.Error(at, err)
		}
	}
}
