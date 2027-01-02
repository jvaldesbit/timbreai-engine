package scan_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/internal/charset"
	"github.com/jvaldesbit/timbreai-engine/scan"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// site is a made-up one, served from this machine under the name of the address that was asked.
type site struct {
	t     *testing.T
	srv   *httptest.Server
	asked int
}

func serve(t *testing.T, pages map[string]string) *site {
	t.Helper()
	s := &site{t: t}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[r.URL.RequestURI()]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if body == "no" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *site) Get(ctx context.Context, address string) (*fetch.Response, error) {
	s.asked++
	at, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	c := fetch.Client{HTTP: s.srv.Client()}
	res, err := c.Get(ctx, s.srv.URL+at.RequestURI())
	if err != nil {
		return nil, err
	}
	res.URL = at
	return res, nil
}

func (s *site) Send(ctx context.Context, r fetch.Request, _ http.CookieJar) (*fetch.Response, error) {
	return s.Get(ctx, r.URL)
}

func schema(t *testing.T) *jsonschema.Resolved {
	t.Helper()
	raw, err := os.ReadFile("../schemas/definition.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	out, err := s.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// proposed scans a page, checks the draft the way timbre check and an editor do, and puts it in an engine that reads the
// same made-up site. It gives the answer of a tool.
func proposed(t *testing.T, s *site, address, tool string, in map[string]string) (*scan.Page, *scan.Draft, map[string]any) {
	t.Helper()
	p, err := scan.Site(t.Context(), s, address)
	if err != nil {
		t.Fatal(err)
	}
	if s.asked != 1 {
		t.Errorf("a scan asked %d times", s.asked)
	}
	e, err := engine.New(engine.WithSender(s))
	if err != nil {
		t.Fatal(err)
	}
	d, err := p.Propose(e)
	if err != nil {
		t.Fatalf("%v\nfound: %+v", err, p.Found)
	}
	if s.asked != 1 || len(e.Sites()) != 0 {
		t.Error("a proposal asked the site or was put to use")
	}
	raw, err := json.MarshalIndent(d.Definition, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	written, err := spec.ParseDefinition(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Check(written); err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	var plain any
	if err := json.Unmarshal(raw, &plain); err != nil {
		t.Fatal(err)
	}
	if err := schema(t).Validate(plain); err != nil {
		t.Fatalf("schema: %v\n%s", err, raw)
	}
	if len(d.Guesses) < 5 || !strings.Contains(d.Definition.Note, "Nobody has reviewed") {
		t.Error("the draft does not say what it guessed")
	}
	if _, err := e.Try(t.Context(), written); err != nil {
		t.Fatalf("try: %v\n%s", err, raw)
	}
	if err := e.Add(written); err != nil {
		t.Fatal(err)
	}
	res, err := e.Use(t.Context(), written.Site, tool, in)
	if err != nil {
		t.Fatalf("%s: %v\n%s", tool, err, raw)
	}
	raw, _ = json.Marshal(res.Data)
	var data map[string]any
	_ = json.Unmarshal(raw, &data)
	return p, d, data
}

func rowsOf(t *testing.T, data map[string]any, key string, n int) []map[string]any {
	t.Helper()
	all, _ := data[key].([]any)
	if len(all) != n {
		t.Fatalf("%d rows, not %d: %v", len(all), n, data)
	}
	out := make([]map[string]any, n)
	for i, x := range all {
		out[i] = x.(map[string]any)
	}
	return out
}

func is(t *testing.T, row map[string]any, want map[string]any) {
	t.Helper()
	for k, v := range want {
		if !reflect.DeepEqual(row[k], v) {
			t.Errorf("%s is %#v, not %#v", k, row[k], v)
		}
	}
}

func TestLinkedDataOfASearch(t *testing.T) {
	t.Parallel()
	s := serve(t, map[string]string{"/find?s=lamp&page=1&utm_source=x": `<html><head><title>Lamp - Lumen</title><meta property="og:site_name" content="Lumen">
<script type="application/ld+json">{"@context":"https://schema.org","@graph":[{"@type":"BreadcrumbList","itemListElement":[{"@type":"ListItem","name":"Home"}]},
{"@type":"ItemList","itemListElement":[
{"@type":"ListItem","position":1,"item":{"@type":"Product","name":"Desk lamp","url":"https://www.lumen.example/p/desk","image":["https://img.example/1.jpg"],"offers":{"@type":"Offer","price":"19.90","priceCurrency":"EUR","availability":"https://schema.org/InStock"}}},
{"@type":"ListItem","position":2,"item":{"@type":"Product","name":"Floor lamp","url":"https://www.lumen.example/p/floor","image":["https://img.example/2.jpg"],"offers":{"@type":"Offer","price":"49","priceCurrency":"EUR","availability":"https://schema.org/OutOfStock"}}}]}]}</script></head></html>`,
		"/find?s=lamp&page=1": ""})
	// The address without what follows the visitor is the one the draft asks for.
	pages := s.srv.Config.Handler
	s.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery == "s=lamp&page=1" {
			r.URL.RawQuery += "&utm_source=x"
		}
		pages.ServeHTTP(w, r)
	})
	_, d, data := proposed(t, s, "https://www.lumen.example/find?s=lamp&page=1&utm_source=x", "search_site", map[string]string{"query": "lamp"})
	if d.Definition.Name != "Lumen" || d.Definition.Site != "lumen.example" || d.Definition.Address != "www.lumen.example" {
		t.Errorf("listing: %+v", d.Definition)
	}
	if u := d.Definition.Reads["found"][0].Request.URL; u != "https://www.lumen.example/find?s={escape(query)}&page=1" {
		t.Error("address:", u)
	}
	rows := rowsOf(t, data, "items", 2)
	is(t, rows[0], map[string]any{"title": "Desk lamp", "url": "https://www.lumen.example/p/desk", "price": "19.9", "currency": "EUR", "available": true, "image": "https://img.example/1.jpg"})
	is(t, rows[1], map[string]any{"title": "Floor lamp", "available": false})
}

func TestLinkedDataOfOneThing(t *testing.T) {
	t.Parallel()
	s := serve(t, map[string]string{"/p/desk/": `<script type="application/ld+json">
<!-- {"@type":["Product"],"name":"Desk lamp","sku":"D1","description":"Warm
light","brand":{"@type":"Brand","name":"Lumen"},"offers":[{"@type":"Offer","price":19.9,"availability":"InStock"}]} -->
</script>`})
	_, _, data := proposed(t, s, "lumen.example/p/desk/", "get_product", map[string]string{"product": "https://lumen.example/p/desk/"})
	one := data["product"].(map[string]any)
	is(t, one, map[string]any{"name": "Desk lamp", "brand": "Lumen", "description": "Warm light"})
	is(t, one["variants"].([]any)[0].(map[string]any), map[string]any{"id": "D1", "price": "19.9", "available": true})
}

func TestMicrodata(t *testing.T) {
	t.Parallel()
	s := serve(t, map[string]string{"/offices": `<div itemscope itemtype="https://schema.org/ProfessionalService"><h2 itemprop="name">North office</h2>
<p itemprop="address" itemscope itemtype="https://schema.org/PostalAddress"><span itemprop="streetAddress">1 First St</span>, <span itemprop="addressLocality">Springfield</span></p>
<meta itemprop="openingHours" content="Mo-Fr 08:00-17:00"><meta itemprop="openingHours" content="Sa 08:00-12:00"><a itemprop="url" href="/offices/north">See</a><a itemprop="telephone" href="tel:1">555 0001</a></div>
<div itemscope itemtype="https://schema.org/ProfessionalService"><h2 itemprop="name">South office</h2>
<p itemprop="address" itemscope itemtype="https://schema.org/PostalAddress"><span itemprop="streetAddress">2 Second St</span>, <span itemprop="addressLocality">Shelbyville</span></p>
<meta itemprop="openingHours" content="Mo-Fr 08:00-17:00"><meta itemprop="openingHours" content="Sa 09:00-12:00"><a itemprop="url" href="/offices/south">See</a></div>`})
	_, _, data := proposed(t, s, "https://bureau.example/offices", "find_offices", map[string]string{"area": "Shelbyville"})
	is(t, rowsOf(t, data, "offices", 1)[0], map[string]any{"name": "South office", "address": "2 Second St Shelbyville", "area": "Shelbyville",
		"hours": "Mo-Fr 08:00-17:00, Sa 09:00-12:00", "url": "https://bureau.example/offices/south"})
}

const table = `<h2>Bridges</h2><table><thead><tr><th rowspan="2">Bridge</th><th colspan="2">Size</th><th rowspan="2">Built</th></tr><tr><th>Length</th><th>Width</th></tr></thead>
<tbody><tr><td><a href="/bridge/1">Old bridge</a></td><td>120</td><td>8</td><td rowspan="2">1901</td></tr>
<tr><td><a href="/bridge/2">New bridge</a></td><td>300</td><td></td></tr>
<tr><td colspan="4">In the south</td></tr>
<tr><td><a href="/bridge/3">It's "long"</a></td><td>450</td><td>12</td><td>1977</td></tr></tbody></table>`

func TestTable(t *testing.T) {
	t.Parallel()
	s := serve(t, map[string]string{"/bridges": `<table><tr><td>Menu</td><td><table><tr><td>a</td></tr></table></td></tr></table>` + table})
	p, _, data := proposed(t, s, "https://roads.example/bridges", "find_records", map[string]string{"query": ""})
	if f := p.Found[0]; f.Title != "Bridges" || f.Count != 3 || f.Fields[0].Name != "Bridge" || f.Fields[2].Name != "Size Length" {
		t.Errorf("found: %+v", f)
	}
	rows := rowsOf(t, data, "records", 3)
	is(t, rows[1], map[string]any{"title": "New bridge", "url": "https://roads.example/bridge/2", "details": []any{
		map[string]any{"name": "Size Length", "value": "300"}, map[string]any{"name": "Built", "value": "1901"}}})
	is(t, rows[2], map[string]any{"title": `It's "long"`})
}

func TestEmbeddedJSON(t *testing.T) {
	t.Parallel()
	const list = `[{"id":1,"name":"Blue mug","path":"/p/blue","price":{"value":"$ 12.500","old":null}},{"id":2,"name":"Red mug","path":"/p/red","price":{"value":"$ 9.900"}},{"id":3,"name":"Green mug","path":"/p/green","price":{"value":"$ 1.200.000"}}]`
	quoted, _ := json.Marshal(`{"shop":{"in":` + list + `}}`)
	pushed, _ := json.Marshal(`4:["$","div",null,{"goods":` + list + `}]`)
	for name, c := range map[string]struct{ page, format, key string }{
		"a script with an id":     {`<script id="__DATA__" type="application/json">{"props":{"goods-list":` + list + `}}</script>`, "script", "__DATA__"},
		"a script without one":    {`<script type="application/json" data-goods>{"goods":` + list + `}</script><script type="application/json" data-other>{}</script>`, "script", "script[data-goods]"},
		"a variable":              {`<script>var a={b:1};window.__STATE__ = {"goods":` + list + `};next()</script>`, "state", "__STATE__"},
		"a variable with a text":  {`<script>window["app.state"]=JSON.parse(` + string(quoted) + `)</script>`, "state", "app.state"},
		"what a framework pushes": {`<script>self.__next_f.push([1,` + string(pushed) + `])</script>`, "next", "goods"},
		"an object by id":         {`<script id="d" type="application/json">{"byId":{"a":{"name":"Blue mug","path":"/p/blue","price":"$ 12.500"},"b":{"name":"Red mug","path":"/p/red","price":"$ 9.900"},"c":{"name":"Green mug","path":"/p/green","price":"$ 1.200.000"}}}</script>`, "script", "d"},
		"lists inside a list":     {`<script id="d" type="application/json">{"blocks":[{"kind":"banner"},{"kind":"goods","of":{"items":` + list + `}}]}</script>`, "script", "d"},
	} {
		t.Run(name, func(t *testing.T) {
			_, d, data := proposed(t, serve(t, map[string]string{"/c/mugs": c.page}), "https://mugs.example/c/mugs", "browse_category", map[string]string{"category": "mugs"})
			if r := d.Definition.Reads["goods"][0].Request; r.Format != c.format || r.Key != c.key || r.URL != "https://mugs.example/c/{category}" {
				t.Errorf("request: %+v", r)
			}
			rows := rowsOf(t, data, "items", 3)
			is(t, rows[0], map[string]any{"title": "Blue mug", "price": "12500", "url": "https://mugs.example/p/blue"})
			is(t, rows[2], map[string]any{"price": "1200000"})
		})
	}
}

func TestDataByItself(t *testing.T) {
	t.Parallel()
	_, _, data := proposed(t, serve(t, map[string]string{"/api/talks": `{"talks":[{"title":"Bees","room":"A","when":"2026-05-01T10:00:00Z"},{"title":"Ants","room":"B","when":"2026-05-01T11:00:00Z"}]}`}),
		"https://talks.example/api/talks", "find_records", map[string]string{"query": "ants"})
	is(t, rowsOf(t, data, "records", 1)[0], map[string]any{"title": "Ants"})
}

func TestPricesAsPeopleWriteThem(t *testing.T) {
	t.Parallel()
	for _, c := range [][3]string{
		{"$ 1.234,50", "€ 20,00", "1234.5"}, {"1,234.50 USD", "20.00 USD", "1234.5"}, {"COP 12.900", "COP 1.100.000", "12900"},
		{"R$ 9,90", "R$ 10,00", "9.9"}, {"$1,200", "$950", "1200"}, {"£5", "£6", "5"}, {"1 299,50 kr", "99,00 kr", "1299.5"}, {"CHF 1'200.50", "CHF 80.00", "1200.5"}, {"12\u202f500 €", "900 €", "12500"},
	} {
		page := `<table><tr><th>Product</th><th>Price</th></tr><tr><td>One thing</td><td>` + c[0] + `</td></tr><tr><td>Another</td><td>` + c[1] + `</td></tr></table>`
		_, _, data := proposed(t, serve(t, map[string]string{"/": page}), "https://prices.example", "browse_category", map[string]string{"category": "home"})
		if got := rowsOf(t, data, "items", 2)[0]["price"]; got != c[2] {
			t.Errorf("%s was read as %v", c[0], got)
		}
	}
}

// The figures of a site are read its own way in any country, and the country decides the ones that say nothing.
func TestAnAddressInAnotherScript(t *testing.T) {
	t.Parallel()
	page := `<title>カップ</title><table><tr><th>Product</th><th>Price</th></tr><tr><td>赤いカップ</td><td>900</td></tr><tr><td>青いカップ</td><td>800</td></tr></table>`
	at := "/c/%E3%82%AB%E3%83%83%E3%83%97"
	_, d, data := proposed(t, serve(t, map[string]string{at: page}), "https://mugs.example"+at, "browse_category", map[string]string{"category": "カップ"})
	if got := d.Definition.Reads["goods"][0].Request.URL; got != "https://mugs.example/c/{category}" || len(data["items"].([]any)) != 2 {
		t.Error(got, data)
	}
}

func TestASearchInAnotherEncoding(t *testing.T) {
	t.Parallel()
	page := charset.Encode("shift_jis", `<html><head><meta charset="Shift_JIS"><title>カップ</title></head><table><tr><th>Product</th><th>Price</th></tr><tr><td>赤いカップ</td><td>900</td></tr><tr><td>青いカップ</td><td>800</td></tr></table>`)
	at := "/find?s=" + charset.Query("shift_jis", "カップ")
	s := serve(t, map[string]string{at: page})
	pages := s.srv.Config.Handler
	s.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html") // or the test server says that it is UTF-8
		pages.ServeHTTP(w, r)
	})
	_, d, data := proposed(t, s, "https://mugs.example"+at, "search_site", map[string]string{"query": "カップ"})
	if got := d.Definition.Reads["found"][0].Request.URL; got != "https://mugs.example/find?s={escape(query, 'shift_jis')}" || rowsOf(t, data, "items", 2)[0]["title"] != "赤いカップ" {
		t.Error(got, data)
	}
	if got := d.Definition.Tries["search_site"][0]["query"]; got != "カップ" {
		t.Errorf("it would try %q", got)
	}
}

