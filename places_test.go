package engine_test

import (
	"encoding/json"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode"

	"golang.org/x/text/currency"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Where a country, a city or a currency can be named: the data of each country and of each language, and what shows how a
// definition is written. The schemas of UCP are of others, and only its tests read them.
var ofSomewhere = []string{"ucp/testdata/", "spec/places/", "spec/words/", "internal/money/marks.json", "mapping/clock.json", "examples/"}

// What the rest can still name, and why. An exception that nothing needs fails too, so this list only gets shorter.
var allowed = map[string][]string{
	"spec/settings.go":               {"US"},      // the default of the variable Country
	"spec/moved.go":                  {"bogota"},  // the old name of serves, read for one more version
	"spec/recipe.go":                 {"MXN"},     // shows how to write a currency
	"schemas/definition.schema.json": {"USD"},     // the same
	"internal/words/words.go":        {"myanmar"}, // the name of a script in Unicode
	"spec/vocabulary.go":             {"myanmar"}, // the same
}

// More cities than the engine has, so a new one does not get in because nobody wrote its file.
var moreCities = []string{"amsterdam", "asuncion", "athens", "bangkok", "beijing", "brussels", "cairo", "caracas", "chapinero", "delhi", "dubai", "dublin", "geneva",
	"guayaquil", "istanbul", "jakarta", "kyoto", "lagos", "lisbon", "lisboa", "london", "londres", "manila", "melbourne", "milan", "montevideo", "montreal", "moscow",
	"mumbai", "nairobi", "osaka", "oslo", "paris", "prague", "quito", "rome", "seoul", "shanghai", "singapore", "stockholm", "suba", "sydney", "tokyo", "toronto", "vienna", "warsaw", "zurich"}

// Peoples and money, by the words that people use for them.
var moreWords = []string{"american", "argentine", "brazilian", "british", "chilean", "chinese", "colombian", "colombiana", "colombiano", "french", "german", "italian", "japanese", "mexican",
	"mexicana", "mexicano", "peruvian", "spanish", "pesos", "dollar", "dollars", "dolares", "euro", "euros", "yen", "yens", "rupee", "rupees", "soles", "reais", "sterling"}

type fence struct {
	begin    map[string][]string // the names, by their first word
	names    *regexp.Regexp      // folded, whole
	word     *regexp.Regexp      // what can be a code: capitals, whole
	tag      *regexp.Regexp      // es-CO
	currency map[string]bool
}

// notInWord is what can be around a name, as the expressions of the fence say it.
func notInWord(r rune) bool { return !unicode.IsLetter(r) && !unicode.Is(unicode.N, r) }

// newFence is the same for every test, which only read it.
var newFence = sync.OnceValue(func() fence {
	names := slices.Concat(moreCities, moreWords)
	var inWords []display.Namer
	for _, t := range []language.Tag{language.English, language.Spanish, language.Portuguese, language.French, language.German} {
		inWords = append(inWords, display.Regions(t))
	}
	for a := 'A'; a <= 'Z'; a++ {
		for b := 'A'; b <= 'Z'; b++ {
			r, err := language.ParseRegion(string([]rune{a, b}))
			if err != nil || !r.IsCountry() {
				continue
			}
			for _, in := range inWords {
				names = append(names, spec.Fold(in.Name(r)))
			}
		}
	}
	for _, p := range spec.PlaceFiles() {
		for _, c := range p.Cities {
			names = append(names, spec.Fold(c.Name), strings.ReplaceAll(c.Key, "_", " "))
		}
	}
	names = slices.DeleteFunc(names, func(s string) bool { return len(s) < 3 })
	begin := map[string][]string{}
	for i, name := range names {
		first := strings.FieldsFunc(name, notInWord)[0]
		begin[first] = append(begin[first], name)
		names[i] = regexp.QuoteMeta(name)
	}
	return fence{
		begin:    begin,
		names:    regexp.MustCompile(`(?:^|[^\p{L}\p{N}])(` + strings.Join(names, "|") + `)(?:$|[^\p{L}\p{N}])`),
		word:     regexp.MustCompile(`(?:^|[^\p{L}\p{N}_])([A-Z]{3})(?:$|[^\p{L}\p{N}_])`),
		tag:      regexp.MustCompile(`^(?:[a-z]{2,3}[-_])?([A-Z]{2})$`),
		currency: map[string]bool{},
	}
})

// in gives what a text names of a place in the world.
func (f fence) in(text string) (out []string) {
	folded := strings.ReplaceAll(spec.Fold(text), "_", " ")
	// Most texts have no name, and the expression with all of them is slow: it only runs over a text that has the letters of one.
	some := slices.ContainsFunc(strings.FieldsFunc(folded, notInWord), func(word string) bool {
		return slices.ContainsFunc(f.begin[word], func(name string) bool { return strings.Contains(folded, name) })
	})
	for at := 0; some && at < len(folded); { // one can start where the last one ended
		m := f.names.FindStringSubmatchIndex(folded[at:])
		if m == nil {
			break
		}
		out = append(out, folded[at+m[2]:at+m[3]])
		at += m[3]
	}
	for _, m := range f.word.FindAllStringSubmatch(strings.Join(strings.Fields(text), "  "), -1) {
		if _, err := currency.ParseISO(m[1]); err == nil {
			out = append(out, m[1])
		}
	}
	if m := f.tag.FindStringSubmatch(strings.TrimSpace(text)); m != nil {
		if r, err := language.ParseRegion(m[1]); err == nil && r.IsCountry() {
			out = append(out, m[1])
		}
	}
	return out
}

var twoCapitals = regexp.MustCompile(`\b[A-Z]{2}\b`)

// codesIn gives the two-letter codes of countries inside a sentence. In code they can be anything, so it is only for what the
// engine says.
func codesIn(text string) (out []string) {
	for _, x := range twoCapitals.FindAllString(text, -1) {
		if slices.Contains([]string{"AM", "PM", "MM", "DD"}, x) { // hours and days: 7:30 PM, HH:MM, YYYY-MM-DD
			continue
		}
		if r, err := language.ParseRegion(x); err == nil && r.IsCountry() {
			out = append(out, x)
		}
	}
	return out
}

var camel = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// The engine names no country, no city and no currency. If this fails, what you are adding goes in the file of a country
// (spec/places), in the one of a language (spec/words), in the settings of a program or in the definition of a site.
func TestTheEngineIsOfNoCountry(t *testing.T) {
	t.Parallel()
	f := newFence()
	used := map[string]bool{}
	check := func(file, where, text string) {
		for _, x := range f.in(text) {
			if slices.Contains(allowed[file], x) {
				used[file+" "+x] = true
				continue
			}
			t.Errorf("%s:%s names %s: %s", file, where, x, spec.Truncate(spec.CleanLine(text), 100))
		}
	}
	files := 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		path = filepath.ToSlash(path)
		if d.IsDir() && path != "." && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		if d.IsDir() || slices.ContainsFunc(ofSomewhere, func(p string) bool { return strings.HasPrefix(path, p) }) {
			return nil
		}
		switch {
		case strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go"):
			files++
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			var s scanner.Scanner
			set := token.NewFileSet()
			s.Init(set.AddFile(path, set.Base(), len(raw)), raw, nil, 0)
			for {
				pos, tok, text := s.Scan()
				if tok == token.EOF {
					return nil
				}
				line := strconv.Itoa(set.Position(pos).Line)
				switch tok {
				case token.IDENT:
					check(path, line, strings.ToLower(camel.ReplaceAllString(text, "$1 $2")))
				case token.STRING:
					if said, err := strconv.Unquote(text); err == nil {
						check(path, line, said)
					}
				}
			}
		case strings.HasSuffix(path, ".json"):
			files++
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			var v any
			if err := json.Unmarshal(raw, &v); err != nil {
				return err
			}
			var walk func(at string, v any)
			walk = func(at string, v any) {
				switch x := v.(type) {
				case string:
					check(path, at, x)
					if strings.HasPrefix(path, "spec/messages/") || strings.HasPrefix(path, "spec/toolsets/") {
						for _, c := range codesIn(x) {
							t.Errorf("%s:%s names %s: %s", path, at, c, spec.Truncate(spec.CleanLine(x), 100))
						}
					}
				case []any:
					for i, y := range x {
						walk(at+"/"+strconv.Itoa(i), y)
					}
				case map[string]any:
					for k, y := range x {
						check(path, at, k)
						walk(at+"/"+k, y)
					}
				}
			}
			walk("", v)
		}
		return nil
	})
	if err != nil || files < 60 {
		t.Fatal("it did not read the whole engine:", files, err)
	}
	for file, list := range allowed {
		for _, x := range list {
			if !used[file+" "+x] {
				t.Errorf("%s no longer names %s: take it out of allowed", file, x)
			}
		}
	}
}

func TestTheFenceSeesWhatItLooksFor(t *testing.T) {
	t.Parallel()
	f := newFence()
	for text, want := range map[string]string{
		"Shows in Bogotá for the day": "bogota", "America/Mexico_City": "mexico", "en São Paulo.": "sao paulo", "a site of Germany": "germany", "in pesos": "pesos",
		"use COP here": "COP", "es-CO": "CO", "JP": "JP", "Ciudad de México": "ciudad de mexico", "colombian shops": "colombian", "ventas en Alemania": "alemania",
	} {
		if got := f.in(text); !slices.Contains(got, want) {
			t.Errorf("%q: %v", text, got)
		}
	}
	if got := codesIn("Shops of CO at 7:30 PM"); !slices.Equal(got, []string{"CO"}) {
		t.Error("a code inside a sentence:", got)
	}
	for _, text := range []string{"GET", "the parish of", "calif", "A text of ours", "id", "POST", "", "how it costs"} {
		if got := f.in(text); len(got) > 0 {
			t.Errorf("%q: %v", text, got)
		}
	}
}
