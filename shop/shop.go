// Package shop fills carts and opens accounts on the platforms behind many shops. How their products are read is data:
// see spec.Platform. It only reads: nothing here buys, books or changes an account.
package shop

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Sender is the guarded HTTP client.
type Sender interface {
	Send(ctx context.Context, r fetch.Request, jar http.CookieJar) (*fetch.Response, error)
}

type Shop struct {
	Fetch Sender
	// Product reads one product of the site of a recipe, as the file of its platform says.
	Product func(ctx context.Context, r spec.Recipe, at string) (spec.Product, error)
}

type platform interface {
	tools() []string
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

// of says which platform a recipe talks to, by the address that already answered a search.
func (s Shop) of(r spec.Recipe) platform {
	host, path, ok := At(r)
	if !ok {
		return nil
	}
	c := caller{s.Fetch, host, func(ctx context.Context, at string) (spec.Product, error) { return s.Product(ctx, r, at) }}
	switch {
	case strings.Contains(path, "/api/catalog_system/") || strings.Contains(path, "/api/intelligent-search/"):
		return vtex{c}
	case strings.HasSuffix(path, "/search/suggest.json"):
		return shopify{c}
	case strings.HasSuffix(path, wooAPI):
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
		return spec.ToolResult{}, spec.ErrNotFound
	}
	return p.use(ctx, tool, in)
}

// caller asks one host and nobody else.
type caller struct {
	fetch   Sender
	host    string
	product func(ctx context.Context, at string) (spec.Product, error)
}

func (c caller) at(path string) string { return "https://" + c.host + path }

func (c caller) send(ctx context.Context, r fetch.Request, jar http.CookieJar) (*fetch.Response, error) {
	res, err := c.fetch.Send(ctx, r, jar)
	switch {
	case errors.Is(err, fetch.ErrBlocked):
		return nil, spec.ErrBlockedAddress
	case err != nil:
		return nil, spec.ErrActionFailed
	case !spec.OwnHost(spec.BareDomain(c.host), res.URL.Hostname()):
		return nil, spec.ErrActionFailed
	}
	return res, nil
}

func (c caller) get(ctx context.Context, path string, out any) error {
	return c.json(ctx, fetch.Request{Method: http.MethodGet, URL: c.at(path), Headers: map[string]string{"Accept": "application/json"}}, out)
}

func (c caller) json(ctx context.Context, r fetch.Request, out any) error {
	res, err := c.send(ctx, r, nil)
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
	if err != nil || n < 1 || n > 20 {
		return 0, spec.Invalid(map[string]string{"input.quantity": "Use a whole number between 1 and 20."})
	}
	return n, nil
}

func choose(p spec.Product, id string) (spec.Variant, error) {
	for _, v := range p.Variants {
		if id == "" && v.Available || id != "" && v.ID == id {
			return v, nil
		}
	}
	if id != "" {
		return spec.Variant{}, spec.Invalid(map[string]string{"input.variant": "This product has no such variant."})
	}
	return spec.Variant{}, spec.ErrSoldOut
}

func answer(message, key string, v any) (spec.ToolResult, error) {
	return spec.ToolResult{Message: message, Data: map[string]any{key: v}}, nil
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

var (
	unseen = regexp.MustCompile(`(?is)<(script|style)\b.*?</(script|style)>`)
	tag    = regexp.MustCompile(`<[^>]*>`)
)

func plain(s string, most int) string {
	return spec.Truncate(spec.CleanLine(html.UnescapeString(tag.ReplaceAllString(unseen.ReplaceAllString(s, " "), " "))), most)
}

// money writes an amount without decimals it does not have.
func money(v float64) string {
	if v <= 0 {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func link(base string, raw string) string {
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
