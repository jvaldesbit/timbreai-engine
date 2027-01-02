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

// platforms are the ones the learner knows at sight. A file that says nothing of it and takes the place of one that comes
// with the engine is known as that one is.
func (l *Learner) platforms() []spec.Platform {
	own := spec.RuleFiles().Platforms
	if l.Platforms == nil {
		return own
	}
	out := slices.Clone(l.Platforms)
	for i, p := range out {
		if j := slices.IndexFunc(own, func(o spec.Platform) bool { return o.Name == p.Name }); p.Learn == nil && j >= 0 {
			out[i].Learn = own[j].Learn
		}
	}
	return out
}

func hostOf(site string) string {
	u, err := url.Parse(site)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// Shortcut finds a recipe without a browser: the platform's own address or a plain search form. On a platform whose file does
// not find anything in this shop, and without a form that does, it gives the recipe of the file all the same.
func (l *Learner) Shortcut(ctx context.Context, site string, words []string) (Outcome, error) {
	o, k, err := l.quick(ctx, site, words, false)
	if err != nil && k != nil && k.alone != nil {
		return Outcome{Recipe: *k.alone}, nil
	}
	return o, err
}

// quick is Shortcut for who can go on when it is not enough, which is what more says. With an error, it also gives the platform
// of the site when it is known.
func (l *Learner) quick(ctx context.Context, site string, words []string, more bool) (Outcome, *known, error) {
	res, err := l.Fetch.Get(ctx, site)
	if err != nil {
		return Outcome{}, nil, err
	}
	if res.Status == 401 || res.Status == 403 || res.Status == 429 {
		return Outcome{}, nil, ErrRefused
	}
	if res.URL.Scheme != "https" {
		return Outcome{}, nil, ErrNoCall
	}
	v, language := l.words(), l.Settings.Filled().Language
	labels, forms, speaks := readHome(v, res.URL, res.Body, res.Charset)
	if len(words) < 2 {
		words = append(pickWords(v, labels, 3, res.URL.Host), trials(v, language, speaks)...)
	}
	steps, of := []Step{}, []*known{} // of each step, the platform whose address it is
	var k *known
	// The page says which platform it runs on, so no site is asked for what it does not have.
	for _, p := range l.platforms() {
		if !p.Learn.In(res.Body) {
			continue
		}
		mine := &known{Platform: p, host: res.URL.Hostname()}
		for _, at := range p.Learn.SearchAt(res.URL.Host) {
			s := Step{Method: "GET", URL: at}
			// An address too common to tell the platform, such as /search/: the page is what tells, and its file knows how to
			// read the answers, so it is the file that is tried: a shop that also gives what is only similar would not pass prove.
			if u, err := url.Parse(strings.ReplaceAll(at, mark, "x")); err != nil || !p.Match(u.Path) {
				if mine.alone != nil { // the file has one search, whatever its addresses
					continue
				}
				r := spec.Recipe{Site: site, Search: s, Probe: "-", Platform: p.Name}
				if !more && len(forms) == 0 || l.finds(ctx, p, r, words) { // with nothing else to try, a trial changes nothing
					return Outcome{Recipe: r}, nil, nil
				}
				mine.alone = &r
				if k == nil {
					k = mine
				}
				continue
			}
			steps, of = append(steps, s), append(of, mine)
		}
	}
	forms = forms[:min(len(forms), 2)]
	steps, of = append(steps, forms...), append(of, make([]*known, len(forms))...)
	found, failed := make([]*Outcome, len(steps)), make([]error, len(steps))
	var wg sync.WaitGroup
	for i, s := range steps {
		wg.Go(func() {
			if o, err := l.prove(ctx, spec.Recipe{Site: site, Search: s}, words); err == nil {
				found[i] = &o
			} else {
				failed[i] = err
			}
		})
	}
	wg.Wait()
	for i, o := range found { // in order: a platform's data beats a page
		if o != nil && of[i] != nil {
			return *o, nil, nil
		}
		// An address that tells the platform and that the site does not have tells that it is not on it.
		if k == nil && of[i] != nil && !errors.Is(failed[i], errNoPage) {
			k = of[i]
		}
		if o != nil {
			o.Recipe = k.beside(o.Recipe)
			return *o, nil, nil
		}
	}
	return Outcome{}, k, ErrNoCall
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
