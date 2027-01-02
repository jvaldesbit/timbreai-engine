// Package shop fills carts on the platforms behind many shops. How their products are read is data: see spec.Platform.
// Nothing here buys, books or signs in.
package shop

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"html"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/internal/money"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Sender is the guarded HTTP client. The Body of its answers is in UTF-8: see fetch.Text.
// It follows no redirect of a request with a body, which can carry a header that is only for that host.
type Sender interface {
	Send(ctx context.Context, r fetch.Request, jar http.CookieJar) (*fetch.Response, error)
}

type Shop struct {
	Fetch Sender
	// Product reads one product of the site of a recipe, as the file of its platform says.
	Product func(ctx context.Context, r spec.Recipe, at string) (spec.Product, error)
	// Settings say the country of a delivery, the cities people can ask about and the language of what it says. What is empty takes its default.
	Settings spec.Settings
}

// Platform is the system a shop is built on. Its value is the name of its file in spec.
type Platform string

const (
	VTEX        Platform = "vtex"
	Shopify     Platform = "shopify"
	WooCommerce Platform = "woocommerce"
)

// PlatformOf tells what a shop is built on, by the address that already answered a search, as the files of spec say. It is
// empty when it is none of the above, which are the ones with code to fill a cart.
func PlatformOf(r spec.Recipe) Platform {
	_, path, ok := At(r)
	if !ok {
		return ""
	}
	for _, p := range spec.PlatformFiles() {
		if name := Platform(p.Name); p.Match(path) && slices.Contains([]Platform{VTEX, Shopify, WooCommerce}, name) {
			return name
		}
	}
	return ""
}

type platform interface {
	tools() []string
	find(ctx context.Context, list []spec.CartItem) ([]Line, []spec.MissingLine, error)
	cartLink(ctx context.Context, list []spec.CartItem) (spec.ToolResult, error)
	use(ctx context.Context, tool string, in map[string]string) (spec.ToolResult, error)
}

// At is where a recipe asks: the host of the site and the path that answered a search.
func At(r spec.Recipe) (host, path string, ok bool) {
	u, err := url.Parse(strings.ReplaceAll(r.Search.URL, spec.QueryMark, "x"))
	if err != nil || u.Scheme != "https" || u.Host == "" || !spec.OwnHost(spec.BareDomain(hostOf(r.Site)), u.Hostname()) {
		return "", "", false
	}
	return u.Hostname(), u.Path, true
}

func (s Shop) of(r spec.Recipe) platform {
	host, _, _ := At(r)
	settings := s.Settings.Filled()
	c := caller{Host{s.Fetch, host}, func(ctx context.Context, at string) (spec.Product, error) { return s.Product(ctx, r, at) }, settings,
		money.Of(cmp.Or(r.Country, settings.Country), r.Currency), cmp.Or(r.Channel, "1")}
	switch PlatformOf(r) {
	case VTEX:
		return vtex{c}
	case Shopify:
		return shopify{c}
	case WooCommerce:
		return woocommerce{c}
	}
	return nil
}

// Known is for sites with tools of their own: a platform has none.
func (s Shop) Known(string) (spec.Recipe, bool) { return spec.Recipe{}, false }

