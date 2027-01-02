package spec

import (
	"embed"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// WordFile has the words of one language that the engine looks for in the pages of others: what a form calls a card, how a
// shop names its search box, how it says thanks. They are not what the engine says to people: see Words.
//
// Most of them are found anywhere in a text, whatever the capitals, the accents and the marks between words. A space at an
// end of a word means that nothing else is joined to it there: " pin " is not in shipping. ^ at the start and $ at the end
// mean that the text starts or ends there. See docs/words.md.
type WordFile struct {
	// Language has no country: es, pt, zh-Hant. It is und in the one of the names that sites use in any language.
	Language string    `json:"language"`
	Form     FormWords `json:"form,omitzero"`
	Search   struct {
		Says  []string `json:"says,omitempty"`  // what a search box, or the button that opens it, says of itself
		Names []string `json:"names,omitempty"` // the whole name of its input, such as q
		Not   []string `json:"not,omitempty"`   // what a box for something else says, such as a newsletter
	} `json:"search,omitzero"`
	Paging struct {
		Next     []string `json:"next,omitempty"`     // what goes to the next page of a list says of itself
		Previous []string `json:"previous,omitempty"` // what goes back to the one before
		More     []string `json:"more,omitempty"`     // what adds more to the list
	} `json:"paging,omitzero"`
	Shop struct {
		Try  []string `json:"try,omitempty"`  // things to look for in a shop that says nothing of what it sells
		Skip []string `json:"skip,omitempty"` // whole words of a shop that are not something it sells
	} `json:"shop,omitzero"`
	Data struct {
		Fields     map[string][]string `json:"fields,omitempty"`      // whole names of a field, best first, by what it means: title, price…
		NotResults []string            `json:"not_results,omitempty"` // names of lists that are not what somebody looked for
		HasPrice   []string            `json:"has_price,omitempty"`   // names of what has a price inside
		OldPrice   []string            `json:"old_price,omitempty"`   // what the name of a price says when it is not the one to pay
	} `json:"data,omitzero"`
	Menu       []string            `json:"menu,omitempty"` // whole lines of a page that are only its buttons
	Singular   Singular            `json:"singular,omitzero"`
	Categories map[string][]string `json:"categories,omitempty"` // whole words that people use for each category of site
}

// FormWords are the ones that decide what an agent may do with a form.
type FormWords struct {
	Sensitive []string `json:"sensitive,omitempty"` // data that an agent never fills
	Consent   []string `json:"consent,omitempty"`   // what only the person can accept
	Payment   []string `json:"payment,omitempty"`   // what the button of a form that buys or pays says
	Trap      []string `json:"trap,omitempty"`      // a field left there for robots to fill
	Mail      []string `json:"mail,omitempty"`      // an email address
	Thanks    []string `json:"thanks,omitempty"`    // the site took what it was given
	Problem   []string `json:"problem,omitempty"`   // it did not. When both are there, this one counts
}

// Singular takes the plural off a word.
type Singular struct {
	Words   map[string]string `json:"words,omitempty"`   // the ones that follow no rule
	Endings []Ending          `json:"endings,omitempty"` // of the ones that fit, the longest is used
}

// Ending changes how a word ends, when it has at least some letters.
type Ending struct {
	End   string `json:"end"`
	To    string `json:"to"`
	Least int    `json:"least"`
}

const noLanguage = "und"

//go:embed words/*.json
var wordFiles embed.FS

// WordFiles are the ones that come with the engine. They are yours to change: each call gives new ones. The names that code
// uses in every language go first, because the first name of a field wins.
func WordFiles() (out []WordFile) {
	list, err := wordFiles.ReadDir("words")
	if err != nil {
		panic(err)
	}
	for _, f := range list {
		raw, err := wordFiles.ReadFile("words/" + f.Name())
		if err != nil {
			panic(err)
		}
		x, err := ParseWords(raw)
		if err != nil || x.Language+".json" != f.Name() {
			panic(fmt.Sprint(f.Name(), ": ", err)) // embedded: a test reads them
		}
		out = append(out, x)
	}
	first := func(f WordFile) int { return slices.Index([]string{"en", noLanguage}, f.Language) }
	slices.SortStableFunc(out, func(a, b WordFile) int { return first(b) - first(a) })
	return out
}

func ParseWords(raw []byte) (f WordFile, err error) { return f, Decode(raw, MaxRule, &f) }

// Vocabulary is what the engine looks for in pages, in all its languages at once: a page is understood whatever the language
// of the engine. It never changes once it is made, so many engines can share one.
type Vocabulary struct {
	sensitive, consent, payment, trap, mail, thanks, problem *Matcher
	searchSays, searchNot, notResults, hasPrice, oldPrice    *Matcher
	next, previous, more                                     *Matcher

	searchNames, skip, menu map[string]bool
	fields                  map[string][]string
	categories              map[string]*Matcher
	files                   map[string]WordFile // one for each language
}

// NewVocabulary joins some files. Two of the same language are added up, so a short file is enough to add words to one that
// comes with the engine; to replace that one, leave it out.
func NewVocabulary(files ...WordFile) (*Vocabulary, error) {
	if len(files) == 0 {
		return nil, errors.New("words: at least one language is needed")
	}
	v := &Vocabulary{searchNames: map[string]bool{}, skip: map[string]bool{}, menu: map[string]bool{}, fields: map[string][]string{},
		categories: map[string]*Matcher{}, files: map[string]WordFile{}}
	matchers := map[string]*Matcher{}
	var bad error
	fail := func(f WordFile, list, word string) {
		bad = errors.Join(bad, fmt.Errorf("words: %s: %s: %q has no letters", f.Language, list, word))
	}
	match := func(f WordFile, list string, words []string) *Matcher {
		m := matchers[list]
		if m == nil {
			m = &Matcher{}
			matchers[list] = m
		}
		for _, w := range words {
			if !m.add(w) {
				fail(f, list, w)
			}
		}
		return m
	}
	whole := func(f WordFile, list string, into map[string]bool, words []string, plain func(string) string) {
		for _, w := range words {
			if plain(w) == "" {
				fail(f, list, w)
			}
			into[plain(w)] = true
		}
	}
	for _, f := range files {
		if f.Language != noLanguage && !plainLanguage.MatchString(f.Language) {
			return nil, fmt.Errorf("words: %q is not a language without its country, such as es", f.Language)
		}
		v.sensitive = match(f, "form.sensitive", f.Form.Sensitive)
		v.consent = match(f, "form.consent", f.Form.Consent)
		v.payment = match(f, "form.payment", f.Form.Payment)
		v.trap = match(f, "form.trap", f.Form.Trap)
		v.mail = match(f, "form.mail", f.Form.Mail)
		v.thanks = match(f, "form.thanks", f.Form.Thanks)
		v.problem = match(f, "form.problem", f.Form.Problem)
		v.searchSays = match(f, "search.says", f.Search.Says)
		v.searchNot = match(f, "search.not", f.Search.Not)
		v.next = match(f, "paging.next", f.Paging.Next)
		v.previous = match(f, "paging.previous", f.Paging.Previous)
		v.more = match(f, "paging.more", f.Paging.More)
		v.notResults = match(f, "data.not_results", f.Data.NotResults)
		v.hasPrice = match(f, "data.has_price", f.Data.HasPrice)
		v.oldPrice = match(f, "data.old_price", f.Data.OldPrice)
		whole(f, "search.names", v.searchNames, f.Search.Names, FieldName)
		whole(f, "shop.skip", v.skip, f.Shop.Skip, spaced)
		whole(f, "menu", v.menu, f.Menu, spaced)
		for _, kind := range slices.Sorted(maps.Keys(f.Data.Fields)) {
			for _, w := range f.Data.Fields[kind] {
				name := FieldName(w)
				if name == "" {
					fail(f, "data.fields."+kind, w)
				} else if !slices.Contains(v.fields[kind], name) {
					v.fields[kind] = append(v.fields[kind], name)
				}
			}
		}
		for _, c := range slices.Sorted(maps.Keys(f.Categories)) {
			var words []string
			for _, w := range f.Categories[c] {
				words = append(words, wholeWord(w))
			}
			v.categories[c] = match(f, "categories."+c, words)
		}
		for _, x := range f.Singular.Endings {
			if x.End == "" || x.Least <= utf8.RuneCountInString(x.End) {
				bad = errors.Join(bad, fmt.Errorf("words: %s: singular: the ending %q must leave some letters", f.Language, x.End))
			}
		}
		v.files[f.Language] = v.files[f.Language].plus(f)
	}
	if bad != nil {
		return nil, bad
	}
	v.trap.also = trapName
	return v, nil
}

// trapName has the marks that programs leave in the name of a field. Nobody reads them, so they have no language.
var trapName = regexp.MustCompile(`(?i)(honeypot|\bhp[-_]|_gotcha|captcha|csrf|nonce|token|_wpcf7)`)

// plus keeps what is asked of one language at a time.
func (f WordFile) plus(o WordFile) WordFile {
	out := WordFile{Language: o.Language, Categories: map[string][]string{}}
	out.Shop.Try = slices.Concat(f.Shop.Try, o.Shop.Try)
	out.Singular = Singular{Words: map[string]string{}, Endings: slices.Concat(f.Singular.Endings, o.Singular.Endings)}
	for _, x := range []WordFile{f, o} {
		for many, one := range x.Singular.Words {
			out.Singular.Words[spaced(many)] = spaced(one)
		}
		for c, words := range x.Categories {
			out.Categories[c] = slices.Concat(out.Categories[c], words)
		}
	}
	return out
}

// DefaultVocabulary has all the files that come with the engine.
var DefaultVocabulary = sync.OnceValue(func() *Vocabulary {
	v, err := NewVocabulary(WordFiles()...)
	if err != nil {
		panic(err) // embedded: a test reads them
	}
	return v
})

// Languages are the ones it has.
func (v *Vocabulary) Languages() []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(v.files)), func(l string) bool { return l == noLanguage })
}

