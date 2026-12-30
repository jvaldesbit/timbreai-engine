package browser

import "testing"

func TestAmount(t *testing.T) {
	for in, want := range map[string]string{
		"349.900":           "349900",
		"1.199.900":         "1199900",
		"21990":             "21990",
		"$ 349,900":         "349900",
		"$349.900 COP":      "349900",
		"45000.00":          "45000",
		"1.200,50":          "1200.5",
		"1,200.50":          "1200.5",
		"12,50":             "12.5",
		"0.999":             "0.999",
		"$10.000 - $20.000": "$10.000 - $20.000",
		"Consultar":         "Consultar",
	} {
		if got, _ := amount(in, "", "CO"); got != want {
			t.Errorf("amount(%q) = %q, want %q", in, got, want)
		}
	}
}
