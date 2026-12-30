package browser

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"

	"github.com/jvaldesbit/timbreai-engine/internal/charset"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Shops built on these platforms answer searches at an address everybody knows. The page says which one
// it runs on, so no site is asked for what it does not have.
//
// file is for an address too common to tell the platform, such as /search/. The page is what tells, and its file knows how
// to read the answers, so no words are tried: a shop that also gives what is only similar would not pass.
var platforms = []struct{ sign, path, file string }{
	{"vtex", "/api/io/_v/api/intelligent-search/product_search/?query=" + mark + "&count=10&page=1", ""},
	{"vtex", "/api/catalog_system/pub/products/search?ft=" + mark + "&_from=0&_to=9", ""},
	{"cdn.shopify.com", "/search/suggest.json?q=" + mark + "&resources[type]=product&resources[limit]=10", ""},
	{"woocommerce", "/wp-json/wc/store/v1/products?search=" + mark + "&per_page=20", ""},
	{"ls.store = {", "/search/?q=" + mark, "tiendanube"},
}

func hostOf(site string) string {
	u, err := url.Parse(site)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// Shortcut finds a recipe without a browser: the platform's own address or a plain search form.
func (l *Learner) Shortcut(ctx context.Context, site string, words []string) (Outcome, error) {
	res, err := l.Fetch.Get(ctx, site)
	if err != nil {
		return Outcome{}, err
	}
	if res.Status == 401 || res.Status == 403 || res.Status == 429 {
		return Outcome{}, ErrRefused
	}
	if res.URL.Scheme != "https" {
		return Outcome{}, ErrNoCall
	}
	v, language := l.words(), l.Settings.Filled().Language
	labels, forms, speaks := readHome(v, res.URL, res.Body, res.Charset)
	if len(words) < 2 {
		words = append(pickWords(v, labels, 3, res.URL.Host), trials(v, language, speaks)...)
	}
	steps := []Step{}
	page := bytes.ToLower(res.Body)
	for _, p := range platforms {
		if bytes.Contains(page, []byte(p.sign)) {
			s := Step{Method: "GET", URL: "https://" + res.URL.Host + p.path}
			if p.file != "" {
				return Outcome{Recipe: spec.Recipe{Site: site, Search: s, Probe: "-", Platform: p.file}}, nil
			}
			steps = append(steps, s)
		}
	}
	steps = append(steps, forms[:min(len(forms), 2)]...)
	found := make([]*Outcome, len(steps))
	var wg sync.WaitGroup
	for i, s := range steps {
		wg.Go(func() {
			if o, err := l.prove(ctx, spec.Recipe{Site: site, Search: s}, words); err == nil {
				found[i] = &o
			}
		})
	}
	wg.Wait()
	for _, o := range found { // in order: a platform's data beats a page
		if o != nil {
			return *o, nil
		}
	}
	return Outcome{}, ErrNoCall
}

// trials are words to try in a shop that does not say what it sells: in the language of the engine and in the one of the
// page, one of each, since only a few are asked.
func trials(v *spec.Vocabulary, own, page string) (out []string) {
	a, b := v.Trials(own, page), v.Trials(page, own)
	for i := range max(len(a), len(b)) {
		for _, list := range [][]string{a, b} {
			if i < len(list) && !slices.Contains(out, list[i]) {
				out = append(out, list[i])
			}
		}
	}
	return out
}

// readHome also gives the language that the page says it is in, without its country. The forms send their words in the
// encoding that the page declares, unless they ask for another.
func readHome(v *spec.Vocabulary, base *url.URL, body []byte, encoding string) (labels []string, forms []Step, language string) {
	root, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return
	}
	var walk func(*html.Node, *html.Node)
	walk = func(n, form *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "html":
				language, _, _ = strings.Cut(strings.ToLower(strings.TrimSpace(attr(n, "lang"))), "-")
			case "form":
				form = n
			case "a":
				labels = append(labels, inner(n))
			case "input":
				if s, ok := searchForm(v, base, form, n, encoding); ok && !slices.ContainsFunc(forms, func(f Step) bool { return f.URL == s.URL && f.Charset == s.Charset }) {
					forms = append(forms, s)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, form)
		}
	}
	walk(root, nil)
	return
}

func searchForm(v *spec.Vocabulary, base *url.URL, form, in *html.Node, encoding string) (Step, bool) {
	name, kind := attr(in, "name"), strings.ToLower(attr(in, "type"))
	if form == nil || name == "" || strings.EqualFold(attr(form, "method"), "post") || kind != "" && kind != "text" && kind != "search" {
		return Step{}, false
	}
	if kind != "search" && !v.SearchInput(name) && !strings.EqualFold(name, "text") {
		return Step{}, false
	}
	u, err := base.Parse(attr(form, "action"))
	if err != nil || u.Scheme != "https" || u.Host != base.Host {
		return Step{}, false
	}
	u.Fragment = ""
	u.RawQuery = ""
	encoding = charset.Form(attr(form, "accept-charset"), encoding)
	return Step{Method: "GET", URL: u.String() + "?" + charset.Query(encoding, name) + "=" + mark, Charset: encoding}, true
}

// prove asks several words until two get answers that fit and differ. When the first words fit nothing in
// this shop, the results themselves say which words do.
func (l *Learner) prove(ctx context.Context, r spec.Recipe, words []string) (Outcome, error) {
	r.Probe = "-"
	if err := r.CheckWith(spec.BareDomain(hostOf(r.Site)), l.Settings.Filled().SearchHosts); err != nil {
		return Outcome{}, err
	}
	type answer struct {
		word string
		list []spec.ResultItem
	}
	var good []answer
	last := errEmpty
	pool, asked := slices.Clone(words), 0
	for i := 0; i < len(pool) && asked < 7; i++ {
		asked++
		list, took, err := l.timed(ctx, r, pool[i])
		if l.Trace != nil {
			first := ""
			if len(list) > 0 {
				first = list[0].Title
			}
			l.Trace("      ask %.75s %q: %d of %d fit, %v, first %.50q", r.Search.URL, pool[i], about(list, pool[i]), len(list), err, first)
		}
		if errors.Is(err, errEmpty) {
			continue
		}
		if err != nil {
			return Outcome{}, err
		}
		if about(list, pool[i])*2 >= len(list) {
			for _, g := range good {
				if last = proves(g.list, list, g.word, pool[i]); last == nil {
					// Common words may come from a cache that asks nobody who they are; a new one does not.
					fresh := fmt.Sprintf("%s %d", g.word, time.Now().UnixNano()%1e6)
					if _, _, err := l.timed(ctx, r, fresh); err != nil && !errors.Is(err, errEmpty) {
						return Outcome{}, err
					}
					r.Probe = g.word
					return Outcome{Recipe: r, Words: [2]string{g.word, pool[i]}, Sample: list, Run: took}, nil
				}
			}
			good = append(good, answer{pool[i], list})
		} else {
			last = errors.New("the results are not about the word")
		}
		if len(pool) == len(words) {
			titles := []string{}
			for _, it := range list {
				titles = append(titles, it.Title)
			}
			at, _ := url.Parse(r.Search.URL)
			for _, w := range pickWords(l.words(), titles, 6, at.Host) {
				if !slices.Contains(pool, w) {
					pool = slices.Insert(pool, min(len(pool), i+1+len(pool)-len(words)), w)
				}
			}
		}
	}
	return Outcome{}, last
}
