package shop_test

import (
	"context"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// A cart takes what the shop has before what it does not tell about, and does not call that sold out.
func TestCartOfWhatNobodyTells(t *testing.T) {
	no, untold, yes := spec.Variant{ID: "1", Price: "5", Available: new(false)}, spec.Variant{ID: "2", Price: "5"}, spec.Variant{ID: "3", Price: "5", Available: new(true)}
	for want, list := range map[string][]spec.Variant{"3": {no, untold, yes}, "2": {no, untold}, "": {no}} {
		s := shop.Shop{Fetch: shops{}, Product: func(context.Context, spec.Recipe, string) (spec.Product, error) {
			return spec.Product{Name: "Cup", Currency: "USD", Variants: list}, nil
		}}
		found, _, err := s.Find(t.Context(), onShopify, items("shopify.example", "cup"))
		if want == "" {
			if !spec.ErrSoldOut.Is(err) {
				t.Error(found, err)
			}
		} else if err != nil || len(found) != 1 || found[0].ID != want {
			t.Errorf("%+v %v instead of %s", found, err, want)
		}
	}
}
