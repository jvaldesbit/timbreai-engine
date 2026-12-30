package mapping

import (
	"strings"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// parcels is a toolset written in a language that the engine does not have, with a second one that lacks a sentence.
func parcels() spec.Toolset {
	return spec.Toolset{Kind: "parcels", Language: "pl",
		Texts: map[string]spec.SetTexts{
			"pl": {Say: map[string]spec.Message{"found": {"one": "{n} paczka", "few": "{n} paczki", "many": "{n} paczek", "other": "{n} paczki"}, "none": {"other": "Nie ma {words.what}."}}},
			"de": {Say: map[string]spec.Message{"found": {"one": "{n} Paket", "other": "{n} Pakete"}}},
		},
		Tools: []spec.ToolProgram{{Texts: map[string]spec.ToolTexts{"pl": {Title: "Znajdź", Text: "Szuka.", Job: "Szukaj", Words: map[string]string{"what": "paczek"}}, "de": {Title: "Finden", Text: "Sucht.", Job: "Suchen", Words: map[string]string{"what": "Pakete"}}}}}}
}

func TestASetSpeaksTheLanguagesItHas(t *testing.T) {
	s := spec.Settings{Language: "pl"}.Filled()
	lang := dialectOf(s)
	set := parcels()
	langs := languagesOf(set, set.Tools[0])
	if strings.Join(langs, " ") != "pl de" {
		t.Fatal(langs)
	}
	found, err := lang.spokenIn(set, langs, "found", "len(list)", []string{"list", "words"})
	if err != nil {
		t.Fatal(err)
	}
	for l, want := range map[string][]string{"pl": {"1 paczka", "3 paczki", "5 paczek"}, "de": {"1 Paket", "3 Pakete", "5 Pakete"}} {
		for i, n := range []int{1, 3, 5} {
			got, err := found.in(l)(Scope{"list": make([]any, n)})
			if err != nil || Text(got) != want[i] {
				t.Errorf("%s: %v %v, not %s", l, got, err, want[i])
			}
		}
	}
	// What German lacks is said in the language of the toolset, since it has no English.
	none, err := lang.spokenIn(set, langs, "none", "", []string{"words"})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := none.in("de")(Scope{"words": map[string]any{"what": "x"}}); err != nil || Text(got) != "Nie ma x." {
		t.Error(got, err)
	}
	if _, err := lang.spokenIn(set, langs, "nothing", "", nil); err == nil {
		t.Error("a name that no language has")
	}
	if _, err := lang.spokenIn(set, langs, "found", "", nil); err == nil {
		t.Error("plural forms without a count")
	}
	// A text that is not a name is said the same in all of them.
	plain, err := lang.spokenIn(set, langs, "{len(list)} in all", "", []string{"list"})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := plain.in("de")(Scope{"list": []any{1}}); Text(got) != "1 in all" {
		t.Error(got)
	}
}
