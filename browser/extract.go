package browser

import (
	"bytes"
	"encoding/json"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/text/currency"
	"golang.org/x/text/language"

	"github.com/jvaldesbit/timbreai-engine/internal/money"
	"github.com/jvaldesbit/timbreai-engine/internal/words"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const maxItems = 20

type node = map[string]any

// reading is how the answers of sites are read for one engine: the names a field can have, and which of its languages,
// currencies and countries goes first.
type reading struct {
	words                                   *spec.Vocabulary
	language, country, coin                 string // in lowercase
	where, three                            string // the country in capitals, and in three letters
	titles, about, links, prices, pics, how []string
}

func readingOf(s spec.Settings) reading {
	s = s.Filled()
	v := s.Vocabulary
	r := reading{words: v, where: s.Country, language: s.Language, country: strings.ToLower(s.Country), titles: v.Fields("title"), links: v.Fields("link"),
		prices: append(v.Fields("price"), v.Fields("other_price")...), pics: v.Fields("image"), how: v.Fields("currency")}
	r.about = append(slices.Clone(r.titles), v.Fields("description")...) // some only describe what they have
	region, _ := language.ParseRegion(s.Country)
	r.three = strings.ToLower(region.ISO3())
	if coin, ok := currency.FromRegion(region); ok {
		r.coin = strings.ToLower(coin.String())
	}
	return r
}

// Some shops (SAP Commerce, Solr) write the type, the language and the currency into the name: name_text_es,
// price_eur_double.
var typed = regexp.MustCompile(`^(.+)_(?:text|string|double|int|long|boolean)(?:_mv)?((?:_[a-z]{2,3})*)$`)

// isCode is true for the two letters of a language and the three of a currency.
func isCode(s string) bool {
	if len(s) == 3 {
		_, err := currency.ParseISO(s)
		return err == nil
	}
	_, err := language.ParseBase(s)
	return len(s) == 2 && err == nil
}

// key is the plain name of a field, and the languages and currencies that were written into it.
func key(s string) (name string, codes []string) {
	s = strings.ToLower(strings.ReplaceAll(s, "-", "_"))
	m := typed.FindStringSubmatch(s)
	if m == nil {
		return spec.FieldName(s), nil
	}
	codes = strings.FieldsFunc(m[2], func(r rune) bool { return r == '_' })
	if slices.ContainsFunc(codes, func(c string) bool { return !isCode(c) }) {
		return spec.FieldName(s), nil
	}
	name = m[1]
	for {
		i := strings.LastIndex(name, "_")
		if i <= 0 || name[i+1:] == "id" || !isCode(name[i+1:]) { // product_id_string is not in Indonesian
			return spec.FieldName(name), codes
		}
		name, codes = name[:i], append(codes, name[i+1:])
	}
}

// plain is a thing with its fields by their plain names. When one comes in several languages or currencies, the ones of
// the engine go first. coins are the currencies that were written into the names.
func (r reading) plain(o node) (low map[string]any, coins map[string]string) {
	low, coins = map[string]any{}, map[string]string{}
	rank := map[string]int{}
	for _, k := range slices.Sorted(keysOf(o)) {
		name, codes := key(k)
		n := 2
		if len(codes) > 0 {
			n = 1
		}
		if slices.ContainsFunc(codes, func(c string) bool { return c == r.language || c == r.coin || c == r.country }) {
			n = 3
		}
		if o[k] == nil || o[k] == "" {
			n = 0
		}
		if had, ok := rank[name]; !ok || n > had {
			low[name], rank[name], coins[name] = o[k], n, ""
			if i := slices.IndexFunc(codes, func(c string) bool { return len(c) == 3 }); i >= 0 {
				coins[name] = strings.ToUpper(codes[i])
			}
		}
	}
	return low, coins
}

// pick is the text of the first of some names that has one, as it is or with the language of the engine: name, name_de.
func (r reading) pick(low map[string]any, names []string) string {
	for _, k := range names {
		if s := first(r.text(low[k]), r.text(low[k+r.language])); s != "" {
			return s
		}
	}
	return ""
}

// named is the name of a thing that says it as one.
func (r reading) named(o node) string {
	low, _ := r.plain(o)
	return r.pick(low, r.titles)
}

func (r reading) text(v any) string {
	switch v := v.(type) {
	case string:
		return spec.Truncate(spec.CleanLine(html.UnescapeString(tag.ReplaceAllString(v, " "))), 200)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any:
		if len(v) > 0 {
			return r.text(v[0])
		}
	case node:
		for _, k := range []string{"value", "default", "label", "text", "name", r.language, "amount", "formatted", "price", "sales", "centamount"} {
			if s := r.text(v[k]); s != "" {
				return s
			}
		}
		return r.text(r.translated(v))
	}
	return ""
}

// translated is what a thing says in the language of the engine, or in another, when all it has is the same in several
// languages: {"de": …, "en": …}, {"pt-BR": …}.
func (r reading) translated(o node) any {
	best, score := "", -1
	for _, k := range slices.Sorted(keysOf(o)) {
		base, _, _ := strings.Cut(strings.ReplaceAll(k, "-", "_"), "_")
		if len(base) != 2 || !isCode(base) {
			return nil
		}
		n := 0
		if base == "en" {
			n = 1
		}
		if base == r.language {
			n = 2
		}
		if n > score {
			best, score = k, n
		}
	}
	return o[best]
}

var tag = regexp.MustCompile(`<[^>]*>`)

// amount writes a price the same way for every shop: 349.900, $ 349,900 and 349900.00 are all 349900. code is its currency,
// when something besides the price tells it, and country the one of the engine. What is not a single figure, like a range,
// stays as the site wrote it. It also gives the currency that the price says.
func amount(s, code, country string) (out, coin string) {
	here := money.Of(country, "")
	x, ok := here.Only(s)
	if !ok {
		return s, ""
	}
	v, ok := here.Amount(x, code)
	if !ok || v <= 0 {
		return s, x.Code
	}
	return strconv.FormatFloat(v, 'f', -1, 64), x.Code
}

// numeric tells the figures that a site gives as numbers and need no reading: their dot is the one of the decimals. Where
// money has none, 12.9 is still a price of 12.900 that somebody wrote as a number.
func numeric(v any, code, country string) bool {
	_, is := v.(float64)
	return is && money.Of(country, "").Digits(code) > 0
}

// units turns cents into the amount, for shops that say how many digits of the figure are decimals.
func units(v, digits any) (string, bool) {
	n, whole := v.(float64)
	d, told := digits.(float64)
	if !whole || !told || d < 1 || d > 4 || n != math.Trunc(n) {
		return "", false
	}
	return strconv.FormatFloat(n/math.Pow10(int(d)), 'f', -1, 64), true
}

// ProductPages is where a product opens, by bare domain, for shops whose search only gives its short name and id:
// "/product/{pid}/{slug}". It is empty: fill it before the engine is made.
var ProductPages = map[string]string{}

// readable tells whether a name can be a piece of an address, once escaped.
func readable(s string) bool {
	return s != "" && len(s) <= 600 && !strings.ContainsFunc(s, func(r rune) bool { return r != '-' && r != '_' && !words.Is(r) })
}

var plainName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,200}$`)

func (r reading) productPage(base *url.URL, o node) string {
	path, ok := ProductPages[spec.BareDomain(base.Hostname())]
	pid := first(r.text(o["pid"]), r.text(o["productId"]), r.text(o["id"]))
	slug := first(r.text(o["slug"]), words.Slug(first(r.text(o["displayName"]), r.text(o["productName"]))))
	if !ok || !readable(slug) || !plainName.MatchString(pid) {
		return ""
	}
	return "https://" + base.Host + strings.NewReplacer("{slug}", url.PathEscape(slug), "{pid}", pid).Replace(path)
}

// price looks one or two levels down, where shops keep it. code is the currency that the levels above say; it gives the one
// of the price.
func (r reading) price(o node, code string, depth int) (out, coin string) {
	low, coins := r.plain(o)
	if c := strings.ToUpper(r.pick(low, r.how)); money.Known(c) {
		code = c
	}
	type one struct {
		value any
		coin  string
	}
	// Salesforce names its price lists, one for each country; the one for club members is not for everyone.
	for _, k := range append(slices.Clone(r.prices), "pricesale"+r.three, "pricelist"+r.three) { // a zero means there is no such price, not that it is free
		for _, x := range []one{{low[k], coins[k]}, {low[k+r.country], ""}, {low[k+r.coin], strings.ToUpper(r.coin)}} { // shops of several countries write one price for each
			if s := r.text(x.value); strings.ContainsAny(s, "123456789") && len(s) < 30 {
				code = first(x.coin, code)
				if u, ok := units(x.value, low["fractiondigits"]); ok {
					return u, code
				}
				if numeric(x.value, code, r.where) {
					return s, code
				}
				s, coin = amount(s, code, r.where)
				return s, first(coin, code)
			}
		}
	}
	if depth == 0 {
		return "", ""
	}
	last := func(k string) int { // the price before the discount
		if r.words.OldPrice(k) {
			return 1
		}
		return 0
	}
	keys := slices.Sorted(keysOf(o))
	slices.SortStableFunc(keys, func(a, b string) int { return last(a) - last(b) })
	for _, k := range keys {
		v := o[k]
		if l, ok := v.([]any); ok && len(l) > 0 {
			v = l[0]
		}
		if m, ok := v.(node); ok && r.words.HasPrice(k) {
			if s, coin := r.price(m, code, depth-1); s != "" {
				return s, coin
			}
		}
	}
	return "", ""
}

// picture is the first photo of a thing. Some shops keep it inside its first variant.
func (r reading) picture(base *url.URL, o node, depth int) string {
	low, _ := r.plain(o)
	for _, k := range r.pics {
		if u := r.photo(base, low[k], 3); u != "" {
			return u
		}
	}
	if depth == 0 {
		return ""
	}
	for _, k := range []string{"items", "skus", "variants"} {
		if l, ok := low[k].([]any); ok && len(l) > 0 {
			if in, ok := l[0].(node); ok {
				if u := r.picture(base, in, depth-1); u != "" {
					return u
				}
			}
		}
	}
	return ""
}

func (r reading) photo(base *url.URL, v any, depth int) string {
	switch v := v.(type) {
	case string:
		return address(base, v)
	case []any:
		if len(v) > 0 && depth > 0 {
			return r.photo(base, v[0], depth-1)
		}
	case node:
		low, _ := r.plain(v)
		for _, k := range []string{"src", "url", "imageurl", "href", "original", "large", "medium", "image", "value", "link"} {
			if low[k] != nil && depth > 0 {
				if u := r.photo(base, low[k], depth-1); u != "" {
					return u
				}
			}
		}
	}
	return ""
}

// address drops what is not a public picture: data in the page, or a bare file name nobody can open.
func address(base *url.URL, raw string) string {
	raw = strings.TrimSpace(html.UnescapeString(raw))
	if len(raw) > 600 || !strings.Contains(raw, "/") {
		return ""
	}
	u, err := base.Parse(raw)
	if err != nil {
		return ""
	}
	if u.Scheme == "http" {
		u.Scheme = "https"
	}
	if u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return u.String()
}

func keysOf(o node) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range o {
			if !yield(k) {
				return
			}
		}
	}
}

func (r reading) toItem(base *url.URL, v any) (spec.ResultItem, bool) {
	o, ok := v.(node)
	if !ok {
		return spec.ResultItem{}, false
	}
	for _, wrap := range []string{"_source", "document", "node", "product", "item", "data", "attributes", "hit"} { // the thing itself, one level in
		if in, ok := o[wrap].(node); ok && r.named(o) == "" {
			o = in
		}
	}
	low, _ := r.plain(o)
	t := r.pick(low, r.about)
	if len(t) < 3 || !strings.ContainsFunc(t, func(r rune) bool { return r >= 'A' }) {
		return spec.ResultItem{}, false
	}
	it := spec.ResultItem{Title: t, Currency: r.pick(low, r.how), Image: r.picture(base, o, 1)}
	coin := ""
	if it.Price, coin = r.price(o, "", 4); it.Currency == "" || utf8.RuneCountInString(it.Currency) > 5 {
		it.Currency = coin
	}
	if raw := r.pick(low, r.links); raw != "" { // a bare slug does not say where the page is
		if u, err := base.Parse(raw); err == nil && (u.Scheme == "https" || u.Scheme == "http") && strings.ContainsAny(raw, "/") && !strings.Contains(raw, "/dw/shop/") { // that is the API of Salesforce, not a page
			it.URL = u.String()
		}
	}
	if it.URL == "" {
		it.URL = r.productPage(base, o)
	}
	return it, true
}

// fromJSON finds the list of results inside any answer: the longest one whose things have a name, preferring
// those with a price or a link.
func (r reading) fromJSON(base *url.URL, doc any) (best []spec.ResultItem) {
	score := 0
	var walk func(v any, name string, depth int)
	walk = func(v any, name string, depth int) {
		if depth > 14 {
			return
		}
		switch v := v.(type) {
		case node:
			for _, k := range slices.Sorted(keysOf(v)) {
				walk(v[k], k, depth+1)
			}
		case []any:
			items, points := []spec.ResultItem{}, 0
			if !r.words.NotResults(name) {
				for _, x := range v {
					if it, ok := r.toItem(base, x); ok {
						points++
						if it.Price != "" {
							points += 3
						}
						if it.URL != "" {
							points++
						}
						items = append(items, it)
					}
				}
			}
			if points > score && len(items)*2 >= len(v) {
				score, best = points, items
			}
			if len(items) > 1 && priced(items)*2 >= len(v) {
				return // these are the things; what is inside describes them
			}
			for i, x := range v {
				if i < 60 {
					walk(x, "", depth+1)
				}
			}
		}
	}
	walk(doc, "", 0)
	return best[:min(len(best), maxItems)]
}

// fromHTML reads the data a page carries for its own scripts, then its markup.
func (r reading) fromHTML(base *url.URL, body []byte) []spec.ResultItem {
	root, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil
	}
	var best []spec.ResultItem
	var cards []spec.ResultItem
	seen := map[string]bool{}
	var walk func(n *html.Node, chrome, content bool)
	walk = func(n *html.Node, chrome, content bool) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script":
				kind := attr(n, "type")
				if n.FirstChild != nil && (strings.Contains(kind, "json") || attr(n, "id") == "__NEXT_DATA__") {
					var doc any
					if json.Unmarshal([]byte(n.FirstChild.Data), &doc) == nil {
						if l := r.fromJSON(base, doc); len(l) > len(best) || len(l) == len(best) && priced(l) > priced(best) {
							best = l
						}
					}
				}
				return
			case "style", "svg", "noscript", "template":
				return
			case "nav", "footer", "aside":
				chrome = true
			case "article", "main":
				chrome, content = false, true
			case "header": // an article has its own, with the title in it
				chrome = chrome || !content
			case "a":
				if !chrome {
					if it, ok := card(base, n, r.where); ok && !seen[it.URL] {
						seen[it.URL] = true
						cards = append(cards, it)
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, chrome, content)
		}
	}
	walk(root, false, false)
	if len(best) >= 3 {
		return best
	}
	return cards[:min(len(cards), maxItems)]
}

func priced(l []spec.ResultItem) (n int) {
	for _, i := range l {
		if i.Price != "" {
			n++
		}
	}
	return
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func inner(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data + " ")
		}
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style") {
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return spec.CleanLine(b.String())
}

// titled tells whether the text of a link can be the name of a thing and not a button or a section. Scripts that say it in
// a few characters need no space.
func titled(s string) bool {
	if words.Compact(s) {
		letters := 0
		for _, r := range s {
			if words.Is(r) && !unicode.IsMark(r) {
				letters++
			}
		}
		return letters >= 4
	}
	return utf8.RuneCountInString(s) >= 8 && strings.Contains(s, " ")
}

// card is a link to a thing: its title and, close by, its price.
func card(base *url.URL, a *html.Node, country string) (spec.ResultItem, bool) {
	u, err := base.Parse(strings.TrimSpace(attr(a, "href")))
	if err != nil || u.Scheme != "https" || u.Path == base.Path || len(u.Path) < 8 {
		return spec.ResultItem{}, false
	}
	u.Fragment = ""
	t := first(attr(a, "title"), attr(a, "aria-label"), inner(a))
	if !titled(t) {
		return spec.ResultItem{}, false
	}
	it := spec.ResultItem{Title: spec.Truncate(spec.CleanLine(t), 200), URL: u.String()}
	for n, up := a, 0; n != nil && up < 4 && it.Price == ""; n, up = n.Parent, up+1 {
		if s := inner(n); utf8.RuneCountInString(s) < 600 {
			it.Price, it.Currency = marked(s, country, false)
			if it.Image == "" {
				it.Image = shown(base, n)
			}
		}
	}
	for n, up := a, 0; n != nil && up < 4 && it.Price == ""; n, up = n.Parent, up+1 { // no sign: a code, such as 12.99 EUR
		if s := inner(n); utf8.RuneCountInString(s) < 600 {
			if it.Price, it.Currency = marked(strings.Replace(s, t, " ", 1), country, true); it.Price == "" {
				it.Price, it.Currency = marked(s, country, true)
			}
		}
	}
	return it, true
}

// marked is the first price in what a card says, with its currency when that is clear.
func marked(s, country string, words bool) (price, code string) {
	here := money.Of(country, "")
	x, ok := here.InText(s, words)
	if !ok {
		return "", ""
	}
	v, ok := here.Amount(x, "")
	if !ok || v <= 0 {
		return "", ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64), x.Code
}

// shown finds the photo of a card. Pages that load it later keep the address in another attribute.
func shown(base *url.URL, n *html.Node) string {
	if n.Type == html.ElementNode && n.Data == "img" {
		for _, k := range []string{"data-src", "data-lazy-src", "data-original", "src"} {
			if raw := attr(n, k); !strings.HasPrefix(raw, "data:") {
				if u := address(base, raw); u != "" {
					return u
				}
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if u := shown(base, c); u != "" {
			return u
		}
	}
	return ""
}

func first(s ...string) string {
	for _, x := range s {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

// items are what an answer lists.
func (r reading) items(base *url.URL, body []byte) []spec.ResultItem {
	b := bytes.TrimSpace(body)
	if len(b) > 0 && (b[0] == '{' || b[0] == '[') {
		var doc any
		if json.Unmarshal(b, &doc) == nil {
			return r.fromJSON(base, doc)
		}
	}
	return r.fromHTML(base, body)
}

// stem is a word without the ending that changes in the plural, where words have one.
func stem(w string) string {
	w = spec.Fold(w)
	if words.Compact(w) {
		return w
	}
	r := []rune(w)
	return string(r[:min(len(r), max(4, len(r)-2))])
}

// about counts the results that mention the word: what tells an answer from a page that ignores the question.
func about(list []spec.ResultItem, word string) (n int) {
	s := stem(word)
	for _, i := range list {
		if strings.Contains(spec.Fold(i.Title), s) {
			n++
		}
	}
	return
}
