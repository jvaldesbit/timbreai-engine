package spec

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestTheFilesOfTheEngineSayEverything(t *testing.T) {
	var languages []string
	for _, f := range MessageFiles() {
		languages = append(languages, f.Language)
		if got, want := slices.Sorted(maps.Keys(f.Messages)), slices.Sorted(maps.Keys(english().Messages)); !slices.Equal(got, want) {
			t.Errorf("%s: it does not have the same sentences as English", f.Language)
		}
		for key, m := range f.Messages {
			for _, at := range gap.FindAllString(english().Messages[key][otherForm], -1) {
				if !strings.Contains(m[otherForm], at) {
					t.Errorf("%s: %s: it does not say %s", f.Language, key, at)
				}
			}
		}
	}
	if !slices.Equal(languages, []string{"en", "es", "pt"}) {
		t.Error(languages)
	}
	for _, set := range DefaultMessages().Fill(RuleFiles().Toolsets) {
		for _, l := range languages {
			for key := range set.Texts["en"].Say {
				if len(set.Texts[l].Say[key]) == 0 {
					t.Errorf("%s: %s: no %s", l, set.Kind, key)
				}
			}
			if set.Guide != "" && l != set.language() && set.Texts[l].Guide == "" {
				t.Errorf("%s: %s: no guide", l, set.Kind)
			}
			for _, p := range set.Tools {
				x, ok := p.Texts[l]
				if !ok || x.Title == "" || x.Text == "" || x.Job == "" {
					t.Errorf("%s: %s: %+v", l, p.Name, x)
				}
				for _, f := range p.Input {
					if x.Fields[f.Name] == "" || x.Help[f.Name] == "" {
						t.Errorf("%s: %s: %s", l, p.Name, f.Name)
					}
				}
				if !slices.Equal(slices.Sorted(maps.Keys(x.Words)), slices.Sorted(maps.Keys(p.Texts["en"].Words))) {
					t.Errorf("%s: %s: words", l, p.Name)
				}
			}
		}
	}
	// The ones written in the file of another language cannot be the same by an oversight.
	for _, l := range []string{"es", "pt"} {
		for name, x := range DefaultMessages().files[l].Toolsets[codeKind].Tools {
			if x.Title == english().Toolsets[codeKind].Tools[name].Title {
				t.Error(l, name, "is in English")
			}
		}
	}
}

// Every sentence that the code asks for is in the file, and every one in the file is asked for.
func TestTheCodeAndTheFilesHaveTheSameKeys(t *testing.T) {
	asked := regexp.MustCompile(`"([a-z_]+(?:\.[a-z_]+)*\.?)"`)
	said := regexp.MustCompile(`(?:Key: |say\(ctx, |wrong\(\w+, |mistaken\("\w+", )"([a-z_]+\.[a-z_.]*[a-z_])"[,})]`)
	seen := map[string]bool{}
	for _, dir := range []string{".", "..", "../mapping", "../shop", "../browser", "../scan", "../mcp", "../openapi", "../poppy", "../ucp"} {
		files, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
				continue
			}
			raw, err := os.ReadFile(dir + "/" + f.Name())
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range asked.FindAllStringSubmatch(string(raw), -1) {
				seen[m[1]] = true
			}
			for _, m := range said.FindAllStringSubmatch(string(raw), -1) {
				if _, there := english().Messages[m[1]]; !there {
					t.Errorf("%s: no file has %s", f.Name(), m[1])
				}
			}
		}
	}
	for key := range english().Messages {
		at := strings.LastIndex(key, ".")
		first, rest, _ := strings.Cut(key, ".")
		if !seen[key] && (!seen[key[at+1:]] || !seen[key[:at+1]] && !seen[first+"."]) && (!seen[rest] || !seen[first+"."]) {
			t.Errorf("nothing asks for %s", key)
		}
	}
}

