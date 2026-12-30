package charset

import (
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/net/html/charset"
)

func in(t testing.TB, label, s string) []byte {
	t.Helper()
	e, _ := charset.Lookup(label)
	out, err := e.NewEncoder().String(s)
	if err != nil || strings.Contains(out, "&#") {
		t.Fatalf("%s cannot write %q: %v", label, s, err)
	}
	return []byte(out)
}

func TestText(t *testing.T) {
	far := "<html><head><title>靴下</title><!--" + strings.Repeat("x", 3000) + "-->"
	for name, x := range map[string]struct {
		header   string
		raw      []byte
		want     string
		declared string
	}{
		"header":              {"text/html; charset=Shift_JIS", in(t, "shift_jis", "<p>メンズ靴下 表示"), "<p>メンズ靴下 表示", "shift_jis"},
		"header in quotes":    {`text/html;Charset="EUC-KR"`, in(t, "euc-kr", "<p>운동화"), "<p>운동화", "euc-kr"},
		"twice in the header": {"text/html; charset=gbk; charset=utf-8", in(t, "gbk", "<p>运动鞋"), "<p>运动鞋", "gbk"},
		"no media type":       {"; charset=gbk", in(t, "gbk", "<p>运动鞋"), "<p>运动鞋", "gbk"},
		"meta":                {"text/html", in(t, "gbk", `<meta charset="GB2312"><p>运动鞋`), `<meta charset="GB2312"><p>运动鞋`, "gbk"},
		"meta of before": {"text/html", in(t, "windows-1251", `<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=windows-1251">обувь`),
			`<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=windows-1251">обувь`, "windows-1251"},
		"meta without its pragma":   {"text/html", []byte(`<meta name="x" content="charset=windows-1251">café`), `<meta name="x" content="charset=windows-1251">café`, ""},
		"meta in a comment":         {"text/html", []byte("<!--<meta charset=shift_jis>-->café"), "<!--<meta charset=shift_jis>-->café", ""},
		"meta in a script":          {"text/html", []byte("<script>'<meta charset=shift_jis>'</script>café"), "<script>'<meta charset=shift_jis>'</script>café", ""},
		"meta that comes late":      {"text/html", in(t, "shift_jis", far+"<meta charset=shift_jis>"), far + "<meta charset=shift_jis>", "shift_jis"},
		"meta in the body":          {"text/html", []byte(strings.Repeat("x", 2000) + "<body>café<meta charset=shift_jis>"), strings.Repeat("x", 2000) + "<body>café<meta charset=shift_jis>", ""},
		"meta that says utf-16":     {"text/html", []byte("<meta charset=utf-16>café"), "<meta charset=utf-16>café", "utf-8"},
		"xml":                       {"text/xml", in(t, "iso-8859-1", `<?xml version="1.0" encoding="ISO-8859-1"?><a>niño`), `<?xml version="1.0" encoding="ISO-8859-1"?><a>niño`, "windows-1252"},
		"latin1 is windows-1252":    {"text/html; charset=ISO-8859-1", []byte("<p>\x93caf\xe9\x94 5 \x80"), "<p>“café” 5 €", "windows-1252"},
		"utf-16 with its mark":      {"text/html", []byte("\xff\xfe<\x00p\x00>\x00\x74\x97"), "<p>靴", "utf-16le"},
		"the other utf-16":          {"text/html; charset=utf-8", []byte("\xfe\xff\x00<\x00p\x00>\x97\x74"), "<p>靴", "utf-16be"},
		"the mark beats the rest":   {"text/html; charset=shift_jis", []byte("\xef\xbb\xbf<p>café"), "<p>café", "utf-8"},
		"the header beats meta":     {"text/html; charset=utf-8", []byte("<meta charset=shift_jis>靴下"), "<meta charset=shift_jis>靴下", "utf-8"},
		"unknown header, then meta": {"text/html; charset=none", in(t, "euc-kr", "<meta charset=euc-kr>운동화"), "<meta charset=euc-kr>운동화", "euc-kr"},
		"refused by browsers":       {"text/html; charset=iso-2022-kr", []byte("<p>café"), "<p>café", ""},

		"a label that is wrong, as browsers read it": {"text/html; charset=iso-8859-1", []byte("<p>café"), "<p>cafÃ©", "windows-1252"},
		"nothing told, utf-8":                        {"text/html", []byte("<p>靴下"), "<p>靴下", ""},
		"nothing told, not utf-8":                    {"text/html", []byte("<p>ni\xf1o"), "<p>niño", ""},
		"nothing told, utf-8 with a broken letter":   {"text/html", []byte("<p>café niño \xc3 año"), "<p>café niño \xc3 año", ""},
		"plain text says nothing of itself":          {"text/plain", []byte("<meta charset=shift_jis>café"), "<meta charset=shift_jis>café", ""},
		"no header":                                  {"", in(t, "shift_jis", "<meta charset=shift_jis>靴下"), "<meta charset=shift_jis>靴下", "shift_jis"},

		"json":                       {"application/json", []byte(`{"a":"靴下"}`), `{"a":"靴下"}`, ""},
		"json with a mark":           {"application/json", []byte("\xef\xbb\xbf{}"), "{}", "utf-8"},
		"json in another encoding":   {"application/json; charset=windows-1251", in(t, "windows-1251", `{"a":"обувь"}`), `{"a":"обувь"}`, "windows-1251"},
		"json with a wrong label":    {"application/json; charset=iso-8859-1", []byte(`{"a":"niño"}`), `{"a":"niño"}`, "utf-8"},
		"json called html":           {"text/html; charset=iso-8859-1", []byte(` {"a":"niño"}`), ` {"a":"niño"}`, "utf-8"},
		"json in iso-2022-jp":        {"application/json; charset=iso-2022-jp", in(t, "iso-2022-jp", `{"a":"靴下"}`), `{"a":"靴下"}`, "iso-2022-jp"},
		"json that is broken":        {"application/ld+json", []byte("{\"a\":\"\xf1\"}"), "{\"a\":\"\xf1\"}", ""},
		"events are always in utf-8": {"text/event-stream; charset=shift_jis", []byte("data: 靴下"), "data: 靴下", ""},
		"a picture":                  {"image/png", []byte("\x89PNG\r\n\x1a\n\x00\x00"), "\x89PNG\r\n\x1a\n\x00\x00", ""},
		"a picture called text":      {"text/plain; charset=iso-8859-1", []byte("\x89PNG\r\n\x1a\n\x00\x00"), "\x89PNG\r\n\x1a\n\x00\x00", ""},
		"a picture without a header": {"", []byte("\xff\xd8\xff\xe0\x00\x10JFIF"), "\xff\xd8\xff\xe0\x00\x10JFIF", ""},
		"a document called text":     {"text/html", []byte("%PDF-1.4\n%\xe2\xe3\xcf\xd3"), "%PDF-1.4\n%\xe2\xe3\xcf\xd3", ""},
		"a file":                     {"application/octet-stream", []byte("caf\xe9"), "caf\xe9", ""},
		"empty":                      {"text/html; charset=shift_jis", nil, "", "shift_jis"},
	} {
		got, declared := Text(x.header, x.raw, false)
		if string(got) != x.want || declared != x.declared {
			t.Errorf("%s: %q in %q, not %q in %q", name, got, declared, x.want, x.declared)
		}
	}
}