func TestADraftIsForOneEngine(t *testing.T) {
	t.Parallel()
	page := func(a, b string) map[string]string {
		return map[string]string{"/": `<title>Rare plants</title><table><tr><th>Product</th><th>Price</th></tr><tr><td>One thing</td><td>` + a + `</td></tr><tr><td>Another</td><td>` + b + `</td></tr></table>`}
	}
	for _, c := range []struct {
		settings   spec.Settings
		a, b, want string
		category   string
	}{
		{spec.Settings{Country: "US"}, "1.234,50", "20,00", "1234.5", "services"},
		{spec.Settings{Country: "CO"}, "1,234.50", "20.00", "1234.5", "services"},
		{spec.Settings{Country: "US"}, "12.900", "8.500", "12900", "services"},
		{spec.Settings{Country: "KW"}, "12.900", "8.500", "12.9", "services"},
		{spec.Settings{Country: "MX", Categories: []string{"minerals", "plants"}}, "1", "2", "1", "plants"},
		{spec.Settings{Country: "MX", Categories: []string{"minerals"}}, "1", "2", "1", "minerals"},
	} {
		s := serve(t, page(c.a, c.b))
		e, err := engine.New(engine.WithSender(s), engine.WithSettings(c.settings))
		if err != nil {
			t.Fatal(err)
		}
		p, err := scan.Site(t.Context(), s, "https://plants.example/")
		if err != nil {
			t.Fatal(err)
		}
		d, err := p.Propose(e)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Add(d.Definition); err != nil {
			t.Fatal(err)
		}
		res, err := e.Use(t.Context(), "plants.example", "browse_category", map[string]string{"category": "home"})
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Data["items"].([]any)[0].(map[string]any)["price"]; got != c.want || d.Definition.Category != c.category {
			t.Errorf("%s in %s was read as %v, category %s", c.a, c.settings.Country, got, d.Definition.Category)
		}
	}
	// With only some toolsets, the draft uses what there is.
	s := serve(t, page("1", "2"))
	rules := spec.RuleFiles()
	rules.Toolsets = slices.DeleteFunc(slices.Clone(rules.Toolsets), func(x spec.Toolset) bool { return x.Kind != "records" })
	rules.Platforms = nil
	e, err := engine.New(engine.WithRules(rules))
	if err != nil {
		t.Fatal(err)
	}
	p, err := scan.Site(t.Context(), s, "https://plants.example/")
	if err != nil {
		t.Fatal(err)
	}
	h := scan.DefaultHints()
	h.Detector = detect.Detector{Signatures: []detect.Signature{{ID: "sys", Name: "Sys", Kind: "cms", HTML: []string{"<table"}}}, Platforms: []spec.Platform{{Name: "sys"}}}
	if p, err := h.Site(t.Context(), s, "https://plants.example/"); err != nil || len(p.Built) != 1 || !p.Built[0].Readable {
		t.Errorf("%v %+v", err, p)
	}
	if d, err := p.Propose(e); err != nil || d.Answers[0].Tool != "find_records" {
		t.Errorf("%v %+v", err, d)
	}
}