func hostOf(site string) string {
	u, err := url.Parse(site)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// Tries has nothing to say: the check knows how to try the tools of a shop.
func (s Shop) Tries(string, string, map[string]map[string]any) []map[string]string { return nil }

// Offers names the tools of the site's platform, besides its search.
func (s Shop) Offers(r spec.Recipe) []string {
	if p := s.of(r); p != nil {
		return p.tools()
	}
	return nil
}

func (s Shop) Use(ctx context.Context, r spec.Recipe, tool string, in map[string]string) (spec.ToolResult, error) {
	p := s.of(r)
	if p == nil || !slices.Contains(p.tools(), tool) {
		return spec.ToolResult{}, s.explain(ctx, spec.ErrNotFound)
	}
	res, err := p.use(ctx, tool, in)
	return res, s.explain(ctx, err)
}

// Host asks one host and nobody else: an answer that comes from another site is refused.
type Host struct {
	Fetch Sender
	Name  string // as At gives it
}

type caller struct {
	Host
	product  func(ctx context.Context, at string) (spec.Product, error)
	settings spec.Settings
	here     money.Place // where the shop is, for a price without a currency
	channel  string      // the sales channel, on the platforms where a shop has several
}

// Send is the one of Host, in the language of the person.
func (c caller) Send(ctx context.Context, r fetch.Request, jar http.CookieJar) (*fetch.Response, error) {
	headers := map[string]string{"Accept-Language": c.settings.AcceptLanguage()}
	maps.Copy(headers, r.Headers)
	r.Headers = headers
	return c.Host.Send(ctx, r, jar)
}

// At is the address of a path of the host.
func (h Host) At(path string) string { return "https://" + h.Name + path }

// Send makes a request and returns the answer whatever its status. The cookies live in the jar, which can be nil.
func (h Host) Send(ctx context.Context, r fetch.Request, jar http.CookieJar) (*fetch.Response, error) {
	res, err := h.Fetch.Send(ctx, r, jar)
	switch {
	case errors.Is(err, fetch.ErrBlocked):
		return nil, spec.ErrBlockedAddress
	case err != nil:
		return nil, spec.ErrActionFailed
	case !spec.OwnHost(spec.BareDomain(h.Name), res.URL.Hostname()):
		return nil, spec.ErrActionFailed
	}
	return res, nil
}

func (c caller) get(ctx context.Context, path string, out any) error {
	return c.json(ctx, fetch.Request{Method: http.MethodGet, URL: c.At(path), Headers: map[string]string{"Accept": "application/json"}}, out)
}

func (c caller) json(ctx context.Context, r fetch.Request, out any) error {
	res, err := c.Send(ctx, r, nil)
	if err != nil {
		return err
	}
	switch {
	case res.Status == 404:
		return spec.ErrNotFound
	case res.Status == 401 || res.Status == 403:
		return spec.ErrSiteRefused
	case res.Status >= 300 || json.Unmarshal(res.Body, out) != nil:
		return spec.ErrActionFailed
	}
	return nil
}

func quantity(in map[string]string) (int, error) {
	n, err := strconv.Atoi(cmp.Or(in["quantity"], "1"))
	if err != nil || n < 1 || n > spec.MostOfOne {
		return 0, mistaken("quantity", "shop.quantity", spec.Args{"most": spec.MostOfOne})
	}
	return n, nil
}

func choose(p spec.Product, id string) (spec.Variant, error) {
	if id == "" {
		if i := spec.FirstToOffer(p.Variants); i >= 0 {
			return p.Variants[i], nil
		}
		return spec.Variant{}, spec.ErrSoldOut
	}
	for _, v := range p.Variants {
		if v.ID == id {
			return v, nil
		}
	}
	return spec.Variant{}, mistaken("variant", "shop.no_variant", nil)
}

func answer(message, key string, v any) (spec.ToolResult, error) {
	return spec.ToolResult{Message: message, Data: map[string]any{key: v}}, nil
}

var (
	unseen = regexp.MustCompile(`(?is)<(script|style)\b.*?</(script|style)>`)
	tag    = regexp.MustCompile(`<[^>]*>`)
)

// Plain turns a fragment of HTML into one line of text.
func Plain(s string, most int) string {
	return spec.Truncate(spec.CleanLine(html.UnescapeString(tag.ReplaceAllString(unseen.ReplaceAllString(s, " "), " "))), most)
}

// Money writes an amount without decimals it does not have.
func Money(v float64) string {
	if v <= 0 {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// Link is an https address read from a page, whole, or nothing when it is of another kind.
func Link(base string, raw string) string {
	b, err := url.Parse(base)
	if err != nil || raw == "" {
		return ""
	}
	u, err := b.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return ""
	}
	return u.String()
}
