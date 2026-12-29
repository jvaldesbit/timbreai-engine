package shop

import (
	"context"
	"fmt"
	"strings"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// shopify takes a cart in an address.
type shopify struct{ caller }

func (shopify) tools() []string {
	return []string{spec.ToolCart}
}

func (s shopify) use(ctx context.Context, tool string, in map[string]string) (spec.ToolResult, error) {
	if tool != spec.ToolCart {
		return spec.ToolResult{}, spec.ErrNotFound
	}
	list, err := shoppingList(in)
	if err != nil {
		return spec.ToolResult{}, err
	}
	return s.cart(ctx, list)
}

func (s shopify) cart(ctx context.Context, list []spec.CartItem) (spec.ToolResult, error) {
	found, missing, err := fill(ctx, list, s.product)
	if err != nil {
		return spec.ToolResult{}, err
	}
	at := fmt.Sprintf("/cart/add?id=%s&quantity=%d&return_to=/cart", found[0].id, found[0].Quantity)
	if len(found) > 1 { // this address replaces the cart instead of adding to it
		items := make([]string, len(found))
		for i, x := range found {
			items[i] = fmt.Sprintf("%s:%d", x.id, x.Quantity)
		}
		at = "/cart/" + strings.Join(items, ",") + "?storefront=true"
	}
	return cartAnswer(s.at(at), found, missing, ""), nil
}