func TestAPageWithNothing(t *testing.T) {
	t.Parallel()
	s := serve(t, map[string]string{"/": `<html><title>Hello</title><p>Only words.</p><script>var x = {a: 1}; window.y = {}</script></html>`, "/no": "no",
		"/packed": `<script type="application/json" id="d">[{"data":1,"state":3},{"list":2},[4,5],{},{"name":6},{"name":7},"a","b"]</script><script type="application/json" id="e">{broken</script>`})
	e, err := engine.New()
	if err != nil {
		t.Fatal(err)
	}
	p, err := scan.Site(t.Context(), s, "https://quiet.example/")
	if err != nil || len(p.Found) != 0 {
		t.Fatalf("%v %+v", err, p)
	}
	if d, err := p.Propose(e); err != scan.ErrNothing || d != nil {
		t.Fatalf("a draft of nothing: %v %v", d, err)
	}
	if p, err = scan.Site(t.Context(), s, "https://quiet.example/packed"); err != nil || len(p.Notes) != 2 {
		t.Fatalf("it did not tell what it could not read: %v %+v", err, p)
	}
	for _, address := range []string{"https://quiet.example/no", "https://quiet.example/missing", "ftp://quiet.example/", "https://127.0.0.1/"} {
		if _, err := scan.Site(t.Context(), s, address); err == nil {
			t.Errorf("%s was read", address)
		}
	}
}

