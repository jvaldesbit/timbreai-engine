package ucp_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
	"github.com/jvaldesbit/timbreai-engine/ucp"
)

type obj = map[string]any

const (
	endpoint = "https://acme.example/ucp"
	agent    = endpoint + ucp.AgentPath
)

// web answers for the made-up shops, and remembers what it was asked. An address with a number answers that status.
type web struct {
	mu    sync.Mutex
	pages map[string]string
	asked []string
}

func (w *web) Send(_ context.Context, r fetch.Request, _ http.CookieJar) (*fetch.Response, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.asked = append(w.asked, r.URL)
	u, _ := url.Parse(r.URL)
	body, ok := w.pages[r.URL]
	res := &fetch.Response{URL: u, Status: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: []byte(body)}
	if !ok {
		res.Status = 404
	}
	if body == "403" {
		res.Status = 403
	}
	return res, nil
}

func (w *web) count(part string) (n int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, a := range w.asked {
		if strings.Contains(a, part) {
			n++
		}
	}
	return n
}

// learned knows how the shops without a definition are asked.
type learned struct{}

func (learned) Learn(_ context.Context, site string) (spec.Recipe, error) {
	return spec.Recipe{Site: "https://" + site, Search: spec.Step{Method: "GET", URL: "https://" + site + "/wp-json/wc/store/v1/products?search={query}"}, Probe: "-", Platform: "woocommerce"}, nil
}

func (learned) Search(_ context.Context, site string, _ spec.Recipe, _ string) (spec.ActionResult, error) {
	if site == "closed.example" {
		return spec.ActionResult{}, spec.ErrSiteRefused
	}
	yes := true
	return spec.ActionResult{Items: []spec.ResultItem{
		{Title: "Tea cup", URL: "https://woo.example/product/tea-cup/", Price: "12.5", Available: &yes, Image: "https://woo.example/cup.jpg"},
		{Title: "Tea with no price", URL: "https://woo.example/product/gift/", Currency: "EUR"},
		{Title: "Tea with half a price", URL: "https://woo.example/product/x/", Price: "ask", Currency: "EUR"},
	}}, nil
}

const teas = `{"site":"teas.example","name":"The Teas","category":"food","currency":"JPY","home":"https://teas.example","sells":"tea infusions","reads":{
	"found":[{"request":{"url":"https://teas.example/s?q={escape(query)}"},"each":["root as p"],"fields":{"title":"p.name","url":"own(p.url)","price":"p.price","available":"p.stock"}}],
	"product":[{"request":{"url":"https://teas.example/d?id={escape(last(split(pathof(product), '/')))}"},"each":["[root] as p"],"fields":{"name":"p.name","url":"own(p.url)","brand":"p.brand","category":"'green'","currency":"'JPY'",
		"variants":"map(p.sizes, ({id: .id, name: .name, price: .price, list_price: .was, available: .stock}))"}}]},
	"tries":{"search_site":[{"query":"tea"}],"get_product":[{"product":"https://teas.example/p/1"}]}}`

// town is a server with two shops and what each one was asked.
func town(t *testing.T, change func(*ucp.Options)) (*ucp.Server, *web) {
	t.Helper()
	var many []string
	for _, n := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"} {
		many = append(many, `{"name":"Sencha `+n+`","url":"https://teas.example/p/`+n+`","price":"`+n+`80","stock":true}`)
	}
	w := &web{pages: map[string]string{
		"https://teas.example/s?q=tea":      "[" + strings.Join(many, ",") + "]",
		"https://teas.example/d?id=1":       `{"name":"Sencha","url":"https://teas.example/p/1","brand":"Leaf","sizes":[{"id":"s","name":"50 g","price":"980","was":"","stock":false},{"id":"m","name":"100 g","price":"1800","was":"1980","stock":true},{"id":"l","name":"200 g","price":"3300","was":"","stock":true}]}`,
		"https://teas.example/d?id=noprice": `{"name":"Old","url":"https://teas.example/p/noprice","sizes":[{"id":"a","name":"one","price":"","stock":true}]}`,
		"https://teas.example/d?id=shut":    "403",
		"https://woo.example/wp-json/wc/store/v1/products?slug=tea-cup": `[{"id":7,"name":"Tea cup","permalink":"https://woo.example/product/tea-cup/","type":"simple","is_in_stock":true,"is_purchasable":true,
			"prices":{"price":"1250","regular_price":"1500","currency_code":"EUR","currency_minor_unit":2}}]`,
	}}
	e, err := engine.New(engine.WithSender(w), engine.WithLearner(learned{}), engine.WithSettings(spec.Settings{Language: "en"}))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON([]byte(teas)); err != nil {
		t.Fatal(err, fields(err))
	}
	o := ucp.Options{Endpoint: endpoint, Name: "acme", Version: "1", Shops: []string{"www.woo.example", "closed.example"}}
	if change != nil {
		change(&o)
	}
	s, err := ucp.New(e, o)
	if err != nil {
		t.Fatal(err)
	}
	return s, w
}

func fields(err error) any {
	if e := (*spec.Error)(nil); errors.As(err, &e) {
		return e.Fields
	}
	return nil
}

type answer struct {
	status int
	header http.Header
	body   obj
}

