package shop

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// woocommerce reads the Store API, the one the blocks of every WooCommerce shop use, without a key.
type woocommerce struct{ caller }

const wooAPI = "/wp-json/wc/store/v1/products"

func (woocommerce) tools() []string {
	return []string{spec.ToolCart}
}

type wooPrices struct {
	Price    string `json:"price"`
	Regular  string `json:"regular_price"`
	Currency string `json:"currency_code"`
	Minor    int    `json:"currency_minor_unit"`
}

func (p wooPrices) read(s string) string {
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return ""
	}
	for range min(p.Minor, 4) {
		n /= 10
	}
	return Money(n)
}

type wooProduct struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	Variation   string    `json:"variation"`
	Permalink   string    `json:"permalink"`
	Short       string    `json:"short_description"`
	Description string    `json:"description"`
	InStock     bool      `json:"is_in_stock"`
	Prices      wooPrices `json:"prices"`
	Images      []struct {
		URL string `json:"src"`
	} `json:"images"`
	Categories []struct {
		Name string `json:"name"`
	} `json:"categories"`
	Attributes []struct {
		Name  string `json:"name"`
		Terms []struct {
			Name string `json:"name"`
		} `json:"terms"`
	} `json:"attributes"`
	Variations []struct {
		ID         int64 `json:"id"`
		Attributes []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"attributes"`
	} `json:"variations"`
}

// open tells which options a variant leaves for the person to choose on the page.
func (x wooProduct) open(variant string) []string {
	out := []string{}
	for _, v := range x.Variations {
		if strconv.FormatInt(v.ID, 10) != variant {
			continue
		}
		for _, a := range v.Attributes {
			if a.Value == "" {
				out = append(out, Plain(a.Name, 80))
			}
		}
	}
	return out
}

func (w woocommerce) list(ctx context.Context, q url.Values) ([]wooProduct, error) {
	var out []wooProduct
	err := w.get(ctx, wooAPI+"?"+q.Encode(), &out)
	return out, err
}

// product also returns the address that puts each variant in the cart, by its id.
func (w woocommerce) open(ctx context.Context, at string) (spec.Product, wooProduct, map[string]string, error) {
	none := spec.Product{}
	bad := spec.Invalid(map[string]string{"input.product": "It must be the address of a product of this site."})
	u, err := url.Parse(strings.TrimSpace(at))
	if err != nil || u.Host != "" && !spec.OwnHost(spec.BareDomain(w.Name), u.Hostname()) {
		return none, wooProduct{}, nil, bad
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/") // every shop names the folder its own way
	slug := parts[len(parts)-1]
	if slug == "" || len(slug) > 300 {
		return none, wooProduct{}, nil, bad
	}
	found, err := w.list(ctx, url.Values{"slug": {slug}})
	if err != nil {
		return none, wooProduct{}, nil, err
	}
	i := slices.IndexFunc(found, func(x wooProduct) bool { return x.Type != "variation" }) // they share the slug
	if i < 0 {
		return none, wooProduct{}, nil, spec.ErrNotFound
	}
	x := found[i]
	id := strconv.FormatInt(x.ID, 10)
	p := spec.Product{Name: Plain(x.Name, 200), URL: Link(w.At("/"), x.Permalink), Description: Plain(cmp.Or(x.Short, x.Description), 1500),
		Currency: x.Prices.Currency, Variants: []spec.Variant{}, Attributes: []spec.Attribute{}}
	if len(x.Images) > 0 {
		p.Image = Link(w.At("/"), x.Images[0].URL)
	}
	if len(x.Categories) > 0 {
		p.Category = Plain(x.Categories[0].Name, 100)
	}
	for _, a := range x.Attributes[:min(len(x.Attributes), 20)] {
		terms := []string{}
		for _, t := range a.Terms {
			terms = append(terms, Plain(t.Name, 120))
		}
		p.Attributes = append(p.Attributes, spec.Attribute{Name: Plain(a.Name, 80), Value: spec.Truncate(strings.Join(terms, " | "), 1500)})
	}
	pages := map[string]string{}
	add := func(v wooProduct) {
		one := spec.Variant{ID: strconv.FormatInt(v.ID, 10), Name: Plain(v.Variation, 160), Price: v.Prices.read(v.Prices.Price), Available: v.InStock}
		if before := v.Prices.read(v.Prices.Regular); before != one.Price {
			one.ListPrice = before
		}
		if one.Price != "" { // a variant without a price cannot be bought
			p.Variants = append(p.Variants, one)
			pages[one.ID] = Link(w.At("/"), v.Permalink)
		}
	}
	if x.Type != "variable" {
		add(x)
		return p, x, pages, nil
	}
	all, err := w.list(ctx, url.Values{"type": {"variation"}, "parent": {id}, "per_page": {"40"}, "orderby": {"price"}, "order": {"asc"}})
	if err != nil {
		return none, wooProduct{}, nil, err
	}
	for _, v := range all {
		p.Currency = cmp.Or(p.Currency, v.Prices.Currency)
		add(v)
	}
	return p, x, pages, nil
}

func (w woocommerce) use(ctx context.Context, tool string, in map[string]string) (spec.ToolResult, error) {
	if tool != spec.ToolCart {
		return spec.ToolResult{}, spec.ErrNotFound
	}
	return w.cart(ctx, in)
}

func (w woocommerce) cart(ctx context.Context, in map[string]string) (spec.ToolResult, error) {
	none := spec.ToolResult{}
	list, err := shoppingList(in)
	if err != nil {
		return none, err
	}
	if len(list) > 1 {
		return w.cartLink(ctx, list)
	}
	n := list[0].Quantity
	p, x, pages, err := w.open(ctx, list[0].URL)
	if err != nil {
		return none, err
	}
	v, err := choose(p, in["variant"])
	if err != nil {
		return none, err
	}
	data := map[string]any{"cart_url": pages[v.ID], "product": p.Name, "variant": v.Name}
	if missing := x.open(v.ID); len(missing) > 0 {
		return spec.ToolResult{Message: "The person opens this page, chooses " + strings.Join(missing, " and ") + ", and adds it to the cart. Nothing was bought.", Data: data}, nil
	}
	u, err := url.Parse(pages[v.ID])
	if err != nil || u.Host == "" || x.Type != "simple" && x.Type != "variable" {
		return none, spec.ErrActionFailed
	}
	q := u.Query()
	q.Set("add-to-cart", strconv.FormatInt(x.ID, 10))
	q.Set("quantity", fmt.Sprint(n))
	if x.Type == "variable" {
		q.Set("variation_id", v.ID)
	}
	u.RawQuery = q.Encode()
	data["cart_url"] = u.String()
	return spec.ToolResult{Message: "The person opens this link: it adds the product to their cart, where they review and pay. Nothing was bought.", Data: data}, nil
}
