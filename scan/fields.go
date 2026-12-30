package scan

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/currency"
	"golang.org/x/text/language"

	script "github.com/jvaldesbit/timbreai-engine/internal/words"
	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	mostDetails  = 12
	longestWrite = 1800 // letters of one expression; the engine takes 2000
	longText     = 300
)

// plainNames are the ways to call a field when it is compared: offers.price for Offers.price or node.offers.price.
func plainNames(f Field, table bool) (out []string) {
	plain := func(s string) string {
		var parts []string
		for _, x := range strings.Split(spec.Fold(s), ".") {
			x = strings.Map(func(r rune) rune {
				if !script.Is(r) {
					return -1
				}
				return r
			}, x)
			if x != "" {
				parts = append(parts, x)
			}
		}
		for len(parts) > 1 && slices.Contains(words.Wrappers, parts[0]) {
			parts = parts[1:]
		}
		return strings.Join(parts, ".")
	}
	out = append(out, plain(f.Name))
	if first, _, more := strings.Cut(f.Name, " "); table && more && !strings.HasSuffix(f.Name, " link") {
		out = append(out, plain(first)) // Price (USD)
	}
	return out
}

// assign says which field of the rows is each one of the read. It is false when one that is needed is not there.
func (w writer) assign(h hint, r Records) (fields map[string]string, guesses []string, ok bool) {
	fields = map[string]string{}
	parts := map[string]string{}
	used, taken := map[string]bool{}, map[string]bool{} // used is also for what is only a piece of another
	var title Field
	take := func(name string, x hintField, f Field) bool {
		as, note, ok := w.write(f, x.As)
		if !ok {
			return false
		}
		if used[f.Path], taken[f.Path] = true, true; x.Part {
			parts[name] = as
		} else {
			fields[name] = as
		}
		g := fmt.Sprintf("%s.%s: read from %q, as in %q", h.Read, name, f.Name, f.Sample)
		if f.Have < r.Count {
			g += fmt.Sprintf("; only %d of %d rows have it", f.Have, r.Count)
		}
		if note != "" {
			g += "; " + note
		}
		guesses = append(guesses, g)
		return true
	}
	find := func(name string, need bool) (Field, bool) {
		for _, f := range r.Fields {
			if slices.Contains(plainNames(f, r.Source.Format == "tables"), name) && (!need || f.Have*2 >= r.Count) {
				return f, true
			}
		}
		return Field{}, false
	}
	for _, x := range h.Fields {
		done := false
		switch {
		case x.Rest:
			if s := details(r, used); s != "" {
				fields[x.Name], done = s, true
			}
		case x.Write != "":
			continue // once all the parts are known
		}
		var pieces []string
		for _, name := range x.Join {
			if f, ok := find(name, false); ok {
				if s, _, ok := w.write(f, x.As); ok {
					pieces = append(pieces, s)
					used[f.Path] = true
				}
			}
		}
		if len(pieces) > 1 {
			fields[x.Name], done = "texts("+strings.Join(pieces, ", ")+")", true
			guesses = append(guesses, fmt.Sprintf("%s.%s: put together from %d fields", h.Read, x.Name, len(pieces)))
		}
		for _, name := range x.From {
			if done {
				break
			}
			if f, ok := find(name, x.Need); ok && !taken[f.Path] && take(x.Name, x, f) {
				if done = true; x.Name == "title" {
					title = f
				}
			}
		}
		if !done && x.Any {
			if f, ok := w.likely(x, r, title); ok && take(x.Name, x, f) {
				if done = true; x.Name == "title" {
					title = f
				}
			}
		}
		if x.Need && !done {
			return nil, nil, false
		}
	}
	for _, x := range h.Fields {
		if x.Write == "" {
			continue
		}
		s := x.Write
		for _, y := range h.Fields {
			if v := parts[y.Name]; v != "" {
				s = strings.ReplaceAll(s, "$"+y.Name, v)
			} else if y.Part {
				s = strings.ReplaceAll(s, "$"+y.Name, "nil")
			}
		}
		fields[x.Name] = s
	}
	// Any two fields of a page are not yet rows worth reading: something has to come with the title.
	return fields, guesses, len(fields) > 1
}

