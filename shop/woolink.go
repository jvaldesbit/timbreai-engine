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

// cartLink fills the cart of a WooCommerce shop with one address, which these shops have since version 10.
func (w woocommerce) cartLink(ctx context.Context, list []spec.CartItem) (spec.ToolResult, error) {
	none := spec.ToolResult{}
	found, missing, err := fill(ctx, list, func(ctx context.Context, at string) (spec.Product, error) {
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
		kept := []inCart{}
		for i, x := range found {
			if good[i] {
				kept = append(kept, x)
			} else {
				missing = append(missing, leftOut{x.Name, "the shop did not add it"})
			}
		}
		if found = kept; len(found) > 0 {
			at, err = w.tryLink(ctx, found)
		}
	}
	if err != nil {
		return none, err
	}
	return cartAnswer(at, found, missing, ""), nil
}

func (w woocommerce) tryLink(ctx context.Context, list []inCart) (string, error) {
	items := make([]string, len(list))
	for i, x := range list {
		items[i] = fmt.Sprintf("%s:%d", x.id, x.Quantity)
	}
	at := w.at("/checkout-link/?products=" + strings.Join(items, ","))
	res, err := w.send(ctx, fetch.Request{Method: http.MethodGet, URL: at}, nil)
	if err != nil {
		return "", err
	}
	if res.Status >= 300 || !res.URL.Query().Has("session") {
		return "", spec.ErrActionFailed
	}
	return at, nil
}