func TestTextThatDidNotArriveWhole(t *testing.T) {
	if got, _ := Text("text/html", []byte("<p>caf\xc3"), true); string(got) != "<p>caf\xc3" {
		t.Errorf("%q", got)
	}
	if got, _ := Text("text/html", []byte("<p>caf\xe9"), false); string(got) != "<p>café" {
		t.Errorf("%q", got)
	}
	if got, _ := Text("application/json; charset=latin1", []byte("[\"ni\xc3\xb1o\", \"\xe9\x9d"), true); string(got) != "[\"niño\", \"\xe9\x9d" {
		t.Errorf("%q", got)
	}
	raw := in(t, "shift_jis", "<p>靴下")
	if got, _ := Text("text/html; charset=shift_jis", raw[:len(raw)-1], true); string(got) != "<p>靴\ufffd" {
		t.Errorf("%q", got)
	}
}

// What is in UTF-8 and does not say otherwise is the same bytes, not even copied.
func FuzzUTF8StaysAsItIs(f *testing.F) {
	for _, s := range []string{"<p>café", "靴下", `{"a":"обувь"}`, "\x00", "%PDF-", "<?xml version='1.0'?><a>ñ"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if !utf8.ValidString(s) || s == "" || strings.HasPrefix(s, "\ufeff") {
			return
		}
		for _, header := range []string{"", "text/html", "text/plain", "application/json", "text/html; charset=utf-8", "application/json;charset=UTF-8", "application/xml; charset=utf8"} {
			if !strings.Contains(header, "charset") && strings.Contains(strings.ToLower(s), "<meta") || strings.Contains(s, "encoding") {
				continue // it can declare another
			}
			raw := []byte(s)
			if got, _ := Text(header, raw, false); &got[0] != &raw[0] || len(got) != len(raw) {
				t.Errorf("%s: %q became %q", header, s, got)
			}
		}
	})
}

func TestWords(t *testing.T) {
	for _, x := range []struct{ label, word, query, path string }{
		{"", "靴下 a", "%E9%9D%B4%E4%B8%8B+a", "%E9%9D%B4%E4%B8%8B%20a"},
		{"utf-8", "é", "%C3%A9", "%C3%A9"},
		{"Shift_JIS", "靴下", "%8CC%89%BA", "%8CC%89%BA"},
		{"shift_jis", "表", "%95%5C", "%95%5C"}, // its second byte is a backslash
		{"euc-kr", "가방", "%B0%A1%B9%E6", "%B0%A1%B9%E6"},
		{"gb2312", "鞋", "%D0%AC", "%D0%AC"},
		{"cp1251", "обувь", "%EE%E1%F3%E2%FC", "%EE%E1%F3%E2%FC"},
		{"iso-8859-1", "niño €", "ni%F1o+%80", "ni%F1o%20%80"},
		{"iso-2022-jp", "靴", "%1B%24B7%24%1B%28B", "%1B$B7$%1B%28B"},
		{"windows-1251", "靴", "%26%2338772%3B", "&%2338772%3B"}, // as a browser sends what does not exist there
	} {
		if q, p := Query(x.label, x.word), Path(x.label, x.word); q != x.query || p != x.path {
			t.Errorf("%s %s: %s %s", x.label, x.word, q, p)
		}
	}
	if Decode("shift_jis", Encode("shift_jis", "靴下")) != "靴下" || Decode("", "靴下") != "靴下" {
		t.Error("it was not read back")
	}
	for _, x := range [][3]string{{"", "", ""}, {"", "utf-8", ""}, {"", "Shift_JIS", "shift_jis"}, {"", "utf-16le", ""}, {"UTF-8", "shift_jis", ""},
		{"nothing euc-jp utf-8", "utf-8", "euc-jp"}, {"nothing", "shift_jis", ""}, {"utf-16", "shift_jis", ""}} {
		if got := Form(x[0], x[1]); got != x[2] {
			t.Errorf("a form for %q in a page in %q sends %q", x[0], x[1], got)
		}
	}
}
