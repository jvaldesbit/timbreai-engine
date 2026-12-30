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

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Shops built on these platforms answer searches at an address everybody knows. The page says which one
// it runs on, so no site is asked for what it does not have.
var platforms = []struct{ sign, path string }{
	{"vtex", "/api/io/_v/api/intelligent-search/product_search/?query=" + mark + "&count=10&page=1"},
	{"vtex", "/api/catalog_system/pub/products/search?ft=" + mark + "&_from=0&_to=9"},
	{"cdn.shopify.com", "/search/suggest.json?q=" + mark + "&resources[type]=product&resources[limit]=10"},
	{"woocommerce", "/wp-json/wc/store/v1/products?search=" + mark + "&per_page=20"},
	{"ls.store = {", "/sitemap.xml#" + mark}, // the robots.txt of these shops closes their search, and gives this list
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
	labels, forms := readHome(res.URL, res.Body)
	if len(words) < 2 {
		words = append(pickWords(labels, 3, res.URL.Host), "negro", "agua", "cafe", "libro")
	}
	steps := []Step{}
	page := bytes.ToLower(res.Body)
	for _, p := range platforms {
		if !bytes.Contains(page, []byte(p.sign)) {
			continue
		}
		s := Step{Method: "GET", URL: "https://" + res.URL.Host + p.path}
		if r := (spec.Recipe{Site: site, Search: s, Probe: "-"}); r.Listed() {
			return l.listed(ctx, r)
		}
		steps = append(steps, s)
	}
	for _, f := range forms[:min(len(forms), 2)] {
		steps = append(steps, Step{Method: "GET", URL: f})
	}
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

// listed takes the list of a shop that wants no robots in its search. Without the list the answer is a refusal, so nobody
// goes on to its search form, here or with a browser.
func (l *Learner) listed(ctx context.Context, r spec.Recipe) (Outcome, error) {
	if err := r.Check(spec.BareDomain(hostOf(r.Site))); err != nil {
		return Outcome{}, err
	}
	start := time.Now()
	res, err := l.Fetch.Get(ctx, r.Search.URL)
	if err != nil {
		return Outcome{}, fmt.Errorf("%w: its list did not open: %w", ErrRefused, err)
	}
	if res.Status != 200 || !bytes.Contains(res.Body, []byte("<urlset")) {
		return Outcome{}, fmt.Errorf("%w: it closes its search and gives no list: HTTP %d", ErrRefused, res.Status)
	}
	return Outcome{Recipe: r, Run: time.Since(start)}, nil
}

func readHome(base *url.URL, body []byte) (labels, forms []string) {
	root, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return
	}
	var walk func(*html.Node, *html.Node)
	walk = func(n, form *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "form":
				form = n
			case "a":
				labels = append(labels, inner(n))
			case "input":
				if u := searchForm(base, form, n); u != "" && !slices.Contains(forms, u) {
					forms = append(forms, u)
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

func searchForm(base *url.URL, form, in *html.Node) string {
	name, kind := attr(in, "name"), strings.ToLower(attr(in, "type"))
	if form == nil || name == "" || strings.EqualFold(attr(form, "method"), "post") || kind != "" && kind != "text" && kind != "search" {
		return ""
	}
	if kind != "search" && !slices.Contains([]string{"q", "s", "query", "search", "buscar", "keyword", "text"}, strings.ToLower(name)) {
		return ""
	}
	u, err := base.Parse(attr(form, "action"))
	if err != nil || u.Scheme != "https" || u.Host != base.Host {
		return ""
	}
	u.Fragment = ""
	u.RawQuery = ""
	return u.String() + "?" + url.QueryEscape(name) + "=" + mark
}

// prove asks several words until two get answers that fit and differ. When the first words fit nothing in
// this shop, the results themselves say which words do.
func (l *Learner) prove(ctx context.Context, r spec.Recipe, words []string) (Outcome, error) {
	r.Probe = "-"
	if err := r.Check(spec.BareDomain(hostOf(r.Site))); err != nil {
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
		list, took, err := timed(ctx, l.Fetch, r, pool[i])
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
					if _, _, err := timed(ctx, l.Fetch, r, fresh); err != nil && !errors.Is(err, errEmpty) {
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
			for _, w := range pickWords(titles, 6, at.Host) {
				if !slices.Contains(pool, w) {
					pool = slices.Insert(pool, min(len(pool), i+1+len(pool)-len(words)), w)
				}
			}
		}
	}
	return Outcome{}, last
}
