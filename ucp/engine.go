package ucp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/internal/money"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	mostShops   = 8  // that one search asks
	mostItems   = 30 // of each shop
	mostMore    = 20
	askTime     = 20 * time.Second
	resultLife  = 5 * time.Minute // so the next page does not ask the shops again
	mostResults = 500
	mostID      = 1000 // letters of an address
)

// FromEngine is the catalog of the shops of an engine: its definitions that can search, and the domains of others, which it
// learns by itself. One search asks a few shops, the ones that sell what is looked for first.
func FromEngine(e *engine.Engine, shops ...string) Catalog {
	c := &engineCatalog{e: e, results: map[string]result{}, coins: map[string]string{}}
	for _, s := range shops {
		c.others = append(c.others, spec.BareDomain(s))
	}
	return c
}

type engineCatalog struct {
	e      *engine.Engine
	others []string

	mu      sync.Mutex
	results map[string]result
	coins   map[string]string // of the shops that nobody described, as the page of one product said it
}

type result struct {
	items []spec.ResultItem
	until time.Time
}

// shop is one of the catalog, with what the engine needs to ask it.
type shop struct {
	Shop
	site     string // how the engine calls it
	sells    string
	general  bool
	currency string // of the prices that do not say theirs
}

func (c *engineCatalog) shops(ctx context.Context) (out []shop) {
	here := c.e.Settings().Country
	for _, s := range c.e.Sites() {
		if !c.searches(ctx, s) {
			continue
		}
		coin := s.Currency
		if coin == "" {
			coin = money.Of(cmp.Or(s.Country, here), "").Code()
		}
		out = append(out, shop{Shop{spec.BareDomain(s.Domain), s.Name, s.Category}, s.Domain, s.Sells, s.General, coin})
	}
	for _, d := range c.others {
		if c.e.Learns() && !slices.ContainsFunc(out, func(s shop) bool { return s.Domain == d }) {
			out = append(out, shop{Shop: Shop{Domain: d, Name: d}, site: d, general: true}) // nobody said what it sells
		}
	}
	return out
}

func (c *engineCatalog) searches(ctx context.Context, s spec.CatalogSite) bool {
	if s.Searches() && c.e.Learns() {
		return true
	}
	tools, err := c.e.Tools(ctx, s.Domain) // its definition tells: nobody is asked
	return err == nil && slices.ContainsFunc(tools, func(t spec.SiteTool) bool { return t.Name == spec.ToolSearch })
}

// choose gives the shops to ask, and the others that could have it.
func (c *engineCatalog) choose(ctx context.Context, q Query) (ask, more []shop, unknown []string) {
	all := c.shops(ctx)
	if len(q.Shops) > 0 {
		for _, d := range q.Shops {
			at := slices.IndexFunc(all, func(s shop) bool { return s.Domain == spec.BareDomain(d) })
			if at < 0 {
				unknown = append(unknown, d)
			} else if !slices.ContainsFunc(ask, func(s shop) bool { return s.Domain == all[at].Domain }) {
				ask = append(ask, all[at])
			}
		}
	} else {
		ask = all
	}
	if len(q.Categories) > 0 {
		ask = slices.DeleteFunc(ask, func(s shop) bool { return !slices.Contains(q.Categories, s.Category) })
	}
	if len(q.Shops) == 0 {
		words := strings.Fields(spec.Fold(q.Text))
		rank := map[string]int{}
		for _, s := range ask {
			sells := " " + spec.Fold(s.sells+" "+s.Name) + " "
			for _, w := range words {
				if len(w) > 2 && strings.Contains(sells, " "+w) {
					rank[s.Domain] += 2
				}
			}
			if s.general {
				rank[s.Domain]++
			}
		}
		slices.SortStableFunc(ask, func(a, b shop) int { return rank[b.Domain] - rank[a.Domain] })
	}
	if len(ask) > mostShops {
		ask, more = ask[:mostShops], ask[mostShops:]
	}
	return ask, more, unknown
}

func (c *engineCatalog) Search(ctx context.Context, q Query) (Found, error) {
	ask, more, unknown := c.choose(ctx, q)
	var out Found
	for _, d := range unknown {
		out.Silent = append(out.Silent, Silent{Shop{Domain: d, Name: d}, spec.ErrNotFound})
	}
	for _, s := range more[:min(len(more), mostMore)] {
		out.More = append(out.More, s.Domain)
	}
	ctx, cancel := context.WithTimeout(ctx, askTime)
	defer cancel()
	items, errs := make([][]spec.ResultItem, len(ask)), make([]error, len(ask))
	var wait sync.WaitGroup
	for i, s := range ask {
		wait.Go(func() { items[i], errs[i] = c.ask(ctx, s, q.Text) })
	}
	wait.Wait()
	for i, err := range errs {
		if err != nil {
			out.Silent = append(out.Silent, Silent{ask[i].Shop, err})
		}
	}
	for n := range mostItems { // the first of each shop, then the second
		for i, list := range items {
			if n < len(list) {
				out.Items = append(out.Items, Item{list[n], ask[i].Shop})
			}
		}
	}
	return out, nil
}

