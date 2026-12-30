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
	"golang.org/x/text/language"

	"github.com/jvaldesbit/timbreai-engine/internal/money"
	"github.com/jvaldesbit/timbreai-engine/internal/words"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const maxItems = 20

type node = map[string]any

// Names sites use for the same thing, best first.
var (
	titleKeys = []string{"displayname", "productname", "product_name", "fulltitle", "title", "name", "nombre", "titulo", "mediadescription", "description", "descripcion"}
	linkKeys  = []string{"url", "link", "producturl", "product_url", "permalink", "href", "pdpurl", "canonicalurl", "slug", "linktext", "handle", "urlkey"}
	priceKeys = []string{"offerprice", "saleprice", "sale_price", "specialprice", "bestprice", "discountprice", "price", "pricevalue", "precio", "fullprice", "listprice", "lowprice", "lowestprice", "baseprice", "pricewithouttax"}
	imageKeys = []string{"image", "imageurl", "mediaurls", "image_url", "featured_image", "featuredimage", "mainimage", "primaryimage", "defaultimage", "thumbnail", "thumbnailurl", "thumb", "img", "picture", "photo", "imagen", "images", "media", "gallery"}
	coinKeys  = []string{"currency", "pricecurrency", "currencycode", "currency_code", "moneda"}
	// Lists that look like results and are not: menus, filters and the searches other people made.
	notResults = regexp.MustCompile(`(?i)(facet|filter|breadcrumb|categor|navigation|menu|header|footer|banner|suggest(ed)?terms|suggestions?$|popular|trending|sort|brand|translations|locale|payment|installment|tax|specification|propert|cluster|teaser|image|variation|seller|reference|attribute|option|^terms$)`)
)

// Some shops (SAP Commerce, Solr) write the type and the language into the name: name_text_es, price_cop_double.
var suffix = regexp.MustCompile(`(_(es|en|cop))*_(text|string|double|int|long|boolean)(_mv)?(_(es|en|cop))*$`)

func key(s string) string {
	return suffix.ReplaceAllString(strings.ToLower(strings.ReplaceAll(s, "-", "_")), "")
}

func pick(o node, keys []string) any {
	low := map[string]any{}
	for k, v := range o {
		low[key(k)] = v
	}
	for _, k := range keys {
		if v, ok := low[k]; ok && v != nil && v != "" {
			return v
		}
	}
	return nil
}