func send(t *testing.T, h http.Handler, path, body string, set ...string) answer {
	t.Helper()
	method := http.MethodPost
	if body == "" {
		method = http.MethodGet
	}
	r := httptest.NewRequestWithContext(t.Context(), method, "https://acme.example"+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	for i := 0; i < len(set); i += 2 {
		r.Header.Set(set[i], set[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	a := answer{status: w.Code, header: w.Header()}
	if w.Body.Len() > 0 {
		_ = json.Unmarshal(w.Body.Bytes(), &a.body)
	}
	return a
}

var asAgent = []string{"UCP-Agent", `v=1, profile="` + agent + `"`}

func rest(t *testing.T, h http.Handler, path, body string) answer {
	t.Helper()
	return send(t, h, "/ucp"+path, body, asAgent...)
}

// tool calls one over MCP as the agent with a profile.
func tool(t *testing.T, h http.Handler, profile, name, payload string) answer {
	t.Helper()
	meta := `{}`
	if profile != "" {
		meta = `{"ucp-agent":{"profile":"` + profile + `"}}`
	}
	return send(t, h, "/ucp/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`","arguments":{"meta":`+meta+`,"catalog":`+payload+`}}}`)
}

// at walks an answer: at(x, "products", 0, "id").
func at(v any, path ...any) any {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, _ := v.(obj)
			v = m[k]
		case int:
			l, _ := v.([]any)
			if k >= len(l) {
				return nil
			}
			v = l[k]
		}
	}
	return v
}

func size(v any) int { l, _ := v.([]any); return len(l) }

func codes(v any) (out []string) {
	l, _ := v.([]any)
	for _, m := range l {
		out = append(out, at(m, "code").(string))
	}
	return out
}

// official checks answers with the schemas that the protocol publishes: see testdata.
func official(t *testing.T) func(what string, v any) {
	t.Helper()
	check := schemas(t)
	return func(what string, v any) {
		t.Helper()
		if err := check(what, v); err != nil {
			raw, _ := json.MarshalIndent(v, "", " ")
			t.Errorf("%s: %v\n%s", what, err, raw)
		}
	}
}

func schemas(t *testing.T) func(what string, v any) error {
	t.Helper()
	all := map[string]*jsonschema.Schema{}
	err := filepath.WalkDir("testdata/schemas", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		x := &jsonschema.Schema{}
		if err := json.Unmarshal(raw, x); err != nil {
			return err
		}
		all[x.ID] = x
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	load := func(u *url.URL) (*jsonschema.Schema, error) {
		if x, ok := all[u.String()]; ok {
			return x.CloneSchemas(), nil
		}
		return nil, errors.New("it is not in testdata: " + u.String())
	}
	known := map[string]*jsonschema.Resolved{}
	return func(what string, v any) error {
		t.Helper()
		if known[what] == nil {
			x, err := (&jsonschema.Schema{Ref: "https://ucp.dev/schemas/" + what}).Resolve(&jsonschema.ResolveOptions{BaseURI: "https://test.example/", Loader: load})
			if err != nil {
				t.Fatal(what, err)
			}
			known[what] = x
		}
		return known[what].Validate(v)
	}
}

func TestTheSchemasSayNo(t *testing.T) { // so that their yes means something
	check := schemas(t)
	price := obj{"amount": 1., "currency": "JPY"}
	product := func(change func(p, v obj)) obj {
		v := obj{"id": "v", "title": "x", "description": obj{"plain": "x"}, "price": price}
		p := obj{"id": "p", "title": "x", "description": obj{"plain": "x"}, "price_range": obj{"min": price, "max": price}, "variants": []any{v}}
		change(p, v)
		return obj{"ucp": obj{"version": ucp.Version, "status": "success"}, "products": []any{p}}
	}
	const what = "shopping/catalog_search.json#/$defs/search_response"
	if err := check(what, product(func(obj, obj) {})); err != nil {
		t.Error(err)
	}
	for name, change := range map[string]func(p, v obj){
		"no price":     func(_, v obj) { delete(v, "price") },
		"half a cent":  func(_, v obj) { v["price"] = obj{"amount": 1.5, "currency": "JPY"} },
		"no variants":  func(p, _ obj) { p["variants"] = []any{} },
		"odd currency": func(_, v obj) { v["price"] = obj{"amount": 1., "currency": "$"} },
	} {
		if check(what, product(change)) == nil {
			t.Error("it took:", name)
		}
	}
	if check("shopping/catalog_lookup.json#/$defs/lookup_response", product(func(obj, obj) {})) == nil {
		t.Error("it took a lookup without inputs")
	}
}

func TestProfile(t *testing.T) {
	valid := official(t)
	s, _ := town(t, nil)
	mux := http.NewServeMux()
	s.Mount(mux)
	a := send(t, mux, ucp.Path, "")
	valid("profile.json#/$defs/business_schema", a.body)
	if a.status != 200 || a.header.Get("ETag") == "" || a.header.Get("Cache-Control") != "public, max-age=300" || at(a.body, "ucp", "version") != ucp.Version {
		t.Error(a)
	}
	caps, _ := at(a.body, "ucp", "capabilities").(obj)
	if len(caps) != 2 || caps[ucp.Search] == nil || caps[ucp.Lookup] == nil || size(at(a.body, "ucp", "services", "dev.ucp.shopping")) != 2 || at(a.body, "ucp", "payment_handlers") == nil {
		t.Error(a.body)
	}
	if again := send(t, mux, ucp.Path, "", "If-None-Match", a.header.Get("ETag")); again.status != 304 {
		t.Error(again.status)
	}
	a = send(t, mux, "/ucp/agent.json", "")
	valid("profile.json#/$defs/platform_schema", a.body)

	s, _ = town(t, func(o *ucp.Options) { o.Transports = []ucp.Transport{ucp.MCP} })
	if a := send(t, s, ucp.Path, ""); size(at(a.body, "ucp", "services", "dev.ucp.shopping")) != 1 || at(a.body, "ucp", "services", "dev.ucp.shopping", 0, "endpoint") != endpoint+"/mcp" {
		t.Error(a.body)
	}
	if a := rest(t, s, "/catalog/search", `{"query":"tea"}`); a.status != 404 {
		t.Error("it serves what it does not say", a.status)
	}
}

func TestSearch(t *testing.T) {
	valid := official(t)
	s, w := town(t, nil)
	a := rest(t, s, "/catalog/search", `{"query":"tea"}`)
	valid("shopping/catalog_search.json#/$defs/search_response", a.body)
	if a.status != 200 || size(at(a.body, "products")) != 10 || at(a.body, "pagination", "has_next_page") != true || at(a.body, "pagination", "total_count") != 13. {
		t.Fatal(a)
	}
	if caps, _ := at(a.body, "ucp", "capabilities").(obj); len(caps) != 1 || caps[ucp.Search] == nil {
		t.Error(caps)
	}
	// Yens have no cents and euros have two, and each shop gives one before the second of another.
	if p := at(a.body, "products", 0, "variants", 0, "price"); at(p, "amount") != 180. || at(p, "currency") != "JPY" {
		t.Error(p)
	}
	if p := at(a.body, "products", 1, "variants", 0); at(p, "price", "amount") != 1250. || at(p, "id") != "https://woo.example/product/tea-cup/#variant=any" || at(p, "availability", "status") != "in_stock" {
		t.Error(p)
	}
	if got := codes(at(a.body, "messages")); !slices.Equal(got, []string{"without_price", "shop_refused"}) {
		t.Error(got)
	}
	if n := w.count("teas.example/s"); n != 1 {
		t.Error(n)
	}

	if n := w.count("slug=tea-cup"); n != 1 { // its results do not say the currency, and one product does
		t.Error(n)
	}
	next, _ := json.Marshal(at(a.body, "pagination", "cursor"))
	a = rest(t, s, "/catalog/search", `{"query":"tea","pagination":{"cursor":`+string(next)+`}}`)
	valid("shopping/catalog_search.json#/$defs/search_response", a.body)
	if size(at(a.body, "products")) != 3 || at(a.body, "pagination", "has_next_page") != false || at(a.body, "pagination", "cursor") != nil {
		t.Error(a.body)
	}
	if n := w.count("teas.example/s"); n != 1 {
		t.Error("the next page asked the shop again", n)
	}
	if a = rest(t, s, "/catalog/search", `{"query":"cup","pagination":{"cursor":`+string(next)+`}}`); a.status != 400 {
		t.Error("a cursor of another search", a)
	}

	for name, x := range map[string]struct {
		body  string
		n     int
		codes []string
	}{
		"one shop":        {`{"query":"tea","filters":{"shops":["teas.example"]},"pagination":{"limit":999}}`, 12, nil},
		"category":        {`{"query":"tea","filters":{"categories":["food","books"]},"pagination":{"limit":50}}`, 12, nil},
		"no category":     {`{"query":"tea","filters":{"categories":["books"]}}`, 0, nil},
		"unknown shop":    {`{"query":"tea","filters":{"shops":["127.0.0.1"]}}`, 0, []string{"not_found"}},
		"price":           {`{"query":"tea","context":{"currency":"JPY"},"filters":{"shops":["teas.example"],"price":{"min":280,"max":480}}}`, 3, nil},
		"no currency":     {`{"query":"tea","filters":{"shops":["teas.example"],"price":{"max":480}},"pagination":{"limit":50}}`, 12, []string{"filter_ignored"}},
		"other money":     {`{"query":"tea","context":{"currency":"EUR"},"filters":{"shops":["teas.example"],"price":{"max":1}},"pagination":{"limit":50}}`, 12, []string{"filter_ignored"}},
		"unknown filter":  {`{"query":"tea","filters":{"shops":["teas.example"],"com.example.color":"red"},"pagination":{"limit":50}}`, 12, []string{"filter_ignored"}},
		"nothing matches": {`{"query":"sofa","filters":{"shops":["teas.example"]}}`, 0, []string{"not_found"}},
	} {
		a := rest(t, s, "/catalog/search", x.body)
		valid("shopping/catalog_search.json#/$defs/search_response", a.body)
		if a.status != 200 || size(at(a.body, "products")) != x.n || !slices.Equal(codes(at(a.body, "messages")), x.codes) {
			t.Errorf("%s: %d %d %v", name, a.status, size(at(a.body, "products")), at(a.body, "messages"))
		}
	}
	for _, body := range []string{`{}`, `{"query":""}`, `{"query":7}`, `{"query":"` + strings.Repeat("a", 201) + `"}`, `{"query":"tea","pagination":{"limit":0}}`, `{"query":"tea","pagination":{"cursor":"x"}}`,
		`{"query":"tea","filters":{"price":{"min":-1}}}`, `{"query":"tea","filters":{"price":{"max":1.5}}}`, `{"query":"tea","filters":{"shops":"teas.example"}}`, `[]`, `{`} {
		if a := rest(t, s, "/catalog/search", body); a.status != 400 || at(a.body, "code") != "invalid_request" || at(a.body, "content") == "" {
			t.Error(body, a)
		}
	}
	if a := rest(t, s, "/catalog/search", `{"query":"`+strings.Repeat("a", 300<<10)+`"}`); a.status != 413 {
		t.Error(a.status)
	}
}

func TestLookup(t *testing.T) {
	valid := official(t)
	s, w := town(t, nil)
	const tea = "https://teas.example/p/1"
	a := rest(t, s, "/catalog/lookup", `{"ids":["`+tea+`","`+tea+`#variant=l","`+tea+`#variant=l","`+tea+`#variant=any","`+tea+`#variant=zz","https://teas.example/p/none","https://evil.example/p","http://teas.example/p/1",
		"https://teas.example/p/shut","https://teas.example/p/noprice","https://woo.example/product/tea-cup/"]}`)
	valid("shopping/catalog_lookup.json#/$defs/lookup_response", a.body)
	if a.status != 200 || size(at(a.body, "products")) != 2 {
		t.Fatal(a)
	}
	v := at(a.body, "products", 0, "variants")
	if size(v) != 2 || at(v, 0, "id") != tea+"#variant=m" || at(v, 0, "inputs", 0, "match") != "featured" || at(v, 0, "inputs", 1, "id") != tea+"#variant=any" || at(v, 1, "inputs", 0, "match") != "exact" ||
		at(v, 0, "price", "amount") != 1800. || at(v, 0, "list_price", "amount") != 1980. {
		t.Error(v)
	}
	missing := []string{}
	l, _ := at(a.body, "messages").([]any)
	for _, m := range l {
		if at(m, "code") == "not_found" {
			missing = append(missing, at(m, "content").(string))
		}
	}
	for _, id := range []string{tea + "#variant=zz", "https://evil.example/p", "http://teas.example/p/1"} {
		if !slices.Contains(missing, id) {
			t.Error("it does not say that it is missing", id, missing)
		}
	}
	if got := codes(at(a.body, "messages")); !slices.Contains(got, "shop_refused") || !slices.Contains(got, "without_price") {
		t.Error(got)
	}
	if w.count("evil") != 0 || w.count("teas.example/d?id=1") != 1 {
		t.Error(w.asked)
	}
	a = rest(t, s, "/catalog/lookup", `{"ids":["`+tea+`"],"context":{"currency":"JPY"},"filters":{"price":{"max":100}}}`)
	valid("shopping/catalog_lookup.json#/$defs/lookup_response", a.body)
	if size(at(a.body, "products")) != 0 {
		t.Error(a.body)
	}
	ids, _ := json.Marshal(make([]string, 21))
	if a := rest(t, s, "/catalog/lookup", `{"ids":`+string(ids)+`}`); a.status != 400 || at(a.body, "code") != "request_too_large" {
		t.Error(a)
	}
	if a := rest(t, s, "/catalog/lookup", `{"ids":[]}`); a.status != 400 {
		t.Error(a)
	}
}

func TestOneProduct(t *testing.T) {
	valid := official(t)
	s, _ := town(t, nil)
	const tea = "https://teas.example/p/1"
	a := rest(t, s, "/catalog/product", `{"id":"`+tea+`#variant=l","selected":[{"name":"Size","label":"200 g"}]}`)
	valid("shopping/catalog_lookup.json#/$defs/get_product_response", a.body)
	p := at(a.body, "product")
	if a.status != 200 || at(p, "variants", 0, "id") != tea+"#variant=l" || size(at(p, "variants")) != 3 || at(p, "price_range", "min", "amount") != 980. || at(p, "price_range", "max", "amount") != 3300. ||
		at(p, "metadata", "brand") != "Leaf" || at(p, "categories", 1, "value") != "green" || at(p, "metadata", "cart_url") != nil {
		t.Error(p)
	}
	if got := codes(at(a.body, "messages")); !slices.Equal(got, []string{"selection_ignored"}) {
		t.Error(got)
	}
	a = rest(t, s, "/catalog/product", `{"id":"`+tea+`"}`)
	if at(a.body, "product", "variants", 0, "id") != tea+"#variant=m" { // the first in stock
		t.Error(a.body)
	}
	a = rest(t, s, "/catalog/product", `{"id":"https://woo.example/product/tea-cup/"}`)
	valid("shopping/catalog_lookup.json#/$defs/get_product_response", a.body)
	if link, _ := at(a.body, "product", "metadata", "cart_url").(string); !strings.HasPrefix(link, "https://woo.example/") {
		t.Error(a.body)
	}
	for id, code := range map[string]string{"https://evil.example/p": "not_found", "x": "not_found", tea + "#variant=zz": "not_found", "https://teas.example/p/shut": "shop_refused", "https://teas.example/p/noprice": "item_unavailable"} {
		a := rest(t, s, "/catalog/product", `{"id":"`+id+`"}`)
		valid("common/types/error_response.json", a.body)
		if a.status != 200 || at(a.body, "ucp", "status") != "error" || at(a.body, "messages", 0, "code") != code || at(a.body, "messages", 0, "severity") != "unrecoverable" {
			t.Error(id, a)
		}
	}
}

func TestMCP(t *testing.T) {
	valid := official(t)
	s, _ := town(t, nil)
	a := send(t, s, "/ucp/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "Accept-Language", "es-CO,es;q=0.9")
	if size(at(a.body, "result", "tools")) != 3 || !strings.HasPrefix(at(a.body, "result", "tools", 2, "description").(string), "Busca") {
		t.Error(a.body)
	}
	for name, x := range map[string][2]string{"search_catalog": {`{"query":"tea"}`, "shopping/catalog_search.json#/$defs/search_response"},
		"lookup_catalog": {`{"ids":["https://teas.example/p/1"]}`, "shopping/catalog_lookup.json#/$defs/lookup_response"},
		"get_product":    {`{"id":"https://teas.example/p/1"}`, "shopping/catalog_lookup.json#/$defs/get_product_response"}} {
		a := tool(t, s, agent, name, x[0])
		out := at(a.body, "result", "structuredContent")
		valid(x[1], out)
		var text any
		_ = json.Unmarshal([]byte(at(a.body, "result", "content", 0, "text").(string)), &text)
		if a.status != 200 || at(text, "ucp", "version") != ucp.Version {
			t.Error(name, a)
		}
	}
	a = tool(t, s, agent, "search_catalog", `{"query":"","context":{"language":"pt"}}`)
	if a.status != 400 || at(a.body, "error", "code") != -32602. || !strings.HasPrefix(at(a.body, "error", "message").(string), "Este campo falta ou") {
		t.Error(a)
	}
	if a = tool(t, s, agent, "get_product", `{"id":"x"}`); a.status != 200 || at(a.body, "result", "structuredContent", "ucp", "status") != "error" {
		t.Error(a)
	}
}

func TestWhoAsks(t *testing.T) {
	doc := func(version, capabilities string) string {
		return `{"ucp":{"version":"` + version + `","services":{},"payment_handlers":{},"capabilities":{` + capabilities + `}}}`
	}
	entry := func(name, version, schema string) string {
		return `"` + name + `":[{"version":"` + version + `","schema":"` + schema + `"}]`
	}
	profiles := map[string]string{
		"/ok":      doc(ucp.Version, entry(ucp.Search, ucp.Version, "https://ucp.dev/x.json")),
		"/old":     doc("2026-01-11", entry(ucp.Search, "2026-01-11", "https://ucp.dev/x.json")),
		"/bad":     `{"ucp":{}}`,
		"/none":    doc(ucp.Version, ""),
		"/mixed":   doc(ucp.Version, entry(ucp.Search, "2026-01-11", "https://ucp.dev/x.json")),
		"/usurper": doc(ucp.Version, entry(ucp.Search, ucp.Version, "https://evil.example/x.json")),
	}
	asked := 0
	s, _ := town(t, func(o *ucp.Options) {
		o.Home = "https://acme.example/"
		o.Profiles = func(_ context.Context, at string) ([]byte, error) {
			asked++
			if raw, ok := profiles[strings.TrimPrefix(at, "https://bot.example")]; ok {
				return []byte(raw), nil
			}
			return nil, errors.New("nothing here")
		}
	})
	valid := official(t)
	for path, want := range map[string]struct {
		status int
		code   string
	}{"/ok": {200, ""}, "/old": {422, "version_unsupported"}, "/bad": {422, "profile_malformed"}, "/gone": {424, "profile_unreachable"},
		"/none": {200, "capabilities_incompatible"}, "/mixed": {200, "capabilities_incompatible"}, "/usurper": {200, "capabilities_incompatible"}} {
		at1 := "https://bot.example" + path
		a := send(t, s, "/ucp/catalog/search", `{"query":"tea"}`, "UCP-Agent", `profile="`+at1+`"`)
		m := tool(t, s, at1, "search_catalog", `{"query":"tea"}`)
		if a.status != want.status || m.status != want.status {
			t.Error(path, a.status, m.status, want.status)
		}
		switch {
		case want.status != 200:
			if at(a.body, "code") != want.code || at(m.body, "error", "code") != -32001. || at(m.body, "error", "data", "code") != want.code || at(a.body, "continue_url") != "https://acme.example/" {
				t.Error(path, a.body, m.body)
			}
		case want.code != "":
			valid("common/types/error_response.json", a.body)
			if at(a.body, "messages", 0, "code") != want.code || at(m.body, "result", "structuredContent", "messages", 0, "code") != want.code {
				t.Error(path, a.body, m.body)
			}
		}
	}
	if asked != 7 {
		t.Error("a profile is read once, also when it does not open", asked)
	}
	for _, header := range []string{"", "acme/1", `profile="nowhere"`, `profile="https://user:pass@bot.example/"`} {
		if a := send(t, s, "/ucp/catalog/search", `{"query":"tea"}`, "UCP-Agent", header); a.status != 400 || at(a.body, "code") != "invalid_profile_url" {
			t.Error(header, a)
		}
	}
	if m := tool(t, s, "", "search_catalog", `{"query":"tea"}`); m.status != 400 || at(m.body, "error", "code") != -32001. {
		t.Error(m)
	}
}

// Without a reader of its own, the server only goes to public addresses.
func TestAProfileIsNotAWayIn(t *testing.T) {
	hits := 0
	inside := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer inside.Close()
	s, _ := town(t, nil)
	if a := send(t, s, "/ucp/catalog/search", `{"query":"tea"}`, "UCP-Agent", `profile="`+inside.URL+`"`); a.status != 424 || hits != 0 {
		t.Error(a, hits)
	}
	if a := send(t, s, "/ucp/catalog/search", `{"query":"tea"}`, "UCP-Agent", `profile="http://bot.example/"`); a.status != 400 {
		t.Error(a)
	}
}

// A program puts its cart next to the catalog.
func TestAnOperationOfTheProgram(t *testing.T) {
	const cart, gifts = "dev.ucp.shopping.cart", "com.example.gifts"
	var got *ucp.Call
	add := func(o *ucp.Options) {
		o.Capabilities = map[string]ucp.Capability{
			cart:  {Version: ucp.Version, Schema: "https://ucp.dev/" + ucp.Version + "/schemas/shopping/cart.json"},
			gifts: {Version: "2026-01-01", Schema: "https://example.com/gifts.json", Extends: []string{cart}},
		}
		o.PaymentHandlers = map[string]any{"com.example.pay": []any{obj{"id": "pay", "version": "2026-01-01", "schema": "https://example.com/pay.json"}}}
		o.Keys = []map[string]any{{"kid": "1", "kty": "EC", "crv": "P-256", "x": "a", "y": "b"}}
		o.Operations = []ucp.Operation{{Capability: cart, Tool: "update_cart", Method: "PUT", Path: "/carts/{id}", Status: 201, Payload: "cart",
			Describe: func(spec.Voice) ucp.Description {
				return ucp.Description{Title: "x", Text: "y", Payload: obj{"type": "object"}, Arguments: obj{"id": obj{"type": "string"}}}
			},
			Do: func(_ context.Context, c *ucp.Call) (map[string]any, error) {
				got = c
				var id string
				var in struct {
					Items []any `json:"line_items"`
				}
				if err := errors.Join(c.Read("id", &id), c.Read("cart", &in)); err != nil {
					return nil, err
				}
				if id == "slow" {
					return nil, &ucp.Error{Status: 429, Code: "rate_limited", Content: "slow down", RetryAfter: 30}
				}
				if id == "broken" {
					return nil, errors.New("secret of the database")
				}
				return obj{"id": id, "ucp": obj{"payment_handlers": obj{}, "version": "never"}}, nil
			}}}
	}
	s, _ := town(t, add)
	official(t)("profile.json#/$defs/business_schema", send(t, s, ucp.Path, "").body)
	put := func(id, body string) answer {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "https://acme.example/ucp/carts/"+id, strings.NewReader(body))
		r.Header.Set("UCP-Agent", asAgent[1])
		r.Header.Set("Idempotency-Key", "k1")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		a := answer{status: w.Code, header: w.Header()}
		_ = json.Unmarshal(w.Body.Bytes(), &a.body)
		return a
	}
	a := put("c1", `{"line_items":[]}`)
	if a.status != 201 || at(a.body, "id") != "c1" || at(a.body, "ucp", "version") != ucp.Version || at(a.body, "ucp", "payment_handlers") == nil || got.Meta["idempotency-key"] != "k1" || got.Agent != agent || got.Transport != ucp.REST {
		t.Error(a, got)
	}
	if caps, _ := at(a.body, "ucp", "capabilities").(obj); len(caps) != 2 || caps[gifts] == nil { // its own and what extends it, not the catalog
		t.Error(caps)
	}
	if a := put("slow", `{}`); a.status != 429 || a.header.Get("Retry-After") != "30" {
		t.Error(a)
	}
	if a := put("broken", `{}`); a.status != 500 || strings.Contains(at(a.body, "content").(string), "secret") {
		t.Error(a)
	}
	call := func(id string) answer {
		return send(t, s, "/ucp/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"update_cart","arguments":{"meta":{"ucp-agent":{"profile":"`+agent+`"},"idempotency-key":"k2"},"id":"`+id+`","cart":{}}}}`)
	}
	if a := call("c2"); a.status != 200 || at(a.body, "result", "structuredContent", "id") != "c2" || got.Meta["idempotency-key"] != "k2" || got.Transport != ucp.MCP {
		t.Error(a)
	}
	if a := call("slow"); a.status != 429 || at(a.body, "error", "code") != -32000. || at(a.body, "error", "data", "retry_after") != 30. || a.header.Get("Retry-After") != "30" {
		t.Error(a)
	}
	if a := call("broken"); a.status != 500 || at(a.body, "error", "code") != -32603. {
		t.Error(a)
	}
}

func TestWhatDoesNotStart(t *testing.T) {
	e, err := engine.New()
	if err != nil {
		t.Fatal(err)
	}
	op := ucp.Operation{Capability: ucp.Search, Tool: "x", Method: "POST", Path: "/x", Describe: func(spec.Voice) ucp.Description { return ucp.Description{} },
		Do: func(context.Context, *ucp.Call) (map[string]any, error) { return nil, nil }}
	schema := "https://example.com/x.json"
	for name, change := range map[string]func(*ucp.Options){
		"no endpoint": func(o *ucp.Options) { o.Endpoint = "" },
		"plain http":  func(o *ucp.Options) { o.Endpoint = "http://acme.example" },
		"home":        func(o *ucp.Options) { o.Home = "acme" },
		"transport":   func(o *ucp.Options) { o.Transports = []ucp.Transport{"a2a"} },
		"no learner":  func(o *ucp.Options) { o.Shops = []string{"shop.example"} },
		"taken": func(o *ucp.Options) {
			o.Capabilities = map[string]ucp.Capability{ucp.Search: {Version: ucp.Version, Schema: "https://ucp.dev/x"}}
		},
		"name": func(o *ucp.Options) {
			o.Capabilities = map[string]ucp.Capability{"gifts": {Version: "2026-01-01", Schema: schema}}
		},
		"version": func(o *ucp.Options) {
			o.Capabilities = map[string]ucp.Capability{"com.example.x": {Version: "1", Schema: schema}}
		},
		"other version": func(o *ucp.Options) {
			o.Capabilities = map[string]ucp.Capability{"dev.ucp.x": {Version: "2026-01-01", Schema: "https://ucp.dev/x"}}
		},
		"somebody's name": func(o *ucp.Options) {
			o.Capabilities = map[string]ucp.Capability{"com.other.x": {Version: "2026-01-01", Schema: schema}}
		},
		"extends nothing": func(o *ucp.Options) {
			o.Capabilities = map[string]ucp.Capability{"com.example.x": {Version: "2026-01-01", Schema: schema, Extends: []string{"dev.ucp.y"}}}
		},
		"private key":      func(o *ucp.Options) { o.Keys = []map[string]any{{"kty": "EC", "d": "secret"}} },
		"no capability":    func(o *ucp.Options) { x := op; x.Capability = "com.example.x"; o.Operations = []ucp.Operation{x} },
		"nothing to do":    func(o *ucp.Options) { x := op; x.Do = nil; o.Operations = []ucp.Operation{x} },
		"no tool":          func(o *ucp.Options) { x := op; x.Tool = ""; o.Operations = []ucp.Operation{x} },
		"no path":          func(o *ucp.Options) { x := op; x.Path = ""; o.Operations = []ucp.Operation{x} },
		"two tools":        func(o *ucp.Options) { x := op; x.Tool = "get_product"; o.Operations = []ucp.Operation{x} },
		"currency":         func(o *ucp.Options) { o.Currency = "pesos" },
		"page":             func(o *ucp.Options) { o.PageSize = -1 },
		"pages":            func(o *ucp.Options) { o.PageSize, o.MaxPageSize = 20, 10 },
		"two at one place": func(o *ucp.Options) { x := op; x.Path = "/catalog/search"; o.Operations = []ucp.Operation{x} },
	} {
		o := ucp.Options{Endpoint: endpoint}
		change(&o)
		if s, err := ucp.New(e, o); err == nil || s != nil {
			t.Error("it took:", name)
		}
	}
	if _, err := ucp.New(e, ucp.Options{Endpoint: "http://127.0.0.1:8080/ucp"}); err != nil {
		t.Error(err)
	}
}

// limited is a catalog of the program that counts what each one asks for.
type limited struct{ ucp.Catalog }

type caller struct{}

func (limited) Search(ctx context.Context, _ ucp.Query) (ucp.Found, error) {
	who, _ := ctx.Value(caller{}).(string) // a handler before put it there
	return ucp.Found{}, &ucp.Error{Status: 429, Code: "rate_limited", Content: "later, " + who, RetryAfter: 9}
}

func TestACatalogOfTheProgram(t *testing.T) {
	s, err := ucp.NewFor(limited{}, spec.Settings{Language: "en"}, ucp.Options{Endpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), caller{}, "ana")))
	})
	if a := rest(t, h, "/catalog/search", `{"query":"tea"}`); a.status != 429 || a.header.Get("Retry-After") != "9" || at(a.body, "content") != "later, ana" {
		t.Error(a)
	}
	if a := tool(t, h, agent, "search_catalog", `{"query":"tea"}`); a.status != 429 || at(a.body, "error", "message") != "later, ana" {
		t.Error(a)
	}
}

