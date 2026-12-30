package shop

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// find leaves out what cannot be bought without choosing something on its page.
func (w woocommerce) find(ctx context.Context, list []spec.CartItem) ([]Line, []spec.MissingLine, error) {
	return w.fill(ctx, list, func(ctx context.Context, at string) (spec.Product, error) {
		p, x, _, err := w.open(ctx, at)
		if err != nil {
			return p, err
		}
		p.Variants = slices.DeleteFunc(p.Variants, func(v spec.Variant) bool { return len(x.open(v.ID)) > 0 })
		if len(p.Variants) == 0 || x.Type != "simple" && x.Type != "variable" {
			return p, errChoose
		}
		return p, nil
	})
}

// cartLink fills the cart of a WooCommerce shop with one address, which these shops have since version 10.
func (w woocommerce) cartLink(ctx context.Context, list []spec.CartItem) (spec.ToolResult, error) {
	none := spec.ToolResult{}
	found, missing, err := w.find(ctx, list)
	if err != nil {
		return none, err
	}
	at, err := w.tryLink(ctx, found)
	if spec.ErrActionFailed.Is(err) && len(found) > 1 { // one product the shop rejects spoils the whole link
		good := make([]bool, len(found))
		var g sync.WaitGroup
		turns := make(chan struct{}, atOnce)
		for i := range found {
			g.Go(func() {
				turns <- struct{}{}
				defer func() { <-turns }()
				_, err := w.tryLink(ctx, found[i:i+1])
				good[i] = err == nil
			})
		}
		g.Wait()
		kept := []Line{}
		for i, x := range found {
			if good[i] {
				kept = append(kept, x)
			} else {
				missing = append(missing, spec.MissingLine{URL: x.Name, Reason: w.say(ctx, "shop.missing.not_added", nil)})
			}
		}
		if found = kept; len(found) > 0 {
			at, err = w.tryLink(ctx, found)
		}
	}
	if err != nil {
		return none, err
	}
	return w.cartAnswer(ctx, at, found, missing, ""), nil
}

func (w woocommerce) tryLink(ctx context.Context, list []Line) (string, error) {
	items := make([]string, len(list))
	for i, x := range list {
		items[i] = fmt.Sprintf("%s:%d", x.ID, x.Quantity)
	}
	at := w.At("/checkout-link/?products=" + strings.Join(items, ","))
	res, err := w.Send(ctx, fetch.Request{Method: http.MethodGet, URL: at}, nil)
	if err != nil {
		return "", err
	}
	if res.Status >= 300 || !res.URL.Query().Has("session") {
		return "", spec.ErrActionFailed
	}
	return at, nil
}
