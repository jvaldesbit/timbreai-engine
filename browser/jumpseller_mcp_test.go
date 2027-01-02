package browser

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// The catalog of an invented shop, as its entrance for agents tells it.
var (
	jumpsellerShirt = object{"id": "gid://shop/Product/11", "name": "Camisa & blanca", "permalink": "camisa-blanca", "url": "https://shop.test/camisa-blanca",
		"description": "Made by hand &amp; with care", "brand": "Invented", "price": 31.5, "currency": "EUR", "stock_available": true,
		"images": []any{"https://cdn.example/11.jpg", "https://cdn.example/12.jpg"}, "categories": []any{"Shirts", "New"},
		"variants": []any{
			object{"id": "gid://shop/ProductVariant/101", "price": 31.5, "stock_available": false, "options": []any{object{"name": "Color", "value": "White"}, object{"name": "Size", "value": "S"}}},
			object{"id": "gid://shop/ProductVariant/102", "price": 29.5, "compare_at_price": 32.0, "stock_available": true, "options": []any{object{"name": "Color", "value": "White"}, object{"name": "Size", "value": "M"}}},
		}}
	jumpsellerBag = object{"id": "gid://shop/Product/12", "name": "Morral", "permalink": "morral-ñandú", "url": "https://shop.test/morral-%C3%B1and%C3%BA",
		"description": "", "brand": nil, "price": 45000.0, "compare_at_price": 60000.0, "currency": "CLP", "stock_available": false, "images": []any{}, "categories": []any{}, "variants": []any{}}
)

// jumpsellerEntrance answers like a server of MCP over HTTP: 406 to who does not take both types, and an event stream to who does.
func jumpsellerEntrance(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	accept := r.Header.Get("Accept")
	if !strings.Contains(accept, "application/json") || !strings.Contains(accept, "text/event-stream") {
		w.WriteHeader(http.StatusNotAcceptable)
		return
	}
	var q struct {
		ID     int
		Method string
		Params struct {
			Name      string
			Arguments map[string]any
		}
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil || q.Method != "tools/call" {
		t.Error(q, err)
	}
	about := ""
	for _, k := range []string{"query", "product", "category"} {
		if v, ok := q.Params.Arguments[k].(string); ok {
			about += v
		}
	}
	var said any
	switch q.Params.Name + " " + about {
	case "search_products camisa & café", "list_products ropa/camisas":
		said = []any{object{"product": jumpsellerShirt}, object{"product": jumpsellerBag}}
	case "search_products nada":
		said = []any{}
	case "get_product camisa-blanca":
		said = object{"product": jumpsellerShirt}
	case "get_product morral-ñandú":
		said = object{"product": jumpsellerBag}
	case "list_categories ":
		said = []any{object{"category": object{"name": "Ropa", "permalink": "ropa", "url": "https://shop.test/ropa"}},
			object{"category": object{"name": "Camisas", "permalink": "ropa/camisas", "url": "https://shop.test/ropa/camisas"}}}
	}
	text, _ := json.Marshal(said)
	result := object{"content": []any{object{"type": "text", "text": string(text)}}}
	if said == nil {
		result = object{"content": []any{object{"type": "text", "text": "Product not found"}}, "isError": true}
	}
	answer, _ := json.Marshal(object{"jsonrpc": "2.0", "id": q.ID, "result": result})
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/message\"}\n\nevent: message\ndata: %s\n\n", answer)
}

func jumpsellerAgents(t *testing.T, entrance http.HandlerFunc) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, jumpsellerHome)
		case "/api/mcp":
			entrance(w, r)
		case "/search":
			fmt.Fprint(w, jumpsellerResults)
		case "/camisa-blanca":
			fmt.Fprint(w, jumpsellerPage("11", "Camisa blanca", "30.0", "30.0", "EUR", "instock", jumpsellerVariants))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	l := New("", "")
	l.learner.Fetch = web
	e, err := engine.New(engine.WithSender(web), engine.WithLearner(l), engine.WithSettings(spec.Settings{Country: "CL"}))
	if err != nil {
		t.Fatal(err)
	}
	return e, asked
}

