package mapping

import (
	"cmp"
	"errors"
	"fmt"
	"html"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/expr-lang/expr"

	"github.com/jvaldesbit/timbreai-engine/internal/charset"
	"github.com/jvaldesbit/timbreai-engine/internal/money"
	"github.com/jvaldesbit/timbreai-engine/internal/words"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// kit is where functions are written down, each with how many values it takes.
type kit struct{ options []expr.Option }

func (k *kit) add(name string, least, most int, f func([]any) (any, error)) {
	k.options = append(k.options, expr.Function(name, func(in ...any) (any, error) {
		if len(in) < least || len(in) > most {
			return nil, errors.New(name + " takes another number of values")
		}
		return f(in)
	}))
}

func (k *kit) text(name string, f func(string) string) {
	k.add(name, 1, 1, func(in []any) (any, error) { return f(Text(in[0])), nil })
}

func (k *kit) moment(name string, f func(time.Time) string) {
	k.text(name, func(s string) string {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return ""
		}
		return f(t)
	})
}

func noCharset(label string) error {
	return fmt.Errorf("escape: there is no encoding %q to write in, such as shift_jis or windows-1251", label)
}

// functions are the only ones a definition can call, besides those of the language (filter, map, len, sum, join…).
// The ones of placed go with them. None can reach the network, the disk or a key, and every one serves any site.
var functions = func() []expr.Option {
	var k kit
	add, text := k.add, k.text
	pattern := func(name string, p *regexp.Regexp) {
		text(name, func(s string) string {
			if p.MatchString(s) {
				return s
			}
			return ""
		})
	}

	// Texts.
	text("clean", spec.CleanLine)
	text("fold", spec.Fold)
	text("upper", strings.ToUpper) // these three replace the ones of the language, which fail when the value is missing
	text("lower", strings.ToLower)
	add("join", 2, 2, func(in []any) (any, error) {
		var parts []string
		for _, x := range list(in[0]) {
			if s := Text(x); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, Text(in[1])), nil
	})
	text("slug", words.Slug)
	text("dashes", func(s string) string {
		return url.PathEscape(strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", "-")))
	})
	add("escape", 1, 2, func(in []any) (any, error) { // any text as one piece of an address, in UTF-8 or in the encoding that the site reads
		label := ""
		if len(in) == 2 {
			if label = Text(in[1]); charset.Name(label) == "" {
				return nil, noCharset(label)
			}
		}
		return strings.ReplaceAll(charset.Query(label, Text(in[0])), "+", "%20"), nil
	})
	text("unescape", func(s string) string { out, _ := url.PathUnescape(s); return out })
	text("pathof", func(s string) string { // /a/b of https://site.co/a/b?c
		u, err := url.Parse(strings.TrimSpace(s))
		if err != nil {
			return ""
		}
		return u.EscapedPath()
	})
	add("within", 2, 2, func(in []any) (any, error) { // an address of a site, or one without a host
		u, err := url.Parse(strings.TrimSpace(Text(in[0])))
		return err == nil && (u.Host == "" || spec.OwnHost(Text(in[1]), u.Hostname())), nil
	})
	text("untag", func(s string) string { // what a piece of a page says
		return spec.CleanLine(html.UnescapeString(tag.ReplaceAllString(unseen.ReplaceAllString(s, " "), " ")))
	})
	text("trimzero", func(s string) string { return strings.TrimPrefix(s, "0") })
	text("capital", func(s string) string {
		r := []rune(strings.ToLower(spec.CleanLine(s)))
		if len(r) == 0 {
			return ""
		}
		return strings.ToUpper(string(r[0])) + string(r[1:])
	})
	pattern("key", regexp.MustCompile(`^[a-z0-9-]{1,200}$`))
	pattern("uuid", regexp.MustCompile(`^[0-9a-f-]{36}$`))
	pattern("positive", regexp.MustCompile(`^[1-9]\d{0,17}$`))
	filler := regexp.MustCompile(`^\d?0+$`) // a phone such as 3000000 is there to fill a form
	text("phone", func(s string) string {
		if filler.MatchString(s) {
			return ""
		}
		return s
	})
	add("cut", 2, 2, func(in []any) (any, error) {
		n, ok := number(in[1])
		if !ok || n < 0 {
			return nil, errors.New("cut needs how many letters")
		}
		s := Text(in[0])
		return spec.Cut(s, int(min(n, float64(len(s))))), nil
	})
	add("before", 2, 2, func(in []any) (any, error) {
		s, _, _ := strings.Cut(Text(in[0]), Text(in[1]))
		return strings.TrimSpace(s), nil
	})
	add("after", 2, 2, func(in []any) (any, error) {
		_, s, _ := strings.Cut(Text(in[0]), Text(in[1]))
		return strings.TrimSpace(s), nil
	})
	// found gives the groups of a pattern in a text, or nothing.
	add("found", 2, 2, func(in []any) (any, error) {
		p, err := patternOf(Text(in[1]))
		if err != nil {
			return nil, err
		}
		if m := p.FindStringSubmatch(Text(in[0])); m != nil {
			return list(m), nil
		}
		return nil, nil
	})
	add("foundAll", 2, 2, func(in []any) (any, error) {
		p, err := patternOf(Text(in[1]))
		if err != nil {
			return nil, err
		}
		out := []any{}
		for _, m := range p.FindAllStringSubmatch(Text(in[0]), 500) {
			out = append(out, list(m))
		}
		return out, nil
	})
	add("without", 2, 2, func(in []any) (any, error) {
		p, err := patternOf(Text(in[1]))
		if err != nil {
			return nil, err
		}
		return spec.CleanLine(p.ReplaceAllString(Text(in[0]), " ")), nil
	})
	add("cells", 1, 1, func(in []any) (any, error) { return cellsOf(Text(in[0])) }) // the rows of the tables of a piece of a page
	add("texts", 1, 8, func(in []any) (any, error) {                                // the ones that are not empty, with a space between them
		var parts []string
		for _, x := range in {
			if s := spec.CleanLine(Text(x)); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " "), nil
	})
	add("either", 2, 8, func(in []any) (any, error) { // the first that is not empty
		for _, x := range in {
			if x != nil && x != "" {
				return x, nil
			}
		}
		return "", nil
	})
	// mentions is true when every word asked for starts some word of the text, whatever the accents. The short ones
	// do not count, so "de la" never decides; mentionsAll counts them: 2D is not 3D. In a script without spaces, like the
	// Japanese one, the word can be anywhere in the text.
	add("mentions", 2, 2, func(in []any) (any, error) { return words.Mentions(Text(in[0]), Text(in[1]), 3, false), nil })
	add("mentionsAll", 2, 2, func(in []any) (any, error) { return words.Mentions(Text(in[0]), Text(in[1]), 1, false), nil })
	// mentionsWhole wants the words whole: papa is not papaya. singular takes the plural off them first.
	add("mentionsWhole", 2, 2, func(in []any) (any, error) {
		return words.Mentions(Text(in[0]), Text(in[1]), 3, true), nil
	})

	// Days and hours.
	add("clock", 1, 1, func(in []any) (any, error) {
		if n, ok := Minutes(Text(in[0])); ok {
			return n, nil
		}
		return nil, nil
	})
	add("msday", 2, 2, func(in []any) (any, error) { // /Date(1798050600000)/ in the zone the site keeps, in hours from UTC
		n, ok := number(in[1])
		ms, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(Text(in[0]), "/Date("), ")/"), 10, 64)
		if !ok || err != nil {
			return "", nil
		}
		return time.UnixMilli(ms).In(time.FixedZone("site", int(n*3600))).Format(time.DateOnly), nil
	})

	add("nextdays", 2, 2, func(in []any) (any, error) {
		t, err := time.Parse(time.DateOnly, Text(in[0]))
		n, ok := number(in[1])
		if err != nil || !ok || n < 1 || n > 31 {
			return nil, errors.New("nextdays needs a day and how many, up to 31")
		}
		out := []any{}
		for i := range int(n) {
			d := t.AddDate(0, 0, i)
			out = append(out, map[string]any{"date": d.Format(time.DateOnly), "day": d.Day(), "month": int(d.Month()), "year": d.Year()})
		}
		return out, nil
	})
	add("nearday", 3, 3, func(in []any) (any, error) { // a day written without its year is the one closest to today
		now, err := time.Parse(time.DateOnly, Text(in[0]))
		m, isM := number(in[1])
		d, isD := number(in[2])
		if err != nil || !isM || !isD || m < 1 || m > 12 || d < 1 || d > 31 {
			return "", nil
		}
		best := time.Time{}
		for y := now.Year() - 1; y <= now.Year()+1; y++ {
			if x := time.Date(y, time.Month(int(m)), int(d), 0, 0, 0, 0, time.UTC); best.IsZero() || x.Sub(now).Abs() < best.Sub(now).Abs() {
				best = x
			}
		}
		return best.Format(time.DateOnly), nil
	})

	// Numbers.
	add("num", 1, 1, func(in []any) (any, error) {
		if n, ok := number(in[0]); ok {
			return n, nil
		}
		return nil, nil
	})
	add("decimal", 1, 1, func(in []any) (any, error) { // 1234567.5, never 1.2345675e+06
		if n, ok := number(in[0]); ok {
			return Text(n), nil
		}
		return "", nil
	})
	add("priced", 1, 1, func(in []any) (any, error) { // the same, and nothing for what costs nothing: it has no price
		if n, ok := number(in[0]); ok && n > 0 {
			return Text(n), nil
		}
		return "", nil
	})

	// Lists.
	add("uniq", 1, 1, func(in []any) (any, error) {
		out := []any{}
		seen := map[string]bool{}
		for _, x := range list(in[0]) {
			if s := Text(x); s != "" && !seen[s] {
				seen[s], out = true, append(out, x)
			}
		}
		return out, nil
	})
	add("index", 2, 2, func(in []any) (any, error) { // finds each one by a field
		out := map[string]any{}
		for _, x := range list(in[0]) {
			if s := Text(at(x, Text(in[1]))); s != "" {
				out[s] = x
			}
		}
		return out, nil
	})
	add("ordered", 2, 5, func(in []any) (any, error) { // by some fields; the equal ones keep their order
		out := slices.Clone(list(in[0]))
		slices.SortStableFunc(out, func(a, b any) int {
			for _, k := range in[1:] {
				if c := compare(at(a, Text(k)), at(b, Text(k))); c != 0 {
					return c
				}
			}
			return 0
		})
		return out, nil
	})
	add("groups", 2, 6, func(in []any) (any, error) { // in the order they appear, each with its items
		out := []any{}
		place := map[string]map[string]any{}
		for _, x := range list(in[0]) {
			var id []string
			for _, k := range in[1:] {
				id = append(id, Text(at(x, Text(k))))
			}
			name := strings.Join(id, "\x00")
			g := place[name]
			if g == nil {
				g = map[string]any{"items": []any{}}
				for _, k := range in[1:] {
					g[Text(k)] = at(x, Text(k))
				}
				place[name], out = g, append(out, g)
			}
			g["items"] = append(g["items"].([]any), x)
		}
		return out, nil
	})
	add("together", 3, 3, together)
	add("drawing", 3, 3, drawing)
	add("convert", 3, 3, func(in []any) (any, error) { // 2 kg in lb. Nothing when one unit is unknown or measures something else
		n, ok := number(in[0])
		if !ok {
			return nil, nil
		}
		if n, ok = spec.Convert(n, Text(in[1]), Text(in[2])); !ok {
			return nil, nil
		}
		return math.Round(n*1000) / 1000, nil
	})
	return k.options
}()

