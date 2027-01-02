package ucp

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/jvaldesbit/timbreai-engine/internal/money"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	usualPage   = 10
	largestPage = 50
	mostIDs     = 20
	idsAtOnce   = 4 // products read at the same time in one call
	mostVariant = 100
	mostQuery   = 200 // letters
	mostFilter  = 20  // values of one filter
	mostText    = 1000
)

// What an agent sends. Fields that are not here are read by nobody, as the protocol asks for.
type (
	searchIn struct {
		Query      string         `json:"query"`
		Context    buyer          `json:"context"`
		Filters    map[string]any `json:"filters"`
		Pagination *struct {
			Cursor string `json:"cursor"`
			Limit  *int   `json:"limit"`
		} `json:"pagination"`
	}
	lookupIn struct {
		IDs     []string       `json:"ids"`
		Context buyer          `json:"context"`
		Filters map[string]any `json:"filters"`
	}
	productIn struct {
		ID       string `json:"id"`
		Selected []struct {
			Name  string `json:"name"`
			Label string `json:"label"`
		} `json:"selected"`
		Preferences []string       `json:"preferences"`
		Context     buyer          `json:"context"`
		Filters     map[string]any `json:"filters"`
	}
	buyer struct {
		Country    string `json:"address_country"`
		Region     string `json:"address_region"`
		PostalCode string `json:"postal_code"`
		Intent     string `json:"intent"`
		Currency   string `json:"currency"`
	}
)

func (s *Server) catalogOperations() []Operation {
	yes := true // it asks the shops, live
	return []Operation{
		{Capability: Search, Tool: "search_catalog", Method: http.MethodPost, Path: "/catalog/search", Payload: "catalog", ReadOnly: true, OpenWorld: &yes,
			Describe: s.aboutSearch, Do: s.search},
		{Capability: Lookup, Tool: "lookup_catalog", Method: http.MethodPost, Path: "/catalog/lookup", Payload: "catalog", ReadOnly: true, OpenWorld: &yes,
			Describe: s.aboutLookup, Do: s.lookup},
		{Capability: Lookup, Tool: "get_product", Method: http.MethodPost, Path: "/catalog/product", Payload: "catalog", ReadOnly: true, OpenWorld: &yes,
			Describe: s.aboutProduct, Do: s.product},
	}
}

// filters are the ones this catalog understands. The unknown ones are told, and nobody is left out for them.
type filters struct {
	categories, shops []string
	low, high         int64 // -1 without it
	currency          string
	notes             []object
}

