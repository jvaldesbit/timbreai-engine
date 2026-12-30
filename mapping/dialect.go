package mapping

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/expr-lang/expr"
	"golang.org/x/text/currency"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// dialect is how expressions are compiled for one engine: the same functions for all, and the ones that depend on where
// its people live. Nothing in it changes once it is made.
type dialect struct {
	functions []expr.Option
	zone      *time.Location
}

func dialectOf(s spec.Settings) *dialect {
	s = s.Filled()
	return &dialect{slices.Concat(functions, placed(s.Zone, numbersOf(s.Country)), registered), s.Zone}
}

func (lang *dialect) today(now time.Time) string { return now.In(lang.zone).Format(time.DateOnly) }

// numbers is how a country writes an amount of money.
type numbers struct {
	print *message.Printer
	coin  currency.Unit // the one people pay with there
	known bool          // it has one
	plain *strings.Replacer
}

// numbersOf goes by what most people speak in the country, and not by the language of the engine: prices in the shops of a
// place are written one way, whoever reads them.
func numbersOf(country string) numbers {
	region, _ := language.ParseRegion(country)
	base, _ := language.Make("und-" + country).Base()
	tag, _ := language.Compose(base, region)
	if latin, err := tag.SetTypeForKey("nu", "latn"); err == nil { // the digits that prices on the web have
		tag = latin
	}
	n := numbers{print: message.NewPrinter(tag)}
	n.coin, n.known = currency.FromRegion(region)
	var marks []string
	if n.known {
		marks = append(marks, n.coin.String(), "", n.symbol(), "")
	}
	for _, r := range n.print.Sprintf("%.0f", 1234567.0) {
		if !unicode.IsDigit(r) {
			marks = append(marks, string(r), "")
		}
	}
	for _, r := range n.print.Sprintf("%.1f", 1.5) {
		if !unicode.IsDigit(r) {
			marks = append(marks, string(r), ".")
		}
	}
	n.plain = strings.NewReplacer(marks...)
	return n
}

func (n numbers) symbol() string { return n.print.Sprint(currency.NarrowSymbol(n.coin)) }

// read gives the number in an amount as the country writes it.
func (n numbers) read(s string) (float64, bool) {
	return number(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.Is(unicode.Sc, r) || r == '\'' {
			return -1
		}
		return r
	}, n.plain.Replace(s)))
}

// money writes an amount as the country does. The money of another place goes with its code, so nobody takes it for theirs.
// Cents are only written when there are some.
func (n numbers) money(v float64, code string) string {
	coin, known, sign := n.coin, n.known, ""
	if known {
		sign = n.symbol()
	}
	if code = strings.ToUpper(strings.TrimSpace(code)); code != "" && (!known || code != coin.String()) {
		sign = code
		other, err := currency.ParseISO(code)
		coin, known = other, err == nil
	}
	digits := 2
	if known {
		digits, _ = currency.Standard.Rounding(coin)
	}
	whole := math.Pow10(digits)
	v = math.Round(v*whole) / whole
	if v == math.Trunc(v) {
		digits = 0
	}
	out := n.print.Sprintf("%."+strconv.Itoa(digits)+"f", math.Abs(v))
	if v < 0 {
		out = "-" + out
	}
	return strings.TrimSpace(sign + " " + out)
}
