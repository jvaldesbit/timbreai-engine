package spec

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"
	"golang.org/x/text/language"

	"github.com/jvaldesbit/timbreai-engine/internal/charset"
	"github.com/jvaldesbit/timbreai-engine/internal/money"
)

// QueryMark stands in a recipe for what the person searches.
const QueryMark = "{query}"

// Step is one request a site's own page makes.
type Step struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
	// Charset is the encoding in which the site expects the words, such as shift_jis. Without it, UTF-8.
	Charset string `json:"charset,omitempty"`
}

// Recipe is how a site answers a search: data learned by watching it, never code. Before opens an
// anonymous visit when the site wants one; every use opens its own, so no session is shared.
type Recipe struct {
	Site   string `json:"site"`
	Before []Step `json:"before,omitempty"`
	Search Step   `json:"search"`
	Probe  string `json:"probe"` // a word known to have results: tells "nothing found" from "the site changed"
	// Platform is the name of the file that reads the site, when the address of its search is too common to tell.
	Platform string `json:"platform,omitempty"`
	// PlatformAt is the host of the site that the file of Platform reads, when the search of that file does not work there. Then
	// Search says how the site is searched, and the file gives everything else.
	PlatformAt string `json:"platform_at,omitempty"`
	// Country, Currency and Channel are the ones of a Definition, for a shop that has none or whose definition does not say.
	Country  string `json:"country,omitempty"`
	Currency string `json:"currency,omitempty"`
	Channel  string `json:"channel,omitempty"`
}

var plainChannel = regexp.MustCompile(`^[A-Za-z0-9_-]{0,40}$`)

// CheckPlace tells what is wrong with the country, the currency and the sales channel of a site. Any can be empty.
func CheckPlace(country, code, channel string) error {
	if r, err := language.ParseRegion(country); country != "" && (err != nil || len(country) != 2 || country != strings.ToUpper(country) || !r.IsCountry()) {
		return fmt.Errorf("country: %q is not the two letters of a country, such as MX", country)
	}
	if code != "" && !money.Known(code) {
		return fmt.Errorf("currency: %q is not the three letters of a currency, such as MXN", code)
	}
	if !plainChannel.MatchString(channel) {
		return errors.New("channel: up to 40 letters and digits")
	}
	return nil
}

// SearchHosts are companies that run the search box of other people's sites, for an engine whose Settings have none: it copies
// them when it is made. Any other host is refused, so a page cannot teach us to send requests to somebody else.
var SearchHosts = []string{"algolia.net", "algolianet.com", "typesense.net", "doofinder.com", "klevu.com", "ksearchnet.com",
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

// Check accepts only recipes that stay on the site or on one of the variable SearchHosts.
func (r Recipe) Check(site string) error { return r.CheckWith(site, SearchHosts) }

// CheckWith is Check with the search companies of an engine: Settings.SearchHosts.
func (r Recipe) CheckWith(site string, searchHosts []string) error {
	if len(r.Before) > 4 || r.Probe == "" || !strings.Contains(r.Search.URL+r.Search.Body, QueryMark) {
		return errors.New("incomplete recipe")
	}
	if err := CheckPlace(r.Country, r.Currency, r.Channel); err != nil {
		return err
	}
	if at, err := url.Parse("https://" + r.PlatformAt); r.PlatformAt != "" && (r.Platform == "" || err != nil || at.Host != r.PlatformAt || at.Port() != "" || !OwnHost(site, r.PlatformAt)) {
		return errors.New("platform_at: it is a host of the site, next to its platform")
	}
	for _, s := range append(slices.Clone(r.Before), r.Search) {
		u, err := url.Parse(strings.ReplaceAll(s.URL, QueryMark, "x"))
		if err != nil || u.Scheme != "https" || u.User != nil || s.Method != "GET" && s.Method != "POST" || len(s.URL) > 8000 || len(s.Body) > 64<<10 || len(s.Headers) > 40 {
			return errors.New("malformed step")
		}
		if s.Charset != "" && charset.Name(s.Charset) == "" {
			return fmt.Errorf("charset: there is no %q to write words in", s.Charset)
		}
		host := strings.ToLower(u.Hostname())
		if strings.Contains(strings.SplitN(strings.TrimPrefix(s.URL, "https://"), "/", 2)[0], "{") {
			return errors.New("the query cannot choose the host")
		}
		if !OwnHost(site, host) && !sibling(site, host) && !slices.ContainsFunc(searchHosts, func(p string) bool { return strings.HasSuffix(host, "."+p) }) {
			return errors.New("host outside the site: " + host)
		}
	}
	return nil
}