// Sensitive tells if a form asks for something that an agent never fills. When in doubt it says yes.
func (v *Vocabulary) Sensitive(text string) bool { return v.sensitive.MatchString(text) }

// Consent tells if a box accepts something that only the person can accept.
func (v *Vocabulary) Consent(text string) bool { return v.consent.MatchString(text) }

// Payment tells if a button buys or pays.
func (v *Vocabulary) Payment(text string) bool { return v.payment.MatchString(text) }

// Trap tells if a field is there for robots.
func (v *Vocabulary) Trap(text string) bool { return v.trap.MatchString(text) }

// Mail tells if a field takes an email address.
func (v *Vocabulary) Mail(text string) bool { return v.mail.MatchString(text) }

// Thanks tells if a text sounds like the site took what it was given. Ask Complains too: "not sent" also has a "sent".
func (v *Vocabulary) Thanks(text string) bool { return v.thanks.MatchString(text) }

// Complains tells if a text sounds like the site did not take what it was given.
func (v *Vocabulary) Complains(text string) bool { return v.problem.MatchString(text) }

// SearchInput tells if an input is a search box by its name.
func (v *Vocabulary) SearchInput(name string) bool {
	return v.searchNames[FieldName(name)] || v.searchSays.MatchString(name)
}

// SearchWords are the words that tell a search box, for a script that looks for one: see WordFile.Search.
func (v *Vocabulary) SearchWords() (says, names, not []string) {
	return slices.Clone(v.searchSays.words), slices.Sorted(maps.Keys(v.searchNames)), slices.Clone(v.searchNot.words)
}

