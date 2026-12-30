package spec

import (
	"bytes"
	"cmp"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
)

// MessageFile has what the engine says in one language: its own sentences and, by the kind of each toolset, the ones of its
// tools. What the engine recognizes in the pages of others is not here: see WordFile. See docs/messages.md.
type MessageFile struct {
	Language string `json:"language"` // without a country: es, pt, zh-Hant
	// Messages are the sentences of the engine, by their key. A {name} in one is filled with a value.
	Messages map[string]Message `json:"messages,omitempty"`
	// Toolsets are what toolsets say in this language. What a toolset says itself in its Texts goes first.
	Toolsets map[string]ToolsetMessages `json:"toolsets,omitempty"`
}

// ToolsetMessages are the words of a toolset and of its tools.
type ToolsetMessages struct {
	SetTexts
	Tools map[string]ToolTexts `json:"tools,omitempty"`
}

// Message is a sentence, or one for each plural form that its language has: zero, one, two, few, many and other. In JSON, a
// text alone is the form other, which every message has.
type Message map[string]string

const otherForm = "other"

var pluralForms = map[plural.Form]string{plural.Zero: "zero", plural.One: "one", plural.Two: "two", plural.Few: "few", plural.Many: "many", plural.Other: otherForm}

func (m *Message) UnmarshalJSON(raw []byte) error {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		*m = Message{otherForm: one}
	} else if err := json.Unmarshal(raw, (*map[string]string)(m)); err != nil {
		return errors.New("a message is a text, or one text for each plural form")
	}
	return m.check()
}

func (m Message) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	x := json.NewEncoder(&b)
	x.SetEscapeHTML(false)
	var err error
	if one, ok := m[otherForm]; ok && len(m) == 1 {
		err = x.Encode(one)
	} else {
		err = x.Encode(map[string]string(m))
	}
	return b.Bytes(), err
}

func (m Message) check() error {
	for form, s := range m {
		if !slices.Contains(slices.Collect(maps.Values(pluralForms)), form) {
			return fmt.Errorf("%q is not a plural form", form)
		}
		if strings.TrimSpace(s) == "" {
			return fmt.Errorf("the form %s is empty", form)
		}
	}
	if m[otherForm] == "" {
		return errors.New(`the form "other" is needed`)
	}
	return nil
}

// Form is the plural form that a number takes in a language: with n things, few in Polish for 3 and other in English.
func Form(lang string, n float64) string {
	tag, err := language.Parse(lang)
	if err != nil {
		return otherForm
	}
	whole, decimals, _ := strings.Cut(strings.TrimPrefix(strconv.FormatFloat(n, 'f', -1, 64), "-"), ".")
	if len(whole) > 9 { // only its last digits count
		whole = "1" + whole[len(whole)-8:]
	}
	decimals = decimals[:min(len(decimals), 9)]
	i, _ := strconv.Atoi(whole)
	f, _ := strconv.Atoi(cmp.Or(decimals, "0"))
	return pluralForms[plural.Cardinal.MatchPlural(tag, i, len(decimals), len(decimals), f, f)]
}

// For is the sentence for a number of things, in the plural of a language.
func (m Message) For(lang string, n float64) string { return cmp.Or(m[Form(lang, n)], m[otherForm]) }

// Args are the values of a sentence, by name. The plural follows n.
type Args = map[string]any

// Phrase is something the engine says, before it has a language.
type Phrase struct {
	Key  string // in MessageFile.Messages
	Args Args
}

var gap = regexp.MustCompile(`\{([a-z_]+)\}`)

// fill puts the values in their places, once: what a value says is never read as a place.
func fill(s string, args Args) string {
	return gap.ReplaceAllStringFunc(s, func(at string) string {
		if v, ok := args[at[1:len(at)-1]]; ok {
			return plainNumber(v)
		}
		return at
	})
}