// placed are the ones that depend on where the people of an engine live and on where the site is. here is how those people
// write money, and there how the site does.
func placed(zone *time.Location, clock string, here, there money.Place) []expr.Option {
	var k kit
	hour := func(t time.Time) string { return t.Format(clock) }
	code := func(in []any, at int) string { // the currency that comes as a value, or the one of the site
		if len(in) > at {
			return cmp.Or(strings.ToUpper(strings.TrimSpace(Text(in[at]))), there.Code())
		}
		return there.Code()
	}
	k.moment("day", func(t time.Time) string { return t.In(zone).Format(time.DateOnly) })
	k.moment("hour", func(t time.Time) string { return hour(t.In(zone)) })
	k.moment("utchour", func(t time.Time) string { return hour(t.UTC()) })
	k.text("ampm", func(s string) string { // 18:10:00 as 6:10 PM, or as 18:10 where people write it so
		n, ok := Minutes(s)
		if !ok || !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsDigit(r) }) { // 18 alone is any number
			return ""
		}
		return hour(time.Date(1, 1, 1, 0, n, 0, 0, time.UTC))
	})
	k.add("money", 1, 2, func(in []any) (any, error) { // 82000 as $ 82.000 in Colombia; money(82000, 'EUR') there is EUR 82.000
		v, ok := number(in[0])
		if !ok {
			return nil, nil
		}
		if len(in) == 2 {
			return here.Write(v, Text(in[1])), nil
		}
		return here.Write(v, ""), nil
	})
	k.add("amount", 1, 1, func(in []any) (any, error) { // the number in $ 7.000, as the country of the site writes it
		if v, ok := in[0].(float64); ok {
			return v, nil
		}
		if v, ok := there.Read(Text(in[0])); ok {
			return v, nil
		}
		return nil, nil
	})
	k.add("plain", 1, 2, func(in []any) (any, error) { // a price without marks, with the decimals of its currency: 46000, 12.99
		if n, ok := number(in[0]); ok {
			n, _ = number(strconv.FormatFloat(n, 'f', there.Digits(code(in, 1)), 64))
			return Text(n), nil
		}
		return nil, nil
	})
	k.add("minor", 1, 2, func(in []any) (any, error) { // 1299 cents of a euro as 12.99, and 1980 yens as 1980
		if n, ok := number(in[0]); ok {
			return n / math.Pow10(there.Minor(code(in, 1))), nil
		}
		return nil, nil
	})
	k.add("currency", 0, 1, func(in []any) (any, error) { // the one of the site, or the one a price says: € 5, 5.00 MXN
		if len(in) == 0 {
			return there.Code(), nil
		}
		if x, ok := nowhere.Only(Text(in[0])); ok && x.Code != "" {
			return x.Code, nil
		}
		return nil, nil // a plain $ is of many
	})
	return k.options
}