// PagingWords are the words that tell what goes to another page of a list, for a script that looks for it: see WordFile.Paging.
func (v *Vocabulary) PagingWords() (next, previous, more []string) {
	return slices.Clone(v.next.words), slices.Clone(v.previous.words), slices.Clone(v.more.words)
}

// Trials are things to look for in a shop, in the first of the languages that has some, or in English.
func (v *Vocabulary) Trials(languages ...string) []string {
	for _, l := range append(languages, "en") {
		if list := v.files[l].Shop.Try; len(list) > 0 {
			return slices.Clone(list)
		}
	}
	return nil
}

// Skips tells if a word of a shop is not something it sells.
func (v *Vocabulary) Skips(word string) bool { return v.skip[spaced(word)] }

// Button tells if a line of a page is only one of its buttons.
func (v *Vocabulary) Button(line string) bool { return v.menu[spaced(line)] }

// Fields are the names of a field in the data of a page, best first, as FieldName writes them.
func (v *Vocabulary) Fields(kind string) []string { return slices.Clone(v.fields[kind]) }

// NotResults tells if a list of the data of a page is about something else, by its name.
func (v *Vocabulary) NotResults(name string) bool { return v.notResults.MatchString(name) }

// HasPrice tells if there can be a price inside what has this name.
func (v *Vocabulary) HasPrice(name string) bool { return v.hasPrice.MatchString(name) }