func TestTheSameAnswerEveryTime(t *testing.T) {
	t.Parallel()
	page := table + `<script id="d" type="application/json">{"a":{"z":{"t":"One","n":1},"y":{"t":"Two","n":2},"x":{"t":"Three","n":3}}}</script>`
	first := ""
	for range 10 {
		p, err := scan.Site(t.Context(), serve(t, map[string]string{"/": page}), "https://same.example/")
		if err != nil {
			t.Fatal(err)
		}
		e, _ := engine.New()
		d, err := p.Propose(e)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal([]any{p, d})
		if first == "" {
			first = string(raw)
		}
		if string(raw) != first {
			t.Fatal("two scans of a page differ")
		}
	}
}

func TestAPersonChoosesTheRows(t *testing.T) {
	t.Parallel()
	p, err := scan.Site(t.Context(), serve(t, map[string]string{"/": table + `<h2>Tolls</h2><table><tr><th>Toll</th><th>Hours</th></tr><tr><td>East gate</td><td>Day</td></tr><tr><td>West gate</td><td>Night</td></tr></table>`}), "https://roads.example/")
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(p.Found, func(r scan.Records) bool { return r.Title == "Tolls" })
	e, _ := engine.New()
	d, err := p.Propose(e, p.Found[i])
	if err != nil || d.Answers[0].Rows != 2 {
		t.Fatalf("%v %+v", err, d)
	}
}

