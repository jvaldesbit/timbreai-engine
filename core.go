// Package engine reads a few sites that no platform connector covers, page by page, when a person asks.
// It opens public pages under our own name, keeps them a few minutes and never buys. Only account.go signs in, with
// the account that its person connected.
package engine

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/html"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

type tool func(ctx context.Context, g *Core, in map[string]string) (spec.ToolResult, error)

type guide struct {
	home  string
	names []string // in the order people see them
	tools map[string]tool
}

const (
	keep     = 10 * time.Minute
	maxPages = 100
)

type page struct {
	body  []byte
	until time.Time
}

// Core adds these sites to the ones the shop platforms serve.
type Core struct {
	shop.Shop
	Browser interface { // for the pages that only show their data once they run; nil when there is none
		Watch(context.Context, spec.PageWatch) ([]spec.PageAnswer, error)
	}
	mu    sync.Mutex
	pages map[string]page
	now   func() time.Time

	state atomic.Pointer[state]
}

// state changes all at once, so a tool never runs with the steps of one version and the reads of another.
type state struct {
	rules   *rules
	defined map[string]defined // every site with a definition, and the other names people type for it
}

func newCore(s shop.Shop) *Core {
	g := &Core{Shop: s, pages: map[string]page{}, now: time.Now}
	g.Product = g.product
	if err := g.Load(spec.RuleFiles(), nil); err != nil {
		panic(err) // the files come with the program: a test reads them
	}
	return g
}

func (g *Core) guide(site string) (guide, bool) {
	x := g.state.Load().defined[site]
	return x.guide, len(x.names) > 0
}

func (g *Core) Known(site string) (spec.Recipe, bool) {
	x, ok := g.guide(spec.BareDomain(site))
	return spec.Recipe{Site: x.home}, ok
}

func (g *Core) of(r spec.Recipe) (guide, bool) {
	u, err := url.Parse(r.Site)
	if err != nil || r.Search.URL != "" {
		return guide{}, false
	}
	return g.guide(spec.BareDomain(u.Hostname()))
}

func (g *Core) Offers(r spec.Recipe) []string {
	if x, ok := g.of(r); ok {
		return slices.Clone(x.names)
	}
	now := g.state.Load().rules
	return inOrder(append(now.offers(now.platform(r)), g.Shop.Offers(r)...))
}

func (g *Core) Use(ctx context.Context, r spec.Recipe, name string, in map[string]string) (spec.ToolResult, error) {
	x, ok := g.of(r)
	if !ok {
		now := g.state.Load().rules
		if site := now.platform(r); slices.Contains(now.offers(site), name) {
			return g.usePlatform(ctx, now, site, name, in)
		}
		return g.Shop.Use(ctx, r, name, in)
	}
	if x.tools[name] == nil {
		return spec.ToolResult{}, spec.ErrNotFound
	}
	return x.tools[name](ctx, g, in)
}

func (g *Core) read(ctx context.Context, address string) ([]byte, error) {
	return g.ask(ctx, fetch.Request{Method: http.MethodGet, URL: address, Headers: map[string]string{"Accept": "text/html", "Accept-Language": spec.Language + "-" + spec.Country + "," + spec.Language}})
}

// ask keeps each answer a few minutes, so many people asking do not become many visits.
func (g *Core) ask(ctx context.Context, r fetch.Request) ([]byte, error) {
	return g.askFor(ctx, r, keep)
}

func (g *Core) askFor(ctx context.Context, r fetch.Request, keep time.Duration) ([]byte, error) {
	address, key := r.URL, r.URL+" "+string(r.Body)
	if body, ok := g.kept(key); ok {
		return body, nil
	}

	res, err := g.Fetch.Send(ctx, r, nil)
	if err != nil && ctx.Err() == nil { // small sites drop a connection now and then, and reading twice is harmless
		res, err = g.Fetch.Send(ctx, r, nil)
	}
	if err != nil {
		return nil, spec.ErrActionFailed
	}
	asked, err := url.Parse(address)
	switch {
	case err != nil || !spec.OwnHost(spec.BareDomain(asked.Hostname()), res.URL.Hostname()):
		return nil, spec.ErrActionFailed
	case res.Status == 404:
		return nil, spec.ErrNotFound
	case res.Status == 401 || res.Status == 403 || res.Status == 429:
		return nil, spec.ErrSiteRefused
	case res.Status != 200 && res.Status != 206 || res.Truncated:
		return nil, spec.ErrActionFailed
	}
	if len(res.Body) <= fetch.MaxBody {
		g.put(key, res.Body, keep)
	}
	return res.Body, nil
}

func (g *Core) kept(key string) ([]byte, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	p, ok := g.pages[key]
	return p.body, ok && time.Now().Before(p.until)
}

func (g *Core) put(key string, body []byte, keep time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.pages) >= maxPages {
		clear(g.pages)
	}
	g.pages[key] = page{body, time.Now().Add(keep)}
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func text(n *html.Node) string {
	var b strings.Builder
	for x := range n.Descendants() {
		if x.Type == html.TextNode && x.Parent.Data != "script" && x.Parent.Data != "style" {
			b.WriteString(x.Data + " ")
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func all(n *html.Node, tag string) (out []*html.Node) {
	for x := range n.Descendants() {
		if x.Type == html.ElementNode && x.Data == tag {
			out = append(out, x)
		}
	}
	return
}

// matches is true when every word asked for starts some word of the text.
func matches(words, in string) bool {
	have := strings.FieldsFunc(spec.Fold(in), notWord)
	for _, w := range strings.FieldsFunc(spec.Fold(words), notWord) {
		if len(w) > 2 && !slices.ContainsFunc(have, func(h string) bool { return strings.HasPrefix(h, w) }) {
			return false
		}
	}
	return true
}

func notWord(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }
