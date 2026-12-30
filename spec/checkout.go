package spec

// CartItem is a product someone asked for.
type CartItem struct {
	URL      string
	Variant  string // "" for the first one in stock
	Quantity int
}

const (
	MostCartItems = 40
	MostOfOne     = 20
)