func (s *Server) filters(ctx context.Context, in map[string]any, who buyer) (f filters, err error) {
	f.low, f.high = -1, -1
	words := func(name string) (out []string, err error) {
		list, ok := in[name].([]any)
		if in[name] != nil && !ok || len(list) > mostFilter {
			return nil, invalid("filters." + name)
		}
		for _, x := range list {
			w, ok := x.(string)
			if !ok {
				return nil, invalid("filters." + name)
			}
			out = append(out, w)
		}
		return out, nil
	}
	if f.categories, err = words("categories"); err != nil {
		return f, err
	}
	if f.shops, err = words(s.o.ShopFilter); err != nil {
		return f, err
	}
	if in["price"] != nil {
		p, ok := in["price"].(map[string]any)
		if !ok {
			return f, invalid("filters.price")
		}
		for name, to := range map[string]*int64{"min": &f.low, "max": &f.high} {
			if p[name] == nil {
				continue
			}
			n, ok := p[name].(float64)
			if !ok || n < 0 || n != float64(int64(n)) || n > 1<<53-1 {
				return f, invalid("filters.price." + name)
			}
			*to = int64(n)
		}
		if f.low >= 0 || f.high >= 0 {
			if f.currency = cmp.Or(who.Currency, s.o.Currency); !money.Known(f.currency) {
				f.low, f.high, f.currency = -1, -1, ""
				f.notes = append(f.notes, info("filter_ignored", "", s.say(ctx, "ucp.price_without_currency", nil)))
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(in)) {
		if name != "categories" && name != "price" && name != s.o.ShopFilter && len(f.notes) < mostFilter {
			f.notes = append(f.notes, info("filter_ignored", "", s.say(ctx, "ucp.unknown_filter", spec.Args{"filter": spec.Truncate(name, 60)})))
		}
	}
	return f, nil
}

func (f filters) priced(units int64, currency string) bool {
	return f.currency == "" || currency != f.currency || (f.low < 0 || units >= f.low) && (f.high < 0 || units <= f.high)
}

// otherMoney says that some prices could not be compared with the ones of the filter.
func (s *Server) otherMoney(ctx context.Context, f filters) object {
	return info("filter_ignored", "", s.say(ctx, "ucp.other_currency", spec.Args{"currency": f.currency}))
}

func info(code, path, content string) object {
	out := object{"type": "info", "content": content}
	if code != "" {
		out["code"] = code
	}
	if path != "" {
		out["path"] = path
	}
	return out
}

func (s *Server) search(ctx context.Context, c *Call) (map[string]any, error) {
	var in searchIn
	if err := c.Read("catalog", &in); err != nil {
		return nil, err
	}
	in.Query = spec.CleanLine(in.Query)
	if in.Query == "" || utf8.RuneCountInString(in.Query) > mostQuery {
		return nil, invalid("query")
	}
	limit, from := s.o.PageSize, 0
	mark := in.mark(spec.LanguageOf(ctx))
	if in.Pagination != nil {
		if in.Pagination.Limit != nil {
			if limit = min(*in.Pagination.Limit, s.o.MaxPageSize); limit < 1 {
				return nil, invalid("pagination.limit")
			}
		}
		if in.Pagination.Cursor != "" {
			var ok bool
			if from, ok = place(in.Pagination.Cursor, mark); !ok {
				return nil, invalid("pagination.cursor")
			}
		}
	}
	f, err := s.filters(ctx, in.Filters, in.Context)
	if err != nil {
		return nil, err
	}
	found, err := s.catalog.Search(ctx, Query{Text: in.Query, Categories: f.categories, Shops: f.shops, Intent: spec.Truncate(in.Context.Intent, mostText),
		Country: in.Context.Country, Region: in.Context.Region, PostalCode: in.Context.PostalCode})
	if err != nil {
		return nil, s.failed(ctx, err)
	}
	all, unpriced, foreign := []object{}, 0, false
	seen := map[string]bool{}
	for _, x := range found.Items {
		p, units, ok := listed(x)
		if !ok {
			unpriced++
			continue
		}
		if seen[x.URL] || !f.priced(units, x.Currency) {
			continue
		}
		seen[x.URL] = true
		foreign = foreign || f.currency != "" && x.Currency != f.currency
		all = append(all, p)
	}
	notes := f.notes
	for _, x := range found.Notes {
		notes = append(notes, info(x.Code, "", x.Content))
	}
	if foreign {
		notes = append(notes, s.otherMoney(ctx, f))
	}
	if unpriced > 0 {
		notes = append(notes, info("without_price", "", s.say(ctx, "ucp.without_price", spec.Args{"n": unpriced})))
	}
	for _, x := range found.Silent {
		code, why := s.reason(ctx, x.Err)
		notes = append(notes, info(code, "", s.say(ctx, "ucp.silent_shop", spec.Args{"shop": cmp.Or(x.Shop.Name, x.Shop.Domain), "reason": why})))
	}
	if len(found.More) > 0 {
		notes = append(notes, info("more_shops", "", s.say(ctx, "ucp.more_shops", spec.Args{"filter": s.o.ShopFilter, "shops": strings.Join(found.More, ", ")})))
	}
	from = min(from, len(all))
	to := min(from+limit, len(all))
	pages := object{"has_next_page": to < len(all), "total_count": len(all)}
	if to < len(all) {
		pages["cursor"] = base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(to) + "." + mark))
	}
	return with(object{"products": all[from:to], "pagination": pages}, notes), nil
}

func with(out object, notes []object) object {
	if len(notes) > 0 {
		out["messages"] = notes
	}
	return out
}

// mark ties a cursor to the search it came from.
func (in searchIn) mark(lang string) string {
	h := fnv.New64a()
	_, _ = fmt.Fprint(h, in.Query, "\n", lang, "\n", in.Filters, "\n", in.Context.Currency) // a map is written in order
	return strconv.FormatUint(h.Sum64(), 36)
}

func place(cursor, mark string) (int, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, false
	}
	at, of, _ := strings.Cut(string(raw), ".")
	n, err := strconv.Atoi(at)
	return n, err == nil && n >= 0 && of == mark
}

