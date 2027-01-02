package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const magentoHome = `<html lang="en"><body data-container="body"><script type="text/x-magento-init">{"*": {}}</script>` + menu

type object = map[string]any

func magentoPrice(final, regular float64) object {
	return object{"minimum_price": object{"final_price": object{"value": final, "currency": "EUR"}, "regular_price": object{"value": regular, "currency": "EUR"}}}
}

func magentoItem(kind, sku, name, key string, suffix any, stock string, price object) object {
	return object{"__typename": kind, "sku": sku, "name": name, "url_key": key, "url_suffix": suffix, "stock_status": stock, "price_range": price,
		"small_image": object{"url": "https://shop.test/media/" + key + ".jpg"}, "image": object{"url": "https://shop.test/media/big/" + key + ".jpg"},
		"short_description": object{"html": ""}, "description": object{"html": "<p>Made of <b>cotton</b> &amp; linen</p>"},
		"categories": []any{object{"name": "Camisas", "level": 3}, object{"name": "Ropa", "level": 2}}}
}

func magentoVariant(sku, stock string, final, regular float64, labels ...string) object {
	var of []any
	for _, l := range labels {
		of = append(of, object{"label": l, "code": "any"})
	}
	return object{"attributes": of, "product": object{"sku": sku, "stock_status": stock, "price_range": magentoPrice(final, regular)}}
}

func magentoStock() []object {
	shirt := magentoItem("ConfigurableProduct", "CB", "Camisa blanca &amp; lisa", "camisa-blanca", ".html", "IN_STOCK", magentoPrice(19.99, 25))
	shirt["configurable_options"] = []any{object{"label": "Color", "values": []any{object{"label": "White"}, object{"label": "Ivory"}}}, object{"label": "Size", "values": []any{object{"label": "M"}}}}
	shirt["variants"] = []any{magentoVariant("CB-W-M", "IN_STOCK", 19.99, 25, "White", "M"), magentoVariant("CB-I-M", "OUT_OF_STOCK", 25, 25, "Ivory", "M"), object{"attributes": []any{}, "product": nil}}
	return []object{
		shirt,
		magentoItem("SimpleProduct", "CA", "Camisa azul", "camisa-azul", nil, "OUT_OF_STOCK", magentoPrice(30, 30)),
		magentoItem("SimpleProduct", "ZN", "Zapatos negros", "zapatos-negros", "/", "IN_STOCK", magentoPrice(80, 80)),
	}
}

var graphWord = regexp.MustCompile(`\.\.\.|[{}]|\([^)]*\)|\w+`)

// graphPick gives of v only what a query asks for, as GraphQL does: a field that the file reads and does not ask for is not there.
func graphPick(t *testing.T, words []string, v any) (any, []string) {
	t.Helper()
	if words[0] != "{" {
		t.Fatal("a selection starts by {:", words)
	}
	end, depth := 0, 0
	for i, w := range words {
		if w == "{" {
			depth++
		} else if w == "}" {
			if depth--; depth == 0 {
				end = i
				break
			}
		}
	}
	if end == 0 {
		t.Fatal("a selection is not closed")
	}
	rest := words[end+1:]
	switch x := v.(type) {
	case nil:
		return nil, rest
	case []any:
		out := []any{}
		for _, one := range x {
			got, _ := graphPick(t, words, one)
			out = append(out, got)
		}
		return out, rest
	}
	from, out := v.(object), object{}
	for in := words[1:end]; len(in) > 0; {
		if in[0] == "..." { // ... on Type { }
			var some any
			some, in = graphPick(t, in[3:], map[bool]any{true: v}[from["__typename"] == words[slices.Index(words, "on")+1]])
			if m, ok := some.(object); ok {
				for k, x := range m {
					out[k] = x
				}
			}
			continue
		}
		name := in[0]
		if in = in[1:]; len(in) > 0 && in[0][0] == '(' {
			in = in[1:]
		}
		if out[name] = from[name]; len(in) > 0 && in[0] == "{" {
			out[name], in = graphPick(t, in, from[name])
		}
	}
	return out, rest
}

