package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/mcp"
	"github.com/jvaldesbit/timbreai-engine/openapi"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const marketItem = "https://market.test/product/"

// market is a shop on a known platform whose definition, the one of the examples, adds its stores, what things cost in each
// one and its windows. It is asked in a test server, and remembers what for.
type market struct {
	srv   *httptest.Server
	asked []string
}

func openMarket(t *testing.T) *market {
	t.Helper()
	product := func(id, kind, slug string) string {
		return `[{"id":` + id + `,"type":"` + kind + `","name":"` + slug + `","permalink":"` + marketItem + slug + `/","is_in_stock":true,"prices":{"price":"1100","regular_price":"1100","currency_code":"CLP","currency_minor_unit":0}}]`
	}
	answers := map[string]string{
		"/wp-json/wc/store/v1/products?slug=milk": product("7", "simple", "milk"),
		"/wp-json/wc/store/v1/products?slug=odd":  product("8", "simple", "odd"),
		"/wp-json/wc/store/v1/products?slug=gone": `[]`,
		"/wp-json/wc/store/v1/products?slug=rice": product("20", "variable", "rice"),
		"/wp-json/wc/store/v1/products?type=variation&parent=20&per_page=40&orderby=price&order=asc": `[
			{"id":21,"type":"variation","variation":"1 kg","is_in_stock":true,"prices":{"price":"1000","regular_price":"1000","currency_code":"CLP","currency_minor_unit":0}},
			{"id":22,"type":"variation","variation":"5 kg","is_in_stock":true,"prices":{"price":"4500","regular_price":"4500","currency_code":"CLP","currency_minor_unit":0}}]`,
		"/api/locales": `{"locales":[
			{"id":1,"nombre":"Ñuñoa","comuna":"Ñuñoa","direccion":"Calle Uno 1","horario":"8:00-22:00"},
			{"id":2,"nombre":"Costa","comuna":"Valparaíso","direccion":"Calle Dos 2"},
			{"id":3,"nombre":"Centro Norte","comuna":"Santiago"},
			{"id":4,"nombre":"Centro Sur","comuna":"Santiago"}]}`,
		"/api/precios?sku=7": `{"precios":[
			{"local":1,"nombre":"Ñuñoa","comuna":"Ñuñoa","ciudad":"Santiago","precio":"$ 1.290","antes":"$ 1.490","por":"1 L","stock":4},
			{"local":2,"nombre":"Costa","comuna":"Valparaíso","ciudad":"Valparaíso","precio":"$ 990","stock":0},
			{"local":3,"nombre":"Centro Norte","comuna":"Santiago","ciudad":"Santiago","precio":"$ 1.190","antes":"$ 1.190","stock":2},
			{"local":5,"nombre":"Maipú","comuna":"Maipú","ciudad":"Santiago","stock":3},
			{"local":6,"nombre":"Renca","comuna":"Renca","ciudad":"Santiago","precio":"$ 900","stock":0},
			{"local":7,"nombre":"Talca","comuna":"Talca","ciudad":"Talca","precio":"$ 800"}]}`,
		"/api/precios?sku=8":  `{"precios":[{"local":1,"nombre":"Ñuñoa"}]}`,
		"/api/precios?sku=22": `{"precios":[{"local":1,"nombre":"Ñuñoa","precio":"$ 4.390","stock":1}]}`,
		"/api/despacho?comuna=Providencia": `{"ventanas":[
			{"fecha":"2099-12-31","desde":"14:00","hasta":"16:00","valor":"$ 2.990","minimo":"$ 15.000","cupos":3},
			{"fecha":"2099-12-31","desde":"08:00","hasta":"10:00","gratis":true,"cupos":1},
			{"fecha":"2099-12-30","desde":"20:00","hasta":"24:00"},
			{"fecha":"2099-12-30","desde":"10:00","hasta":"12:00","valor":"$ 2.990","cupos":0},
			{"fecha":"2020-12-29","desde":"10:00","hasta":"12:00","valor":"$ 2.990","cupos":9}]}`,
		"/api/despacho?comuna=Renca": `{"ventanas":[{"fecha":"2099-01-01","desde":"10:00","hasta":"12:00","valor":"$ 1.000","cupos":0}]}`,
		"/api/despacho?comuna=Arica": `{"ventanas":[]}`,
		"/api/retiro?local=1":        `{"horarios":[{"dias":"Lunes a viernes","desde":"9:00 AM","hasta":"8:00 PM","valor":"$ 0"}]}`,
	}
	m := &market{}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at, _, _ := strings.Cut(r.URL.RequestURI(), "&desde=")
		body, ok := answers[at]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *market) Send(ctx context.Context, r fetch.Request, _ http.CookieJar) (*fetch.Response, error) {
	u, err := url.Parse(r.URL)
	if err != nil || u.Host != "market.test" {
		return nil, fmt.Errorf("it left the site: %s", r.URL)
	}
	m.asked = append(m.asked, u.RequestURI())
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, m.srv.URL+u.RequestURI(), nil)
	if err != nil {
		return nil, err
	}
	res, err := m.srv.Client().Do(q)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	return &fetch.Response{URL: u, Status: res.StatusCode, Header: res.Header, Body: body}, err
}

