package spec

import (
	"errors"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// QueryMark stands in a recipe for what the person searches.
const QueryMark = "{query}"

// Step is one request a site's own page makes.
type Step struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
}

// Recipe is how a site answers a search: data learned by watching it, never code. Before opens an
// anonymous visit when the site wants one; every use opens its own, so no session is shared.
type Recipe struct {
	Site   string `json:"site"`
	Before []Step `json:"before,omitempty"`
	Search Step   `json:"search"`
	Probe  string `json:"probe"` // a word known to have results: tells "nothing found" from "the site changed"
}

// Listed says that the site is never told what the person searches: the mark is only in the fragment of the address, which
// is not sent. The site gives the whole list of what it has, and the file of its platform searches in it.
func (r Recipe) Listed() bool {
	sent, _, _ := strings.Cut(r.Search.URL, "#")
	return strings.Contains(r.Search.URL, QueryMark) && !strings.Contains(sent+r.Search.Body, QueryMark)
}

// Companies that run the search box of other people's sites. Any other host is refused, so a page
// cannot teach us to send requests to somebody else.
var searchProviders = []string{"algolia.net", "algolianet.com", "typesense.net", "doofinder.com", "klevu.com", "ksearchnet.com",
	"cnstrc.com", "searchspring.io", "bloomreach.com", "dxpapi.com", "empathy.co", "coveo.com", "elastic-cloud.com", "myvtex.com", "vtexcommercestable.com.br"}

// sibling accepts the same name under another ending: example.com for example.com.co.
func sibling(site, host string) bool {
	name := func(h string) string {
		d, err := publicsuffix.EffectiveTLDPlusOne(h)
		if err != nil {
			return ""
		}
		n, _, _ := strings.Cut(d, ".")
		return n
	}
	n := name(BareDomain(site))
	return len(n) >= 5 && n == name(host)
}

// Check accepts only recipes that stay on the site or on a known search provider.
func (r Recipe) Check(site string) error {
	if len(r.Before) > 4 || r.Probe == "" || !strings.Contains(r.Search.URL+r.Search.Body, QueryMark) {
		return errors.New("incomplete recipe")
	}
	for _, s := range append(slices.Clone(r.Before), r.Search) {
		u, err := url.Parse(strings.ReplaceAll(s.URL, QueryMark, "x"))
		if err != nil || u.Scheme != "https" || u.User != nil || s.Method != "GET" && s.Method != "POST" || len(s.URL) > 8000 || len(s.Body) > 64<<10 || len(s.Headers) > 40 {
			return errors.New("malformed step")
		}
		host := strings.ToLower(u.Hostname())
		if strings.Contains(strings.SplitN(strings.TrimPrefix(s.URL, "https://"), "/", 2)[0], "{") {
			return errors.New("the query cannot choose the host")
		}
		if !OwnHost(site, host) && !sibling(site, host) && !slices.ContainsFunc(searchProviders, func(p string) bool { return strings.HasSuffix(host, "."+p) }) {
			return errors.New("host outside the site: " + host)
		}
	}
	return nil
}
