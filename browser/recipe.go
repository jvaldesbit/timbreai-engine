// Package browser learns how a website searches by watching its own page do it once, and then asks the same
// question directly: no browser and no model. What it learns is data, never code.
package browser

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/internal/charset"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const mark = spec.QueryMark

type Step = spec.Step

var (
	errStatus = errors.New("the site refused")
	errNoPage = fmt.Errorf("%w: HTTP 404", errStatus)
	errEmpty  = errors.New("no results could be read")
)

func with(s Step, word string) (fetch.Request, error) {
	u := strings.ReplaceAll(s.URL, mark, charset.Query(s.Charset, word))
	if path, query, ok := strings.Cut(s.URL, "?"); ok || strings.Contains(path, mark) {
		u = strings.ReplaceAll(path, mark, charset.Path(s.Charset, word))
		if ok {
			u += "?" + strings.ReplaceAll(query, mark, charset.Query(s.Charset, word))
		}
	}
	body := s.Body
	if strings.Contains(body, mark) {
		in := charset.Query(s.Charset, word)
		if t := strings.TrimSpace(body); strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
			raw, _ := json.Marshal(word)
			in = string(raw[1 : len(raw)-1])
			if strings.Contains(body, "="+mark) || strings.Contains(body, mark+"&") { // a query string inside JSON
				in = charset.Query(s.Charset, word)
			}
		}
		body = strings.ReplaceAll(body, mark, in)
	}
	r := fetch.Request{Method: s.Method, URL: u, Headers: s.Headers}
	if body != "" {
		r.Body = []byte(body)
	}
	return r, nil
}

// ask puts the question to the site directly.
func (l Learner) ask(ctx context.Context, r spec.Recipe, word string) ([]spec.ResultItem, *fetch.Response, error) {
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return nil, nil, err
	}
	for _, s := range r.Before {
		q, err := with(s, word)
		if err != nil {
			return nil, nil, err
		}
		if _, err := l.Fetch.Send(ctx, q, jar); err != nil {
			return nil, nil, err
		}
	}
	q, err := with(r.Search, word)
	if err != nil {
		return nil, nil, err
	}
	res, err := l.Fetch.Send(ctx, q, jar)
	if err != nil {
		return nil, nil, err
	}
	if res.Status == 404 {
		return nil, res, errNoPage
	}
	if res.Status != 200 {
		return nil, res, fmt.Errorf("%w: HTTP %d", errStatus, res.Status)
	}
	who := l.Settings
	who.Country = cmp.Or(r.Country, who.Country)
	list := readingOf(who).items(linksOf(r, res.URL), res.Body)
	if len(list) == 0 {
		return nil, res, errEmpty
	}
	return list, res, nil
}

// linksOf is what relative links hang from: the shop, also when its search lives with a provider or on
// a server of its own that people do not visit.
func linksOf(r spec.Recipe, answered *url.URL) *url.URL {
	site, err := url.Parse(r.Site)
	if err != nil || site.Host == "" {
		return answered
	}
	host := answered.Hostname()
	if strings.HasPrefix(host, "cms.") || strings.HasPrefix(host, "api") || !spec.OwnHost(spec.BareDomain(site.Hostname()), host) {
		return site
	}
	return answered
}

func (l Learner) timed(ctx context.Context, r spec.Recipe, word string) ([]spec.ResultItem, time.Duration, error) {
	start := time.Now()
	list, _, err := l.ask(ctx, r, word)
	return list, time.Since(start), err
}

// proves tells whether two different questions got two different and fitting answers.
func proves(a, b []spec.ResultItem, wordA, wordB string) error {
	if len(a) == 0 || len(b) == 0 {
		return errEmpty
	}
	if about(a, wordA)*2 < len(a) || about(b, wordB)*2 < len(b) {
		return fmt.Errorf("the results are not about the word: %d of %d and %d of %d", about(a, wordA), len(a), about(b, wordB), len(b))
	}
	same := map[string]bool{}
	for _, i := range a {
		same[i.Title] = true
	}
	n := 0
	for _, i := range b {
		if same[i.Title] {
			n++
		}
	}
	if n*2 > len(b) {
		return errors.New("both words got the same results")
	}
	return nil
}