func (c *engineCatalog) ask(ctx context.Context, s shop, text string) ([]spec.ResultItem, error) {
	key := s.Domain + "\n" + spec.LanguageOf(ctx) + "\n" + text
	c.mu.Lock()
	had, ok := c.results[key]
	c.mu.Unlock()
	if ok && time.Now().Before(had.until) {
		return had.items, nil
	}
	res, err := c.e.Use(ctx, s.site, spec.ToolSearch, map[string]string{"query": text})
	if err != nil {
		return nil, err
	}
	var got struct {
		Items []spec.ResultItem `json:"items"`
	}
	if err := as(res.Data, &got); err != nil {
		return nil, err
	}
	list := got.Items[:min(len(got.Items), mostItems)]
	coin := s.currency
	for i := range list {
		if money.Known(list[i].Currency) {
			continue
		}
		if coin == "" {
			if coin = c.coin(ctx, s, list); coin == "" {
				break // a price in the wrong currency is worse than none
			}
		}
		list[i].Currency = coin
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.results) >= mostResults {
		clear(c.results)
	}
	c.results[key] = result{list, time.Now().Add(resultLife)}
	return list, nil
}

// coin is the currency of a shop whose results do not say it: the one of the first of its products, which is read once.
func (c *engineCatalog) coin(ctx context.Context, s shop, list []spec.ResultItem) string {
	c.mu.Lock()
	coin := c.coins[s.Domain]
	c.mu.Unlock()
	at := slices.IndexFunc(list, func(x spec.ResultItem) bool { return x.URL != "" && x.Price != "" })
	if coin != "" || at < 0 {
		return coin
	}
	p, err := c.read(ctx, s, list[at].URL)
	if err != nil || !money.Known(p.Currency) {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.coins[s.Domain] = p.Currency
	return p.Currency
}

func (c *engineCatalog) read(ctx context.Context, s shop, at string) (p spec.Product, err error) {
	res, err := c.e.Use(ctx, s.site, spec.ToolProduct, map[string]string{"product": at})
	if err != nil {
		return p, err
	}
	return p, as(res.Data["product"], &p)
}

// as reads the answer of a tool: it is of the types of spec when a platform gave it, and plain when a definition did.
func as(data any, v any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("the tool of a shop answered something else: %w", err)
	}
	return nil
}

func (c *engineCatalog) Product(ctx context.Context, w Wanted) (Product, error) {
	u, err := url.Parse(w.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Port() != "" || u.User != nil || len(w.URL) > mostID {
		return Product{}, spec.ErrNotFound
	}
	all := c.shops(ctx)
	at := slices.IndexFunc(all, func(s shop) bool { return spec.OwnHost(s.Domain, u.Hostname()) })
	if at < 0 {
		return Product{}, spec.ErrNotFound
	}
	s := all[at]
	ctx, cancel := context.WithTimeout(ctx, askTime)
	defer cancel()
	p := Product{Shop: s.Shop}
	if p.Product, err = c.read(ctx, s, w.URL); err != nil {
		return Product{}, err
	}
	if !money.Known(p.Currency) {
		p.Currency = s.currency
	}
	if w.Cart {
		p.CartURL = c.cart(ctx, s, w, p)
	}
	return p, nil
}

// cart is the link that the shop has for it, if it has one. Without it there is still the page of the product.
func (c *engineCatalog) cart(ctx context.Context, s shop, w Wanted, p Product) string {
	v, ok := pick(p.Variants, w.Variant)
	if !ok || !v.Available {
		return ""
	}
	tools, err := c.e.Tools(ctx, s.site)
	if err != nil || !slices.ContainsFunc(tools, func(t spec.SiteTool) bool { return t.Name == spec.ToolCart }) {
		return ""
	}
	in := map[string]string{"product": w.URL, "quantity": "1"}
	if v.ID != "" {
		in["variant"] = v.ID
	}
	res, err := c.e.Use(ctx, s.site, spec.ToolCart, in)
	if err != nil {
		return ""
	}
	link, _ := res.Data["cart_url"].(string)
	return link
}

// pick is the variant with an ID, or the first in stock when there is no ID, or else the first.
func pick(list []spec.Variant, id string) (spec.Variant, bool) {
	at := slices.IndexFunc(list, func(v spec.Variant) bool {
		if id != "" {
			return v.ID == id
		}
		return v.Available
	})
	if at < 0 && id == "" && len(list) > 0 {
		at = 0
	}
	if at < 0 {
		return spec.Variant{}, false
	}
	return list[at], true
}

var errNoLearner = errors.New("the shops without a definition need an engine with a learner: see engine.WithLearner")
