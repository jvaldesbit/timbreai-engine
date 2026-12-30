package browser

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

func TestProductsInAnyLanguage(t *testing.T) {
	base, _ := url.Parse("https://shop.example/search")
	for what, c := range map[string]struct {
		country, body, title, price, currency string
	}{
		"German":                         {"CO", `{"artikel":[{"bezeichnung":"Blaue Lampe","preis":20,"waehrung":"EUR","bild":"/a.jpg"},{"bezeichnung":"Rote Lampe","preis":30}]}`, "Blaue Lampe", "20", "EUR"},
		"Portuguese":                     {"US", `{"lista":[{"Nome":"Lâmpada azul","Preço":20,"imagem":"/a.jpg"},{"Nome":"Lâmpada verde","Preço":30}]}`, "Lâmpada azul", "20", ""},
		"French":                         {"US", `[{"libelle":"Lampe bleue","prix_barre":30,"prix":20,"visuel":"/a.jpg"},{"libelle":"Lampe rouge","prix":30}]`, "Lampe bleue", "20", ""},
		"Italian":                        {"US", `[{"nome":"Lampada blu","prezzi":{"prezzo_listino":30,"prezzo":20},"immagine":"/a.jpg"},{"nome":"Lampada rossa","prezzo":30}]`, "Lampada blu", "20", ""},
		"Japanese":                       {"US", `[{"商品名":"青いランプ","価格":20,"画像":"/a.jpg"},{"商品名":"赤いランプ","価格":30}]`, "青いランプ", "20", ""},
		"a currency in the name":         {"US", `[{"name_text_de":"Blaue Lampe","price_eur_double":20,"image":"/a.jpg"},{"name_text_de":"Rote Lampe","price_eur_double":30}]`, "Blaue Lampe", "20", "EUR"},
		"the currency of the engine":     {"DE", `[{"name":"Blue lamp","price_chf_double":25,"price_eur_double":20,"price_usd_double":30,"image":"/a.jpg"}]`, "Blue lamp", "20", "EUR"},
		"the language of the engine":     {"US", `[{"name_text_de":"Blaue Lampe","name_text_en":"Blue lamp","price":20,"image":"/a.jpg"}]`, "Blue lamp", "20", ""},
		"each language inside":           {"US", `[{"title":{"de":"Blaue Lampe","en-GB":"Blue lamp"},"price":20,"image":"/a.jpg"}]`, "Blue lamp", "20", ""},
		"a language nobody asked":        {"US", `[{"title":{"nl":"Blauwe lamp"},"price":20,"image":"/a.jpg"}]`, "Blauwe lamp", "20", ""},
		"an id is not a language":        {"US", `[{"image_id_string":"7","name":"Blue lamp","price":20,"image":"/a.jpg"}]`, "Blue lamp", "20", ""},
		"before, without being the best": {"US", `[{"name":"Blue lamp","listPrice":{"value":30},"salePrice":{"value":20},"image":"/a.jpg"}]`, "Blue lamp", "20", ""},
	} {
		got := readingOf(spec.Settings{Country: c.country}).items(base, []byte(c.body))
		if len(got) == 0 || got[0].Title != c.title || got[0].Price != c.price || got[0].Currency != c.currency || got[0].Image != "https://shop.example/a.jpg" {
			t.Errorf("%s: %+v", what, got)
		}
	}
	for in, want := range map[string]string{"price_eur_double": "price", "name_text_ja": "name", "price_cop_double": "price", "name_text_es_mv": "nametextesmv", "name_text_mv_es": "name", "product_id_string": "productid", "sold_xxz_string": "soldxxz", "text": "text", "Price-List": "pricelist"} {
		if got, _ := key(in); got != want {
			t.Errorf("%s is %s, not %s", in, got, want)
		}
	}
}

func TestComplaintsInAnyLanguage(t *testing.T) {
	menu := strings.Split("Start Lampen Tische Stoffe Farben Holz Glas Metall Papier Leder Wolle Seide Kork", " ")
	for _, said := range []string{"Fehler: ungültige Adresse", "Erro: endereço inválido", "Adresse invalide", "Indirizzo non valido", "エラー"} {
		if !Complains(said) || News(nil, append(slices.Clone(menu), said)) != said {
			t.Error("not seen as a complaint:", said)
		}
	}
	if got := News(nil, append(slices.Clone(menu), "Vielen Dank für Ihre Nachricht")); got != "Vielen Dank für Ihre Nachricht" {
		t.Error(got)
	}
}