func TestPluralsOfEachLanguage(t *testing.T) {
	for _, x := range []struct {
		lang string
		n    float64
		want string
	}{{"en", 1, "one"}, {"en", 0, "other"}, {"en", 1.5, "other"}, {"pl", 1, "one"}, {"pl", 3, "few"}, {"pl", 5, "many"}, {"pl", 22, "few"}, {"ru", 21, "one"},
		{"ar", 0, "zero"}, {"ar", 2, "two"}, {"ja", 1, "other"}, {"fr", 0, "one"}, {"??", 1, "other"}} {
		if got := Form(x.lang, x.n); got != x.want {
			t.Errorf("%s %v: %s, not %s", x.lang, x.n, got, x.want)
		}
	}
	f, err := ParseMessages([]byte(`{"language":"pl","messages":{"search.results":{"one":"{n} wynik","few":"{n} wyniki","many":"{n} wyników","other":"{n} wyniku"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewMessages(f)
	if err != nil {
		t.Fatal(err)
	}
	v := Settings{Language: "pl", Messages: m}.Voice(t.Context())
	for n, want := range map[int]string{1: "1 wynik", 4: "4 wyniki", 12: "12 wyników", 22: "22 wyniki"} {
		if got := v.Say(Phrase{"search.results", Args{"n": n}}); got != want {
			t.Error(got)
		}
	}
	if got := v.Say(Phrase{Key: "search.none"}); got != "The site found no results." {
		t.Error("the engine has it in English:", got)
	}
	raw, _ := json.Marshal(Message{"other": "a & <b>"})
	if string(raw) != `"a & <b>"` {
		var back Message
		if err := json.Unmarshal(raw, &back); err != nil || back["other"] != "a & <b>" {
			t.Error(string(raw), err)
		}
	}
}

func TestMessagesThatDoNotFit(t *testing.T) {
	for _, raw := range []string{
		`{"language":"es-CO"}`, `{"language":""}`,
		`{"language":"es","messages":{"nothing.at_all":"x"}}`,
		`{"language":"es","messages":{"input.required":"falta {n}"}}`,
		`{"language":"es","messages":{"input.required":{"one":"a","other":"b"}}}`,
		`{"language":"es","messages":{"search.results":{"one":"a"}}}`,
		`{"language":"es","messages":{"search.results":{"several":"a","other":"b"}}}`,
		`{"language":"es","messages":{"search.none":" "}}`,
		`{"language":"es","messages":{"search.none":["a"]}}`,
		`{"language":"es","other":1}`,
	} {
		f, err := ParseMessages([]byte(raw))
		if err == nil {
			_, err = NewMessages(f)
		}
		if err == nil {
			t.Error("it took", raw)
		}
	}
	if (Voice{}).Say(Phrase{Key: "no.such"}) != "no.such" {
		t.Error("a key that nobody has")
	}
	// What a value says is not a place for another.
	if got := fill("{city} {n}", Args{"city": "{n}", "n": 2.0}); got != "{n} 2" {
		t.Error(got)
	}
}

func TestInputsAreExplainedInTheWordsOfTheEngine(t *testing.T) {
	_, err := FoundAction{Fields: []ActionField{{Name: "city", Type: FieldText, Required: true}, {Name: "note", Type: FieldText, Most: 2}, {Name: "one", Type: FieldText, Most: 1}}}.CheckInput(map[string]any{"note": "long", "one": "xx"})
	var e *Error
	if !errors.As(err, &e) || e.Message != "Check the marked fields." || e.Fields["input.city"] != "This field is required." || e.Fields["input.one"] != "Use at most 1 character." {
		t.Fatal(err, e)
	}
	es := Settings{Language: "es"}.Voice(t.Context())
	if !errors.As(es.Explain(err), &e) || e.Message != "Revisa los campos marcados." || e.Fields["input.city"] != "Este campo es obligatorio." || e.Fields["input.note"] != "Usa máximo 2 caracteres." || e.Fields["input.one"] != "Usa máximo 1 carácter." {
		t.Error(e)
	}
	// It can be said again in another.
	pt := Settings{Language: "pt"}.Voice(t.Context())
	if !errors.As(pt.Explain(es.Explain(err)), &e) || e.Fields["input.city"] != "Este campo é obrigatório." || !e.Is(ErrBadRequest) && e.Code == "" {
		t.Error(e)
	}
}

// What a program wrote in an error is its own, in every language.
func TestExplainKeepsWhatAProgramWrote(t *testing.T) {
	es := Settings{Language: "es"}.Voice(t.Context())
	mine := &Error{Code: "mine", Message: "Mine."}
	if es.Explain(mine) != error(mine) || es.Explain(nil) != nil {
		t.Error("it changed an error of the program")
	}
	other := errors.New("other")
	if es.Explain(other) != other {
		t.Error("it changed an error of another")
	}
	changed := *ErrBusy
	changed.Message = "Come back later."
	if got := es.Explain(&changed); got.Error() != changed.Error() {
		t.Error(got)
	}
	if got := es.Explain(ErrBusy); !errors.Is(got, ErrBusy) || !ErrBusy.Is(got) || got == error(ErrBusy) {
		t.Error(got)
	}
	if en := (Settings{Language: "en"}).Voice(t.Context()); en.Explain(ErrBusy) != error(ErrBusy) {
		t.Error("in English it is the very same one")
	}
}

func TestTheOrderOfTheLanguages(t *testing.T) {
	s := Settings{Language: "es"}
	for _, x := range []struct {
		asked string
		have  []string
		want  string
	}{{"", []string{"en", "es", "pt"}, "es"}, {"pt-BR", []string{"en", "es", "pt"}, "pt"}, {"fr", []string{"en", "es"}, "es"}, {"fr", []string{"en", "pt"}, "en"}, {"fr", []string{"pt", "de"}, "de"},
		{"zh-Hant", []string{"zh", "en"}, "zh"}, {"", nil, ""}} {
		if got := s.Voice(WithLanguage(t.Context(), x.asked)).Choose(x.have); got != x.want {
			t.Errorf("%s of %v: %s, not %s", x.asked, x.have, got, x.want)
		}
	}
}

// The variables of the package are read once for each engine.
func TestTheVariablesAreReadOnce(t *testing.T) {
	country, lang, profile := Country, Language, AgentProfile
	t.Cleanup(func() { Country, Language, AgentProfile = country, lang, profile })
	Country, Language = "MX", "es"
	s := Settings{}.Filled()
	Country, Language, AgentProfile = "BR", "pt", "https://later.example/ucp"
	if again := s.Filled(); again.Country != "MX" || again.Language != "es" || again.AgentProfile != "" {
		t.Errorf("%+v", again)
	}
	if got := s.Voice(context.Background()).Say(Phrase{Key: "answer.yes"}); got != "Sí" {
		t.Error(got)
	}
}
