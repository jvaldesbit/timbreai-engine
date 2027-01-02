package scan

import "testing"

func TestNamesOfColumnsInEveryScript(t *testing.T) {
	t.Parallel()
	w := writer{page: &Page{hints: DefaultHints()}}
	for name, want := range map[string]string{
		"店舗/住所": "店舗住所", "Filiale/Anschrift": "filialeanschrift", "Адрес магазина": "адресмагазина", "Straße": "strasse", "Dirección": "direccion",
		"العنوان": "العنوان", "כתובת": "כתובת", "पता": "पता", "ที่อยู่": "ที่อยู่", "주소": "주소", "node.offers.price": "offers.price", "価格 (円)": "価格円",
	} {
		if got := w.plainNames(Field{Name: name}, false)[0]; got != want {
			t.Errorf("%q is %q, not %q", name, got, want)
		}
	}
	if got := w.plainNames(Field{Name: "価格 (円)"}, true); len(got) != 2 || got[1] != "価格" {
		t.Error(got)
	}
}
