package browser

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// pagedBy explores a page whose list has controls that say nothing else of where they go: {next} and {back} are what they do.
// After a click in anything else, the page asks for /wrong.
func pagedBy(t *testing.T, controls string) {
	t.Helper()
	x, s, err := explore(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		switch r.URL.Path {
		case "/api":
			reply(w, map[string]any{"items": stationsOf("", "", (whole(r.URL.Query().Get("page"), 1)-1)*5, 5)})
		case "/":
			fmt.Fprint(w, `<div id="list"></div><div>`+strings.NewReplacer("{next}", `onclick="go(1)"`, "{back}", `onclick="go(-1)"`, "{other}", `onclick="fetch('/wrong')"`).Replace(controls)+`</div><script>`+draw+`
const load=async()=>show((await(await fetch('/api?page='+state.page)).json()).items),go=n=>{state.page+=n;load()};load()</script>`)
		}
	})
	if err != nil || len(x.Data) != 1 {
		t.Fatal(err, dump(x))
	}
	if got := told(x.Data[0]); !slices.Equal(got, []string{"page query page"}) {
		t.Error(got, dump(x.Trials))
	} else if p := param(t, x.Data[0], KindPage); p.Values[0] != "1" || p.Values[1] != "2" {
		t.Errorf("%+v", p)
	}
	if s.count("/wrong") != 0 {
		t.Error("it pressed something else:", s.all())
	}
}

// The only sign of the next page is a word.
func TestExploreWordsOfTheNextPageWithBrowser(t *testing.T) {
	t.Parallel()
	for name, c := range map[string][2]string{
		"Spanish": {"Anterior", "Siguiente"}, "Portuguese": {"Anterior", "Próxima"}, "French": {"Précédent", "Suivant »"}, "German": {"Zurück", "Weiter"}, "Italian": {"Precedente", "Successiva"},
		"Japanese": {"前へ", "次へ"}, "English": {"Previous", "Next"}, "a phrase": {"Página anterior", "Ir a la página siguiente"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pagedBy(t, `<button {back}>`+c[0]+`</button> <button {next}>`+c[1]+`</button>`)
		})
	}
	for name, controls := range map[string]string{
		"more":                 `<button {next}>Cargar más productos</button>`,
		"more in German":       `<button {next}>Mehr anzeigen</button>`,
		"a label":              `<button {back} aria-label="Vorherige Seite">a</button><button {next} aria-label="Nächste Seite">b</button>`,
		"code names both ways": `<button class="prev-next" {back}>Anterior</button><button class="prev-next" {next}>Siguiente</button>`,
		"a word that starts":   `<button {other}>Weiter zur Kasse</button><button {other}>Próxima función</button><button {next}>Weiter</button>`,
		"one for each card":    strings.Repeat(`<button {other}>Ver más</button>`, 3) + `<button {next}>Mostrar más</button>`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pagedBy(t, controls)
		})
	}
}

// The words of a program count as the ones that come with the engine.
func TestNextPageTakesTheWordsOfTheProgram(t *testing.T) {
	nl, err := spec.ParseWords([]byte(`{"language": "nl", "paging": {"next": ["^volgende$"], "previous": [" vorige "], "more": ["meer laden"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	v, err := spec.NewVocabulary(nl)
	if err != nil {
		t.Fatal(err)
	}
	next, previous, more := v.PagingWords()
	if !slices.Equal(next, []string{"^ volgende $"}) || !slices.Equal(previous, []string{" vorige "}) || !slices.Equal(more, []string{"meer laden", "meerladen"}) {
		t.Error(next, previous, more)
	}
	if code := nextPage(v); !strings.Contains(code, "volgende") || strings.Contains(code, "siguiente") || strings.Contains(code, "load more") {
		t.Error(code)
	}
}