// The names of the fields and the words of each category come from the vocabulary, in any writing.
func TestAPageInAnyLanguage(t *testing.T) {
	t.Parallel()
	for what, c := range map[string]struct{ title, columns, a, b, tool, category, field, want string }{
		"German shop":     {"Spielzeug und Spiele", "Bezeichnung|Preis", "Rote Lampe|20", "Blaue Lampe|30", "browse_category", "toys", "title", "Rote Lampe"},
		"French shop":     {"Vêtements et chaussures", "Désignation|Prix", "Robe|20", "Jupe|30", "browse_category", "fashion", "title", "Robe"},
		"Japanese shop":   {"おもちゃの店", "商品名|価格", "赤い車|20", "青い車|30", "browse_category", "toys", "title", "赤い車"},
		"Italian offices": {"Farmacia centrale", "Sede|Indirizzo|Orari", "Nord|Via Uno 1|Lun", "Sud|Via Due 2|Mar", "find_offices", "pharmacy", "address", "Via Uno 1"},
		"German offices":  {"Ihre Versicherung", "Filiale|Straße|Öffnungszeiten", "Nord|Weg 1|Mo", "Süd|Weg 2|Di", "find_offices", "insurance", "hours", "Mo"},
	} {
		row := func(cell, s string) string {
			return "<tr><" + cell + ">" + strings.ReplaceAll(s, "|", "</"+cell+"><"+cell+">") + "</" + cell + "></tr>"
		}
		page := "<title>" + c.title + "</title><table>" + row("th", c.columns) + row("td", c.a) + row("td", c.b) + "</table>"
		in := map[string]string{"category": "home"}
		key := "items"
		if c.tool == "find_offices" {
			in, key = map[string]string{"area": ""}, "offices"
		}
		_, d, data := proposed(t, serve(t, map[string]string{"/": page}), "https://words.example/", c.tool, in)
		if got := rowsOf(t, data, key, 2)[0][c.field]; got != c.want || d.Definition.Category != c.category {
			t.Errorf("%s: %v in %s", what, got, d.Definition.Category)
		}
	}
}