// noted is a catalog with something to say, and a shop where others sell.
type noted struct{ ucp.Catalog }

func (noted) Search(context.Context, ucp.Query) (ucp.Found, error) {
	return ucp.Found{Notes: []ucp.Note{{Code: "category_ignored", Content: "there is no such category"}, {Content: "and no code"}}}, nil
}

func (noted) Product(_ context.Context, w ucp.Wanted) (ucp.Product, error) {
	return ucp.Product{Shop: ucp.Shop{Domain: "teas.example", Name: "The Teas"}, Product: spec.Product{Name: "Sencha", Currency: "JPY", Variants: []spec.Variant{
		{ID: "a", Price: "1", Seller: "1", Available: new(false)}, {ID: "b", Price: "1", Seller: "77", SellerName: "Leaf", Available: new(false)}}}}, nil
}

func TestWhatACatalogSays(t *testing.T) {
	valid := official(t)
	s, err := ucp.NewFor(noted{}, spec.Settings{Language: "en"}, ucp.Options{Endpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}
	a := rest(t, s, "/catalog/search", `{"query":"tea"}`)
	valid("shopping/catalog_search.json#/$defs/search_response", a.body)
	if at(a.body, "messages", 0, "code") != "category_ignored" || at(a.body, "messages", 0, "type") != "info" || at(a.body, "messages", 1, "content") != "and no code" || at(a.body, "messages", 1, "code") != nil {
		t.Error(a.body)
	}
	a = rest(t, s, "/catalog/product", `{"id":"https://teas.example/p"}`)
	valid("shopping/catalog_lookup.json#/$defs/get_product_response", a.body)
	if at(a.body, "product", "variants", 0, "seller", "name") != "The Teas" || at(a.body, "product", "variants", 1, "seller", "name") != "Leaf" {
		t.Error(a.body)
	}
}

func TestWhatAProgramChooses(t *testing.T) {
	refused := 0
	s, _ := town(t, func(o *ucp.Options) {
		o.Currency, o.PageSize, o.MaxPageSize, o.CategoryHelp = "JPY", 4, 6, "food or books"
		o.Profiles = func(_ context.Context, at string) ([]byte, error) {
			refused++
			if strings.HasSuffix(at, "/many") {
				return nil, &ucp.Error{Status: 429, Code: "rate_limited", Content: "later", RetryAfter: 7}
			}
			return nil, fmt.Errorf("reader: %w", &ucp.Error{Status: 422, Code: "not_a_friend", Content: "we do not know you"})
		}
	})
	const only = `"filters":{"shops":["teas.example"]`
	for body, want := range map[string]int{
		`{"query":"tea",` + only + `}}`:                                                                          4,
		`{"query":"tea",` + only + `},"pagination":{"limit":50}}`:                                                6,
		`{"query":"tea",` + only + `,"price":{"min":280,"max":480}}}`:                                            3, // yens, although nobody says so
		`{"query":"tea","context":{"currency":"EUR"},` + only + `,"price":{"max":1}}}`:                           4, // not yens: it cannot be compared
		`{"query":"tea","context":{"currency":"yens"},` + only + `,"price":{"max":1}},"pagination":{"limit":5}}`: 5, // nor guessed
	} {
		a := rest(t, s, "/catalog/search", body)
		noted := slices.Contains(codes(at(a.body, "messages")), "filter_ignored")
		if a.status != 200 || size(at(a.body, "products")) != want || noted != strings.Contains(body, "currency") {
			t.Error(body, size(at(a.body, "products")), at(a.body, "messages"))
		}
	}
	a := send(t, s, "/ucp/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	seen := 0
	l, _ := at(a.body, "result", "tools").([]any)
	for _, x := range l {
		if at(x, "annotations", "readOnlyHint") != true || at(x, "annotations", "openWorldHint") != true || at(x, "title") == nil || at(x, "title") != at(x, "annotations", "title") {
			t.Error(x)
		}
		in := func(path ...any) any {
			return at(x, append([]any{"inputSchema", "properties", "catalog", "properties"}, path...)...)
		}
		if in("filters", "properties", "categories", "description") != "food or books" || !strings.Contains(in("filters", "properties", "price", "description").(string), "JPY") {
			t.Error(x)
		}
		if at(x, "name") == "search_catalog" && in("pagination", "properties", "limit", "maximum") == 6. {
			seen++
		}
	}
	if len(l) != 3 || seen != 1 {
		t.Error(a.body)
	}

	for range 2 { // it is not kept: the program decides each time
		a = send(t, s, "/ucp/catalog/search", `{"query":"tea"}`, "UCP-Agent", `profile="https://bot.example/x"`)
		if a.status != 422 || at(a.body, "code") != "not_a_friend" || at(a.body, "content") != "we do not know you" {
			t.Error(a)
		}
	}
	if m := tool(t, s, "https://bot.example/x", "search_catalog", `{"query":"tea"}`); m.status != 422 || at(m.body, "error", "code") != -32001. || at(m.body, "error", "data", "code") != "not_a_friend" {
		t.Error(m)
	}
	if m := tool(t, s, "https://bot.example/many", "search_catalog", `{"query":"tea"}`); m.status != 429 || at(m.body, "error", "code") != -32000. || m.header.Get("Retry-After") != "7" {
		t.Error(m)
	}
	if refused != 4 {
		t.Error(refused)
	}
}

func TestHintsOfAnOperation(t *testing.T) {
	no := false
	s, _ := town(t, func(o *ucp.Options) {
		op := ucp.Operation{Capability: ucp.Search, Method: "POST", Describe: func(spec.Voice) ucp.Description { return ucp.Description{Title: "New cart"} },
			Do: func(context.Context, *ucp.Call) (map[string]any, error) { return nil, nil }}
		silent := op
		silent.Tool, silent.Path = "silent", "/silent"
		op.Tool, op.Path, op.Destructive, op.OpenWorld, op.Idempotent = "new_cart", "/new", &no, &no, true
		o.Operations = []ucp.Operation{op, silent}
	})
	a := send(t, s, "/ucp/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	l, _ := at(a.body, "result", "tools").([]any)
	for _, x := range l {
		hints, _ := at(x, "annotations").(obj)
		_, said := hints["destructiveHint"]
		switch at(x, "name") {
		case "new_cart":
			if at(x, "title") != "New cart" || hints["destructiveHint"] != false || hints["openWorldHint"] != false || hints["idempotentHint"] != true || hints["readOnlyHint"] != false {
				t.Error(x)
			}
		case "silent":
			if said || hints["openWorldHint"] != nil {
				t.Error(x)
			}
		}
	}
	if len(l) != 5 {
		t.Error(a.body)
	}
}

func TestItemID(t *testing.T) {
	for id, want := range map[string][2]string{"https://a.example/p": {"https://a.example/p", ""}, "https://a.example/p#variant=any": {"https://a.example/p", ""}, "https://a.example/p#variant=a%20b": {"https://a.example/p", "a b"}} {
		if p, v, ok := ucp.ItemID(id); !ok || p != want[0] || v != want[1] {
			t.Error(id, p, v, ok)
		}
	}
	for _, id := range []string{"", "x", "http://a.example/p", "https://a.example/p#variant=%zz"} {
		if _, _, ok := ucp.ItemID(id); ok {
			t.Error(id)
		}
	}
}

// A shop that is also learned has the search of its definition when there is nobody to learn it.
func TestAShopWithASearchOfItsOwnNeedsNoLearner(t *testing.T) {
	e, err := engine.New(engine.WithSender(&web{pages: map[string]string{"https://teas.example/s?q=tea": `[{"name":"Sencha","url":"https://teas.example/p/1","price":"180","stock":true}]`}}))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON([]byte(strings.Replace(teas, `"category":"food"`, `"category":"food","example":"tea"`, 1))); err != nil {
		t.Fatal(err, fields(err))
	}
	found, err := ucp.FromEngine(e).Search(t.Context(), ucp.Query{Text: "tea"})
	if err != nil || len(found.Items) != 1 || len(found.Silent) != 0 {
		t.Error(found, err)
	}
}