func TestWordsToTry(t *testing.T) {
	v := spec.DefaultVocabulary()
	if got := pickWords(v, []string{"Kontakt", "Angebote", "Deutschland", "Lampen", "Lampen kaufen", "Möbel"}, 5, "shop.example"); !slices.Equal(got, []string{"lampen", "mobel"}) {
		t.Error(got)
	}
	if got := pickWords(v, []string{"カート", "家具", "ログイン", "照明 家具"}, 5, "shop.example"); !slices.Equal(got, []string{"家具", "照明"}) {
		t.Error(got)
	}
	if got := pickWords(v, []string{"Лампы", "Столы", "Лампы"}, 5, "shop.example"); !slices.Equal(got, []string{"лампы", "столы"}) {
		t.Error(got)
	}
	for _, c := range []struct{ own, page, first, second string }{{"de", "", "schwarz", "wasser"}, {"es", "de", "negro", "schwarz"}, {"tr", "fr", "noir", "savon"}, {"tr", "", "black", "water"}} {
		if got := trials(v, c.own, c.page); got[0] != c.first || got[1] != c.second {
			t.Error(c, got)
		}
	}
}

// A shop that says nothing of what it sells is asked in the language of the engine, and its search form is found by its name.
func TestShortcutInTheLanguageOfTheEngine(t *testing.T) {
	var mu sync.Mutex
	asked := []string{}
	_, c := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query().Get("suchbegriff"); q != "" {
			mu.Lock()
			asked = append(asked, q)
			mu.Unlock()
			out := []map[string]any{}
			for _, s := range []string{"Schwarz Lampe", "Schwarz Tisch", "Wasser Flasche", "Wasser Glas"} {
				if strings.Contains(strings.ToLower(s), q) {
					out = append(out, map[string]any{"bezeichnung": s, "preis": 20})
				}
			}
			reply(w, out)
			return
		}
		fmt.Fprint(w, `<html><form action="/finden"><input name="suchbegriff"></form></html>`)
	})
	l := Learner{Fetch: c}.With(spec.Settings{Country: "DE", Language: "de"})
	o, err := l.Shortcut(t.Context(), "https://shop.test", nil)
	if err != nil || asked[0] != "schwarz" || o.Recipe.Search.URL != "https://shop.test/finden?suchbegriff={query}" {
		t.Error(o, err, asked)
	}
}

// With a real browser: the search box of each language, open or behind its icon, among others that are for something else.
func TestSearchBoxWithBrowser(t *testing.T) {
	path := os.Getenv("BROWSER_PATH")
	if path == "" {
		t.Skip("BROWSER_PATH is not set")
	}
	const other = `<input id=n1 placeholder="Name"><input id=n2 name=newsletter placeholder="Suche dir deine E-Mail aus">`
	pages := map[string]string{
		"de":     other + `<input id=x placeholder="Suche">`,
		"ja":     other + `<input id=x placeholder="キーワードを入力"><input id=y placeholder="住所を検索">`,
		"kanji":  other + `<input id=x aria-label="検索">`,
		"pt":     other + `<input id=x name=pesquisa>`,
		"fr":     other + `<input id=x placeholder="Rechercher un produit">`,
		"it":     other + `<input id=x aria-label="Cerca">`,
		"es":     other + `<input id=x placeholder="¿Qué BÚSQUEDA haces?">`,
		"camel":  other + `<input id=x class="headerSearchInput">`,
		"icon":   other + `<button aria-label="Cerca" style="width:40px;height:40px" onclick="x.style.display=''">o</button><input id=x name=q style="display:none">`,
		"street": `<input id=x type=text placeholder="Name"><input id=y placeholder="Suche Straße">`,
	}
	srv, _ := shop(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, pages[strings.Trim(r.URL.Path, "/")])
	})
	p := NewProxy()
	p.Dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	for name := range pages {
		err := Learner{Proxy: p}.Open(t.Context(), path, "https://shop.test/"+name, func(p *Page) error {
			if err := chromedp.Do(p.Tab(), chromedp.WaitReady("#x")); err != nil {
				return err
			}
			found, err := chromedp.Run(p.Tab(), chromedp.Evaluate[bool](boxes(spec.DefaultVocabulary())))
			if err != nil {
				return err
			}
			at, err := chromedp.Run(p.Tab(), chromedp.Evaluate[string]("document.activeElement.id"))
			if want := name != "street"; found != want || want && at != "x" {
				t.Errorf("%s: %v %q", name, found, at)
			}
			return err
		}, chromedp.IgnoreCertErrors, chromedp.NoSandbox)
		if err != nil {
			t.Error(name, err)
		}
	}
}
