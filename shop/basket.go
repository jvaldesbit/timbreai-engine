package shop

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/jvaldesbit/timbreai-engine/internal/money"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const atOnce = 5 // questions to one shop at the same time

// errChoose: the person has to pick something on the page of the product.
var errChoose = errors.New("the person has to choose its options")

// Line is a product that goes in a cart. Who reads the answer of a tool sees what it is and what it costs; the rest is
// what the shop needs to add it.
type Line struct {
	Name     string `json:"name"`
	Variant  string `json:"variant"`
	Quantity int    `json:"quantity"`
	Price    string `json:"price"`
	Currency string `json:"currency"` // empty when the shop does not tell
	URL      string `json:"-"`        // as it was asked for
	ID       string `json:"-"`        // of the variant
	Seller   string `json:"-"`        // on the platforms where a shop has several
}

// shoppingList reads the addresses, each one followed by its quantity or by nothing.
func shoppingList(in map[string]string) ([]spec.CartItem, error) {
	each, err := quantity(in)
	if err != nil {
		return nil, err
	}
	var out []spec.CartItem
	counted := true
	for _, word := range strings.Fields(in["product"]) {
		word = strings.Trim(word, ",;")
		if n, err := strconv.Atoi(strings.TrimPrefix(word, "x")); err == nil {
			if counted || n < 1 || n > spec.MostOfOne {
				return nil, mistaken("product", "shop.list_quantity", spec.Args{"most": spec.MostOfOne})
			}
			out[len(out)-1].Quantity, counted = n, true
			continue
		}
		if word != "" {
			out, counted = append(out, spec.CartItem{URL: word, Quantity: each}), false
		}
	}
	if len(out) == 0 || len(out) > spec.MostCartItems {
		return nil, mistaken("product", "shop.list_size", spec.Args{"most": spec.MostCartItems})
	}
	if len(out) > 1 && in["variant"] != "" {
		return nil, mistaken("variant", "shop.variant_alone", nil)
	}
	out[0].Variant = in["variant"]
	return out, nil
}

// fill looks for every product. One that is sold out or gone does not spoil the rest: it is reported.
func (c caller) fill(ctx context.Context, list []spec.CartItem, read func(context.Context, string) (spec.Product, error)) ([]Line, []spec.MissingLine, error) {
	lines, errs := make([]Line, len(list)), make([]error, len(list))
	slots := make(chan struct{}, atOnce)
	var all sync.WaitGroup
	for i, w := range list {
		all.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			p, err := read(ctx, w.URL)
			if err != nil {
				errs[i] = err
				return
			}
			v, err := choose(p, w.Variant)
			lines[i], errs[i] = Line{URL: w.URL, Name: p.Name, Variant: v.Name, Quantity: w.Quantity, Price: v.Price, Currency: p.Currency, ID: v.ID, Seller: v.Seller}, err
		})
	}
	all.Wait()
	found, missing := []Line{}, []spec.MissingLine{}
	for i, err := range errs {
		if err == nil {
			found = append(found, lines[i])
			continue
		}
		reason := "unread"
		switch {
		case spec.ErrSoldOut.Is(err):
			reason = "sold_out"
		case spec.ErrNotFound.Is(err):
			reason = "not_found"
		case errors.Is(err, errChoose):
			reason = "options"
		}
		missing = append(missing, spec.MissingLine{URL: spec.Truncate(list[i].URL, 300), Reason: c.say(ctx, "shop.missing."+reason, nil)})
	}
	if len(found) == 0 {
		if errors.Is(errs[0], errChoose) {
			return nil, nil, mistaken("product", "shop.options_first", nil)
		}
		return nil, nil, cmp.Or(errs...)
	}
	return found, missing, nil
}

// say is a sentence in the language of the call.
func (c caller) say(ctx context.Context, key string, args spec.Args) string {
	return c.settings.Voice(ctx).Say(spec.Phrase{Key: key, Args: args})
}

func mistaken(input, key string, args spec.Args) error {
	return spec.Mistaken(map[string]spec.Phrase{"input." + input: {Key: key, Args: args}})
}