// reason is why a shop gave nothing, for a program and for a person.
func (s *Server) reason(ctx context.Context, err error) (code, why string) {
	if mine := (*Error)(nil); errors.As(err, &mine) {
		return mine.Code, mine.Content
	}
	var e *spec.Error
	if !errors.As(err, &e) {
		if !errors.Is(err, context.DeadlineExceeded) {
			slog.ErrorContext(ctx, "ucp shop failed", "error", err)
		}
		return "shop_unavailable", s.say(ctx, "error.action_failed", nil)
	}
	switch {
	case spec.ErrSiteRefused.Is(e):
		code = "shop_refused"
	case spec.ErrNotFound.Is(e):
		code = "not_found"
	case spec.ErrToolMissing.Is(e):
		code = "item_unavailable"
	default:
		code = "shop_unavailable"
	}
	if x, ok := s.settings.Voice(ctx).Explain(e).(*spec.Error); ok {
		e = x
	}
	return code, e.Message
}

// failed is the answer when a catalog could not even start. An *Error of the program stays as it is, such as a limit.
func (s *Server) failed(ctx context.Context, err error) error {
	if e := (*Error)(nil); errors.As(err, &e) {
		return e
	}
	code, why := s.reason(ctx, err)
	return &Error{Code: code, Content: why}
}

// amount is a price as the protocol writes it.
func amount(units int64, currency string) object {
	return object{"amount": units, "currency": currency}
}

func described(texts ...string) object {
	for _, t := range texts {
		if t = strings.TrimSpace(t); t != "" {
			return object{"plain": spec.Truncate(t, mostText)}
		}
	}
	return object{"plain": ""}
}

// stocked says whether there is any of a variant. When the shop does not tell, the field is left out.
func stocked(variant object, available *bool) {
	switch {
	case available == nil:
	case *available:
		variant["availability"] = object{"available": true, "status": "in_stock"}
	default:
		variant["availability"] = object{"available": false, "status": "out_of_stock"}
	}
}

// untold is the note for the variants that come without their availability, so nobody takes them for available or sold out.
func (s *Server) untold(ctx context.Context, path string, list []offer) []object {
	if !slices.ContainsFunc(list, func(o offer) bool { return o.Available == nil }) {
		return nil
	}
	return []object{info("availability_not_told", path, s.say(ctx, "ucp.availability_not_told", nil))}
}

func openable(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && len(raw) <= mostID
}

// general are the fields that a product has everywhere.
func general(id, title, picture string, categories ...string) object {
	out := object{"id": id, "title": title, "url": id}
	if openable(picture) {
		out["media"] = []object{{"type": "image", "url": picture}}
	}
	list := []object{}
	for i, c := range categories {
		if c != "" && !slices.Contains(categories[:i], c) {
			list = append(list, object{"value": c, "taxonomy": "merchant"})
		}
	}
	if len(list) > 0 {
		out["categories"] = list
	}
	return out
}

func seller(name string) object { return object{"name": name} }

// listed is a product of the results. It has one variant, the first in stock, because a list does not say more. It says no
// without a price in a currency that is known: the protocol has no way to say that it is missing.
func listed(x Item) (object, int64, bool) {
	units, ok := money.Units(x.Price, x.Currency)
	if !ok || units == 0 || x.Title == "" || !openable(x.URL) {
		return nil, 0, false
	}
	price := amount(units, x.Currency)
	v := object{"id": spec.VariantID(x.URL, ""), "title": x.Title, "description": described(x.Description, x.Title), "price": price, "url": x.URL,
		"seller": seller(cmp.Or(x.Shop.Name, x.Shop.Domain))}
	stocked(v, x.Available)
	p := general(x.URL, x.Title, x.Image, x.Shop.Category)
	p["description"], p["price_range"], p["variants"] = described(x.Description, x.Title), object{"min": price, "max": price}, []object{v}
	return p, units, true
}

// ItemID reads an ID that this package gave: the address of a product, and its variant when it says one.
func ItemID(id string) (product, variant string, ok bool) {
	product, variant, _ = strings.Cut(id, spec.VariantMark)
	variant, err := url.QueryUnescape(variant)
	if err != nil || !openable(product) {
		return "", "", false
	}
	if variant == "any" {
		variant = ""
	}
	return product, variant, true
}