// nowhere reads what a price says of its currency without supposing any.
var nowhere = money.Of("", "")

// registered are the ones of the program, for every engine it makes afterwards.
var (
	registering sync.Mutex
	registered  []expr.Option
)

// added are the functions of the program: the ones of all its engines, and then the ones of one.
func added(s spec.Settings) []expr.Option {
	registering.Lock()
	k := kit{slices.Clone(registered)}
	registering.Unlock()
	for _, f := range s.Functions {
		k.add(f.Name, f.Least, f.Most, f.Do)
	}
	return k.options
}

// taken tells if a function of the program has the name of one of the engine. To make an own version of it would change what
// the files of the engine say.
func (lang *dialect) taken(f spec.Function) bool {
	s := lang.who
	s.Functions = nil
	_, _, err := dialectAt(s, lang.site).expression(f.Name+"()", nil)
	return err == nil || !strings.Contains(err.Error(), "unknown name")
}

// patterns keeps the ones already compiled: definitions write a few, always the same.
var patterns sync.Map

func patternOf(s string) (*regexp.Regexp, error) {
	if p, ok := patterns.Load(s); ok {
		return p.(*regexp.Regexp), nil
	}
	p, err := regexp.Compile(s)
	if err == nil {
		patterns.Store(s, p)
	}
	return p, err
}

var (
	unseen = regexp.MustCompile(`(?is)<(script|style)\b.*?</(script|style)>`)
	tag    = regexp.MustCompile(`<[^>]*>`)
)

func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return n, err == nil && n-n == 0
	}
	return 0, false
}

// at reads a field of x, such as boundary.top.
func at(x any, path string) any {
	for _, k := range strings.Split(path, ".") {
		m, _ := x.(map[string]any)
		x = m[k]
	}
	return x
}

func compare(a, b any) int {
	x, isX := number(a)
	y, isY := number(b)
	if isX && isY {
		return cmp.Compare(x, y)
	}
	return cmp.Compare(Text(a), Text(b))
}

// Register adds a function that definitions, toolsets and platforms can call in their expressions, in every engine made
// after it. It takes from least to most values. A function must be pure: it gets values and returns one, and never reaches
// the network, the disk or the clock.
//
// Deprecated: use spec.Settings.Functions, which are the ones of one engine.
func Register(name string, least, most int, f func(in []any) (any, error)) {
	registering.Lock()
	defer registering.Unlock()
	k := kit{registered}
	k.add(name, least, most, f)
	registered = k.options
}
