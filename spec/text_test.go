package spec

import "testing"

func TestFoldInEveryScript(t *testing.T) {
	for in, want := range map[string]string{
		"Río AZUL Ñandú":                 "rio azul nandu",
		"1ª línea, 20 m²":                "1ª linea, 20 m²", // these signs stay as they were
		"Łódź":                           "lodz",
		"Hauptstraße STRAẞE":             "hauptstrasse strasse",
		"Ærø Œuvre":                      "aero oeuvre",
		"IĞDIR Iğdır İzmir":              "igdir igdir izmir",
		"Tiếng Việt Đà Nẵng":             "tieng viet da nang",
		"o\ufb01cina":                    "oficina",
		"cam\u00adión":                   "camion",
		"ＡＢＣ　１２３":                        "abc 123",
		"ｶﾞﾗｽ ガラス":                       "ガラス ガラス",
		"か\u3099":                        "が",
		"が か":                            "が か",
		"\u1109\u1165\u110b\u116e\u11af": "서울", // written in pieces
		"МОСКВА Пётр за́мок":             "москва петр замок",
		"Йошкар Київ":                    "йошкар київ",
		"ΑΘΉΝΑ οδός ΟΔΌΣ":                "αθηνα οδοσ οδοσ",
		"مُحَمَّد أحمد كـتاب":            "محمد احمد كتاب",
		"مسؤول ۵۰ ٥٠":                    "مسؤول 50 50",
		"שָׁלוֹם \u200fשלום\u200e":       "שלום שלום",
		"हिन्दी में ५":                   "हिन्दी में 5",
		"ที่นี่ ๑๒":                      "ที่นี่ 12",
		"❤\ufe0f":                        "❤",
	} {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, not %q", in, got, want)
		}
		if got := Fold(want); got != want {
			t.Errorf("folding %q again gave %q", want, got)
		}
	}
	if Fold("ป่า") == Fold("ป้า") || Fold("की") == Fold("कु") {
		t.Error("two words became the same")
	}
}

func TestCutKeepsLettersWhole(t *testing.T) {
	for _, x := range []struct {
		in   string
		n    int
		want string
	}{
		{"camión", 5, "camió"}, {"camio\u0301n", 5, "cami"}, {"大阪の店", 2, "大阪"}, {"हिन्दी", 1, ""}, {"नहिं", 2, "न"}, {"ที่นี่", 3, "ที่"},
		{"a👩\u200d💻", 2, "a"}, {"abc", 9, "abc"}, {"abc", 0, ""},
	} {
		got := Cut(x.in, x.n)
		if x.want == "" && x.n > 0 { // a single letter longer than the room: what fits of it
			x.want = string([]rune(x.in)[:x.n])
		}
		if got != x.want {
			t.Errorf("Cut(%q, %d) = %q, not %q", x.in, x.n, got, x.want)
		}
	}
	if got := Truncate("uno dos", 4); got != "uno" {
		t.Errorf("%q", got)
	}
}
