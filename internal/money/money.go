// Package money reads and writes amounts: how each country writes its figures, how many decimals each currency has, and
// which marks on a page name a currency. What a country does comes from golang.org/x/text; the rest is in marks.json.
package money

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/currency"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

//go:embed marks.json
var marksFile []byte

// marks are what x/text does not know.
var marks = func() (out struct {
	// Minor are the digits of the minor unit of ISO 4217, when they are not two. Systems that write amounts in minor units
	// count by them, also in the countries where nobody uses cents, for which Digits gives zero.
	Minor map[string]int `json:"minor"`
	// Words are the ways to write a currency besides its code, with the code when only one is written so.
	Words map[string]string `json:"words"`
}) {
	if err := json.Unmarshal(marksFile, &out); err != nil {
		panic(err) // embedded: a test reads it
	}
	return out
}()

// Place is a country with a currency: how its prices are written. Nothing in it changes once it is made.
type Place struct {
	print   *message.Printer
	coin    currency.Unit
	known   bool   // it has a currency
	decimal rune   // before the decimals. What it writes between thousands is not needed: it is any other mark
	spaced  bool   // it writes a space between thousands
	symbol  string // of its currency, as people there write it
}

type placeKey struct{ country, code string }

var places sync.Map // placeKey → Place

// Of gives a country with one of its currencies, or with the one people pay with there when code is empty.
//
// It goes by what most people speak in the country, and not by the language of who reads: prices in the shops of a place
// are written one way.
func Of(country, code string) Place {
	key := placeKey{country, code}
	if p, ok := places.Load(key); ok {
		return p.(Place)
	}
	region, _ := language.ParseRegion(country)
	base, _ := language.Make("und-" + country).Base()
	tag, _ := language.Compose(base, region)
	if latin, err := tag.SetTypeForKey("nu", "latn"); err == nil { // the digits that prices on the web have
		tag = latin
	}
	p := Place{print: message.NewPrinter(tag), decimal: '.'}
	if p.coin, p.known = unit(code); !p.known {
		p.coin, p.known = currency.FromRegion(region)
	}
	for _, r := range p.print.Sprintf("%.1f", 1.5) {
		if !unicode.IsDigit(r) {
			p.decimal = r
		}
	}
	if p.known {
		p.symbol = p.print.Sprint(currency.NarrowSymbol(p.coin))
	}
	p.spaced = strings.ContainsFunc(p.print.Sprintf("%.0f", 1234567.0), unicode.IsSpace)
	if len(country) == 2 && (code == "" || p.known) { // what comes from a page does not fill the memory
		places.Store(key, p)
	}
	return p
}

func unit(code string) (currency.Unit, bool) {
	if len(code) != 3 || code != strings.ToUpper(code) {
		return currency.Unit{}, false
	}
	u, err := currency.ParseISO(code)
	return u, err == nil && u != currency.XXX
}

// Known tells if a text is the code of a currency, in capitals.
func Known(code string) bool { _, ok := unit(code); return ok }

// Code is the one of the currency of the place, or nothing.
func (p Place) Code() string {
	if !p.known {
		return ""
	}
	return p.coin.String()
}

// Digits are the decimals that people write in a currency: none in yens, two in euros, three in Kuwaiti dinars.
func (p Place) Digits(code string) int {
	coin, known := unit(code)
	if !known {
		coin, known = p.coin, p.known
	}
	if !known {
		return 2
	}
	digits, _ := currency.Standard.Rounding(coin)
	return digits
}

// Minor are the digits of the minor unit of a currency in ISO 4217, which is how systems count. It is two for the peso of
// Colombia, although nobody writes its cents.
func (p Place) Minor(code string) int {
	if !Known(code) {
		code = p.Code()
	}
	if n, ok := marks.Minor[code]; ok {
		return n
	}
	return 2
}

// Units turns an amount as the engine writes it, such as 12.99, into the minor units of its currency: 1299. It says no when
// the currency is not known, or when the text is not one amount that is zero or more.
func Units(amount, code string) (int64, bool) {
	if !Known(code) {
		return 0, false
	}
	v, err := strconv.ParseFloat(amount, 64)
	if err != nil || !(v >= 0) { // also NaN
		return 0, false
	}
	v = math.Round(v * math.Pow10(Place{}.Minor(code)))
	if v > 1<<53-1 { // the largest whole number that every reader of JSON understands
		return 0, false
	}
	return int64(v), true
}

// Round leaves an amount with that many decimals.
func Round(v float64, digits int) float64 {
	whole := math.Pow10(digits)
	return math.Round(v*whole) / whole
}

