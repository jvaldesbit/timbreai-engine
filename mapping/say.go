package mapping

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// spoken is a sentence in every language of a tool, or in one alone, under no name, when it is said the same in all.
type spoken map[string]value

func (s spoken) in(lang string) value {
	if v := s[lang]; v != nil {
		return v
	}
	return s[""]
}

const usual = "en" // the language of a toolset that does not say

// languagesOf are the ones a tool speaks: those of its toolset and its own.
func languagesOf(s spec.Toolset, p spec.ToolProgram) []string {
	out := []string{cmp.Or(s.Language, usual)}
	for _, l := range slices.Concat(slices.Sorted(maps.Keys(s.Texts)), slices.Sorted(maps.Keys(p.Texts))) {
		if !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// saying gives the sentence that a plain name stands for, in the best language for one, and which one it was.
func saying(s spec.Toolset, langs []string, lang, key string) (spec.Message, string, error) {
	for _, l := range append([]string{lang, usual, cmp.Or(s.Language, usual)}, langs...) {
		if m, ok := s.Texts[l].Say[key]; ok {
			return m, l, nil
		}
	}
	return nil, "", fmt.Errorf("say: the texts of %s have no %q", s.Kind, key)
}

// spokenIn compiles a sentence: a text with expressions inside braces, or the name of one in the texts of the toolset. With
// count, it is said in the plural of each language, and names the number n.
func (lang *dialect) spokenIn(s spec.Toolset, langs []string, say, count string, names []string) (spoken, error) {
	var number value
	if count != "" {
		var err error
		if number, _, err = lang.expression(count, names); err != nil {
			return nil, fmt.Errorf("count: %w", err)
		}
		names = append(slices.Clone(names), "n")
	}
	if !name.MatchString(say) {
		v, err := lang.sentenceOf(say, names)
		if err != nil {
			return nil, err
		}
		return spoken{"": counted("", number, map[string]value{"other": v})}, nil
	}
	out, ready := spoken{}, spoken{}
	for _, l := range langs {
		m, from, err := saying(s, langs, l, say)
		if err != nil {
			return nil, err
		}
		if ready[from] == nil {
			forms := map[string]value{}
			for form, text := range m {
				if forms[form], err = lang.sentenceOf(text, names); err != nil {
					return nil, fmt.Errorf("%s: %s: %w", from, say, err)
				}
			}
			if number == nil && len(forms) > 1 {
				return nil, fmt.Errorf("%s: %s: it has plural forms and the tool gives no count", from, say)
			}
			ready[from] = counted(from, number, forms)
		}
		out[l] = ready[from]
	}
	return out, nil
}

// counted chooses the plural form that a number takes in a language.
func counted(lang string, count value, forms map[string]value) value {
	if count == nil {
		return forms["other"]
	}
	return func(sc Scope) (any, error) {
		v, err := count(sc)
		if err != nil {
			return nil, err
		}
		n, ok := number(v)
		if !ok {
			return nil, fmt.Errorf("count: %v is not a number", v)
		}
		in := maps.Clone(sc)
		in["n"] = v
		say := forms[spec.Form(lang, n)]
		if say == nil {
			say = forms["other"]
		}
		return say(in)
	}
}

// told is a sentence of a rule, which has no expressions.
func (lang *dialect) told(s spec.Toolset, langs []string, say string) (spoken, error) {
	if !name.MatchString(say) {
		return spoken{"": func(Scope) (any, error) { return say, nil }}, nil
	}
	return lang.spokenIn(s, langs, say, "", nil)
}

// no is the failure of an input that is not written as its rule says.
func (r rule) no(input, lang string) error {
	v, err := r.say.in(lang)(nil)
	if s := Text(v); err == nil && s != "" {
		return ask(input, s)
	}
	return wrong(input, "input.bad_value", nil)
}

// words are the ones of a tool in a language, for its messages, its answer and its lines.
func (x Tool) words(lang string) map[string]any {
	out := map[string]any{}
	t, ok := x.Texts[lang]
	if !ok && len(x.Texts) > 0 { // its toolset speaks it and the tool does not
		if t, ok = x.Texts[usual]; !ok {
			t = x.Texts[slices.Min(slices.Collect(maps.Keys(x.Texts)))]
		}
	}
	for k, v := range t.Words {
		out[k] = v
	}
	return out
}
