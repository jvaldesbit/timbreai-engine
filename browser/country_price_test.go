package browser

import (
	"net/url"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

func TestPriceByCountryInCents(t *testing.T) {
	ProductPages = map[string]string{"shop-p.example": "/product/{slug}/{pid}"}
	defer func() { ProductPages = map[string]string{} }()
	base, _ := url.Parse("https://www.shop-p.example/api/br_discovery/getProductsByKeyword")
	got := readingOf(spec.Settings{Country: "CO"}).items(base, []byte(`{"response":{"docs":[{"title":"White rice 10 kg","price":0,"price_CO":11990000,"fractionDigits":2,"currency":"COP","slug":"white-rice-26219","pid":"26219"},{"title":"Brown rice","price":0,"price_CO":4290050,"fractionDigits":2,"slug":"a b","pid":"7"}]}}`))
	if len(got) != 2 || got[0].Price != "119900" || got[0].URL != "https://www.shop-p.example/product/white-rice-26219/26219" {
		t.Fatalf("%+v", got)
	}
	if got[1].Price != "42900.5" || got[1].URL != "" {
		t.Errorf("%+v", got[1])
	}
}