// magento answers as a shop of the platform does to any visitor. closed is the status of its /graphql, when it does not answer there.
func magento(t *testing.T, closed int) *fetch.Client {
	t.Helper()
	about := func(word string) (out []object) {
		for _, p := range magentoStock() {
			if strings.Contains(spec.Fold(p["name"].(string)), stem(word)) {
				out = append(out, p)
			}
		}
		return out
	}
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, magentoHome)
		case "/catalogsearch/result/":
			for _, p := range about(r.URL.Query().Get("q")) {
				fmt.Fprintf(w, `<li class="item product product-item"><a class="product photo" href="https://shop.test/%[1]s.html"><img src="/media/%[1]s.jpg" alt=""></a>
					<strong class="product name"><a class="product-item-link" href="https://shop.test/%[1]s.html">%[2]s</a></strong><span class="price">€19.99</span></li>`, p["url_key"], p["name"])
			}
		case "/graphql":
			if closed != 0 {
				w.WriteHeader(closed)
				return
			}
			var in struct {
				Query     string
				Variables map[string]any
			}
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
				t.Error("it is not a request of GraphQL:", r.Method, err)
			}
			for name := range in.Variables {
				if strings.Count(in.Query, "$"+name) != 2 {
					t.Errorf("%s has to be declared and used: %s", name, in.Query)
				}
			}
			items := []any{}
			add := func(list ...object) {
				for _, p := range list {
					items = append(items, p)
				}
			}
			if word, ok := in.Variables["words"].(string); ok {
				if word == "broken" {
					reply(w, object{"errors": []any{object{"message": "Internal server error"}}, "data": object{"products": nil}})
					return
				}
				add(about(word)...)
			}
			if in.Variables["id"] == "12" {
				add(about("zapatos")...)
			}
			for _, p := range magentoStock() {
				if p["url_key"] == in.Variables["key"] {
					add(p)
				}
			}
			query := in.Query[strings.Index(in.Query, "{"):]
			data, rest := graphPick(t, graphWord.FindAllString(query, -1), object{
				"products": object{"items": items},
				"categories": object{"items": []any{object{"id": 2, "name": "Default Category", "children": []any{
					object{"id": 11, "name": "Ropa", "url_path": "ropa", "url_suffix": ".html", "children": []any{object{"id": 12, "name": "Zapatos", "url_path": "ropa/zapatos", "url_suffix": ".html"}}},
				}}}},
			})
			if len(rest) != 0 {
				t.Error("the query goes on after its end:", rest)
			}
			reply(w, object{"data": data})
		default:
			t.Error("it asked for", r.URL)
		}
	})
	return web
}