func plainNumber(v any) string {
	if n, ok := v.(float64); ok {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func (p Phrase) in(lang string, m Message) string {
	s := m[otherForm]
	switch n := p.Args["n"].(type) {
	case int:
		s = m.For(lang, float64(n))
	case float64:
		s = m.For(lang, n)
	}
	return fill(s, p.Args)
}

//go:embed messages/*.json
var messageFiles embed.FS

// MessageFiles are the ones that come with the engine. They are yours to change: each call gives new ones.
func MessageFiles() (out []MessageFile) {
	list, err := messageFiles.ReadDir("messages")
	if err != nil {
		panic(err)
	}
	for _, f := range list {
		out = append(out, readMessages(strings.TrimSuffix(f.Name(), ".json")))
	}
	return out
}

func readMessages(lang string) MessageFile {
	raw, err := messageFiles.ReadFile("messages/" + lang + ".json")
	if err != nil {
		panic(err)
	}
	x, err := ParseMessages(raw)
	if err != nil || x.Language != lang {
		panic(fmt.Sprint(lang, ": ", err)) // embedded: a test reads them
	}
	return x
}

func ParseMessages(raw []byte) (f MessageFile, err error) { return f, Decode(raw, MaxRule, &f) }

const lastLanguage = "en"

// english has every key of the engine: it is what is said when no other language has the sentence.
var english = sync.OnceValue(func() MessageFile { return readMessages(lastLanguage) })

// Messages are what an engine says, in all the languages it has. They never change once made, so many engines can share them.
type Messages struct{ files map[string]MessageFile }

// NewMessages joins some files. In two of the same language, the last one wins sentence by sentence, so a short file is enough
// to change what one says. A file does not need every sentence: the ones it lacks are said in another language, as Voice
// explains.
func NewMessages(files ...MessageFile) (*Messages, error) {
	m := &Messages{map[string]MessageFile{}}
	var bad error
	for _, f := range files {
		if !plainLanguage.MatchString(f.Language) {
			return nil, fmt.Errorf("messages: %q is not a language without its country, such as es", f.Language)
		}
		for _, key := range slices.Sorted(maps.Keys(f.Messages)) {
			if err := fits(key, f.Messages[key]); err != nil {
				bad = errors.Join(bad, fmt.Errorf("messages: %s: %s: %w", f.Language, key, err))
			}
		}
		for _, kind := range slices.Sorted(maps.Keys(f.Toolsets)) {
			for _, key := range slices.Sorted(maps.Keys(f.Toolsets[kind].Say)) {
				if err := f.Toolsets[kind].Say[key].check(); err != nil {
					bad = errors.Join(bad, fmt.Errorf("messages: %s: %s: %s: %w", f.Language, kind, key, err))
				}
			}
		}
		m.files[f.Language] = m.files[f.Language].plus(f)
	}
	return m, bad
}

// fits tells if a sentence can take the place of the one with the same key in English: with the same values, or fewer.
func fits(key string, m Message) error {
	known, ok := english().Messages[key]
	if !ok {
		return errors.New("the engine has no such sentence")
	}
	if err := m.check(); err != nil {
		return err
	}
	if len(m) > 1 && len(known) == 1 {
		return errors.New("it has no plural")
	}
	for _, s := range m {
		for _, at := range gap.FindAllString(s, -1) {
			if !strings.Contains(known[otherForm], at) {
				return fmt.Errorf("it is not given %s", at)
			}
		}
	}
	return nil
}

func (f MessageFile) plus(o MessageFile) MessageFile {
	out := MessageFile{Language: o.Language, Messages: map[string]Message{}, Toolsets: map[string]ToolsetMessages{}}
	for _, x := range []MessageFile{f, o} {
		maps.Copy(out.Messages, x.Messages)
		for kind, set := range x.Toolsets {
			had := out.Toolsets[kind]
			set.SetTexts = set.or(had.SetTexts)
			tools := maps.Clone(had.Tools)
			if tools == nil {
				tools = map[string]ToolTexts{}
			}
			for name, t := range set.Tools {
				tools[name] = t.or(tools[name])
			}
			set.Tools = tools
			out.Toolsets[kind] = set
		}
	}
	return out
}

// DefaultMessages has all the files that come with the engine.
var DefaultMessages = sync.OnceValue(func() *Messages {
	m, err := NewMessages(MessageFiles()...)
	if err != nil {
		panic(err) // embedded: a test reads them
	}
	return m
})

// Languages are the ones it has.
func (m *Messages) Languages() []string { return slices.Sorted(maps.Keys(m.files)) }

type languageKey struct{}

// WithLanguage asks for the answers of one call in another language than the one of the engine: for a person who writes in
// another. The sites are still asked in the one of the engine. See Voice.
func WithLanguage(ctx context.Context, lang string) context.Context {
	return context.WithValue(ctx, languageKey{}, lang)
}

// LanguageOf is the one that WithLanguage asked for, or nothing.
func LanguageOf(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	lang, _ := ctx.Value(languageKey{}).(string)
	return lang
}

// Voice is how an engine speaks in one call. What it has in no text of the language of the call it says in the one of the
// engine; then in English; and then in whichever language has it. A language with more parts, such as zh-Hant, also tries
// without them. The zero one speaks English.
type Voice struct {
	messages *Messages
	order    []string
}

// Voice is the one for a call: in the language of the Settings, unless WithLanguage asked for another.
func (s Settings) Voice(ctx context.Context) Voice {
	if !s.filled {
		s = s.Filled()
	}
	var order []string
	add := func(lang string) {
		tag, err := language.Parse(lang)
		if err != nil {
			return
		}
		for l := tag.String(); l != ""; l = l[:max(strings.LastIndex(l, "-"), 0)] {
			if !slices.Contains(order, l) {
				order = append(order, l)
			}
		}
	}
	add(LanguageOf(ctx))
	add(s.Language)
	add(lastLanguage)
	return Voice{s.Messages, order}
}

// Choose gives the language, of the ones there are, that this voice would rather speak. It is empty when there are none.
func (v Voice) Choose(have []string) string {
	for _, l := range append(slices.Clone(v.order), lastLanguage) {
		if slices.Contains(have, l) {
			return l
		}
	}
	if len(have) == 0 {
		return ""
	}
	return slices.Min(have)
}

// Say writes a phrase. A key that no language has gives the key.
func (v Voice) Say(p Phrase) string {
	if v.messages != nil {
		for _, l := range v.order {
			if m, ok := v.messages.files[l].Messages[p.Key]; ok {
				return p.in(l, m)
			}
		}
	}
	if m, ok := english().Messages[p.Key]; ok {
		return p.in(lastLanguage, m)
	}
	return p.Key
}

// Explain gives the same failure, with the same Code, in the words of this voice. What a program wrote in one itself stays as it
// is, and so does an error that is not an *Error.
func (v Voice) Explain(err error) error {
	e, ok := err.(*Error)
	if !ok || e == nil {
		return err
	}
	out := *e
	changed := false
	if e.said.Key != "" && e.Message == e.wrote {
		out.Message = v.Say(e.said)
		out.wrote = out.Message
		changed = out.Message != e.Message
	}
	if len(e.phrases) > 0 {
		out.Fields = maps.Clone(e.Fields)
		for at, p := range e.phrases {
			if out.Fields[at] == e.wroteIn[at] {
				out.Fields[at] = v.Say(p)
			}
		}
		out.wroteIn = maps.Clone(out.Fields)
		changed = true
	}
	if !changed {
		return err // the very same one, for who compares it
	}
	return &out
}
