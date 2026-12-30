package shop

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/language"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// vtex answers at the addresses its own shops call from the browser, without a key.
type vtex struct{ caller }

func (v vtex) tools() []string {
	if len(v.settings.Cities) == 0 {
		return []string{spec.ToolCart} // the others ask for one
	}
	return []string{spec.ToolStores, spec.ToolDelivery, spec.ToolCart}
}

func (v vtex) use(ctx context.Context, tool string, in map[string]string) (spec.ToolResult, error) {
	none := spec.ToolResult{}
	switch tool {
	case spec.ToolStores:
		return v.stores(ctx, in["city"])
	case spec.ToolDelivery:
		return v.delivery(ctx, in["product"], in["city"])
	case spec.ToolCart:
		list, err := shoppingList(in)
		if err != nil {
			return none, err
		}
		return v.cartLink(ctx, list)
	}
	return none, spec.ErrNotFound
}

var days = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

func (v vtex) stores(ctx context.Context, key string) (spec.ToolResult, error) {
	city, ok := v.settings.City(key)
	if !ok {
		return spec.ToolResult{}, spec.ErrBadRequest
	}
	var in struct {
		Items []struct {
			Distance float64 `json:"distance"`
			Point    struct {
				Name    string `json:"friendlyName"`
				Address struct {
					Street, Number, Neighborhood, Complement, City string
				} `json:"address"`
				Active bool `json:"isActive"`
				Hours  []struct {
					Day   int    `json:"DayOfWeek"`
					Open  string `json:"OpeningTime"`
					Close string `json:"ClosingTime"`
				} `json:"businessHours"`
			} `json:"pickupPoint"`
		} `json:"items"`
	}
	if err := v.get(ctx, "/api/checkout/pub/pickup-points?geoCoordinates="+fmt.Sprintf("%f;%f", city.Lng, city.Lat), &in); err != nil {
		return spec.ToolResult{}, err
	}
	out := []spec.SiteStore{}
	for _, x := range in.Items {
		p := x.Point
		if !p.Active || len(out) == 30 {
			continue
		}
		at := []string{}
		for _, s := range []string{p.Address.Street, p.Address.Number, p.Address.Complement, p.Address.Neighborhood} {
			if s = Plain(s, 150); s != "" && !strings.Contains(strings.Join(at, " "), s) {
				at = append(at, s)
			}
		}
		one := spec.SiteStore{Name: Plain(p.Name, 120), Address: strings.Join(at, ", "), City: Plain(p.Address.City, 80), Distance: float64(int(x.Distance*10)) / 10, Hours: []spec.OpenHours{}}
		for _, h := range p.Hours {
			if h.Day >= 0 && h.Day < 7 && len(h.Open) >= 5 && len(h.Close) >= 5 {
				one.Hours = append(one.Hours, spec.OpenHours{Day: days[h.Day], Open: h.Open[:5], Close: h.Close[:5]})
			}
		}
		out = append(out, one)
	}
	slices.SortStableFunc(out, func(a, b spec.SiteStore) int { return int((a.Distance - b.Distance) * 10) })
	return answer(count(len(out), "store", "stores")+" near "+city.Name, "stores", out)
}

// estimates come as 3bd, 5d, 17h or 45m.
var estimate = regexp.MustCompile(`^(\d+)(bd|d|h|m)$`)

func readEstimate(s string) string {
	m := estimate.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	unit := map[string]string{"bd": "business day", "d": "day", "h": "hour", "m": "minute"}[m[2]]
	if m[1] == "0" {
		return "same day"
	}
	if m[1] != "1" {
		unit += "s"
	}
	return m[1] + " " + unit
}

