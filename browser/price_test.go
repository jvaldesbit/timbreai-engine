package browser

import (
	"net/url"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// The prices of a shop nobody described, as an engine of each country reads them.
func TestPricesWithTheirCurrency(t *testing.T) {
	base, _ := url.Parse("https://shop.example/search")
	card := func(price string) string {
		return `<main><div><a href="/p/blue-tea-cup" title="Blue tea cup"></a><span>` + price + `</span></div></main>`
	}
	for _, x := range []struct{ country, body, price, currency string }{
		{"DE", card("12,99 €"), "12.99", "EUR"}, {"US", card("$12.99"), "12.99", ""}, {"CO", card("$ 349.900"), "349900", ""}, {"US", card("12.99 USD"), "12.99", "USD"},
		{"JP", card("1,980円"), "1980", "JPY"}, {"BR", card("R$ 44,90"), "44.9", "BRL"}, {"KW", card("1.500 KWD"), "1.5", "KWD"}, {"FR", card("1 234,50 €"), "1234.5", "EUR"}, {"CH", card("CHF 1’234.50"), "1234.5", "CHF"},
		{"US", card("sold out"), "", ""},
		{"KW", `[{"title":"Blue tea cup","price":"1.500"}]`, "1.5", ""},
		{"US", `[{"title":"Blue tea cup","price":"1.500","currency":"KWD"}]`, "1.5", "KWD"},
		{"US", `[{"title":"Blue tea cup","offers":{"price":"1 234,50 €"}}]`, "1234.5", "EUR"},
		{"CH", `[{"title":"Blue tea cup","price":"1’234.50"}]`, "1234.5", ""},
		{"US", `[{"title":"Blue tea cup","offers":{"price":"12.900","priceCurrency":"CLP"}}]`, "12900", "CLP"},
		{"US", `[{"title":"Blue tea cup","price":10.917}]`, "10.917", ""}, {"CO", `[{"title":"Blue tea cup","price":349.999}]`, "349999", ""},
		{"US", `[{"title":"Blue tea cup","price":1125,"fractionDigits":3,"currency":"KWD"}]`, "1.125", "KWD"},
	} {
		got := readingOf(spec.Settings{Country: x.country}).items(base, []byte(x.body))
		if len(got) != 1 || got[0].Price != x.price || got[0].Currency != x.currency {
			t.Errorf("%s: %s gave %+v", x.country, x.body, got)
		}
	}
}