// A program brings its own hints and words, and the next scan does not have them.
func TestAProgramBringsItsHints(t *testing.T) {
	t.Parallel()
	const page = `<title>Mooie planten</title><table><tr><th>Naam</th><th>Kosten</th></tr><tr><td>Roos</td><td>20</td></tr><tr><td>Tulp</td><td>30</td></tr></table>`
	at, _ := url.Parse("https://words.example/")
	nl := spec.WordFile{Language: "nl", Categories: map[string][]string{"home": {"planten"}}}
	nl.Data.Fields = map[string][]string{"title": {"naam"}, "sum": {"kosten"}}
	v, err := spec.NewVocabulary(append(spec.WordFiles(), nl)...)
	if err != nil {
		t.Fatal(err)
	}
	mine := scan.DefaultHints()
	for i, h := range mine.Hints {
		for j, f := range h.Fields {
			if h.Read == "goods" && f.Name == "price" {
				mine.Hints[i].Fields = slices.Clone(h.Fields)
				mine.Hints[i].Fields[j].Called = "sum"
			}
		}
	}
	e, err := engine.New(engine.WithSettings(spec.Settings{Vocabulary: v}))
	if err != nil {
		t.Fatal(err)
	}
	p, err := mine.Read(at, nil, []byte(page))
	if err != nil {
		t.Fatal(err)
	}
	d, err := p.Propose(e)
	if err != nil || d.Definition.Reads["goods"] == nil || d.Definition.Category != "home" {
		t.Fatalf("%v %+v", err, d)
	}
	if p, err = scan.Read(at, nil, []byte(page)); err != nil {
		t.Fatal(err)
	}
	other, err := engine.New()
	if err != nil {
		t.Fatal(err)
	}
	if d, err = p.Propose(other); err != nil || d.Definition.Reads["goods"] != nil || d.Definition.Category != "services" {
		t.Fatalf("%v %+v", err, d)
	}
}

