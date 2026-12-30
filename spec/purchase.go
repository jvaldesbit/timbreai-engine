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
		// Currency is the one of the total and of every price. It is empty when the shop does not tell.
		Currency string `json:"currency"`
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

// VariantMark is what VariantID puts between the address of a product and its variant, for whoever reads one back.
const VariantMark = "#variant="

// VariantID names one variant of a product everywhere. Without a variant it means the first in stock.
func VariantID(product, variant string) string {
	if variant == "" {
		variant = "any"
	}
	return product + VariantMark + url.QueryEscape(variant)
}