// likely is the field that most looks like a title, or the link of the row, when its name says nothing.
func (w writer) likely(x hintField, r Records, title Field) (best Field, ok bool) {
	score := 0
	for i, f := range r.Fields {
		n := 0
		switch x.As {
		case "text":
			if f.Kind != "text" && f.Kind != "html" || f.Have*10 < r.Count*8 {
				continue
			}
			n = 100 * f.distinct / f.Have
			if utf8.RuneCountInString(f.Sample) > 90 {
				n /= 3
			}
			if r.Source.Format == "tables" {
				n -= 10 * min(i, 8) // the first columns name the row
			} else {
				n -= 15 * strings.Count(f.Name, ".")
			}
		case "link":
			if f.Kind != "url" || f.distinct*2 < f.Have || f.Have*2 < r.Count {
				continue
			}
			if n = 10; f.Name == title.Name+" link" {
				n = 100
			}
			if _, _, own := w.write(f, x.As); !own {
				continue
			}
		}
		if n > score {
			best, score, ok = f, n, true
		}
	}
	return best, ok
}

// details lists by name what the other fields did not take.
func details(r Records, used map[string]bool) string {
	var out []string
	size := 0
	for _, f := range r.Fields {
		if used[f.Path] || f.Kind == "url" || f.Have*5 < r.Count || f.distinct == 1 && r.Count > 3 {
			continue
		}
		one := fmt.Sprintf("{name: %s, value: %s}", quote(spec.Truncate(f.Name, 60)), plainText(f))
		if size += len(one) + 2; size > longestWrite || len(out) == mostDetails {
			break
		}
		out = append(out, one)
	}
	if len(out) == 0 {
		return ""
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func plainText(f Field) string {
	s := f.Path
	if f.List {
		s = "join(" + s + ", ', ')"
	}
	if f.Kind == "html" {
		s = "untag(" + s + ")"
	}
	return s
}

var (
	stock  = regexp.MustCompile(`(In|OutOf)Stock$|SoldOut$|PreOrder$|BackOrder$|Discontinued$`)
	figure = regexp.MustCompile(`[0-9]{1,3}(?:[\s\x{a0}\x{202f}\x{2019}\x27][0-9]{3})+(?:[.,][0-9]+)?|[0-9][0-9.,]*`) // 1 250,50 and 1'250.50 too
)

// write is the expression that gives a field the way the read wants it, and what to look at in it.
func (w writer) write(f Field, as string) (out, note string, ok bool) {
	one := f.Path
	if f.List {
		one += "[0]"
	}
	switch as {
	case "text", "long":
		if f.Kind == "url" || f.Kind == "boolean" {
			return "", "", false
		}
		s := plainText(f)
		if as == "long" && slices.ContainsFunc(f.values, func(v string) bool { return utf8.RuneCountInString(v) > longText }) {
			s = fmt.Sprintf("cut(%s, %d)", s, longText)
		}
		return s, "", true
	case "number":
		return "num(" + one + ")", "", f.Kind == "number"
	case "yes":
		if f.Kind == "boolean" {
			return one, "", true
		}
		if len(f.values) == 0 || !stock.MatchString(f.values[0]) {
			return "", "", false
		}
		return one + " matches '(InStock|LimitedAvailability|OnlineOnly|InStoreOnly)$'", "", true
	case "image", "link":
		return w.page.address(f, one, as == "link")
	case "price":
		return w.money.price(f, one)
	}
	return "", "", false
}

// address writes a whole address. A link has to be of the site: the engine gives no other.
func (p *Page) address(f Field, path string, own bool) (out, note string, ok bool) {
	votes := map[string]int{}
	base := "https://" + strings.ToLower(p.at.Host)
	for _, v := range f.values {
		u, err := url.Parse(v)
		if err != nil || strings.ContainsAny(v, " \n") || strings.HasPrefix(v, "#") || u.Scheme != "" && u.Scheme != "https" && u.Scheme != "http" {
			votes[""]++
			continue
		}
		if own && u.Host != "" && !spec.OwnHost(spec.BareDomain(p.at.Hostname()), u.Hostname()) {
			votes[""]++
			continue
		}
		switch {
		case u.Scheme == "https":
			votes[path]++
		case u.Scheme == "http":
			votes["'https://' + after("+path+", '://')"]++
		case u.Host != "":
			votes["'https:' + "+path]++
		case strings.HasPrefix(v, "/"):
			votes[quote(base)+" + "+path]++
		case f.Kind == "url" || strings.ContainsAny(v, "./"):
			folder := p.at.EscapedPath()
			votes[quote(base+"/"+strings.TrimPrefix(folder[:strings.LastIndex(folder, "/")+1], "/"))+" + "+path]++
		default:
			votes[""]++
		}
	}
	best := ""
	for _, k := range sortedKeys(votes) {
		if votes[k] > votes[best] {
			best = k
		}
	}
	if best == "" {
		return "", "", false
	}
	if len(votes) > 1 {
		note = "some are written in another way and are left out"
	}
	if own {
		best = "own(" + best + ")"
	}
	return best, note, true
}

func sortedKeys(m map[string]int) (out []string) {
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// writer writes the reads of a draft for one engine.
type writer struct {
	page  *Page
	money money
}

// money is what the country of an engine says of figures that can be read in two ways.
type money struct {
	read  mapping.Value // an amount as that country writes it
	three bool          // its money has three decimals: 1.250 is not over a thousand
}

func moneyOf(s spec.Settings, t *mapping.Tools) (m money, err error) {
	if region, err := language.ParseRegion(s.Country); err == nil {
		if coin, ok := currency.FromRegion(region); ok {
			digits, _ := currency.Standard.Rounding(coin)
			m.three = digits == 3
		}
	}
	m.read, err = t.Compile("amount(s)", "s")
	return m, err
}

// decimals tells if the only mark of a figure, with three digits after it, is the one of the decimals.
func (m money) decimals(figure string) bool {
	if !m.three {
		return false // no price has three
	}
	v, err := m.read(mapping.Scope{"s": figure})
	n, ok := v.(float64)
	whole, _ := strconv.ParseFloat(strings.NewReplacer(".", "", ",", "").Replace(figure), 64)
	return err == nil && ok && n != whole
}

var thousands = regexp.MustCompile(`^[1-9][0-9]{0,2}\.[0-9]{3}$`)

// grouped is true for figures such as 12.900 that look like plain numbers and are over a thousand.
func (m money) grouped(values []string) bool {
	some := false
	for _, v := range values {
		if strings.Contains(v, ".") {
			if !thousands.MatchString(v) || m.decimals(v) {
				return false
			}
			some = true
		}
	}
	return some
}

// price tells how the site writes its numbers from the ones it has. A site writes them its own way, wherever the engine
// serves, so the country only decides when the figures themselves do not tell.
func (m money) price(f Field, path string) (out, note string, ok bool) {
	if f.Kind == "number" && !m.grouped(f.values) {
		if !slices.ContainsFunc(f.values, func(v string) bool { return strings.Contains(v, ".") }) {
			note = "it may be in cents"
		}
		return "priced(" + path + ")", note, true
	}
	if f.Kind != "text" && f.Kind != "html" && f.Kind != "number" {
		return "", "", false
	}
	comma, dot := 0, 0 // above zero it separates decimals, below zero thousands
	seen, several, spaced := 0, false, false
	for _, v := range f.values {
		all := figure.FindAllString(v, -1)
		if len(all) == 0 {
			continue
		}
		seen++
		several = several || len(all) > 1
		n := strings.Map(func(r rune) rune {
			if r == '.' || r == ',' || r >= '0' && r <= '9' {
				return r
			}
			spaced = true
			return -1
		}, strings.TrimRight(all[0], ".,"))
		c, d := strings.LastIndex(n, ","), strings.LastIndex(n, ".")
		switch {
		case c >= 0 && d >= 0 && c > d:
			comma, dot = comma+3, dot-3
		case c >= 0 && d >= 0:
			comma, dot = comma-3, dot+3
		case strings.Count(n, ",") > 1 || c >= 0 && len(n)-c == 4 && !m.decimals(n):
			comma--
		case c >= 0:
			comma += 3
		case strings.Count(n, ".") > 1 || d >= 0 && len(n)-d == 4 && !m.decimals(n):
			dot--
		case d >= 0:
			dot += 3
		}
	}
	if seen*2 < len(f.values) || seen == 0 {
		return "", "", false
	}
	s := path
	if f.Kind == "html" {
		s = "untag(" + s + ")"
	}
	s = "found(" + s + ", " + quote(figure.String()) + ")[0]"
	if spaced {
		s = "join(map(foundAll(" + s + ", '[0-9.,]+'), #[0]), '')"
	}
	// What separates thousands goes first: afterwards the decimals can take the dot.
	if dot < 0 || dot == 0 && comma > 0 {
		s = "replace(" + s + ", '.', '')"
	}
	if comma > 0 {
		s = "replace(" + s + ", ',', '.')"
	} else {
		s = "replace(" + s + ", ',', '')"
	}
	note = "it is a text and the number is taken out of it"
	if f.Kind == "number" {
		note = "a figure such as " + strconv.Quote(f.Sample) + " is taken as over a thousand"
	}
	if several {
		note += "; some have more than one number and the first is taken"
	}
	return "priced(" + s + ")", note, true
}
