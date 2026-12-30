package money

import "testing"

func TestReadAsTheCountryWrites(t *testing.T) {
	for _, x := range []struct {
		country, s string
		want       float64
	}{
		{"US", "$1,234.56", 1234.56}, {"US", "US$ 5", 5}, {"US", "12.50", 12.5}, {"US", "1.234", 1.234}, {"US", "Rs. 1,234", 1234}, {"US", "5 dollars", 5}, {"US", "(5)", -1},
		{"DE", "1.234,50 €", 1234.5}, {"DE", "12,99 €", 12.99}, {"DE", "1,234.56", 1234.56}, {"DE", "12.50", 12.5}, {"DE", "12,- €", 12}, {"DE", "1,659 €", 1.659}, {"DE", "from 5 €", -1},
		{"CO", "$ 7.000", 7000}, {"CO", "$1.200.000 COP", 1200000}, {"CO", "US$ 5", 5}, {"CO", "-82.000", -82000}, {"CO", "$ -82.000", -82000}, {"CO", "$10.000 - $20.000", -1},
		{"JP", "1,980円", 1980}, {"JP", "¥1,980", 1980}, {"JP", "１，９８０円", 1980}, {"KW", "1.500 KWD", 1.5}, {"KW", "KD 1,500.250", 1500.25}, {"KW", "١٫٥٠٠ د.ك", 1.5},
		{"BR", "R$ 1.234,50", 1234.5}, {"TR", "1.234,50 TL", 1234.5}, {"FR", "1\u202f234,50 €", 1234.5}, {"FR", "1.234 €", 1234}, {"CH", "CHF 1’234.50", 1234.5}, {"CH", "1'234.–", 1234},
		{"IN", "₹1,23,456.70", 123456.7}, {"ZA", "R 1 234,50", 1234.5}, {"PE", "S/. 5.90", 5.9}, {"US", "free", -1}, {"US", "Room 5", -1}, {"US", "", -1},
	} {
		if v, ok := Of(x.country, "").Read(x.s); ok != (x.want != -1) || ok && v != x.want {
			t.Errorf("%s: %q gave %v %v, not %v", x.country, x.s, v, ok, x.want)
		}
	}
}

func TestDigits(t *testing.T) {
	p := Of("US", "")
	for code, want := range map[string][2]int{"": {2, 2}, "EUR": {2, 2}, "JPY": {0, 0}, "KWD": {3, 3}, "COP": {0, 2}, "CLP": {0, 0}, "nothing": {2, 2}} {
		if got := [2]int{p.Digits(code), p.Minor(code)}; got != want {
			t.Error(code, got, want)
		}
	}
	for code := range marks.Minor {
		if !Known(code) && code != "UYW" { // x/text does not have it yet
			t.Error("there is no", code)
		}
	}
	for w, code := range marks.Words {
		if code != "" && !Known(code) {
			t.Error(w, code)
		}
	}
	if Of("DE", "USD").Code() != "USD" || Of("DE", "").Code() != "EUR" || Of("AQ", "").Code() != "" || Known("usd") || Known("XXX") {
		t.Error("the currency of a place")
	}
}

func TestPricesOfPagesNobodyDescribed(t *testing.T) {
	for _, x := range []struct {
		country, s, code string
		want             float64
	}{
		{"US", "12,99 €", "EUR", 12.99}, {"US", "Lamp 12,99 € 3 colours", "EUR", 12.99}, {"US", "12,99 € 15,99 €", "EUR", 12.99}, {"US", "3 $ 12.50", "", 12.5}, {"CO", "4.8 $ 12.000", "", 12000},
		{"US", "Cola $2 500 ml", "", 2}, {"US", "Kettle 1.500 KWD", "KWD", 1.5}, {"US", "Kettle 1,500 KWD", "KWD", 1500}, {"US", "Datte 12,500 TND", "TND", 12.5}, {"DE", "Pfanne 1 234,50 €", "EUR", 1234.5},
		{"US", "Tee US$5 a cup", "USD", 5}, {"US", "Camiseta R$ 44,90 2x", "BRL", 44.9}, {"JP", "茶碗 1,980円から", "JPY", 1980}, {"US", "Mug 5.00 USD", "USD", 5}, {"US", "Mug $5.00 CAD", "CAD", 5},
		{"US", "Pack of 12", "", -1}, {"US", "Cable 10 ft", "", -1},
	} {
		p := Of(x.country, "")
		got, ok := p.InText(x.s, false)
		if !ok {
			got, ok = p.InText(x.s, true)
		}
		v, _ := p.Amount(got, "")
		if ok != (x.want != -1) || ok && (v != x.want || got.Code != x.code) {
			t.Errorf("%s: %q gave %v %q %v, not %v %q", x.country, x.s, v, got.Code, ok, x.want, x.code)
		}
	}
}

func TestUnits(t *testing.T) {
	for _, x := range []struct {
		amount, code string
		want         int64
		ok           bool
	}{{"12.99", "EUR", 1299, true}, {"19.9", "USD", 1990, true}, {"89900", "COP", 8990000, true}, {"1980", "JPY", 1980, true}, {"1.5", "KWD", 1500, true}, {"0", "EUR", 0, true}, {"1.005", "USD", 100, true},
		{"12", "", 0, false}, {"12", "$", 0, false}, {"", "EUR", 0, false}, {"-1", "EUR", 0, false}, {"NaN", "EUR", 0, false}, {"1e300", "EUR", 0, false}, {"12,5", "EUR", 0, false}} {
		if got, ok := Units(x.amount, x.code); got != x.want || ok != x.ok {
			t.Errorf("%s %s: %d %v", x.amount, x.code, got, ok)
		}
	}
}
