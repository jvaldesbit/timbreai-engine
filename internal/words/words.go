// Package words finds the words of a text in any script, to compare them and to write addresses with them.
package words

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Is tells whether a character is part of a word: a letter, a mark written on one or a digit. The small letters of 1ª and
// xⁿ, and signs that are letters in no script, like the one of µg, are not.
func Is(r rune) bool {
	if r < utf8.RuneSelf {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
	}
	if longVowel(r) {
		return true
	}
	if unicode.Is(unicode.Common, r) {
		return unicode.IsDigit(r)
	}
	if unicode.Is(unicode.Latin, r) && unicode.In(r, unicode.Lo, unicode.Lm) {
		return false
	}
	return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r)
}

// longVowel is the mark of a long vowel in Japanese, whole and half width. Unicode gives it no script of its own.
func longVowel(r rune) bool { return r == 'ー' || r == 'ｰ' }

// Dense tells whether a character is of a script written without spaces between its words, or that joins them freely, as
// Korean does: 강남 is in 서울강남점.
func Dense(r rune) bool {
	return longVowel(r) || r >= utf8.RuneSelf && unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
}

// Compact tells whether a word is of a dense script, which says a lot in few characters.
func Compact(w string) bool { return strings.ContainsFunc(w, Dense) }

// Of gives the words of a text, folded. Where a script without spaces meets another one, a word ends.
func Of(s string) (out []string) {
	for _, run := range runs(s) {
		start, letter, before := 0, false, rune(0)
		for i, r := range run {
			if i > 0 && (Dense(before) && !Dense(r) || Dense(r) && !Dense(before) && letter) {
				out = append(out, run[start:i])
				start, letter = i, false
			}
			letter, before = letter || unicode.IsLetter(r), r
		}
		out = append(out, run[start:])
	}
	return out
}

// Slug writes a text as one piece of an address: río azul as rio-azul.
func Slug(s string) string { return strings.Join(runs(s), "-") }

func runs(s string) []string {
	return strings.FieldsFunc(spec.Fold(s), func(r rune) bool { return !Is(r) })
}

// Long tells whether a word has enough letters to say something on its own. One of a compact script always does.
func Long(w string, least int) bool { return utf8.RuneCountInString(w) >= least || Compact(w) }

// Text is a text ready to look for words in it.
type Text string

func Read(s string) Text { return Text(strings.Join(runs(s), " ")) }

// Has tells whether some word of the text starts with w or, with whole, is w. In scripts without spaces nobody can tell
// where a word starts, so there it is enough that w is in the text. A figure is never part of a longer one: 3月 is not 13月.
func (t Text) Has(w string, whole bool) bool {
	if w == "" {
		return false
	}
	first, _ := utf8.DecodeRuneInString(w)
	last, _ := utf8.DecodeLastRuneInString(w)
	for at := 0; ; {
		i := strings.Index(string(t[at:]), w)
		if i < 0 {
			return false
		}
		i += at
		before, _ := utf8.DecodeLastRuneInString(string(t[:i]))
		after, _ := utf8.DecodeRuneInString(string(t[i+len(w):]))
		if (i == 0 || apart(before, first)) && (!whole || i+len(w) == len(t) || apart(last, after)) {
			return true
		}
		_, size := utf8.DecodeRuneInString(w)
		at = i + size
	}
}

// apart tells whether a word can end between two characters.
func apart(a, b rune) bool { return a == ' ' || b == ' ' || Dense(a) || Dense(b) }

// Mentions tells whether a text has every word asked for. The ones with fewer letters than least do not count, so "de la"
// never decides. In scripts other than the Latin one they do when nothing else was asked, or ТВ would find everything.
func Mentions(in, asked string, least int, whole bool) bool {
	list := Of(asked)
	long := func(w string) bool { return Long(w, least) }
	latin := func(w string) bool { return !strings.ContainsFunc(w, func(r rune) bool { return r >= utf8.RuneSelf }) }
	if slices.ContainsFunc(list, long) || slices.ContainsFunc(list, latin) {
		list = slices.DeleteFunc(list, func(w string) bool { return !long(w) })
	}
	have := Read(in)
	return !slices.ContainsFunc(list, func(w string) bool { return !have.Has(w, whole) })
}
