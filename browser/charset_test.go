package browser

import (
	"context"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/jvaldesbit/timbreai-engine/internal/charset"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

var legacyShops = []struct {
	label  string
	stock  []string
	links  []string
	word   string // that a person searches later
	other  string // how it goes in the address
	expect int
}{
	{"shift_jis", shelf, []string{"靴下", "旅行鞄", "メンズ"}, "子供用", "%8Eq%8B%9F%97p", 1},
	{"windows-1251", []string{"Зимняя обувь", "Летняя обувь", "Обувь детская", "Куртка зимняя", "Куртка синяя", "Шапка красная"}, []string{"Обувь", "Куртка"}, "шапка", "%F8%E0%EF%EA%E0", 1},
	{"euc-kr", []string{"남성 운동화 흰색", "여성 운동화 검정", "아동 운동화 파랑", "가죽 가방 갈색", "여행 가방 대형", "면 티셔츠 흰색"}, []string{"운동화", "가방"}, "티셔츠", "%C6%BC%BC%C5%C3%F7", 1},
	{"gbk", []string{"男士运动鞋白色", "女士运动鞋黑色", "儿童运动鞋蓝色", "棕色真皮手提包", "大号旅行手提包", "纯棉白色短袖衫"}, []string{"运动鞋", "手提包"}, "短袖衫", "%B6%CC%D0%E4%C9%C0", 1},
}

// legacy is a shop of before: its pages are in an encoding and it reads its addresses in the same one.
func legacy(t *testing.T, label string, stock, links []string, form string) (http.HandlerFunc, func() string) {
	last := ""
	return func(w http.ResponseWriter, r *http.Request) {
		var page strings.Builder
		fmt.Fprintf(&page, `<html><head><meta http-equiv="Content-Type" content="text/html; charset=%s"></head><body>`, label)
		switch r.URL.Path {
		case "/find":
			last = r.URL.RawQuery
			q, err := url.ParseQuery(r.URL.RawQuery)
			if err != nil {
				t.Error(err)
			}
			word := strings.ToLower(charset.Decode(label, q.Get("q")))
			page.WriteString("<main>")
			for i, s := range stock {
				if word != "" && strings.Contains(strings.ToLower(s), word) {
					fmt.Fprintf(&page, `<a href="/products/%d">%s</a>`, i, html.EscapeString(s))
				}
			}
		case "/":
			for i, s := range links {
				fmt.Fprintf(&page, `<a href="/c/%d">%s</a>`, i, s)
			}
			page.WriteString(form)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, charset.Encode(label, page.String()))
	}, func() string { return last }
}

func TestShortcutInOtherEncodings(t *testing.T) {
	for _, x := range legacyShops {
		h, last := legacy(t, x.label, x.stock, x.links, `<form action="/find"><input type="search" name="q"></form>`)
		_, c := shop(t, h)
		o, err := (&Learner{Fetch: c}).Shortcut(t.Context(), "https://shop.test", nil)
		if err != nil || o.Recipe.Search.Charset != x.label || o.Recipe.Search.URL != "https://shop.test/find?q={query}" {
			t.Errorf("%s: %+v %v", x.label, o.Recipe, err)
			continue
		}
		res, err := Learner{Fetch: c}.Search(t.Context(), "shop.test", o.Recipe, x.word)
		if err != nil || len(res.Items) != x.expect || !strings.Contains(strings.ToLower(res.Items[0].Title), x.word) {
			t.Errorf("%s: %+v %v", x.label, res, err)
		}
		if last() != "q="+x.other {
			t.Errorf("%s: it asked for %s", x.label, last())
		}
	}
}

// Only what the page declares counts: neither a page that says nothing nor a form that wants UTF-8 changes how words go.
func TestTheEncodingOfAForm(t *testing.T) {
	base, _ := url.Parse("https://shop.test/")
	for _, x := range []struct{ page, accept, name, want, address string }{
		{"", "", "q", "", "q"},
		{"utf-8", "", "q", "", "q"},
		{"shift_jis", "", "語", "shift_jis", "%8C%EA"},
		{"shift_jis", "UTF-8", "語", "", "%E8%AA%9E"},
		{"utf-8", "nothing shift_jis utf-8", "q", "shift_jis", "q"}, // the first one that exists
		{"utf-8", "euc-jp shift_jis", "q", "euc-jp", "q"},
	} {
		_, forms, _ := readHome(spec.DefaultVocabulary(), base, []byte(`<form accept-charset="`+x.accept+`"><input type="search" name="`+x.name+`"></form>`), x.page)
		if len(forms) != 1 || forms[0].Charset != x.want || forms[0].URL != "https://shop.test/?"+x.address+"={query}" {
			t.Errorf("%+v: %+v", x, forms)
		}
	}
}

func TestWordsGoInTheEncodingOfTheStep(t *testing.T) {
	s := Step{Method: "POST", URL: "https://shop.test/{query}?q={query}", Body: "q={query}&x=1", Charset: "windows-1251"}
	r, err := with(s, "а б")
	if err != nil || r.URL != "https://shop.test/%E0%20%E1?q=%E0+%E1" || string(r.Body) != "q=%E0+%E1&x=1" {
		t.Error(r.URL, string(r.Body), err)
	}
	s.Body = `{"q":"{query}"}` // JSON is always in UTF-8
	if r, _ = with(s, "а"); string(r.Body) != `{"q":"а"}` {
		t.Error(string(r.Body))
	}
	good := spec.Recipe{Site: "https://shop.test", Probe: "x", Search: Step{Method: "GET", URL: "https://shop.test/?q={query}", Charset: "windows-1251"}}
	if err := good.Check("shop.test"); err != nil {
		t.Error(err)
	}
	good.Search.Charset = "none"
	if good.Check("shop.test") == nil {
		t.Error("it took an encoding that does not exist")
	}
}

func TestTheRequestTellsTheEncoding(t *testing.T) {
	for _, x := range []struct {
		word, query string
		form        bool
		want        string
	}{
		{"обувь", "%EE%E1%F3%E2%FC", false, "windows-1251"},
		{"обувь", "%D0%BE%D0%B1%D1%83%D0%B2%D1%8C", true, ""}, // its script sends UTF-8
		{"shoes", "shoes", true, "windows-1251"},
		{"shoes", "shoes", false, ""},
	} {
		s := Step{URL: "https://shop.test/find?q=" + x.query}
		if !carries(s, x.word, "windows-1251") {
			t.Errorf("%+v: the word was not seen", x)
		}
		if got := generic(s, x.word, "windows-1251", x.form); got.URL != "https://shop.test/find?q={query}" || got.Charset != x.want {
			t.Errorf("%+v: %+v", x, got)
		}
	}
}

func TestLearnInOtherEncodingsWithBrowser(t *testing.T) {
	path := os.Getenv("BROWSER_PATH")
	if path == "" {
		t.Skip("BROWSER_PATH is not set")
	}
	for _, x := range legacyShops[:2] {
		h, last := legacy(t, x.label, x.stock, x.links, `<form action="/find"><input type="search" name="q" style="width:200px"></form>`)
		srv, c := shop(t, h)
		p := NewProxy()
		p.Dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
		}
		var o Outcome
		l := Learner{Fetch: c, Proxy: p}
		err := l.open(t.Context(), path, []chromedp.ExecAllocatorOption{chromedp.IgnoreCertErrors, chromedp.NoSandbox}, func(l Learner) (err error) {
			o, err = l.Learn(t.Context(), "https://shop.test", nil) // without the shortcut, which knows it from the page
			return err
		})
		if err != nil || o.Recipe.Search.Charset != x.label {
			t.Errorf("%s: %+v %v %v", x.label, o.Recipe, o.Tried, err)
			continue
		}
		res, err := l.Search(t.Context(), "shop.test", o.Recipe, x.word)
		if err != nil || len(res.Items) != x.expect || last() != "q="+x.other {
			t.Errorf("%s: %+v %v, asked for %s", x.label, res, err, last())
		}
	}
}

// A shop whose page is in UTF-8 gets the recipe it always had.
func TestNothingChangesInUTF8(t *testing.T) {
	const at = "https://shop.test/find?q={query}"
	for _, word := range []string{"camisa azul", "靴下", "обувь"} {
		s := Step{Method: "GET", URL: at}
		if r, err := with(s, word); err != nil || r.URL != "https://shop.test/find?q="+url.QueryEscape(word) {
			t.Error(r.URL, err)
		}
		s.URL = "https://shop.test/find?q=" + url.QueryEscape(word)
		if got := generic(s, word, "", true); got.URL != at || got.Charset != "" {
			t.Errorf("%+v", got)
		}
	}
}