func text(v any) string {
	switch v := v.(type) {
	case string:
		return spec.Truncate(spec.CleanLine(html.UnescapeString(tag.ReplaceAllString(v, " "))), 200)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any:
		if len(v) > 0 {
			return text(v[0])
		}
	case node:
		for _, k := range []string{"value", "default", "label", "text", "name", "es", "amount", "formatted", "price", "sales", "centamount"} {
			if s := text(v[k]); s != "" {
				return s
			}
		}
	}
	return ""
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

func productPage(base *url.URL, o node) string {
	path, ok := ProductPages[spec.BareDomain(base.Hostname())]
	pid := first(text(o["pid"]), text(o["productId"]), text(o["id"]))
	slug := first(text(o["slug"]), words.Slug(first(text(o["displayName"]), text(o["productName"]))))
	if !ok || !readable(slug) || !plainName.MatchString(pid) {
		return ""
	}
	return "https://" + base.Host + strings.NewReplacer("{slug}", url.PathEscape(slug), "{pid}", pid).Replace(path)
}

// price looks one or two levels down, where shops keep it. code is the currency that the levels above say; it gives the one
// of the price.
func price(o node, code, country string, depth int) (out, coin string) {
	low := map[string]any{}
	for k, v := range o {
		low[key(k)] = v
	}
	if c := strings.ToUpper(text(pick(o, coinKeys))); money.Known(c) {
		code = c
	}
	region, _ := language.ParseRegion(country)
	three := strings.ToLower(region.ISO3())
	// Salesforce names its price lists, one for each country; the one for club members is not for everyone.
	for _, k := range append(slices.Clone(priceKeys), "price_sale_"+three, "price_list_"+three) { // a zero means there is no such price, not that it is free
		for _, v := range []any{low[k], low[k+"_"+strings.ToLower(country)]} { // shops of several countries write one price for each
			if s := text(v); strings.ContainsAny(s, "123456789") && len(s) < 30 {
				if u, ok := units(v, low["fractiondigits"]); ok {
					return u, code
				}
				if numeric(v, code, country) {
					return s, code
				}
				s, coin = amount(s, code, country)
				return s, first(coin, code)
			}
		}
	}
	if depth == 0 {
		return "", ""
	}
	keys := slices.Sorted(keysOf(o))
	slices.SortStableFunc(keys, func(a, b string) int { return listed(a) - listed(b) })
	for _, k := range keys {
		low := key(k)
		if !strings.Contains(low, "pric") && !strings.Contains(low, "offer") && !strings.Contains(low, "precio") && low != "items" && low != "sellers" && low != "skus" && low != "variants" {
			continue
		}
		v := o[k]
		if l, ok := v.([]any); ok && len(l) > 0 {
			v = l[0]
		}
		if m, ok := v.(node); ok {
			if s, coin := price(m, code, country, depth-1); s != "" {
				return s, coin
			}
		}
	}
	return "", ""
}

// listed puts the price before the discount last.
func listed(k string) int {
	if k = key(k); strings.Contains(k, "list") || strings.Contains(k, "without") || strings.Contains(k, "old") {
		return 1
	}
	return 0
}

// picture is the first photo of a thing. Some shops keep it inside its first variant.
func picture(base *url.URL, o node, depth int) string {
	low := map[string]any{}
	for k, v := range o {
		low[key(k)] = v
	}
	for _, k := range imageKeys {
		if u := photo(base, low[k], 3); u != "" {
			return u
		}
	}
	if depth == 0 {
		return ""
	}
	for _, k := range []string{"items", "skus", "variants"} {
		if l, ok := low[k].([]any); ok && len(l) > 0 {
			if in, ok := l[0].(node); ok {
				if u := picture(base, in, depth-1); u != "" {
					return u
				}
			}
		}
	}
	return ""
}

func photo(base *url.URL, v any, depth int) string {
	switch v := v.(type) {
	case string:
		return address(base, v)
	case []any:
		if len(v) > 0 && depth > 0 {
			return photo(base, v[0], depth-1)
		}
	case node:
		low := map[string]any{}
		for k, x := range v {
			low[key(k)] = x
		}
		for _, k := range []string{"src", "url", "imageurl", "image_url", "href", "original", "large", "medium", "image", "value", "link"} {
			if low[k] != nil && depth > 0 {
				if u := photo(base, low[k], depth-1); u != "" {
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

func toItem(base *url.URL, v any, country string) (spec.ResultItem, bool) {
	o, ok := v.(node)
	if !ok {
		return spec.ResultItem{}, false
	}
	for _, wrap := range []string{"_source", "document", "node", "product", "item", "data", "attributes", "hit"} { // the thing itself, one level in
		if in, ok := o[wrap].(node); ok && pick(o, titleKeys[:6]) == nil {
			o = in
		}
	}
	t := text(pick(o, titleKeys))
	if len(t) < 3 || !strings.ContainsFunc(t, func(r rune) bool { return r >= 'A' }) {
		return spec.ResultItem{}, false
	}
	it := spec.ResultItem{Title: t, Currency: text(pick(o, coinKeys)), Image: picture(base, o, 1)}
	coin := ""
	if it.Price, coin = price(o, "", country, 4); it.Currency == "" || utf8.RuneCountInString(it.Currency) > 5 {
		it.Currency = coin
	}
	if raw := text(pick(o, linkKeys[:9])); raw != "" { // a bare slug does not say where the page is
		if u, err := base.Parse(raw); err == nil && (u.Scheme == "https" || u.Scheme == "http") && strings.ContainsAny(raw, "/") && !strings.Contains(raw, "/dw/shop/") { // that is the API of Salesforce, not a page
			it.URL = u.String()
		}
	}
	if it.URL == "" {
		it.URL = productPage(base, o)
	}
	return it, true
}

// fromJSON finds the list of results inside any answer: the longest one whose things have a name, preferring
// those with a price or a link.
func fromJSON(base *url.URL, doc any, country string) (best []spec.ResultItem) {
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
			if !notResults.MatchString(name) {
				for _, x := range v {
					if it, ok := toItem(base, x, country); ok {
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
func fromHTML(base *url.URL, body []byte, country string) []spec.ResultItem {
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
						if l := fromJSON(base, doc, country); len(l) > len(best) || len(l) == len(best) && priced(l) > priced(best) {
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
					if it, ok := card(base, n, country); ok && !seen[it.URL] {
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

// items are what an answer lists, with the prices of a country when the site gives one for each.
func items(base *url.URL, body []byte, country string) []spec.ResultItem {
	b := bytes.TrimSpace(body)
	if len(b) > 0 && (b[0] == '{' || b[0] == '[') {
		var doc any
		if json.Unmarshal(b, &doc) == nil {
			return fromJSON(base, doc, country)
		}
	}
	return fromHTML(base, body, country)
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
