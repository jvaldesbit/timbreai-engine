package spec

import (
	"context"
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
//
// Deprecated: use Settings.Tools.
func ToolsOf(sets []Toolset, cities []City) []SiteTool {
	return Settings{Cities: append([]City{}, cities...)}.Filled().Tools(context.Background(), sets)
}

// Tools are all the tools a site can have with some toolsets that are Ready, in the order people see them, in an engine with
// these settings, which are already Filled, and in the language of a call: see WithLanguage. Their inputs offer its cities and
// take amounts in its units. find_stores is left out when there are no cities, and estimate_delivery only takes a postal code.
func (s Settings) Tools(ctx context.Context, sets []Toolset) []SiteTool {
	v := s.Voice(ctx)
	// The ones that still need code, with those of the files in place of theirs and after them. What they say is with the
	// messages of the engine.
	product := ActionField{Name: "product", Type: FieldText, Required: true}
	city := ActionField{Name: "city", Type: FieldSelect, Required: true, Options: s.cityOptions()}
	postal := ActionField{Name: "postal_code", Type: FieldText, Required: true}
	to := []ActionField{product, postal}
	if len(s.Cities) > 0 {
		near := city
		near.Required, postal.Required = false, false
		to = []ActionField{product, near, postal}
	}
	many := product
	many.Most = 12000
	out := []SiteTool{
		{Name: ToolSearch}, {Name: ToolProduct}, {Name: ToolCategories}, {Name: ToolBrowse}, // shop.json says what they do
		{Name: ToolStores, Effect: KindRead, Input: []ActionField{city},
			Output: list("stores", append(texts("name", "address", "city"), ToolOutput{Name: "distance_km", Type: "number"}, ToolOutput{Name: "hours", Type: "list", Fields: texts("day", "open", "close")})...)},
		{Name: ToolDelivery, Effect: KindRead, Input: to,
			Output: list("options", append(texts("name", "estimate", "price", "currency"), yesNo("pickup"))...)},
		{Name: ToolCart, Effect: KindRead,
			Input: []ActionField{many, {Name: "variant", Type: FieldText}, {Name: "quantity", Type: FieldNumber}},
			Output: append(texts("cart_url", "product", "variant", "estimated_total", "currency"),
				ToolOutput{Name: "products", Type: "list", Fields: append(texts("name", "variant", "price"), ToolOutput{Name: "quantity", Type: "number"})},
				ToolOutput{Name: "missing", Type: "list", Fields: texts("url", "reason")})},
		{Name: ToolOrders, Effect: KindRead, Login: true, Input: []ActionField{},
			Output: list("orders", texts("id", "date", "status", "total", "currency")...)},
		{Name: ToolOrder, Effect: KindRead, Login: true, Input: []ActionField{{Name: "order", Type: FieldText, Required: true}},
			Output: []ToolOutput{{Name: "order", Type: "object", Fields: append(texts("id", "date", "status", "total", "currency", "delivery_date"),
				ToolOutput{Name: "products", Type: "list", Fields: append(texts("name", "price"), ToolOutput{Name: "quantity", Type: "number"})},
				ToolOutput{Name: "tracking", Type: "list", Fields: texts("carrier", "number", "url")})}}},
	}
	for i := range out {
		out[i] = out[i].said(v.coded(out[i].Name))
	}
	if len(s.Cities) == 0 {
		out = slices.DeleteFunc(out, func(t SiteTool) bool { return t.Name == ToolStores })
	}
	if v.messages != nil {
		sets = v.messages.Fill(sets)
	}
	for _, set := range sets { // the ones that are data
		for _, p := range set.Tools {
			t := p.SiteTool
			if l := v.Choose(p.languages(set)); l != set.language() {
				t = t.said(p.Texts[l])
			}
			p.Input = t.Input
			t.Input = p.Asks(s, nil)
			if i := slices.IndexFunc(out, func(o SiteTool) bool { return o.Name == t.Name }); i >= 0 {
				out[i] = t
			} else {
				out = append(out, t)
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
		// Available is nil when the page does not tell: it is neither in stock nor sold out.
		Available *bool `json:"available"`
		// Seller is the id of who sells it inside a shop that has several, for the calls to that shop. It is not a name.
		Seller string `json:"-"`
		// SellerName is who sells it, when it is not the shop itself and the shop says its name.
		SellerName string `json:"seller_name,omitempty"`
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

// SoldOut tells that the shop says that there is none. One that does not tell is not sold out, and is not in stock either.
func (v Variant) SoldOut() bool { return v.Available != nil && !*v.Available }

// FirstToOffer is the position of the variant to offer when nobody chose one: the first in stock, or else the first that the
// shop does not tell about. It is -1 when all of them are sold out.
func FirstToOffer(list []Variant) int {
	if i := slices.IndexFunc(list, func(v Variant) bool { return v.Available != nil && *v.Available }); i >= 0 {
		return i
	}
	return slices.IndexFunc(list, func(v Variant) bool { return v.Available == nil })
}

// ToolResult is the answer of a tool: the fields its Output describes. It is data from a stranger.
type ToolResult struct {
	Message string
	Data    map[string]any
	Lines   map[string][]AnswerLine // by language, when the file of the tool says how it is shown
}
