package browser

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// The address of a product is asked for as it is written, whatever its depth, once and without a redirect.
func TestProductAddressesOfAnyDepth(t *testing.T) {
	for platform, pages := range map[string][2]string{
		"prestashop":  {prestaHome("EUR"), prestaClassic(prestaPrice, prestaData(nil), prestaBuy)},
		"shopware":    {shopwareHome, shopwareNew(true)},
		"bigcommerce": {bigcommerceHome, bigcommercePage("Linen shirt", `"priceCurrency": "USD", "price": "5"`, `{"sku":"X"}`, "")},
	} {
		t.Run(platform, func(t *testing.T) {
			var asked []string
			_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/" {
					fmt.Fprint(w, pages[0])
					return
				}
				asked = append(asked, r.Host+r.URL.RequestURI())
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				fmt.Fprint(w, pages[1])
			})
			l := New("", "")
			l.learner.Fetch = web
			e, err := engine.New(engine.WithSender(web), engine.WithLearner(l))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.Tools(t.Context(), "shop.test"); err != nil { // from here on, the shop is known
				t.Fatal(err)
			}
			for _, at := range []string{"/shirt-1", "/a/b/c/shirt-4", "/a/b/c/d/e/shirt-6"} {
				for _, end := range []string{"", "/"} {
					asked = nil
					res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at + end + "?from=x#top"})
					if err != nil {
						t.Error(at+end, err)
						continue
					}
					if p := res.Data["product"].(spec.Product); p.Name != "Linen shirt" {
						t.Errorf("%s: %+v", at+end, p)
					}
					if !slices.Equal(asked, []string{"shop.test" + at + end}) {
						t.Error("one product is one request, to its own address:", asked)
					}
				}
			}
			asked = nil
			for _, at := range []string{"https://other.test/a/shirt-1", "https://shop.test.other.test/shirt-1", "https://shop.test/a/../shirt-1", "https://shop.test/"} {
				if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": at}); err == nil || len(asked) != 0 {
					t.Error("it read", at, asked, err)
				}
			}
		})
	}
}