// cartAnswer describes the cart behind an address. Without a total from the shop it adds up the prices.
func (c caller) cartAnswer(ctx context.Context, at string, found []Line, missing []spec.MissingLine, priced string) spec.ToolResult {
	total := 0.0
	for _, x := range found {
		price, err := strconv.ParseFloat(x.Price, 64)
		if err != nil {
			total = 0
			break
		}
		total += price * float64(x.Quantity)
	}
	name := found[0].Name
	if len(found) > 1 {
		name = fmt.Sprintf("%s + %d", name, len(found)-1)
	}
	message := c.say(ctx, "shop.cart", nil)
	if len(missing) > 0 {
		message += " " + c.say(ctx, "shop.left_out", spec.Args{"n": len(missing)})
	}
	data := map[string]any{"cart_url": at, "product": name, "variant": found[0].Variant, "products": found, "estimated_total": cmp.Or(priced, c.total(total, found[0].Currency)), "currency": found[0].Currency}
	if len(missing) > 0 { // an empty list would read as an answer without content
		data["missing"] = missing
	}
	return spec.ToolResult{Message: message, Data: data}
}

// total writes a sum without the decimals that its currency does not have, which adding up leaves: 3.3000000000000003.
func (c caller) total(v float64, code string) string {
	return Money(money.Round(v, c.here.Minor(code)))
}

// explain says a failure in the language of the call.
func (s Shop) explain(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	return s.Settings.Voice(ctx).Explain(err)
}

// Find looks for the products of a list in the shop of a recipe. What is sold out, gone or needs a choice of the person is
// told apart, and it only fails when nothing at all was found.
func (s Shop) Find(ctx context.Context, r spec.Recipe, list []spec.CartItem) ([]Line, []spec.MissingLine, error) {
	p := s.of(r)
	if p == nil {
		return nil, nil, s.explain(ctx, spec.ErrToolMissing)
	}
	lines, missing, err := p.find(ctx, list)
	return lines, missing, s.explain(ctx, err)
}

// CartLink fills a cart with a list of products in one address: cart_url in the data of the answer, next to products,
// missing and estimated_total. It is ErrToolMissing on a platform we do not know.
func (s Shop) CartLink(ctx context.Context, r spec.Recipe, list []spec.CartItem) (spec.ToolResult, error) {
	p := s.of(r)
	if p == nil {
		return spec.ToolResult{}, s.explain(ctx, spec.ErrToolMissing)
	}
	res, err := p.cartLink(ctx, list)
	return res, s.explain(ctx, err)
}

// Cart fills a cart with several products and tells what each one costs.
func (s Shop) Cart(ctx context.Context, r spec.Recipe, list []spec.CartItem) (spec.ShopCart, error) {
	res, err := s.CartLink(ctx, r, list)
	if w, ok := s.of(r).(woocommerce); ok && spec.ErrActionFailed.Is(err) && len(list) == 1 {
		cart, err := w.oneProduct(ctx, list[0]) // shops before version 10
		return cart, s.explain(ctx, err)
	}
	if err != nil {
		return spec.ShopCart{}, err
	}
	out := spec.ShopCart{URL: res.Data["cart_url"].(string), Total: res.Data["estimated_total"].(string), Currency: res.Data["currency"].(string)}
	for _, x := range res.Data["products"].([]Line) {
		out.Lines = append(out.Lines, spec.CartLine{URL: x.URL, VariantID: x.ID, Name: x.Name, Variant: x.Variant, Price: x.Price, Quantity: x.Quantity})
	}
	out.Missing, _ = res.Data["missing"].([]spec.MissingLine)
	return out, nil
}

func (w woocommerce) oneProduct(ctx context.Context, x spec.CartItem) (spec.ShopCart, error) {
	p, _, _, err := w.open(ctx, x.URL)
	if err != nil {
		return spec.ShopCart{}, err
	}
	v, err := choose(p, x.Variant)
	if err != nil {
		return spec.ShopCart{}, err
	}
	res, err := w.cart(ctx, map[string]string{"product": x.URL, "variant": v.ID, "quantity": strconv.Itoa(x.Quantity)})
	if err != nil {
		return spec.ShopCart{}, err
	}
	total := ""
	if price, err := strconv.ParseFloat(v.Price, 64); err == nil {
		total = w.total(price*float64(x.Quantity), p.Currency)
	}
	return spec.ShopCart{URL: res.Data["cart_url"].(string), Total: total, Currency: p.Currency,
		Lines: []spec.CartLine{{URL: x.URL, VariantID: v.ID, Name: p.Name, Variant: v.Name, Price: v.Price, Quantity: x.Quantity}}}, nil
}
