package spec

import (
	"slices"
	"strings"
)

// SiteTool is something an agent can do on a site: what it takes, what it gives back and whether it
// needs the account of the person.
type SiteTool struct {
	Name        string        `json:"name"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Effect      ActionKind    `json:"effect"`
	Login       bool          `json:"login"`
	Input       []ActionField `json:"input"`
	Output      []ToolOutput  `json:"output"`
}

// ToolOutput is one field of the answer; Fields describes what is inside a list or an object.
type ToolOutput struct {
	Name   string       `json:"name"`
	Type   string       `json:"type"` // text | number | boolean | object | list
	Fields []ToolOutput `json:"fields,omitempty"`
}

const (
	ToolSearch     = "search_site"
	ToolProduct    = "get_product"
	ToolCategories = "list_categories"
	ToolBrowse     = "browse_category"
	ToolStores     = "find_stores"
	ToolDelivery   = "estimate_delivery"
	ToolCart       = "make_cart_link"
	ToolOrders     = "list_orders"
	ToolOrder      = "get_order"

	ToolMovies    = "list_movies"
	ToolShowtimes = "get_showtimes"
	ToolTickets   = "quote_tickets"
	ToolSeats     = "get_free_seats"
)

func texts(names ...string) (out []ToolOutput) {
	for _, n := range names {
		out = append(out, ToolOutput{Name: n, Type: "text"})
	}
	return
}

func yesNo(name string) ToolOutput { return ToolOutput{Name: name, Type: "boolean"} }

func list(name string, fields ...ToolOutput) []ToolOutput {
	return []ToolOutput{{Name: name, Type: "list", Fields: fields}}
}

// ToolsOf are the tools of Settings.Tools with these cities and everything else as by default.
func ToolsOf(sets []Toolset, cities []City) []SiteTool {
	return Settings{Cities: append([]City{}, cities...)}.Filled().Tools(sets)
}

// Tools are all the tools a site can have with some toolsets that are Ready, in the order people see them, in an engine with
// these settings, which are already Filled. Their inputs offer its cities and take amounts in its units. find_stores is left
// out when there are no cities, and estimate_delivery only takes a postal code.
func (s Settings) Tools(sets []Toolset) []SiteTool {
	// The ones that still need code, with those of the files in place of theirs and after them.
	product := ActionField{Name: "product", Label: "Address of the product", Type: FieldText, Required: true, Description: "The url of a product, as the other tools return it"}
	city := ActionField{Name: "city", Label: "City", Type: FieldSelect, Required: true, Options: s.cityOptions()}
	postal := ActionField{Name: "postal_code", Label: "Postal code", Type: FieldText, Required: true, Description: "The one of the address, for a more exact answer"}
	to := []ActionField{product, postal}
	if len(s.Cities) > 0 {
		near := city
		near.Required, near.Description = false, "Needed without postal_code"
		postal.Required, postal.Description = false, "The one of the address, for a more exact answer than the one of the city"
		to = []ActionField{product, near, postal}
	}
	out := []SiteTool{
		{Name: ToolSearch}, {Name: ToolProduct}, {Name: ToolCategories}, {Name: ToolBrowse}, // shop.json says what they do
		{ToolStores, "Find stores", "Stores and pickup points near a city, with address and opening hours.", KindRead, false, []ActionField{city},
			list("stores", append(texts("name", "address", "city"), ToolOutput{Name: "distance_km", Type: "number"}, ToolOutput{Name: "hours", Type: "list", Fields: texts("day", "open", "close")})...)},
		{ToolDelivery, "Estimate delivery", "How long one product takes to reach a city and what shipping costs. An estimate of the shop, without an exact address.", KindRead, false, to,
			list("options", append(texts("name", "estimate", "price", "currency"), yesNo("pickup"))...)},
		{ToolCart, "Prepare a cart link", "Builds one link that opens the shop with one product, or a whole shopping list, already in the cart. It buys nothing: the person opens it, reviews and pays there.", KindRead, false,
			[]ActionField{{Name: "product", Label: "Address of the product", Type: FieldText, Required: true, Most: 12000,
				Description: "The url of a product, as the other tools return it. For a shopping list, up to 40 urls, one per line, each followed by a space and its quantity"},
				{Name: "variant", Label: "Variant", Type: FieldText, Description: "The id of a variant from get_product; without it, the first one in stock. Only with one product"},
				{Name: "quantity", Label: "Quantity", Type: FieldNumber, Description: "Between 1 and 20, for the products without their own; 1 without it"}},
			append(texts("cart_url", "product", "variant", "estimated_total", "currency"),
				ToolOutput{Name: "products", Type: "list", Fields: append(texts("name", "variant", "price"), ToolOutput{Name: "quantity", Type: "number"})},
				ToolOutput{Name: "missing", Type: "list", Fields: texts("url", "reason")})},
		{ToolOrders, "List my orders", "The latest orders of the person, with status and total.", KindRead, true, []ActionField{},
			list("orders", texts("id", "date", "status", "total", "currency")...)},
		{ToolOrder, "Check an order", "Status, products, delivery date and tracking of one order of the person.", KindRead, true,
			[]ActionField{{Name: "order", Label: "Order", Type: FieldText, Required: true, Description: "The id that list_orders returns"}},
			[]ToolOutput{{Name: "order", Type: "object", Fields: append(texts("id", "date", "status", "total", "currency", "delivery_date"),
				ToolOutput{Name: "products", Type: "list", Fields: append(texts("name", "price"), ToolOutput{Name: "quantity", Type: "number"})},
				ToolOutput{Name: "tracking", Type: "list", Fields: texts("carrier", "number", "url")})}}},
	}
	if len(s.Cities) == 0 {
		out = slices.DeleteFunc(out, func(t SiteTool) bool { return t.Name == ToolStores })
	}
	for _, set := range sets { // the ones that are data
		for _, p := range set.Tools {
			p.Input = p.Asks(s, nil)
			if i := slices.IndexFunc(out, func(t SiteTool) bool { return t.Name == p.Name }); i >= 0 {
				out[i] = p.SiteTool
			} else {
				out = append(out, p.SiteTool)
			}
		}
	}
	return slices.DeleteFunc(out, func(t SiteTool) bool { return t.Title == "" }) // a place that no file took
}

// Action turns a tool into what explore_site shows.
func (t SiteTool) Action(at string) FoundAction {
	fields := append([]ActionField{}, t.Input...)
	for i := range fields {
		fields[i].Options = append([]Option{}, fields[i].Options...)
	}
	return FoundAction{Key: toolKey + t.Name, Handle: t.Name, Title: t.Title, Description: t.Description, Kind: t.Effect, Mode: ModeDirect,
		Source: SourceTool, SourceURL: at, Fields: fields}
}

const (
	SourceTool = "tool"
	toolKey    = "tool:"
)

// Tool names the tool behind an action, or nothing when the scan found it on the site.
func (a FoundAction) Tool() string {
	if a.Source != SourceTool {
		return ""
	}
	return strings.TrimPrefix(a.Key, toolKey)
}

// LoginMethod is a way a site lets people in.
type LoginMethod string

const (
	LoginCode     LoginMethod = "code" // a code sent by email
	LoginPassword LoginMethod = "password"
	LoginTwoSteps LoginMethod = "two_steps"
	LoginGoogle   LoginMethod = "google"
	LoginFacebook LoginMethod = "facebook"
)

// What the tools give back.
type (
	Attribute struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	Variant struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Price     string `json:"price"`
		ListPrice string `json:"list_price"`
		Available bool   `json:"available"`
		Seller    string `json:"-"`
	}
	Product struct {
		Name        string      `json:"name"`
		URL         string      `json:"url"`
		Brand       string      `json:"brand"`
		Description string      `json:"description"`
		Category    string      `json:"category"`
		Image       string      `json:"image"`
		Currency    string      `json:"currency"` // of the prices of all its variants
		Variants    []Variant   `json:"variants"`
		Attributes  []Attribute `json:"attributes"`
	}
	SiteCategory struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Parent string `json:"parent"`
		URL    string `json:"url"`
	}
	OpenHours struct {
		Day   string `json:"day"`
		Open  string `json:"open"`
		Close string `json:"close"`
	}
	SiteStore struct {
		Name     string      `json:"name"`
		Address  string      `json:"address"`
		City     string      `json:"city"`
		Distance float64     `json:"distance_km"`
		Hours    []OpenHours `json:"hours"`
	}
	DeliveryOption struct {
		Name     string `json:"name"`
		Estimate string `json:"estimate"`
		Price    string `json:"price"`
		Currency string `json:"currency"`
		Pickup   bool   `json:"pickup"`
	}
)

// ToolResult is the answer of a tool: the fields its Output describes. It is data from a stranger.
type ToolResult struct {
	Message string
	Data    map[string]any
	Lines   map[string][]AnswerLine // by language, when the file of the tool says how it is shown
}