// OldPrice tells if the name of a price says that it is not the one to pay.
func (v *Vocabulary) OldPrice(name string) bool { return v.oldPrice.MatchString(name) }

// About counts the words of a category that a text has.
func (v *Vocabulary) About(category, text string) int {
	return v.categories[category].count(text)
}

// CategoryWords are the ones of a category in some languages, or in all of them when none is given.
func (v *Vocabulary) CategoryWords(category string, languages ...string) (out []string) {
	if len(languages) == 0 {
		languages = slices.Sorted(maps.Keys(v.files))
	}
	for _, l := range languages {
		for _, w := range v.files[l].Categories[category] {
			if !slices.Contains(out, w) {
				out = append(out, w)
			}
		}
	}
	return out
}

// Singular takes the plural off a word, as a language does. A language without rules leaves it as it is.
func (v *Vocabulary) Singular(language, word string) string {
	rules := v.files[language].Singular
	if one, ok := rules.Words[word]; ok {
		return one
	}
	best := Ending{}
	for _, x := range rules.Endings {
		if len(x.End) > len(best.End) && strings.HasSuffix(word, x.End) && utf8.RuneCountInString(word) >= x.Least {
			best = x
		}
	}
	return strings.TrimSuffix(word, best.End) + best.To
}

// Matcher finds some words in a text, as WordFile explains.
type Matcher struct {
	words []string
	also  *regexp.Regexp
}

func (m *Matcher) add(word string) bool {
	start, end := "", ""
	if rest, ok := strings.CutPrefix(word, "^"); ok {
		start, word = "^ ", rest
	} else if strings.HasPrefix(word, " ") {
		start = " "
	}
	if rest, ok := strings.CutSuffix(word, "$"); ok {
		end, word = " $", rest
	} else if strings.HasSuffix(word, " ") {
		end = " "
	}
	if word = spaced(word); word == "" {
		return false
	}
	// Names have their words together: creditcard.
	for _, w := range []string{word, strings.ReplaceAll(word, " ", "")} {
		if w = start + w + end; !slices.Contains(m.words, w) {
			m.words = append(m.words, w)
		}
	}
	return true
}

// MatchString tells if the text has one of the words.
func (m *Matcher) MatchString(text string) bool {
	if m.also != nil && m.also.MatchString(text) {
		return true
	}
	text = heard(text)
	return slices.ContainsFunc(m.words, func(w string) bool { return strings.Contains(text, w) })
}

func (m *Matcher) count(text string) (n int) {
	if m == nil {
		return 0
	}
	text = heard(text)
	for _, w := range m.words {
		if strings.Contains(text, w) {
			n++
		}
	}
	return n
}

// heard is a text ready to look for words in it: with a space around each one, and also with the pieces of a name apart, so
// userDNI2 has a DNI.
func heard(s string) string {
	out := "^ " + spaced(s) + " $"
	if apart := "^ " + spaced(pieces(s)) + " $"; apart != out {
		out += apart
	}
	return out
}

func inWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) }

// spaced is a text without accents, capitals or marks, with one space between its words.
func spaced(s string) string {
	return strings.Join(strings.FieldsFunc(Fold(s), func(r rune) bool { return !inWord(r) }), " ")
}

func pieces(s string) string {
	var b strings.Builder
	list := []rune(s)
	for i, r := range list {
		if i > 0 {
			p := list[i-1]
			next := i+1 < len(list) && unicode.IsLower(list[i+1])
			if unicode.IsUpper(r) && (unicode.IsLower(p) || unicode.IsUpper(p) && next) || unicode.IsDigit(r) != unicode.IsDigit(p) {
				b.WriteByte(' ')
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}

// FieldName is how the name of a field is compared: only its letters and numbers, without accents or capitals.
func FieldName(s string) string {
	return strings.Map(func(r rune) rune {
		if inWord(r) {
			return r
		}
		return -1
	}, Fold(s))
}

// unspaced tells if a letter is of a writing that puts no space between words, or that joins them freely.
func unspaced(r rune) bool {
	return r == 'ー' || unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
}

// wholeWord is a word that nothing is joined to, in the writings that tell.
func wholeWord(w string) string {
	if w = strings.TrimSpace(w); strings.ContainsFunc(w, unspaced) {
		return w
	}
	return " " + w + " "
}
