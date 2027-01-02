package browser

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// The home page of an invented shop, with the head that the document of FastStore writes in every page (vtex/faststore, MIT:
// packages/core/src/pages/_document.tsx).
const fastStoreHome = `<!DOCTYPE html><html dir="ltr" lang="es"><head><link rel="preconnect" href="https://inventedshop.vtexassets.com"/><meta name="storefront" content="fast_store"/></head><body class="theme">` +
	menu + `<script id="__NEXT_DATA__" type="application/json">{"props":{},"page":"/"}</script></body></html>`

func fastStoreEngine(t *testing.T) (*engine.Engine, *[]string) {
	t.Helper()
	goods := func(titles ...string) []any {
		out := []any{}
		for i, name := range titles {
			sku := func(id, size string, price, stock int) map[string]any {
				return map[string]any{"itemId": id, "name": size, "images": []any{map[string]any{"imageUrl": "https://inventedshop.vtexassets.com/" + id + ".jpg"}}, "sellers": []any{map[string]any{
					"sellerId": "1", "sellerName": "Invented shop", "sellerDefault": true, "commertialOffer": map[string]any{"Price": price, "ListPrice": price, "AvailableQuantity": stock}}}}
			}
			link := strings.ReplaceAll(name, " ", "-")
			out = append(out, map[string]any{"productName": name, "linkText": link, "link": "https://shop.test/" + link + "/p",
				"items": []any{sku(fmt.Sprint(100+i), "S", 45000, 0), sku(fmt.Sprint(200+i), "M", 47000, 3)}})
		}
		return out
	}
	asked := &[]string{}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.URL.RequestURI())
		q := r.URL.Query()
		switch at := r.URL.Path; {
		case r.Method != http.MethodGet || at == "/api/graphql":
			t.Error("only its catalog is asked:", r.Method, r.URL)
		case at == "/":
			fmt.Fprint(w, fastStoreHome)
		case at == "/api/catalog_system/pub/products/search" && q.Get("ft") != "":
			titles := []string{}
			for _, x := range find(q.Get("ft")) {
				titles = append(titles, x["productName"].(string))
			}
			reply(w, goods(titles...))
		case at == "/api/catalog_system/pub/products/search/Camisa-blanca/p":
			reply(w, goods("Camisa blanca"))
		case at == "/api/catalog_system/pub/products/search/mesa-2024/p":
			reply(w, goods("mesa 2024"))
		case strings.HasPrefix(at, "/api/catalog_system/pub/products/search"):
			reply(w, []any{})
		default: // the application of the shop knows no other address of the system
			w.WriteHeader(http.StatusNotFound)
		}
	})
	l := New("", "")
	l.learner.Fetch = web
	e, err := engine.New(engine.WithSender(web), engine.WithLearner(l), engine.WithSettings(spec.Settings{Country: "CO"}))
	if err != nil {
		t.Fatal(err)
	}
	return e, asked
}

// A shop window made with FastStore is a VTEX shop: it says so in its pages and the catalog answers in its own host.
func TestFastStoreIsReadAsVTEX(t *testing.T) {
	for name, page := range map[string]string{"whole": fastStoreHome, "only its mark": `<meta name="storefront" content="fast_store"/>`} {
		if got := detect.Page(nil, []byte(page), nil); len(got) == 0 || got[0].ID != "vtex" || !got[0].Readable {
			t.Errorf("%s: %+v", name, got)
		}
	}
	e, asked := fastStoreEngine(t)
	res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "camisa"})
	if err != nil {
		t.Fatal(err, *asked)
	}
	if got := res.Data["items"].([]spec.ResultItem); len(got) != 3 || got[0].Price == "" || !strings.HasPrefix(got[0].URL, "https://shop.test/") {
		t.Errorf("%+v", got)
	}
}

// Its own links end in the id of a variant, which the catalog does not know as part of the address of a product.
func TestFastStoreProductByItsOwnLink(t *testing.T) {
	const catalog = "/api/catalog_system/pub/products/search"
	for at, want := range map[string]struct {
		name  string
		asked []string
	}{
		"/Camisa-blanca-200/p":   {"Camisa blanca", []string{catalog + "/Camisa-blanca-200/p", catalog + "/Camisa-blanca/p"}},
		"/Camisa-blanca-7-100/p": {"", []string{catalog + "/Camisa-blanca-7-100/p", catalog + "/Camisa-blanca-7/p"}},
		"/Camisa-blanca/p":       {"Camisa blanca", []string{catalog + "/Camisa-blanca/p"}},
		"/mesa-2024/p":           {"mesa 2024", []string{catalog + "/mesa-2024/p"}},                      // a number of its own
		"/Otra-cosa-200/p":       {"", []string{catalog + "/Otra-cosa-200/p", catalog + "/Otra-cosa/p"}}, // the variant is of another product
		"/Camisa-roja-999/p":     {"", []string{catalog + "/Camisa-roja-999/p", catalog + "/Camisa-roja/p"}},
		"/Camisa-roja/p":         {"", []string{catalog + "/Camisa-roja/p"}},
	} {
		e, asked := fastStoreEngine(t)
		if _, err := e.Tools(t.Context(), "shop.test"); err != nil { // it is learned
			t.Fatal(err)
		}
		*asked = nil
		res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at})
		if !slices.Equal(*asked, want.asked) {
			t.Error(at, *asked)
		}
		if want.name == "" {
			if !spec.ErrNotFound.Is(err) {
				t.Error(at, res, err)
			}
			continue
		}
		if err != nil {
			t.Error(at, err)
			continue
		}
		if p := res.Data["product"].(spec.Product); p.Name != want.name || len(p.Variants) != 2 || p.URL != "https://shop.test/"+strings.ReplaceAll(want.name, " ", "-")+"/p" ||
			*p.Variants[0].Available || !*p.Variants[1].Available || p.Variants[1].Price != "47000" {
			t.Errorf("%s: %+v", at, p)
		}
	}
}
