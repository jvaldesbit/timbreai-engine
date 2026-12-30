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
