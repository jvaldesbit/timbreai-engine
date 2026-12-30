package mapping

import (
	"strings"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

func answer(t *testing.T, s string, sc Scope) any {
	t.Helper()
	f, _, err := dialectOf(spec.Settings{}).expression(s, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	v, err := f(sc)
	if err != nil {
		t.Fatal(s, err)
	}
	return v
}

func TestMentionsInEveryScript(t *testing.T) {
	for _, x := range []struct {
		in, asked string
		want      bool
	}{
		{"東京 店", "大阪", false}, {"東京大阪店", "大阪", true}, {"東京タワー", "タワー", true}, {"駅前", "駅", true}, {"駅前", "店", false},
		{"iPhone15ケース", "iphone ケース", true}, {"コーヒー 500ml", "コーヒー500ml", true}, {"飲料水500ml", "500ml", true},
		{"13月", "3月", false}, {"2026年3月", "3月", true}, {"ガラス", "ｶﾞﾗｽ", true}, {"カラス", "ガラス", false},
		{"北京烤鸭", "烤鸭", true}, {"北京烤鸭", "上海", false},
		{"서울강남점", "강남", true}, {"서울 본점", "부산", false}, {"LG전자", "전자", true},
		{"Санкт-Петербург", "Москва", false}, {"г. Москва, центр", "МОСКВА", true}, {"Орёл", "орел", true}, {"Магазин в центре", "в центре", true},
		{"Дом книги", "ТВ", false}, {"ТВ и радио", "ТВ", true},
		{"Αθήνα", "ΑΘΗΝΑ", true}, {"Θεσσαλονίκη", "Αθήνα", false}, {"οδός Ερμού", "ΟΔΟΣ", true},
		{"فرع القاهرة", "الاسكندرية", false}, {"فرع الإسكندرية", "الاسكندرية", true}, {"\u200fمُحَمَّد", "محمد", true},
		{"סניף תל אביב", "חיפה", false}, {"סניף תל־אביב", "תל אביב", true}, {"שָׁלוֹם", "שלום", true},
		{"दिल्ली शाखा", "मुंबई", false}, {"दिल्ली शाखा", "दिल्ली", true}, {"घर", "जल", false},
		{"สาขากรุงเทพ", "เชียงใหม่", false}, {"สาขากรุงเทพ", "กรุงเทพ", true}, {"ป่า", "ป้า", false},
		{"Łódź Centrum", "Lodz", true}, {"Lodz", "łódź", true}, {"Hauptstraße 5", "Hauptstrasse", true}, {"HAUPTSTRASSE", "hauptstraße", true},
		{"Iğdır", "IGDIR", true}, {"ISPARTA", "ısparta", true}, {"İstanbul", "istanbul", true}, {"ıhlamur çayı", "IHLAMUR", true},
		// Latin text, as always.
		{"Cafetería La Ñapa", "cafe", true}, {"Cafetería", "teria", false}, {"Bogotá", "de la", true}, {"Bogotá", "", true}, {"Bogotá", "TV", true}, {"Bogotá", "medellin", false},
	} {
		if got := answer(t, "mentions(a, b)", Scope{"a": x.in, "b": x.asked}); got != x.want {
			t.Errorf("mentions(%q, %q) = %v", x.in, x.asked, got)
		}
	}
	for _, x := range []struct {
		f, in, asked string
		want         bool
	}{
		{"mentionsAll", "Sala 3D", "2D", false}, {"mentionsAll", "Зал 2", "3", false}, {"mentionsAll", "2階", "2", true},
		{"mentionsWhole", "papaya", "papa", false}, {"mentionsWhole", "papa criolla", "papa", true}, {"mentionsWhole", "Картофельный", "картофель", false},
		{"mentionsWhole", "新じゃがいも", "じゃがいも", true}, {"mentionsWhole", "玉ねぎ", "じゃがいも", false},
	} {
		if got := answer(t, x.f+"(a, b)", Scope{"a": x.in, "b": x.asked}); got != x.want {
			t.Errorf("%s(%q, %q) = %v", x.f, x.in, x.asked, got)
		}
	}
}

func TestSlugInEveryScript(t *testing.T) {
	for in, want := range map[string]string{
		"Río Azul 1ª ½ – ¡Sí!": "rio-azul-1-si", "Silla 95×60": "silla-95-60", "¿?": "",
		"大阪 店舗": "大阪-店舗", "Новый дом": "новый-дом", "Łódź": "lodz", "Hauptstraße 5": "hauptstrasse-5", "서울 본점": "서울-본점",
		"हिन्दी में": "हिन्दी-में", "تل أبيب": "تل-ابيب", "İstanbul Kapı": "istanbul-kapi",
	} {
		if got := answer(t, "slug(a)", Scope{"a": in}); got != want {
			t.Errorf("slug(%q) = %q, not %q", in, got, want)
		}
	}
	if got := answer(t, "singular(a)", Scope{"a": "Papas Pastusas Tomates 大根"}); got != "papa pastusa tomat 大根" {
		t.Errorf("%q", got)
	}
	if got := answer(t, "cut(a, 3)", Scope{"a": "ที่นี่"}); got != "ที่" {
		t.Errorf("%q", got)
	}
}

// Two characters are a whole name in Japanese, and too little to search with in Latin letters.
func TestShortQuestions(t *testing.T) {
	names := map[string][]string{"procedures": {"list", "name", "procedure"}, "cinema": {"movies", "title", "movie"}}
	tried := 0
	for _, set := range spec.Toolsets() {
		n := names[set.Kind]
		for _, steps := range set.Blocks {
			for _, step := range steps {
				if n == nil || !strings.Contains(step.Let, "mentions(") || !strings.Contains(step.Let, "asked."+n[2]+" matches") {
					continue
				}
				f, _, err := dialectOf(spec.Settings{}).expression(step.Let, []string{n[0], "asked", "exact"})
				if err != nil {
					t.Fatal(err)
				}
				for asked, want := range map[string]int{"旅券": 1, "免許": 0, "ab": 0, "abc": 1} {
					rows := []any{map[string]any{n[1]: "旅券の申請"}, map[string]any{n[1]: "abcd"}}
					v, err := f(Scope{n[0]: rows, "asked": map[string]any{n[2]: asked}, "exact": []any{}})
					if err != nil || len(list(v)) != want {
						t.Errorf("%s %q: %v %v", set.Kind, asked, v, err)
					}
				}
				tried++
			}
		}
	}
	if tried != 2 {
		t.Error("the steps to try have moved:", tried)
	}
}
