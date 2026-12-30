package browser

import (
	"net/url"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

func TestLinksOpenInTheShop(t *testing.T) {
	ProductPages = map[string]string{"shop-b.example": "/store/product/{pid}/{slug}/{pid}/", "shop-c.example": "/productos/{slug}", "shop-d.example": "/{slug}/{pid}.html"}
	defer func() { ProductPages = map[string]string{} }()
	for _, x := range []struct{ site, answered, body, want string }{
		{"https://www.shop-a.example", "https://x-dsn.algolia.net/1/queries", `{"hits":[{"name":"TV grande","price":100,"url":"/tv/p/1"},{"name":"TV chico","price":90,"url":"/tv2/p/2"}]}`, "https://www.shop-a.example/tv/p/1"},
		{"https://www.shop-b.example", "https://www.shop-b.example/store/search?Ntt=silla", `{"results":[{"displayName":"Silla Ergonómica 95×60","productId":"510301","price":100},{"displayName":"Silla","productId":"5","price":90}]}`, "https://www.shop-b.example/store/product/510301/silla-ergonomica-95-60/510301/"},
		{"https://shop-c.example", "https://cms.shop-c.example/api/products", `{"data":[{"title":"Kit de medida","slug":"kit-ft","id":6994,"price":100},{"title":"Cable","slug":"cable","id":2,"price":90}]}`, "https://shop-c.example/productos/kit-ft"},
		{"https://www.shop-d.example", "https://api.shop-d.example/product-service/products/search", `{"hits":[{"productName":"Dolofen 500Mg Caja X 20","productId":"COCV_5","link":"https://beta1.shop-d.example/s/Site/dw/shop/v20_10/products/COCV_5","image":{"alt":"x","link":"https://beta1.shop-d.example/a.jpg"},"prices":{"price-list-col":20400,"price-club-col":14280}},{"productName":"Noxpirin","productId":"COCV_9","prices":{"price-list-col":19450,"price-sale-col":15500}}]}`, "https://www.shop-d.example/dolofen-500mg-caja-x-20/COCV_5.html"},
	} {
		at, _ := url.Parse(x.answered)
		got := readingOf(spec.Settings{Country: "CO"}).items(linksOf(spec.Recipe{Site: x.site}, at), []byte(x.body))
		if len(got) != 2 || got[0].URL != x.want {
			t.Errorf("%s: %+v", x.site, got)
		}
		if x.site == "https://www.shop-d.example" && (got[0].Price != "20400" || got[1].Price != "15500" || got[0].Image != "https://beta1.shop-d.example/a.jpg") {
			t.Errorf("prices or photo: %+v", got)
		}
	}
}