// Write writes an amount as the country does. The money of another place goes with its code, so nobody takes it for
// theirs. Cents are only written when there are some.
func (p Place) Write(v float64, code string) string {
	sign, digits := p.symbol, p.Digits("")
	if code = strings.ToUpper(strings.TrimSpace(code)); code != "" && code != p.Code() {
		if sign, digits = code, 2; Known(code) {
			digits = p.Digits(code)
		}
	}
	if v = Round(v, digits); v == math.Trunc(v) {
		digits = 0
	}
	out := p.print.Sprintf("%."+strconv.Itoa(digits)+"f", math.Abs(v))
	if v < 0 {
		out = "-" + out
	}
	return strings.TrimSpace(sign + " " + out)
}

// Figure finds the amounts in a text, with any mark between thousands: 1 250,50 and 1'250.50 too.
const Figure = `[0-9]{1,3}(?:[\s\p{Zs}'´` + "`" + `\x{2018}\x{2019}\x{2bc}][0-9]{3})+(?:[.,][0-9]+)?|[0-9][0-9.,]*`

var figure = regexp.MustCompile(Figure)

// plain writes the digits and the marks of other scripts as the ones of ours.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r <= unicode.MaxASCII:
			return r
		case r == '٫' || r == '．':
			return '.'
		case r == '٬' || r == '，':
			return ','
		case unicode.IsDigit(r): // each script has its ten together
			n := rune(0)
			for n < 9 && unicode.IsDigit(r-n-1) {
				n++
			}
			return '0' + n
		}
		return r
	}, s)
}

// Split tells which mark of a figure goes before its decimals, or 0 when it has none. The figure almost always says it. It
// does not, and sure is false, when its only mark has three digits after it: 1.500 can be over a thousand or not.
func Split(figure string) (mark byte, sure bool) {
	c, d := strings.LastIndexByte(figure, ','), strings.LastIndexByte(figure, '.')
	last := max(c, d)
	if last < 0 {
		return 0, true
	}
	mark = figure[last]
	switch whole := figure[:last]; {
	case strings.IndexByte(whole, mark) >= 0:
		return 0, true // it comes twice: it separates thousands
	case min(c, d) >= 0 || len(figure)-last != 4 || strings.Trim(whole, "0") == "":
		return mark, true
	}
	return mark, false
}

// Mark is Split for a site that nobody described. No price has three decimals but in the currencies that do.
func (p Place) Mark(figure string) byte {
	mark, sure := Split(figure)
	if !sure && (p.Digits("") != 3 || rune(mark) != p.decimal) {
		return 0
	}
	return mark
}

// value is the number of a figure once its mark of decimals is known.
func value(figure string, mark byte) (float64, bool) {
	n := strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9':
			return r
		case r == rune(mark):
			return '.'
		}
		return -1
	}, figure)
	v, err := strconv.ParseFloat(n, 64)
	return v, err == nil && !math.IsInf(v, 0)
}

