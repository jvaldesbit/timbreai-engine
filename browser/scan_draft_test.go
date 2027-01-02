package browser_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/chromedp/chromedp"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/browser"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/scan"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// gardens are the rows of an invented site, each one with a name of its own.
func gardens(word, city string, skip, n int) []map[string]any {
	out := []map[string]any{}
	for i, name := range strings.Fields("Amber Birch Cedar Dune Ember Fjord Grove Heron Islet Juniper Kelp Lagoon Maple Nectar Orchid Pebble Quartz River Sable Tulip Umber Violet Willow Zephyr") {
		at := []string{"lima", "quito", "cuenca"}[i%3]
		if (city == "" || city == at) && strings.Contains(strings.ToLower(name), strings.ToLower(word)) {
			out = append(out, map[string]any{"id": i + 1, "name": name + " garden", "city": at, "link": "/g/" + strings.ToLower(name), "price": 1010 + 37*i})
		}
	}
	return out[min(skip, len(out)):min(skip+n, len(out))]
}

func number(s string, or int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return or
}

func send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// drafted explores an invented page in a browser, writes its draft and puts it in an engine that reads the same site without a
// browser.
func drafted(t *testing.T, h func(w http.ResponseWriter, r *http.Request, body string)) (*scan.Draft, *engine.Engine, func() []string) {
	t.Helper()
	path := os.Getenv("BROWSER_PATH")
	if path == "" {
		t.Skip("BROWSER_PATH is not set")
	}
	var mu sync.Mutex
	asked := []string{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		asked = append(asked, r.Method+" "+r.URL.RequestURI()+" "+string(raw))
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		h(w, r, string(raw))
	}))
	t.Cleanup(srv.Close)
	dial := func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	proxy := browser.NewProxy()
	proxy.Dial = dial
	x, err := browser.Learner{Proxy: proxy}.Explore(t.Context(), path, "https://shop.test/", chromedp.IgnoreCertErrors, chromedp.NoSandbox)
	if err != nil {
		t.Fatal(err)
	}
	p, err := scan.Explored(x)
	if err != nil {
		t.Fatal(err)
	}
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // a fake site
	tr.DialContext = dial
	e, err := engine.New(engine.WithSender(&fetch.Client{HTTP: &http.Client{Transport: tr}}))
	if err != nil {
		t.Fatal(err)
	}
	all := func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(asked) }
	before := len(all())
	d, err := p.Propose(e)
	if err != nil {
		raw, _ := json.MarshalIndent(x.Data, "", " ")
		t.Fatalf("%v\n%v\n%s", err, p.Notes, raw)
	}
	if len(all()) != before || len(e.Sites()) != 0 {
		t.Error("a proposal asked the site or was put to use")
	}
	raw, _ := json.MarshalIndent(d, "", " ")
	if testing.Verbose() {
		t.Logf("%s", raw)
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("%s", raw)
		}
	})
	raw, _ = json.Marshal(d.Definition)
	again, err := spec.ParseDefinition(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Check(again); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Try(t.Context(), again); err != nil {
		t.Fatal(err)
	}
	if err := e.Add(again); err != nil {
		t.Fatal(err)
	}
	return d, e, all
}

// titles are the ones that a tool gives.
func titles(t *testing.T, e *engine.Engine, tool, list string, in map[string]string) string {
	t.Helper()
	res, err := e.Use(t.Context(), "shop.test", tool, in)
	if err != nil {
		t.Fatalf("%s %v: %v", tool, in, err)
	}
	raw, _ := json.Marshal(res.Data[list])
	var rows []map[string]any
	_ = json.Unmarshal(raw, &rows)
	out := []string{}
	for _, r := range rows {
		out = append(out, fmt.Sprint(r["title"]))
	}
	return strings.Join(out, ", ")
}

// shown are the names of the rows that the page would show.
func shown(word, city string, skip, n int) string {
	out := []string{}
	for _, g := range gardens(word, city, skip, n) {
		out = append(out, g["name"].(string))
	}
	return strings.Join(out, ", ")
}

const gardenPage = `<html><head><title>Gardens - Shop</title></head><main><h1>Gardens</h1>
<form onsubmit="event.preventDefault();Object.assign(state,{q:this.q.value,page:1});load()"><input type="search" name="q" placeholder="Search"></form>
<label>City <select id="city" onchange="Object.assign(state,{city:this.value,page:1});load()"><option value="">All</option><option value="lima">Lima</option><option value="quito">Quito</option><option value="cuenca">Cuenca</option></select></label>
<div id="list"></div><div><button onclick="go(1)">1</button><button onclick="go(2)">2</button><button onclick="go(3)">3</button></div></main>
<script>const state={page:1,city:'',q:''},list=document.querySelector('#list');
const show=items=>{list.innerHTML=items.map(s=>'<div><h3>'+s.name+'</h3><span>'+s.city.toUpperCase()+'</span> <b>$ '+s.price+'</b></div>').join('')};
const go=n=>{state.page=n;load()};%s;load()</script>`

