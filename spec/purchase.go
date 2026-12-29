package spec

import (
	"net/url"
)

type (
	// ShopCart is a cart ready to open in a shop.
	ShopCart struct {
		URL     string        `json:"url"`
		Lines   []CartLine    `json:"lines"`
		Missing []MissingLine `json:"missing"`
		Total   string        `json:"total"`
	}
	CartLine struct {
		URL       string `json:"url"`
		VariantID string `json:"variant_id"`
		Name      string `json:"name"`
		Variant   string `json:"variant"`
		Price     string `json:"price"`
		Quantity  int    `json:"quantity"`
	}
	MissingLine struct {
		URL    string `json:"url"`
		Reason string `json:"reason"`
	}
)

const variantMark = "#variant="

// VariantID names one variant of a product everywhere. Without a variant it means the first in stock.
func VariantID(product, variant string) string {
	if variant == "" {
		variant = "any"
	}
	return product + variantMark + url.QueryEscape(variant)
}
