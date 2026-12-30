package mapping

import (
	"testing"
	"time"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

func TestAmountsAsEachCountryWritesThem(t *testing.T) {
	for _, x := range []struct{ country, s, want string }{
		{"CO", "money(82000)", "$ 82.000"}, {"CO", "money(-82000, 'cop')", "$ -82.000"}, {"CO", "money(12.5, 'USD')", "USD 12,50"}, {"CO", "amount('$ 7.000')", "7000"},
		{"MX", "money(1234.5)", "$ 1,234.50"}, {"MX", "amount('$1,234.50')", "1234.5"}, {"MX", "money(82000, 'COP')", "COP 82,000"},
		{"DE", "money(1234.5)", "€ 1.234,50"}, {"DE", "amount('1.234,50 €')", "1234.5"}, {"BR", "amount('R$ 10,90')", "10.9"}, {"CH", "amount(\"CHF 1'200.50\")", "1200.5"},
		{"CL", "money(1999.6)", "$ 2.000"}, {"CO", "money('')", ""}, {"CO", "amount('free')", ""}, {"CO", "money(5, 'miles')", "MILES 5"},
		{"IN", "amount('Rs. 1,234')", "1234"}, {"TR", "amount('1.234,50 TL')", "1234.5"}, {"JP", "amount('1,980円')", "1980"}, {"CO", "amount('US$ 5')", "5"}, {"DE", "amount('US$ 5')", "5"}, {"KW", "amount('1.500 KWD')", "1.5"},
		{"DE", "amount('1,234.56')", "1234.56"}, {"DE", "amount('12.50')", "12.5"}, {"CO", "amount(12.5)", "12.5"}, {"CO", "amount('Room 5')", ""},
		{"DE", "plain(12.99)", "12.99"}, {"US", "plain('12.999')", "13"}, {"CO", "plain(46000.4)", "46000"}, {"CO", "plain(12.99, 'EUR')", "12.99"}, {"JP", "plain(1980.4)", "1980"}, {"KW", "plain(1.2346)", "1.235"}, {"CO", "plain(5, '')", "5"}, {"CO", "plain('')", ""},
		{"US", "minor(1299)", "12.99"}, {"US", "minor(1980, 'JPY')", "1980"}, {"US", "minor(1500, 'KWD')", "1.5"}, {"CO", "minor(8200000, 'COP')", "82000"}, {"CO", "minor(nil, 'COP')", ""},
		{"BR", "currency()", "BRL"}, {"JP", "currency()", "JPY"},
		{"US", "ampm('18:10:00')", "6:10 PM"}, {"DE", "ampm('6:10 PM')", "18:10"}, {"FR", "ampm('19h30')", "19:30"}, {"CO", "ampm('19.30')", "7:30 PM"}, {"US", "ampm('18')", ""}, {"DE", "hour('2026-01-01T07:05:00Z')", "07:05"},
	} {
		f, err := dialectOf(spec.Settings{Country: x.country}).field(x.s, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := f(Scope{}); err != nil || Text(got) != x.want {
			t.Errorf("%s: %s gave %q %v, not %q", x.country, x.s, Text(got), err, x.want)
		}
	}
}

// What a program compiles with the tools of an engine works as in that engine.
func TestToolsCompileWithTheirSettings(t *testing.T) {
	tools, err := CompileToolsFor(spec.Settings{Zone: time.FixedZone("east", 9*3600)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const day = "day('2026-01-01T20:00:00Z')"
	own, err := tools.Compile(day)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := Compile(day)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := own(Scope{})
	b, _ := plain(Scope{})
	if a != "2026-01-02" || b != "2026-01-01" {
		t.Error(a, b)
	}
	body, err := tools.CompileBody(map[string]any{"on": "{" + day + "}"})
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := body(Scope{}); err != nil || string(raw) != `{"on":"2026-01-02"}` {
		t.Error(string(raw), err)
	}
}