// offer is a variant with its price.
type offer struct {
	spec.Variant
	units int64
}

// offers are the variants that have a price and pass the filters, with the wanted one first. It is empty when that one does not.
func offers(p Product, f filters, wanted string) (out []offer, foreign bool) {
	if len(f.categories) > 0 && !slices.Contains(f.categories, p.Category) && !slices.Contains(f.categories, p.Shop.Category) ||
		len(f.shops) > 0 && !slices.ContainsFunc(f.shops, func(d string) bool { return spec.BareDomain(d) == spec.BareDomain(p.Shop.Domain) }) {
		return nil, false
	}
	for _, v := range p.Variants {
		units, ok := money.Units(v.Price, p.Currency)
		if ok && units > 0 && f.priced(units, p.Currency) {
			out = append(out, offer{v, units})
		}
	}
	first := slices.IndexFunc(out, func(o offer) bool { return o.ID == wanted })
	if wanted == "" {
		left := make([]spec.Variant, len(out))
		for i, o := range out {
			left[i] = o.Variant
		}
		first = spec.FirstToOffer(left)
	}
	if first < 0 && wanted != "" {
		return nil, false
	}
	if first > 0 {
		it := out[first]
		out = slices.Insert(slices.Delete(out, first, first+1), 0, it)
	}
	return out, f.currency != "" && len(out) > 0 && p.Currency != f.currency
}

func detailed(id string, p Product, list []offer) object {
	name := cmp.Or(p.Name, p.Shop.Name, id)
	out := general(id, name, p.Image, p.Shop.Category, p.Category)
	if openable(p.URL) {
		out["url"] = p.URL
	}
	least, most := list[0].units, list[0].units
	variants := []object{}
	for _, o := range list {
		least, most = min(least, o.units), max(most, o.units)
		title := cmp.Or(o.Name, name)
		v := object{"id": spec.VariantID(id, o.ID), "title": title, "description": described(o.Name, p.Description, name), "price": amount(o.units, p.Currency),
			"url": out["url"], "seller": seller(cmp.Or(o.SellerName, p.Shop.Name, p.Shop.Domain))}
		stocked(v, o.Available)
		if before, ok := money.Units(o.ListPrice, p.Currency); ok && before > o.units {
			v["list_price"] = amount(before, p.Currency)
		}
		variants = append(variants, v)
	}
	out["description"] = described(p.Description, name)
	out["price_range"] = object{"min": amount(least, p.Currency), "max": amount(most, p.Currency)}
	out["variants"] = variants
	more := object{}
	if p.Brand != "" {
		more["brand"] = p.Brand
	}
	if len(p.Attributes) > 0 {
		more["attributes"] = p.Attributes
	}
	if openable(p.CartURL) {
		more["cart_url"] = p.CartURL
	}
	if len(more) > 0 {
		out["metadata"] = more
	}
	return out
}