// only keeps the digits, the comma and the dot of a figure, without the dot of the end of a sentence or of "12.-".
func only(figure string) string {
	return strings.TrimRight(strings.Map(func(r rune) rune {
		if r == '.' || r == ',' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, figure), ".,")
}

// Read gives the number in an amount that the country writes, with its currency before or after or without it. A text that
// says anything else, or that has more than one figure, is not an amount.
func (p Place) Read(s string) (float64, bool) {
	s = plain(s)
	at := figure.FindAllStringIndex(s, 2)
	if len(at) != 1 {
		return 0, false
	}
	before, after := s[:at[0][0]], s[at[0][1]:]
	if !p.names(before) || !p.names(after) {
		return 0, false
	}
	n := only(s[at[0][0]:at[0][1]])
	mark, sure := Split(n)
	if !sure && rune(mark) != p.decimal {
		mark = 0
	}
	v, ok := value(n, mark)
	if strings.ContainsAny(before, "-−") {
		v = -v
	}
	return v, ok
}

// names tells if there is nothing but a currency beside a figure.
func (p Place) names(s string) bool {
	for _, w := range strings.Fields(s) {
		if w = trim(sign.ReplaceAllString(w, "")); w == "" {
			continue
		}
		if _, ok := p.word(w); !ok {
			return false
		}
	}
	return true
}

func trim(s string) string { return strings.Trim(s, ".,:-−–—") }

// word tells if a text is a way to write a currency, and gives its code when it has only one.
func (p Place) word(s string) (code string, ok bool) {
	for _, w := range []string{s, trim(s)} {
		if code, ok = marks.Words[w]; ok {
			return code, true
		}
		if Known(w) {
			return w, true
		}
		if w != "" && w == p.symbol {
			return p.Code(), true
		}
	}
	if r, size := utf8.DecodeRuneInString(s); size < len(s) && unicode.In(r, unicode.Han, unicode.Hangul) { // no space after it
		return p.word(s[:size])
	}
	return "", false
}

// A sign, with the letters that tell whose it is: US$, R$, U$S. What is beside a figure is a sign, or a code or a word.
const oneSign = `\p{L}{0,3}\p{Sc}(?:S\b)?`

var (
	sign       = regexp.MustCompile(oneSign)
	signBefore = regexp.MustCompile(`(` + oneSign + `)\s?$`)
	signAfter  = regexp.MustCompile(`^[-–]{0,2}\s?(` + oneSign + `)`)
	wordBefore = regexp.MustCompile(`(?:^|[^\p{L}\p{M}\p{N}])([\p{L}\p{M}./]+)\s?$`)
	wordAfter  = regexp.MustCompile(`^[-–]{0,2}\s?([\p{L}\p{M}./]+)`)
)

func beside(p *regexp.Regexp, s string) string {
	if m := p.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

// codeOf is the currency of a sign, whose first letters may be the end of another word.
func (p Place) codeOf(sign string) string {
	for sign != "" {
		if code, ok := p.word(sign); ok {
			return code
		}
		_, size := utf8.DecodeRuneInString(sign)
		sign = sign[size:]
	}
	return ""
}

// Price is a figure of a page with what the page says of its currency.
type Price struct {
	figure string
	Code   string // nothing when the page does not tell, as with a plain $
}

// Only gives the price in a text that has one figure, whatever else it says.
func (p Place) Only(s string) (Price, bool) {
	s = plain(s)
	at := figure.FindAllStringIndex(s, 2)
	if len(at) != 1 {
		return Price{}, false
	}
	before, after := s[:at[0][0]], s[at[0][1]:]
	after = strings.TrimSpace(sign.ReplaceAllString(after, "")) // $ 5 USD: the code tells more than the sign
	code, _ := p.word(beside(wordAfter, after))
	if code == "" {
		code, _ = p.word(beside(wordBefore, sign.ReplaceAllString(before, " ")))
	}
	if code == "" {
		code = cmp.Or(p.codeOf(beside(signBefore, before)), p.codeOf(beside(signAfter, s[at[0][1]:])))
	}
	return Price{only(s[at[0][0]:at[0][1]]), code}, true
}

// InText gives the first price of a longer text: a figure with a currency beside it. The ones with a sign are looked for
// apart from the ones with a code or a word, which are less sure: in "50 GEL" there may be no price.
func (p Place) InText(s string, words bool) (Price, bool) {
	s = plain(s)
	left, right := signBefore, signAfter
	if words {
		left, right = wordBefore, wordAfter
	}
	is := func(w string) (string, bool) {
		if words {
			return p.word(w)
		}
		return p.codeOf(w), w != ""
	}
	all := figure.FindAllStringIndex(s, 60)
	for i, x := range all {
		text, rest := s[x[0]:x[1]], s[x[1]:]
		if code, ok := is(beside(left, s[:x[0]])); ok {
			if j := strings.IndexFunc(text, unicode.IsSpace); j > 0 && !p.spaced { // $2 500 ml: here no space separates thousands
				text = text[:j]
			} else if w := beside(wordAfter, rest); code == "" && Known(w) { // $ 5 USD
				code = w
			}
			return Price{only(text), code}, true
		}
		mine := beside(right, rest)
		code, ok := is(mine)
		if !ok {
			continue
		}
		if !words && i+1 < len(all) { // in "3 $ 12" the sign is of the next one, and in "12,50 € 3" of this one
			next := s[all[i+1][0]:all[i+1][1]]
			between := strings.TrimSpace(s[x[1]:all[i+1][0]])
			if between == mine && (strings.HasSuffix(mine, "$") || !strings.ContainsAny(only(text), ".,") && strings.ContainsAny(only(next), ".,")) {
				continue
			}
		}
		return Price{only(text), code}, true
	}
	return Price{}, false
}

// homes are the countries of the currencies that only one has.
var homes = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	for q := currency.Query(); q.Next(); {
		code, region := q.Unit().String(), q.Region().String()
		if out[code] != "" && out[code] != region {
			region = "ZZ"
		}
		out[code] = region
	}
	return out
})

// Amount is the number of a price of a site that nobody described. code is its currency, when something besides the text
// of the price tells it.
func (p Place) Amount(x Price, code string) (float64, bool) {
	if code = cmp.Or(x.Code, code); Known(code) && code != p.Code() {
		p = Of(homes()[code], code)
	}
	return value(x.figure, p.Mark(x.figure))
}
