package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

func TestPickWordsInEveryScript(t *testing.T) {
	for _, x := range []struct {
		labels []string
		want   []string
	}{
		{[]string{"Кроссовки", "Мужская обувь", "Кроссовки Пётр"}, []string{"кроссовки", "мужская", "обувь", "пётр"}},
		{[]string{"大阪の靴下", "靴下 メンズ", "レディースファッション"}, []string{"靴下", "大阪", "メンズ", "レディースファッション"}},
		{[]string{"运动鞋", "手机"}, []string{"运动鞋", "手机"}},
		{[]string{"운동화", "남성 가방"}, []string{"운동화", "남성", "가방"}},
		{[]string{"Παπούτσια", "και"}, []string{"παπούτσια"}},
		{[]string{"أحذية رجالية", "في"}, []string{"أحذية", "رجالية"}},
		{[]string{"נעליים", "חלב"}, []string{"נעליים", "חלב"}},
		{[]string{"जूते", "मोबाइल फ़ोन"}, []string{"जूते", "मोबाइल", "\u092b\u093c\u094b\u0928"}},
		{[]string{"รองเท้า", "กระเป๋า"}, []string{"รองเท้า", "กระเป๋า"}},
		{[]string{"Książki", "Żółte łóżka"}, []string{"ksiazki", "zolte", "lozka"}},
		{[]string{"Ayakkabı", "Çanta"}, []string{"ayakkabi", "canta"}},
		{[]string{"Morrales", "Camisas 500mg", "Zapatos", "Té", "Morral niña"}, []string{"morrales", "camisas", "zapatos", "morral", "nina"}},
	} {
		if got := pickWords(spec.DefaultVocabulary(), x.labels, 9, "shop.test"); !slices.Equal(got, x.want) {
			t.Errorf("%q gave %q, not %q", x.labels, got, x.want)
		}
	}
}

func TestStemsAreWholeLetters(t *testing.T) {
	for in, want := range map[string]string{"camisas": "camis", "café": "cafe", "sol": "sol", "обувь": "обув", "кроссовки": "кроссов", "靴下": "靴下", "レディース": "レディース", "운동화": "운동화"} {
		if got := stem(in); got != want {
			t.Errorf("stem(%q) = %q, not %q", in, got, want)
		}
	}
	list := []spec.ResultItem{{Title: "メンズ靴下 3足"}, {Title: "シャツ"}}
	if about(list, "靴下") != 1 || about([]spec.ResultItem{{Title: "Зимняя обувь"}}, "обувь") != 1 {
		t.Error("the results about a word were not told")
	}
}

func TestCardsInEveryScript(t *testing.T) {
	base, _ := url.Parse("https://shop.test/")
	for title, want := range map[string]bool{
		"メンズ靴下三足組": true, "무선이어폰": true, "รองเท้าผ้าใบ": true, "Зимние ботинки": true, "كتاب جديد": true, "नया जूता लाल": true, "Camisa azul": true,
		"購入": false, "カート": false, "Дом 2": false, "Contáctanos": false, "Comprar": false, "Ver más": false,
	} {
		got := readingOf(spec.Settings{}).fromHTML(base, []byte(`<main><a href="/products/1">`+title+`</a></main>`))
		if (len(got) == 1 && got[0].Title == title) != want {
			t.Errorf("%q: %+v", title, got)
		}
	}
}

func TestProductPageOfANameInAnyScript(t *testing.T) {
	ProductPages = map[string]string{"shop.test": "/p/{pid}/{slug}"}
	defer func() { ProductPages = map[string]string{} }()
	base, _ := url.Parse("https://shop.test/")
	for name, want := range map[string]string{"靴下 赤": "https://shop.test/p/7/%E9%9D%B4%E4%B8%8B-%E8%B5%A4", "Silla Ergonómica": "https://shop.test/p/7/silla-ergonomica", "★": ""} {
		if got := readingOf(spec.Settings{}).productPage(base, node{"displayName": name, "id": "7"}); got != want {
			t.Errorf("%q: %q", name, got)
		}
	}
	if got := readingOf(spec.Settings{}).productPage(base, node{"slug": "a/../b", "id": "7"}); got != "" {
		t.Error("it left its folder:", got)
	}
}

var shelf = []string{"メンズ靴下", "レディース靴下", "子供用靴下", "革の鞄", "旅行鞄大型", "布製の鞄"}

func onShelf(word string) []map[string]any {
	out := []map[string]any{}
	for i, s := range shelf {
		if word != "" && strings.Contains(s, word) {
			out = append(out, map[string]any{"productName": s, "link": fmt.Sprintf("/p/%d", i), "price": 900})
		}
	}
	return out
}

const shelfMenu = `<meta charset="utf-8"><a href="/s">靴下</a><a href="/k">旅行鞄</a><a href="/m">メンズ</a>`

func TestShortcutInJapanese(t *testing.T) {
	_, c := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/find" {
			reply(w, onShelf(r.URL.Query().Get("q")))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, shelfMenu+`<form action="/find"><input type="search" name="q"></form>`)
	})
	o, err := (&Learner{Fetch: c}).Shortcut(t.Context(), "https://shop.test", nil)
	if err != nil || o.Recipe.Search.URL != "https://shop.test/find?q={query}" {
		t.Fatal(o, err)
	}
}

func TestLearnInJapaneseWithBrowser(t *testing.T) {
	path := os.Getenv("BROWSER_PATH")
	if path == "" {
		t.Skip("BROWSER_PATH is not set")
	}
	srv, c := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/search" {
			raw, _ := io.ReadAll(r.Body)
			var in struct{ Term string }
			_ = json.Unmarshal(raw, &in)
			reply(w, map[string]any{"hits": onShelf(in.Term)})
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, shelfMenu+`<input type="search" id=i style="width:200px"><script>
i.addEventListener('keydown',e=>{if(e.key==='Enter')fetch('/api/search',{method:'POST',headers:{'content-type':'application/json'},body:JSON.stringify({term:i.value})})})</script>`)
	})
	p := NewProxy()
	p.Dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	o, err := Learner{Fetch: c, Proxy: p}.Visit(t.Context(), path, "https://shop.test", nil, chromedp.IgnoreCertErrors, chromedp.NoSandbox)
	if err != nil {
		t.Fatal(err, o.Tried)
	}
	if !strings.Contains(o.Recipe.Search.Body, spec.QueryMark) {
		t.Errorf("%+v", o.Recipe)
	}
}