func (s *Server) lookup(ctx context.Context, c *Call) (map[string]any, error) {
	var in lookupIn
	if err := c.Read("catalog", &in); err != nil {
		return nil, err
	}
	if len(in.IDs) == 0 {
		return nil, invalid("ids")
	}
	if len(in.IDs) > mostIDs {
		return nil, &Error{Status: http.StatusBadRequest, Code: "request_too_large", Content: s.say(ctx, "ucp.too_many_ids", spec.Args{"max": mostIDs})}
	}
	f, err := s.filters(ctx, in.Filters, in.Context)
	if err != nil {
		return nil, err
	}
	type group struct {
		url     string
		ids     []string // as they were asked
		product Product
		err     error
	}
	groups, notes := []*group{}, f.notes
	missing := func(id string) { notes = append(notes, info("not_found", "", spec.Truncate(id, mostID))) }
	seen := map[string]bool{}
	for _, id := range in.IDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		at, _, ok := ItemID(id)
		if !ok {
			missing(id)
			continue
		}
		if i := slices.IndexFunc(groups, func(g *group) bool { return g.url == at }); i >= 0 {
			groups[i].ids = append(groups[i].ids, id)
		} else {
			groups = append(groups, &group{url: at, ids: []string{id}})
		}
	}
	var wait sync.WaitGroup
	turns := make(chan struct{}, idsAtOnce)
	for _, g := range groups {
		wait.Go(func() {
			turns <- struct{}{}
			defer func() { <-turns }()
			g.product, g.err = s.catalog.Product(ctx, Wanted{URL: g.url})
		})
	}
	wait.Wait()
	products, foreign, all := []object{}, false, []offer{}
	for _, g := range groups {
		if e := (*Error)(nil); errors.As(g.err, &e) && e.Status != 0 {
			return nil, e // the program has a limit, not the shop
		}
		if g.err != nil {
			if code, why := s.reason(ctx, g.err); code != "not_found" {
				notes = append(notes, info(code, "", s.say(ctx, "ucp.silent_product", spec.Args{"id": g.url, "reason": why})))
				continue
			}
			for _, id := range g.ids {
				missing(id)
			}
			continue
		}
		chosen, inputs := []offer{}, map[string][]object{}
		for _, id := range g.ids {
			_, variant, _ := ItemID(id)
			if _, exists := pick(g.product.Variants, variant); !exists && variant != "" {
				missing(id)
				continue
			}
			list, other := offers(g.product, f, variant)
			if len(list) == 0 {
				continue // the filters left it out
			}
			foreign = foreign || other
			o, match := list[0], "exact"
			if variant == "" {
				match = "featured"
			}
			if inputs[o.ID] == nil {
				chosen = append(chosen, o)
			}
			inputs[o.ID] = append(inputs[o.ID], object{"id": id, "match": match})
		}
		if len(chosen) == 0 {
			if !priced(g.product) {
				notes = append(notes, info("without_price", "", s.say(ctx, "ucp.no_price", spec.Args{"id": g.url})))
			}
			continue
		}
		all = append(all, chosen...)
		p := detailed(g.url, g.product, chosen)
		for i, v := range p["variants"].([]object) {
			v["inputs"] = inputs[chosen[i].ID]
		}
		products = append(products, p)
	}
	if foreign {
		notes = append(notes, s.otherMoney(ctx, f))
	}
	return with(object{"products": products}, append(notes, s.untold(ctx, "$.products", all)...)), nil
}

func priced(p Product) bool {
	return slices.ContainsFunc(p.Variants, func(v spec.Variant) bool { n, ok := money.Units(v.Price, p.Currency); return ok && n > 0 })
}

func (s *Server) product(ctx context.Context, c *Call) (map[string]any, error) {
	var in productIn
	if err := c.Read("catalog", &in); err != nil {
		return nil, err
	}
	if in.ID == "" {
		return nil, invalid("id")
	}
	f, err := s.filters(ctx, in.Filters, in.Context)
	if err != nil {
		return nil, err
	}
	none := &Error{Code: "not_found", Content: s.say(ctx, "error.not_found", nil)}
	at, variant, ok := ItemID(in.ID)
	if !ok {
		return nil, none
	}
	p, err := s.catalog.Product(ctx, Wanted{URL: at, Variant: variant, Cart: true})
	if err != nil {
		e := s.failed(ctx, err)
		if x := (*Error)(nil); errors.As(e, &x) && x.Status == 0 && x.ContinueURL == "" && x.Code != "not_found" {
			x.ContinueURL = at // a person can still open it
		}
		return nil, e
	}
	list, foreign := offers(p, f, variant)
	switch _, exists := pick(p.Variants, variant); {
	case !exists && variant != "" || len(list) == 0 && priced(p):
		return nil, none
	case len(list) == 0:
		return nil, &Error{Code: "item_unavailable", Content: s.say(ctx, "ucp.no_price", spec.Args{"id": at}), ContinueURL: at}
	}
	notes := f.notes
	if foreign {
		notes = append(notes, s.otherMoney(ctx, f))
	}
	if len(in.Selected) > 0 {
		notes = append(notes, info("selection_ignored", "", s.say(ctx, "ucp.selection_ignored", nil)))
	}
	if len(list) > mostVariant {
		notes = append(notes, info("more_variants", "$.product.variants", s.say(ctx, "ucp.more_variants", spec.Args{"n": len(list) - mostVariant})))
		list = list[:mostVariant]
	}
	return with(object{"product": detailed(at, p, list)}, append(notes, s.untold(ctx, "$.product.variants", list)...)), nil
}
