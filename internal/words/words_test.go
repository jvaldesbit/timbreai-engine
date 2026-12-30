package words

import (
	"slices"
	"testing"
)

func TestOf(t *testing.T) {
	for in, want := range map[string][]string{
		"Calle 5ª, m² ¡Ñandú!": {"calle", "5", "m", "nandu"},
		"iPhone15ケース":          {"iphone15", "ケース"},
		"コーヒー500ml":            {"コーヒー", "500ml"},
		"3月の大阪、京都":             {"3月の大阪", "京都"},
		"店舗/住所":                {"店舗", "住所"},
		"Привет, мир":          {"привет", "мир"},
		"हिन्दी में":           {"हिन्दी", "में"},
		"★":                    nil,
	} {
		if got := Of(in); !slices.Equal(got, want) {
			t.Errorf("Of(%q) = %q, not %q", in, got, want)
		}
	}
}