// What a trade calls its fields goes in hints.json, which is data.
func TestTheScanNamesNoTrade(t *testing.T) {
	t.Parallel()
	names := []string{"cinema", "movie", "ticket", "hotel", "restaurant", "shipment", "product", "price list", "office"}
	for _, set := range spec.ToolsetFiles() {
		names = append(names, set.Kind)
		for _, p := range set.Tools {
			names = append(names, p.Name)
		}
	}
	bad := regexp.MustCompile(`"(` + strings.Join(names, "|") + `)"`)
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if m := bad.Find(raw); m != nil && !strings.HasSuffix(f, "_test.go") {
			t.Errorf("%s names %s", f, m)
		}
	}
}

// The person who reviews a draft reads it in the language of the engine.
func TestADraftIsExplainedInTheLanguageOfTheEngine(t *testing.T) {
	t.Parallel()
	s := serve(t, map[string]string{"/rows": `<table><tr><th>Name</th><th>Town</th></tr><tr><td>Ana</td><td>Rome</td></tr><tr><td>Luis</td><td>Oslo</td></tr><tr><td>Eva</td><td>Lima</td></tr></table>`})
	p, err := scan.Site(t.Context(), s, "https://www.lumen.example/rows")
	if err != nil {
		t.Fatal(err)
	}
	for lang, want := range map[string][2]string{"es": {"Nadie lo ha revisado", "se toma de 3 filas"}, "pt": {"Ninguém o revisou", "é tirado de 3 linhas"}, "en": {"Nobody has reviewed", "taken from 3 rows"}} {
		e, err := engine.New(engine.WithSettings(spec.Settings{Language: lang}))
		if err != nil {
			t.Fatal(err)
		}
		d, err := p.Propose(e)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(d.Definition.Note, want[0]) || !strings.Contains(strings.Join(d.Guesses, "\n"), want[1]) {
			t.Errorf("%s: %s %q", lang, d.Definition.Note, d.Guesses)
		}
	}
}
