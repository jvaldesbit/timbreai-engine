package mapping

import (
	"fmt"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

func TestSingularInTheLanguageOfTheEngine(t *testing.T) {
	for _, x := range [][3]string{{"en", "Horses", "horse"}, {"es", "Papas criollas", "papa criolla"}, {"es", "limones", "limon"}, {"es", "Papas Pastusas Tomates 大根", "papa pastusa tomat 大根"}, {"de", "Karotten", "karotte"}, {"pt", "Limões", "limao"}, {"fr", "Pommes", "pomme"}} {
		f, err := dialectOf(spec.Settings{Language: x[0]}).field("singular('"+x[1]+"')", nil)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := f(Scope{}); err != nil || got != x[2] {
			t.Errorf("%s: %s gave %v %v, not %s", x[0], x[1], got, err, x[2])
		}
	}
}

// The buttons of a page are left out in any language, or in the ones a program gives.
func TestLinesWithoutTheButtons(t *testing.T) {
	const page = `<main><h1>Paz</h1><p>Drucken</p><p>Imprimer</p><p>Condividi</p><p>Compartir en:</p><p>印刷</p><p>Afdrukken</p><p>Lampen</p></main>`
	got, err := Lines([]byte(page))
	if err != nil || fmt.Sprint(got) != "[Paz Afdrukken Lampen]" {
		t.Error(got, err)
	}
	nl := spec.WordFile{Language: "nl", Menu: []string{"Afdrukken"}}
	v, err := spec.NewVocabulary(append(spec.WordFiles(), nl)...)
	if err != nil {
		t.Fatal(err)
	}
	tools, err := CompileToolsFor(spec.Settings{Vocabulary: v}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := tools.Lines([]byte(page)); err != nil || fmt.Sprint(got) != "[Paz Lampen]" {
		t.Error(got, err)
	}
	read, _, err := format(spec.DefinitionRequest{Format: "lines"}, v)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := read([]byte(page)); err != nil || fmt.Sprint(got) != "[Paz Lampen]" {
		t.Error("a definition reads it in another way:", got, err)
	}
}