func onMagento(t *testing.T, closed int) *engine.Engine {
	t.Helper()
	web := magento(t, closed)
	l := New("", "")
	l.learner.Fetch = web
	r, err := l.Learn(t.Context(), "shop.test")
	if err != nil || r.Platform != "" || r.Search.URL != "https://shop.test/catalogsearch/result/?q={query}" {
		t.Fatalf("%+v %v", r, err)
	}
	if got, err := detect.Site(t.Context(), web, "shop.test"); err != nil || len(got) != 1 || got[0].ID != "magento" || !got[0].Readable {
		t.Fatalf("%+v %v", got, err)
	}
	e, err := engine.New(engine.WithSender(web), engine.WithLearner(l))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestMagentoLists(t *testing.T) {
	parallel(t)
	e := onMagento(t, 0)
	tools, err := e.Tools(t.Context(), "shop.test")
	if err != nil || len(tools) != 4 {
		t.Fatal(tools, err)
	}
	yes, no := true, false
	shirts := []spec.ResultItem{
		{Title: "Camisa blanca & lisa", URL: "https://shop.test/camisa-blanca.html", Price: "19.99", Currency: "EUR", Image: "https://shop.test/media/camisa-blanca.jpg", Available: &yes},
		{Title: "Camisa azul", URL: "https://shop.test/camisa-azul", Price: "30", Currency: "EUR", Image: "https://shop.test/media/camisa-azul.jpg", Available: &no},
	}
	shoes := []spec.ResultItem{{Title: "Zapatos negros", URL: "https://shop.test/zapatos-negros/", Price: "80", Currency: "EUR", Image: "https://shop.test/media/zapatos-negros.jpg", Available: &yes}}
	for _, x := range []struct {
		tool, input, value string
		want               []spec.ResultItem
	}{{spec.ToolSearch, "query", "camisa", shirts}, {"browse_category", "category", "12", shoes}} {
		res, err := e.Use(t.Context(), "shop.test", x.tool, map[string]string{x.input: x.value})
		if err != nil {
			t.Fatal(x.tool, err)
		}
		if got, want := asJSON(t, res.Data["items"]), asJSON(t, x.want); got != want {
			t.Errorf("%s:\n%s\n%s", x.tool, got, want)
		}
	}
	res, err := e.Use(t.Context(), "shop.test", "list_categories", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := asJSON(t, res.Data["categories"]); got != `[{"id":"11","name":"Ropa","parent":"","url":"https://shop.test/ropa.html"},{"id":"12","name":"Zapatos","parent":"Ropa","url":"https://shop.test/ropa/zapatos.html"}]` {
		t.Error(got)
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestMagentoProduct(t *testing.T) {
	parallel(t)
	e := onMagento(t, 0)
	for at, want := range map[string]spec.Product{
		"/ropa/camisa-blanca.html?color=1": {Name: "Camisa blanca & lisa", URL: "https://shop.test/camisa-blanca.html", Image: "https://shop.test/media/big/camisa-blanca.jpg",
			Variants:   []spec.Variant{{ID: "CB-W-M", Name: "White / M", Price: "19.99", ListPrice: "25", Available: new(true)}, {ID: "CB-I-M", Name: "Ivory / M", Price: "25", Available: new(false)}},
			Attributes: []spec.Attribute{{Name: "Color", Value: "White | Ivory"}, {Name: "Size", Value: "M"}}},
		"/camisa-azul": {Name: "Camisa azul", URL: "https://shop.test/camisa-azul", Image: "https://shop.test/media/big/camisa-azul.jpg",
			Variants: []spec.Variant{{ID: "CA", Price: "30", Available: new(false)}}},
		"/zapatos-negros/": {Name: "Zapatos negros", URL: "https://shop.test/zapatos-negros/", Image: "https://shop.test/media/big/zapatos-negros.jpg",
			Variants: []spec.Variant{{ID: "ZN", Price: "80", Available: new(true)}}},
	} {
		want.Description, want.Category, want.Currency = "Made of cotton & linen", "Camisas", "EUR"
		if want.Attributes == nil {
			want.Attributes = []spec.Attribute{}
		}
		res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at})
		if err != nil {
			t.Error(at, err)
			continue
		}
		if got := asJSON(t, res.Data["product"]); got != asJSON(t, want) {
			t.Errorf("%s:\n%s\n%s", at, got, asJSON(t, want))
		}
	}
	for _, at := range []string{"/", "/contact.html"} {
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at}); err == nil {
			t.Error("it is not a product:", at)
		}
	}
}

// A shop can close its /graphql: its page of results is still read as the one of any site, and what nobody can read is an error.
func TestMagentoWithoutGraphQL(t *testing.T) {
	parallel(t)
	for _, status := range []int{403, 404, 500} {
		e := onMagento(t, status)
		res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "camisa"})
		if err != nil {
			t.Fatal(status, err)
		}
		if items := res.Data["items"].([]spec.ResultItem); len(items) != 2 || items[0].Price != "19.99" || items[0].URL != "https://shop.test/camisa-blanca.html" {
			t.Errorf("%d: %+v", status, items)
		}
		if _, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test/camisa-blanca.html"}); err == nil {
			t.Error(status, "nobody answered")
		}
	}
}

// GraphQL says 200 also when it fails. With the platform named there is nobody else to ask, and a failure is not "no results".
func TestMagentoErrorIsNotAnEmptyAnswer(t *testing.T) {
	parallel(t)
	r := spec.Recipe{Site: "https://shop.test", Search: spec.Step{Method: "GET", URL: "https://shop.test/find?q={query}"}, Probe: "-", Platform: "magento"}
	e, err := engine.New(engine.WithSender(magento(t, 0)), engine.WithLearner(taught{r}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "broken"}); err == nil {
		t.Error("a failure was taken as an answer")
	}
	if res, err := e.Use(t.Context(), "shop.test", spec.ToolSearch, map[string]string{"query": "nada"}); err != nil || len(res.Data["items"].([]spec.ResultItem)) != 0 {
		t.Error("nothing found is an answer:", res, err)
	}
}

// taught is a learner that only knows one recipe.
type taught struct{ r spec.Recipe }

func (k taught) Learn(context.Context, string) (spec.Recipe, error) { return k.r, nil }

func (k taught) Search(context.Context, string, spec.Recipe, string) (spec.ActionResult, error) {
	return spec.ActionResult{}, spec.ErrActionFailed
}