// A page that loads empty and asks its own API, with a search box, pages and a list to choose from.
func TestDraftOfAPageWithBrowser(t *testing.T) {
	t.Parallel()
	d, e, all := drafted(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		if r.URL.Path != "/api/gardens" {
			fmt.Fprintf(w, gardenPage, `const load=async()=>show((await(await fetch('/api/gardens?'+new URLSearchParams({page:state.page,size:5,city:state.city,q:state.q,session_id:'s3cr3t'+Math.random(),_:Date.now()}),{headers:{'x-shop-key':'h1dden'}})).json()).data.items)`)
			return
		}
		q := r.URL.Query()
		send(w, map[string]any{"data": map[string]any{"items": gardens(q.Get("q"), q.Get("city"), (number(q.Get("page"), 1)-1)*5, number(q.Get("size"), 5))}})
	})
	before := len(all())
	for _, c := range []struct {
		in         map[string]string
		word, city string
		skip       int
	}{
		{nil, "", "", 0}, {map[string]string{"page": "3"}, "", "", 10}, {map[string]string{"choice": "Cuenca", "page": "2"}, "", "cuenca", 5},
		{map[string]string{"query": "er", "choice": "quito"}, "er", "quito", 0}, {map[string]string{"query": "be"}, "be", "", 0},
	} {
		if got, want := titles(t, e, "browse_records", "records", c.in), shown(c.word, c.city, c.skip, 5); got != want || want == "" {
			t.Errorf("%v: %q, not %q", c.in, got, want)
		}
	}
	if got, want := titles(t, e, "search_site", "items", map[string]string{"query": "be"}), shown("be", "", 0, 5); got != want {
		t.Errorf("search: %q, not %q", got, want)
	}
	for _, a := range all()[before:] {
		if strings.Contains(a, "session_id") || strings.Contains(a, "_=") {
			t.Error("it sends what was of one visit:", a)
		}
	}
	raw, _ := json.Marshal(d)
	for _, no := range []string{"s3cr3t", "h1dden"} {
		if strings.Contains(string(raw), no) {
			t.Error("the draft tells", no)
		}
	}
	said := strings.Join(d.Guesses, "\n")
	for _, want := range []string{"query.session_id", "query._", "x-shop-key", "listed.page", "listed.choice", "listed.query", "query.city"} {
		if !strings.Contains(said, want) {
			t.Errorf("no guess says %s:\n%s", want, said)
		}
	}
	if o := d.Definition.Inputs["browse_records"]["choice"].Options; len(o) != 3 || o[0] != (spec.Option{Value: "lima", Label: "Lima"}) {
		t.Error(o)
	}
}

// The same with a POST of GraphQL, where what is not used is not sent, and pages told by how many go before.
func TestDraftOfPostsWithBrowser(t *testing.T) {
	t.Parallel()
	_, e, _ := drafted(t, func(w http.ResponseWriter, r *http.Request, body string) {
		if r.URL.Path != "/graphql" {
			fmt.Fprintf(w, gardenPage, `const load=async()=>show((await(await fetch('/graphql',{method:'POST',headers:{'content-type':'application/json'},body:JSON.stringify({operationName:'List',query:'query List($skip: Int, $where: Where) { gardens(skip: $skip, where: $where) { id name city link price } }',variables:{skip:(state.page-1)*5,where:{text:state.q||undefined,city:state.city||undefined}}})})).json()).data.gardens)`)
			return
		}
		var ask struct {
			Query     string
			Variables struct {
				Skip  *int
				Where struct{ Text, City *string }
			}
		}
		if json.Unmarshal([]byte(body), &ask) != nil || ask.Query == "" || ask.Variables.Skip == nil || ask.Variables.Where.Text != nil && *ask.Variables.Where.Text == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		text, city := "", ""
		if x := ask.Variables.Where; x.Text != nil {
			text = *x.Text
		}
		if x := ask.Variables.Where; x.City != nil {
			city = *x.City
		}
		send(w, map[string]any{"data": map[string]any{"gardens": gardens(text, city, *ask.Variables.Skip, 5)}})
	})
	for _, c := range []struct {
		in         map[string]string
		word, city string
		skip       int
	}{
		{nil, "", "", 0}, {map[string]string{"page": "2"}, "", "", 5}, {map[string]string{"choice": "lima"}, "", "lima", 0},
		{map[string]string{"query": "er", "choice": "quito"}, "er", "quito", 0}, {map[string]string{"query": "le"}, "le", "", 0},
	} {
		if got, want := titles(t, e, "browse_records", "records", c.in), shown(c.word, c.city, c.skip, 5); got != want || want == "" {
			t.Errorf("%v: %q, not %q", c.in, got, want)
		}
	}
}

// A site that says no in the middle gives an error, and who gets it leaves it alone.
func TestNoDraftOfASiteThatRefusesWithBrowser(t *testing.T) {
	t.Parallel()
	path := os.Getenv("BROWSER_PATH")
	if path == "" {
		t.Skip("BROWSER_PATH is not set")
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	t.Cleanup(srv.Close)
	proxy := browser.NewProxy()
	proxy.Dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	x, err := browser.Learner{Proxy: proxy}.Explore(t.Context(), path, "https://shop.test/", chromedp.IgnoreCertErrors, chromedp.NoSandbox)
	if !errors.Is(err, browser.ErrRefused) {
		t.Fatal(err)
	}
	if _, err := scan.Explored(x); err == nil {
		t.Error("a page that did not open was read")
	}
}
