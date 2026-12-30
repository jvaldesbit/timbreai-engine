package ucp

import (
	"context"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Catalog is where the products come from. FromEngine gives the one of an engine. Write yours to choose the shops in your own
// way, to keep what they answer, or to count what each caller asks for: the context is the one of the request.
type Catalog interface {
	// Search asks some shops for a product. A shop that does not answer goes in Found.Silent, and the rest still counts:
	// an error is only for when nothing could be asked.
	Search(context.Context, Query) (Found, error)
	// Product reads one, by the ID that Search gave. It must refuse, with spec.ErrNotFound, an address of a site that
	// it does not serve: anybody can write one.
	Product(context.Context, Wanted) (Product, error)
}

// Query is what an agent looks for.
type Query struct {
	Text       string
	Categories []string // any of them: the ones of Shop
	Shops      []string // only these domains, when there are some
	Intent     string   // what the person wants it for, as the agent tells it
	Country    string   // where they are, in two letters, when the agent says it
	Region     string
	PostalCode string
}

// Found is what the shops answered, in the order it is shown.
type Found struct {
	Items  []Item
	Silent []Silent
	More   []string // domains of other shops that could have it and were not asked
	Notes  []Note   // anything else that the agent should know, such as a category that does not exist
}

// Note is something to tell the agent about an answer that went well.
type Note struct {
	Code    string // for the program: category_ignored. Optional
	Content string // in the language of the call
}

// Silent is a shop that was asked and gave nothing, and why.
type Silent struct {
	Shop Shop
	Err  error
}

// Shop is who sells something.
type Shop struct{ Domain, Name, Category string }

// Item is a product in the results. Its URL is its ID.
type Item struct {
	spec.ResultItem
	Shop Shop
}

// Wanted is a product to read.
type Wanted struct {
	URL     string
	Variant string // empty for the first one in stock
	Cart    bool   // also a link to a cart with it, if the shop has one
}

// Product is all that is known of one.
type Product struct {
	spec.Product
	Shop    Shop
	CartURL string // opens a cart of the shop with the variant that was wanted. Nothing has been bought
}
