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
	return s.cartLink(ctx, list)
}

func (s shopify) find(ctx context.Context, list []spec.CartItem) ([]Line, []spec.MissingLine, error) {
	return s.fill(ctx, list, s.product)
}

func (s shopify) cartLink(ctx context.Context, list []spec.CartItem) (spec.ToolResult, error) {
	found, missing, err := s.find(ctx, list)
	if err != nil {
		return spec.ToolResult{}, err
	}
	at := fmt.Sprintf("/cart/add?id=%s&quantity=%d&return_to=/cart", found[0].ID, found[0].Quantity)
	if len(found) > 1 { // this address replaces the cart instead of adding to it
		items := make([]string, len(found))
		for i, x := range found {
			items[i] = fmt.Sprintf("%s:%d", x.ID, x.Quantity)
		}
		at = "/cart/" + strings.Join(items, ",") + "?storefront=true"
	}
	return s.cartAnswer(ctx, s.At(at), found, missing, ""), nil
}