var marketRecipe = spec.Recipe{Site: "https://market.test", Search: spec.Step{Method: "GET", URL: "https://market.test/wp-json/wc/store/v1/products?search={query}"}, Probe: "milk", Platform: "woocommerce"}

// marketCore is an engine of another country than the site, on the day of the other tests. change edits the definition.
func marketCore(t *testing.T, m *market, s spec.Settings, change ...string) *engine.Core {
	t.Helper()
	return coreIn(t, s, m, marketDefinition(t, change...))
}

func marketDefinition(t *testing.T, change ...string) string {
	t.Helper()
	return strings.NewReplacer(append([]string{"mercadoarrayan.example", "market.test"}, change...)...).Replace(readExample(t, "mercadoarrayan.example"))
}

func marketEngine(t *testing.T, m *market, s spec.Settings) *engine.Engine {
	t.Helper()
	e, err := engine.NewForTest(engine.WithSettings(s), engine.WithSender(m), engine.WithLearner(learning(marketRecipe, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON([]byte(marketDefinition(t))); err != nil {
		t.Fatal(err)
	}
	return e
}

// shopping uses a tool as an agent does, by each protocol, and gives what both answer.
func shopping(t *testing.T, e *engine.Engine, tool string, in map[string]string) (map[string]any, string) {
	t.Helper()
	input := asJSON(t, in)
	var plain stayAnswer
	over := askIn(t.Context(), openapi.Handler(e, openapi.Options{}), http.MethodPost, "/sites/market.test/actions/"+tool, `{"input":`+input+`}`)
	if err := json.Unmarshal([]byte(over), &plain); err != nil || plain.Data == nil {
		t.Fatal(tool, over, err)
	}
	var said struct {
		Result struct{ StructuredContent stayAnswer }
	}
	over = askIn(t.Context(), mcp.Handler(e, mcp.Options{}), http.MethodPost, "/", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"use_site_action","arguments":{"site":"market.test","action":"`+tool+`","input":`+input+`}}}`)
	if err := json.Unmarshal([]byte(over), &said); err != nil {
		t.Fatal(over, err)
	}
	if a, b := asJSON(t, plain), asJSON(t, said.Result.StructuredContent); a != b {
		t.Errorf("%s: openapi says %s and mcp %s", tool, a, b)
	}
	return plain.Data, plain.Message
}

// listed writes some fields of each row of a list, to compare them at a glance.
func listed(data map[string]any, list string, fields ...string) string {
	var out []string
	rows, _ := data[list].([]any)
	for _, x := range rows {
		var one []string
		for _, f := range fields {
			one = append(one, fmt.Sprint(x.(map[string]any)[f]))
		}
		out = append(out, strings.Join(one, " "))
	}
	return strings.Join(out, ", ")
}

func TestASupermarketIsAShopWithMore(t *testing.T) {
	t.Parallel()
	e := marketEngine(t, openMarket(t), spec.Settings{Country: "US"})
	more := []string{"find_offices", "check_branch_stock", "check_store_price", "get_delivery_windows"}
	if got := namesOf(t, e, "market.test"); !slices.Equal(sorted(got...), sorted(append(more, ofTheShop...)...)) {
		t.Error(got)
	}
	if got, _ := shopping(t, e, "get_product", map[string]string{"product": marketItem + "milk/"}); got["product"].(map[string]any)["name"] != "milk" {
		t.Error(got)
	}
	// Who has it is asked with the tool of any shop with branches.
	got, _ := shopping(t, e, "check_branch_stock", map[string]string{"product": marketItem + "milk/", "city": "Santiago"})
	if have := listed(got, "branches", "branch", "units"); have != "Ñuñoa 4, Centro Norte 2, Maipú 3" {
		t.Error(have)
	}
}

func TestWhatAProductCostsInAStore(t *testing.T) {
	t.Parallel()
	m := openMarket(t)
	e := marketEngine(t, m, spec.Settings{Country: "US"})
	milk := marketItem + "milk/"
	got, message := shopping(t, e, "check_store_price", map[string]string{"product": milk, "store": "nunoa"})
	sameJSON(t, "one store", got, `{"product":"milk","variant":"7","prices":[{"store":"Ñuñoa","area":"Ñuñoa, Santiago","price":"1290","list_price":"1490","currency":"CLP","per":"1 L","available":true,"units":4,"url":null}]}`)
	says(t, message, []string{"as the site shows them now"}, []string{"do not guess", "check_branch_stock", "cannot be bought"})
	if !slices.Contains(m.asked, "/api/precios?sku=7") || !slices.Contains(m.asked, "/api/locales") {
		t.Error(m.asked)
	}
	for _, x := range []struct {
		name, store, area, want string
		yes, no                 []string
	}{
		{"an area, the lowest first and the sold out last", "", "santiago", "Centro Norte 1190 true, Ñuñoa 1290 true, Maipú <nil> true, Renca 900 false", []string{"do not give the one of another store", "cannot be bought there now", "use check_branch_stock"}, []string{"The site answers for"}},
		{"its id", "2", "", "Costa 990 false", []string{"cannot be bought there now"}, nil},
		{"a part of its name", "norte", "", "Centro Norte 1190 true", nil, nil},
		{"the store decides", "Costa", "Santiago", "Costa 990 false", nil, nil},
		{"nobody says if there is any", "", "Talca", "Talca 800 <nil>", []string{"do not guess"}, nil},
		{"a store that does not sell it", "Centro Sur", "", "", []string{"shows nothing for this product", "The site answers for: Ñuñoa, Costa"}, []string{"as the site shows them now"}},
		{"another area", "", "Arica", "", []string{"that does not mean that it is sold out", "The site answers for: Ñuñoa"}, nil},
		{"a part of a word is another place", "", "Santi", "", []string{"shows nothing"}, nil},
	} {
		got, message := shopping(t, e, "check_store_price", map[string]string{"product": milk, "store": x.store, "area": x.area})
		if have := listed(got, "prices", "store", "price", "available"); have != x.want {
			t.Error(x.name, have)
		}
		says(t, message, x.yes, x.no)
	}
	if got, _ := shopping(t, e, "check_store_price", map[string]string{"product": marketItem + "rice/", "store": "1", "variant": "22"}); listed(got, "prices", "price") != "4390" {
		t.Error(got)
	}
	for name, x := range map[string]struct{ product, store, area, variant, field, says string }{
		"no store and no area": {milk, "", "", "", "area", "which store, or which area"},
		"several stores":       {milk, "centro", "", "", "store", "of these: 3 = Centro Norte; 4 = Centro Sur"},
		"no such store":        {milk, "Atlantis", "", "", "store", "1 = Ñuñoa; 2 = Costa"},
		"several options":      {marketItem + "rice/", "1", "", "", "variant", "21 = 1 kg; 22 = 5 kg"},
		"no product":           {marketItem + "gone/", "1", "", "", "product", "no product"},
		"another site":         {"https://other.test/milk", "1", "", "", "product", "of this site"},
	} {
		_, err := e.Use(t.Context(), "market.test", "check_store_price", map[string]string{"product": x.product, "store": x.store, "area": x.area, "variant": x.variant})
		var no *spec.Error
		if !errors.As(err, &no) || !strings.Contains(no.Fields["input."+x.field], x.says) {
			t.Errorf("%s: %+v", name, err)
		}
	}
	// Rows that say neither a price nor whether there is any are not an answer.
	if res, err := e.Use(t.Context(), "market.test", "check_store_price", map[string]string{"product": marketItem + "odd/", "store": "1"}); !errors.Is(err, spec.ErrActionFailed) {
		t.Error(res, err)
	}
}

func TestWhenAnOrderArrivesOrIsPickedUp(t *testing.T) {
	t.Parallel()
	m := openMarket(t)
	e := marketEngine(t, m, spec.Settings{Country: "US"})
	got, message := shopping(t, e, "get_delivery_windows", map[string]string{"area": "Providencia"})
	if have := listed(got, "windows", "day", "from", "until", "cost", "minimum_order"); have != "2099-12-30 8:00 PM 12:00 AM <nil> <nil>, 2099-12-31 8:00 AM 10:00 AM 0 <nil>, 2099-12-31 2:00 PM 4:00 PM 2990 15000" {
		t.Error(have)
	}
	if got["source_url"] != "https://market.test/despacho" || got["area"] != "Providencia" {
		t.Error(got)
	}
	says(t, message, []string{"None is reserved", "1 more are full", "do not say that it is free"}, []string{"every week"})

	got, message = shopping(t, e, "get_delivery_windows", map[string]string{"area": "Providencia", "date": "2099-12-31", "way": "delivery"})
	sameJSON(t, "one day", got, `{"area":"Providencia","source_url":"https://market.test/despacho","windows":[
		{"way":"delivery","store":null,"area":null,"day":"2099-12-31","days":null,"from":"8:00 AM","until":"10:00 AM","cost":"0","minimum_order":null,"currency":"CLP","note":null,"url":null},
		{"way":"delivery","store":null,"area":null,"day":"2099-12-31","days":null,"from":"2:00 PM","until":"4:00 PM","cost":"2990","minimum_order":"15000","currency":"CLP","note":null,"url":null}]}`)
	if !slices.Contains(m.asked, "/api/despacho?comuna=Providencia&desde=2099-12-31") {
		t.Error("the day asked for goes to the read:", m.asked)
	}
	says(t, message, nil, []string{"are full", "do not say that it is free"})

	got, message = shopping(t, e, "get_delivery_windows", map[string]string{"store": "Ñuñoa", "way": "pickup", "date": "2099-12-31"})
	if have := listed(got, "windows", "way", "store", "days", "from", "until", "cost"); have != "pickup Ñuñoa Lunes a viernes 9:00 AM 8:00 PM 0" || got["store"] != "Ñuñoa" {
		t.Error(got)
	}
	says(t, message, []string{"the same every week"}, nil)
	if !slices.Contains(m.asked, "/api/retiro?local=1") {
		t.Error("the id of the store goes to the read:", m.asked)
	}
	// With a store and an area, both ways answer.
	if got, _ = shopping(t, e, "get_delivery_windows", map[string]string{"store": "1", "area": "Providencia", "date": "2099-12-31"}); listed(got, "windows", "way") != "delivery, delivery, pickup" {
		t.Error(got)
	}
	for area, want := range map[string]string{"Renca": "shows all of them as full", "Arica": "does not mean that it does not deliver there"} {
		got, message := shopping(t, e, "get_delivery_windows", map[string]string{"area": area})
		if listed(got, "windows", "way") != "" {
			t.Error(got)
		}
		says(t, message, []string{want}, []string{"None is reserved"})
	}
	for field, in := range map[string]map[string]string{"date": {"area": "Renca", "date": "2020-01-01"}, "area": {"way": "pickup"}, "way": {"area": "Renca", "way": "drone"}} {
		_, err := e.Use(t.Context(), "market.test", "get_delivery_windows", in)
		var no *spec.Error
		if !errors.As(err, &no) || no.Fields["input."+field] == "" {
			t.Errorf("%s: %+v", field, err)
		}
	}
}

// A site whose list has every area or store only shows the ones asked for, and it needs no shop and no list of stores.
func TestTheWindowsOfOneAreaOfAList(t *testing.T) {
	t.Parallel()
	const site = `{"site":"market.test","name":"Market","category":"groceries","currency":"EUR","home":"https://market.test/","reads":{"delivery_windows":[{"request":{"url":"https://market.test/w"},
		"each":["root as w"],"fields":{"way":"w.way","area":"w.area","store":"w.store","days":"w.days","from":"w.from","until":"w.until","cost":"amount(w.cost)"}}]}}`
	const rows = `[{"way":"delivery","area":"1001 Old Port","days":"Mon-Fri","from":"9:00","until":"12:00","cost":4.5},
		{"way":"delivery","area":"10010 Hills","days":"Sat","from":"9:00","until":"12:00","cost":6},
		{"way":"pickup","store":"Harbor","area":"Old Port","days":"Mon-Sat","from":"8:00","until":"20:00"},
		{"way":"pickup","store":"Mill","area":"Hills","days":"Sun"},{"way":"drone","area":"1001","days":"Sun"}]`
	g := coreIn(t, spec.Settings{Country: "US"}, town{map[string]string{"https://market.test/w": rows}, &[]fetch.Request{}}, site)
	for _, x := range []struct{ store, area, way, want string }{
		{"", "1001", "", "delivery <nil> 1001 Old Port 4.5 EUR"},
		{"", "old port", "", "pickup Harbor Old Port <nil> EUR"},
		{"", "Hills", "delivery", ""},
		{"harbor", "", "pickup", "pickup Harbor Old Port <nil> EUR"},
		{"Harbor", "1001", "pickup", "pickup Harbor Old Port <nil> EUR"},
		{"", "Elsewhere", "", ""},
	} {
		res, err := ask(t, g, "market.test", "get_delivery_windows", map[string]string{"store": x.store, "area": x.area, "way": x.way})
		if err != nil {
			t.Fatal(x, err)
		}
		if have := listed(res.Data, "windows", "way", "store", "area", "cost", "currency"); have != x.want {
			t.Errorf("%+v: %s", x, have)
		}
	}
}

// It says so in each language, its definition passes its trial, and a site that serves one city needs no area.
func TestASupermarketInEachLanguage(t *testing.T) {
	t.Parallel()
	m := openMarket(t)
	for lang, want := range map[string]string{"en": "Prices as", "es": "Precios como", "pt": "Preços como"} {
		g := marketCore(t, m, spec.Settings{Country: "CL", Language: lang}, `["santiago", "valparaiso"]`, `["santiago"]`, "/product/leche/", "/product/milk/")
		d, err := spec.ParseDefinition([]byte(marketDefinition(t, "/product/leche/", "/product/milk/")))
		if err != nil {
			t.Fatal(err)
		}
		if trial, err := g.Try(t.Context(), engine.Plain{Definition: d}); err != nil || len(trial.Answers) != 4 {
			t.Errorf("%+v %v", trial, err)
		}
		res, err := ask(t, g, "market.test", "check_store_price", map[string]string{"product": marketItem + "milk/", "variant": "7"})
		if err != nil || res.Data["area"] != "Santiago" || !strings.HasPrefix(res.Message, want) {
			t.Error(lang, res, err)
			continue
		}
		for l, line := range map[string]string{"en": "$ 1.290 per 1 L", "es": "$ 1.290 por 1 L", "pt": "$ 1.290 por 1 L"} {
			if lines := res.Lines[l]; len(lines) != 4 || lines[1].Title != "Ñuñoa" || strings.ReplaceAll(lines[1].Side, "\u00a0", " ") != line {
				t.Error(l, lines)
			}
		}
		res, err = ask(t, g, "market.test", "get_delivery_windows", map[string]string{"area": "Providencia", "date": "2099-12-31"})
		if err != nil || res.Lines["pt"][0].Side != "Grátis" || !strings.HasPrefix(res.Lines["es"][0].Detail, "Entrega") {
			t.Error(lang, res, err)
		}
	}
}