// Whoever has the entrance is read only there: no page is opened but the home, to know it.
func TestJumpsellerByItsEntrance(t *testing.T) {
	parallel(t)
	yes, no := true, false
	e, asked := jumpsellerAgents(t, func(w http.ResponseWriter, r *http.Request) { jumpsellerEntrance(t, w, r) })
	use := func(tool string, in map[string]string) map[string]any {
		t.Helper()
		res, err := e.Use(t.Context(), "shop.test", tool, in)
		if err != nil {
			t.Fatal(tool, in, err)
		}
		return res.Data
	}
	goods := []spec.ResultItem{
		{Title: "Camisa & blanca", URL: "https://shop.test/camisa-blanca", Price: "29.5", Currency: "EUR", Description: "Made by hand & with care", Image: "https://cdn.example/11.jpg", Available: &yes},
		{Title: "Morral", URL: "https://shop.test/morral-%C3%B1and%C3%BA", Price: "45000", Currency: "CLP", Available: &no},
	}
	if got := use(spec.ToolSearch, map[string]string{"query": "camisa & café"})["items"]; !reflect.DeepEqual(got, goods) {
		t.Errorf("%+v", got)
	}
	if got := use(spec.ToolSearch, map[string]string{"query": "nada"})["items"]; len(got.([]spec.ResultItem)) != 0 {
		t.Errorf("%+v", got)
	}
	for at, want := range map[string]spec.Product{
		"/camisa-blanca?utm_source=x": {Name: "Camisa & blanca", URL: "https://shop.test/camisa-blanca", Brand: "Invented", Description: "Made by hand & with care", Category: "Shirts, New",
			Image: "https://cdn.example/11.jpg", Currency: "EUR",
			Variants:   []spec.Variant{{ID: "101", Name: "White / S", Price: "31.5", Available: new(false)}, {ID: "102", Name: "White / M", Price: "29.5", ListPrice: "32", Available: new(true)}},
			Attributes: []spec.Attribute{{Name: "Color", Value: "White"}, {Name: "Size", Value: "S | M"}}},
		"/es/morral-%C3%B1and%C3%BA/": {Name: "Morral", URL: "https://shop.test/morral-%C3%B1and%C3%BA", Currency: "CLP",
			Variants: []spec.Variant{{ID: "12", Price: "45000", ListPrice: "60000", Available: new(false)}}, Attributes: []spec.Attribute{}},
	} {
		if got := use(spec.ToolProduct, map[string]string{"product": "https://shop.test" + at})["product"]; !reflect.DeepEqual(got, want) {
			t.Errorf("%+v", got)
		}
	}
	if got := fmt.Sprint(use("list_categories", nil)); !strings.Contains(got, "{ropa/camisas Camisas Ropa https://shop.test/ropa/camisas}") {
		t.Error(got)
	}
	if got := fmt.Sprint(use("browse_category", map[string]string{"category": "ropa/camisas"})); !strings.Contains(got, "Camisa & blanca") {
		t.Error(got)
	}
	if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test/gone"}); !spec.ErrNotFound.Is(err) {
		t.Error(err)
	}
	if got := slices.DeleteFunc(slices.Clone(*asked), func(s string) bool { return s == "POST /api/mcp" }); !slices.Equal(got, []string{"GET /"}) {
		t.Error("it opened pages:", got)
	}
}

// An entrance that is closed or does not work is not the end, but one that asks to wait is.
func TestJumpsellerWithAClosedEntrance(t *testing.T) {
	parallel(t)
	status := func(n int) http.HandlerFunc { return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(n) } }
	for name, entrance := range map[string]http.HandlerFunc{
		"missing": status(404), "closed": status(403), "broken": status(500),
		"a page": func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, jumpsellerHome) },
		"an error": func(w http.ResponseWriter, _ *http.Request) {
			reply(w, object{"jsonrpc": "2.0", "id": 1, "error": object{"code": -32603}})
		},
	} {
		e, _ := jumpsellerAgents(t, entrance)
		res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "camisa"})
		if err != nil || len(res.Data["items"].([]spec.ResultItem)) != 3 {
			t.Error(name, res, err)
		}
		res, err = e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test/camisa-blanca"})
		if err != nil || len(res.Data["product"].(spec.Product).Variants) != 3 {
			t.Error(name, res, err)
		}
	}
	e, asked := jumpsellerAgents(t, status(429))
	if _, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "camisa"}); !spec.ErrSiteRefused.Is(err) || len(*asked) != 2 {
		t.Error(err, *asked)
	}
}
