package spec

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
	"golang.org/x/text/width"
)

// CleanText trims and drops control characters; it keeps line breaks and tabs.
func CleanText(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == utf8.RuneError || unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s))
}

// CleanLine is CleanText collapsed to a single line.
func CleanLine(s string) string { return strings.Join(strings.Fields(CleanText(s)), " ") }

// Truncate cuts to at most n characters.
func Truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(Cut(s, n))
}

// Cut gives the first n characters. It leaves out a letter whole rather than without its marks, which in some scripts
// would make it another one.
func Cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	const joiner = '\u200d' // holds together what is seen as one character
	for i := n; i > 0; i-- {
		if !unicode.IsMark(r[i]) && r[i] != joiner && r[i-1] != joiner {
			return string(r[:i])
		}
	}
	return string(r[:n])
}

// Fold writes a text the way people search it: in lower case, without accents, with ß as ss, ł as l, digits as 0-9, and
// wide or narrow characters as the usual ones. The marks that make a letter another one stay: が is not か.
func Fold(s string) string {
	s = CleanText(s)
	if !strings.ContainsFunc(s, func(r rune) bool { return r >= utf8.RuneSelf }) {
		return strings.ToLower(s)
	}
	var b strings.Builder
	base := rune(0) // the character that the marks are written on
	for _, r := range norm.NFD.String(width.Fold.String(joined(s))) {
		switch {
		case unseen(r):
			continue
		case unicode.Is(unicode.Mn, r):
			if makesLetter(base, r) {
				b.WriteRune(r)
			}
			continue
		}
		r = unicode.ToLower(r)
		if !unicode.IsMark(r) {
			base = r
		}
		if plain, ok := plainLetters[r]; ok {
			b.WriteString(plain)
		} else {
			b.WriteRune(digit(r))
		}
	}
	return norm.NFC.String(b.String())
}

// Letters that Unicode does not take apart, as people write them without their key.
var plainLetters = map[rune]string{'ß': "ss", 'æ': "ae", 'œ': "oe", 'ø': "o", 'ł': "l", 'đ': "d", 'ð': "d", 'þ': "th", 'ħ': "h", 'ŧ': "t", 'ı': "i",
	'ς': "σ"} // the one that ends a word in Greek

// joined takes apart the characters that stand for several letters, or for a letter in one place of a word: ﬁ is fi.
func joined(s string) string {
	form := func(r rune) bool { return r >= 0xFB00 && r <= 0xFDFF || r >= 0xFE70 && r <= 0xFEFC }
	if !strings.ContainsFunc(s, form) {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if form(r) {
			b.WriteString(norm.NFKC.String(string(r)))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// unseen are the characters that only say how to draw the others: where a word can be cut, which letters join, which way
// the text runs, and the stroke that makes an Arabic word longer.
func unseen(r rune) bool {
	return r == 0xAD || r == 0x640 || r == 0x61C || r >= 0x200C && r <= 0x200F || r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069
}

// makesLetter tells whether a mark is part of the letter it is written on. In Latin and Greek people search without them,
// and in Hebrew and Arabic without the vowels. In Cyrillic й is a letter of its own, but ё and the stress are not typed.
func makesLetter(base, mark rune) bool {
	switch {
	case !unicode.IsLetter(base) || unicode.Is(unicode.Variation_Selector, mark):
		return false
	case unicode.In(base, unicode.Latin, unicode.Greek, unicode.Hebrew, unicode.Syriac):
		return false
	case unicode.In(base, unicode.Cyrillic, unicode.Arabic):
		one := norm.NFC.String(string([]rune{base, mark}))
		return utf8.RuneCountInString(one) == 1 && !strings.Contains("ёѐѝأإآ", one)
	}
	return true
}

// digit writes the digits of any script as 0-9. Unicode keeps each set in order, in blocks of ten.
func digit(r rune) rune {
	if r < utf8.RuneSelf || !unicode.IsDigit(r) {
		return r
	}
	n := rune(0)
	for unicode.IsDigit(r - n - 1) {
		n++
	}
	return '0' + n%10
}