// priced asks the shop what the cart costs, because it is often not what its search says. It corrects
// each price, with its currency, and returns the total, or nothing when the shop does not answer.
func (v vtex) priced(ctx context.Context, found []Line) string {
	items := make([]map[string]any, len(found))
	for i, x := range found {
		items[i] = map[string]any{"id": x.ID, "quantity": x.Quantity, "seller": x.Seller}
	}
	body, err := json.Marshal(map[string]any{"items": items})
	if err != nil {
		return ""
	}
	var in struct {
		Items []struct {
			ID    string  `json:"id"`
			Price float64 `json:"sellingPrice"`
		} `json:"items"`
		Totals []struct {
			ID    string  `json:"id"`
			Value float64 `json:"value"`
		} `json:"totals"`
		Store struct {
			Currency string `json:"currencyCode"`
		} `json:"storePreferencesData"`
	}
	if v.json(ctx, fetch.Request{Method: http.MethodPost, URL: v.At("/api/checkout/pub/orderForms/simulation?sc=" + url.QueryEscape(v.channel)), Headers: map[string]string{"Accept": "application/json"}, Body: body}, &in) != nil || len(in.Items) != len(found) {
		return ""
	}
	total := 0.0
	for i, x := range in.Items {
		if x.ID != found[i].ID || x.Price <= 0 {
			return "" // it did not price them all
		}
	}
	for i, x := range in.Items {
		found[i].Price, found[i].Currency = Money(x.Price/100), cmp.Or(in.Store.Currency, found[i].Currency)
	}
	for _, t := range in.Totals {
		if t.ID == "Items" || t.ID == "Discounts" {
			total += t.Value
		}
	}
	return Money(total / 100)
}

func (v vtex) delivery(ctx context.Context, product, key string) (spec.ToolResult, error) {
	none := spec.ToolResult{}
	city, ok := v.settings.City(key)
	if !ok {
		return none, spec.ErrBadRequest
	}
	p, err := v.product(ctx, product)
	if err != nil {
		return none, err
	}
	x, err := choose(p, "")
	if err != nil {
		return none, err
	}
	country, err := language.ParseRegion(v.settings.Country)
	if err != nil {
		return none, spec.ErrActionFailed
	}
	body, err := json.Marshal(map[string]any{"items": []any{map[string]any{"id": x.ID, "quantity": 1, "seller": x.Seller}}, "country": country.ISO3(), "postalCode": city.Code})
	if err != nil {
		return none, err
	}
	var in struct {
		Logistics []struct {
			Options []struct {
				Name     string  `json:"name"`
				Estimate string  `json:"shippingEstimate"`
				Price    float64 `json:"price"`
				Channel  string  `json:"deliveryChannel"`
			} `json:"slas"`
		} `json:"logisticsInfo"`
		Store struct {
			Currency string `json:"currencyCode"`
		} `json:"storePreferencesData"`
	}
	if err := v.json(ctx, fetch.Request{Method: http.MethodPost, URL: v.At("/api/checkout/pub/orderForms/simulation"), Headers: map[string]string{"Accept": "application/json"}, Body: body}, &in); err != nil {
		return none, err
	}
	out := []spec.DeliveryOption{}
	for _, l := range in.Logistics {
		for _, o := range l.Options {
			if when := readEstimate(o.Estimate); when != "" && len(out) < 20 {
				price := Money(o.Price / 100)
				if price == "" {
					price = "0"
				}
				out = append(out, spec.DeliveryOption{Name: Plain(o.Name, 120), Estimate: when, Price: price, Currency: in.Store.Currency, Pickup: o.Channel == "pickup-in-point"})
			}
		}
	}
	if len(out) == 0 {
		return answer("The shop gave no delivery option for that product in "+city.Name+".", "options", out)
	}
	return answer(count(len(out), "option", "options")+" for "+city.Name+". The price can change with the exact address.", "options", out)
}

func (v vtex) find(ctx context.Context, list []spec.CartItem) ([]Line, []spec.MissingLine, error) {
	return fill(ctx, list, v.product)
}

func (v vtex) cartLink(ctx context.Context, list []spec.CartItem) (spec.ToolResult, error) {
	none := spec.ToolResult{}
	found, missing, err := v.find(ctx, list)
	if err != nil {
		return none, err
	}
	q := url.Values{"redirect": {"true"}, "sc": {v.channel}}
	for _, x := range found { // the shop pairs them by their position
		q.Add("sku", x.ID)
		q.Add("qty", fmt.Sprint(x.Quantity))
		q.Add("seller", x.Seller)
	}
	return v.cartAnswer(v.At("/checkout/cart/add?"+q.Encode()), found, missing, v.priced(ctx, found)), nil
}
