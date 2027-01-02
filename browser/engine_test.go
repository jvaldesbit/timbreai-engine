package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

var stock = []string{"Morral negro de cuero", "Morral azul de lona", "Morral infantil", "Camisa negra de lino", "Camisa azul manga larga", "Camisa blanca", "Zapato de cuero", "Zapato deportivo azul"}

func find(word string) []map[string]any {
	out := []map[string]any{}
	for _, s := range stock {
		if word != "" && strings.Contains(spec.Fold(s), stem(word)) {
			out = append(out, map[string]any{"productName": s, "link": "/" + strings.ReplaceAll(s, " ", "-") + "/p", "priceRange": map[string]any{
				"listPrice": map[string]any{"lowPrice": 99000}, "sellingPrice": map[string]any{"lowPrice": 45000}},
				"payments": []any{map[string]any{"name": "American Express", "price": 1}, map[string]any{"name": "Visa Credito", "price": 1}, map[string]any{"name": "Mastercard Oro", "price": 1}, map[string]any{"name": "Diners Club", "price": 1}}})
		}
	}
	return out
}

// shop serves a fake site under any name; client reaches it for every host.
func shop(t *testing.T, h http.HandlerFunc) (*httptest.Server, *fetch.Client) {
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	c := srv.Client()
	tr := c.Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // a fake site
	tr.DialContext = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	return srv, &fetch.Client{HTTP: &http.Client{Transport: tr}}
}

// parallel is for the tests that make engines, which take a processor each. When there is a browser they go one by one: the
// tests that drive it have time limits, and would wait for a processor.
func parallel(t *testing.T) {
	t.Helper()
	if os.Getenv("BROWSER_PATH") == "" {
		t.Parallel()
	}
}

// knows makes an engine learn the shop of the test, which takes its home page and nothing else. From then on what is asked is of
// each call, and many calls can share the engine, which is slow to make.
func knows(t *testing.T, e *engine.Engine, asked *[]string) {
	t.Helper()
	if _, err := e.Tools(t.Context(), "shop.test"); err != nil || len(*asked) != 1 {
		t.Fatal("to know a shop is one request:", *asked, err)
	}
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

const menu = `<a href="/morrales">Morrales</a><a href="/camisas">Camisas</a><a href="/zapatos">Zapatos</a>`

func TestShortcut(t *testing.T) {
	_, c := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/io/") {
			reply(w, map[string]any{"products": find(r.URL.Query().Get("query"))})
			return
		}
		fmt.Fprint(w, `<link href="https://shop.vtexassets.com/x.css">`+menu)
	})
	l := Learner{Fetch: c}
	o, err := l.Shortcut(t.Context(), "https://www.shop.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	first := o.Sample[0]
	if first.Price != "45000" || !strings.HasPrefix(first.URL, "https://www.shop.test/") || strings.Contains(first.Title, "Express") {
		t.Errorf("%+v", first)
	}
	e := New("", "")
	e.learner = l
	res, err := e.Search(t.Context(), "shop.test", o.Recipe, "camisa")
	if err != nil || len(res.Items) != 3 {
		t.Error(res, err)
	}
	if res, err = e.Search(t.Context(), "shop.test", o.Recipe, "helicoptero"); err != nil || len(res.Items) != 0 {
		t.Error("a word with no results is not a failure:", res, err)
	}
}

// A page that answers the same to everything must never pass for a search.
func TestShortcutRefusesPagesThatIgnoreTheQuestion(t *testing.T) {
	_, c := shop(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<form action="/s"><input type="search" name="q"></form><main>`)
		for _, s := range stock {
			fmt.Fprintf(w, `<a href="/producto/%s">%s</a>`, url.PathEscape(s), s)
		}
	})
	if o, err := (&Learner{Fetch: c}).Shortcut(t.Context(), "https://shop.test", []string{"morral", "camisa", "azul"}); err == nil {
		t.Error("accepted", o.Recipe)
	}
}

func TestSearchNoticesTheSiteChanged(t *testing.T) {
	var mode atomic.Int32
	_, c := shop(t, func(w http.ResponseWriter, r *http.Request) {
		switch mode.Load() {
		case 1:
			reply(w, map[string]any{"message": "moved"}) // 200, and useless
		case 2:
			w.WriteHeader(http.StatusTooManyRequests)
		case 3:
			w.WriteHeader(http.StatusGone)
		default:
			reply(w, find(r.URL.Query().Get("q")))
		}
	})
	e := New("", "")
	e.learner.Fetch = c
	r := spec.Recipe{Site: "https://shop.test", Probe: "morral", Search: Step{Method: "GET", URL: "https://api.shop.test/find?q={query}"}}
	for i, want := range []error{nil, spec.ErrSiteChanged, spec.ErrActionFailed, spec.ErrSiteChanged} {
		mode.Store(int32(i))
		if _, err := e.Search(t.Context(), "shop.test", r, "camisa"); !errors.Is(err, want) && err != want {
			t.Error(i, err)
		}
	}
}

func TestRecipeStaysOnTheSite(t *testing.T) {
	ok := spec.Recipe{Site: "https://shop.test", Probe: "x", Search: Step{Method: "GET", URL: "https://www.shop.test/s?q={query}"}}
	if err := ok.Check("shop.test"); err != nil {
		t.Error(err)
	}
	for _, s := range []Step{
		{Method: "POST", URL: "https://victim.test/send?q={query}"}, {Method: "GET", URL: "http://shop.test/?q={query}"},
		{Method: "DELETE", URL: "https://shop.test/?q={query}"}, {Method: "GET", URL: "https://{query}.shop.test/"},
		{Method: "GET", URL: "https://shop.test@victim.test/?q={query}"}, {Method: "GET", URL: "https://shop.test/?q=fixed"},
		{Method: "GET", URL: "https://evilalgolia.net/?q={query}"}, {Method: "GET", URL: "https://shop.other/?q={query}"},
	} {
		r := ok
		r.Search = s
		if r.Check("shop.test") == nil {
			t.Error("accepted", s.URL)
		}
	}
	r := ok
	r.Search.URL = "https://abc-dsn.algolia.net/1/indexes?q={query}"
	if err := r.Check("shop.test"); err != nil {
		t.Error(err)
	}
}

func TestWordsAreEscapedWhereTheyGo(t *testing.T) {
	for _, c := range []struct{ step, want Step }{
		{Step{URL: "https://a.test/s/{query}?q={query}"}, Step{URL: `https://a.test/s/a%22%20&b?q=a%22+%26b`}},
		{Step{Body: `{"q":"{query}"}`}, Step{Body: `{"q":"a\" \u0026b"}`}},
		{Step{Body: `q={query}&n=1`}, Step{Body: `q=a%22+%26b&n=1`}},
	} {
		got, _ := with(c.step, `a" &b`)
		if got.URL != c.want.URL || string(got.Body) != c.want.Body {
			t.Errorf("%s %s", got.URL, got.Body)
		}
	}
}

func TestProxy(t *testing.T) {
	p := NewProxy()
	srv := httptest.NewServer(p)
	defer srv.Close()
	at, _ := url.Parse(srv.URL)
	c := http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(at)}}
	for range 2 { // closed, then open: never to a private address
		if res, err := c.Get("https://127.0.0.1:443/"); err == nil {
			res.Body.Close()
			t.Error("reached a private address")
		}
		p.open.Add(1)
	}
	if res, err := c.Get("http://example.com/"); err != nil || res.StatusCode != http.StatusForbidden {
		t.Error("plain http went through", err)
	}
}

// With a real browser: a page built by JavaScript, whose API wants an anonymous session.
func TestLearnWithBrowser(t *testing.T) {
	path := os.Getenv("BROWSER_PATH")
	if path == "" {
		t.Skip("BROWSER_PATH is not set")
	}
	srv, c := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.UserAgent(), "timbreai-engine") {
			t.Error("anonymous visit:", r.UserAgent())
		}
		switch r.URL.Path {
		case "/session":
			http.SetCookie(w, &http.Cookie{Name: "guest", Value: "1", Path: "/"})
			reply(w, "ok")
		case "/api/search":
			if _, err := r.Cookie("guest"); err != nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			raw, _ := io.ReadAll(r.Body)
			var in struct{ Term string }
			_ = json.Unmarshal(raw, &in)
			reply(w, map[string]any{"hits": find(in.Term)})
		default:
			fmt.Fprint(w, menu+`<div id=app></div><script>fetch('/session').then(()=>setTimeout(()=>{app.innerHTML='<input placeholder="Buscar productos">';
const i=app.firstChild;i.addEventListener('keydown',e=>{if(e.key==='Enter')fetch('/api/search',{method:'POST',headers:{'content-type':'application/json','x-user-token':'secret'},body:JSON.stringify({term:i.value})})})},700))</script>`)
		}
	})
	p := NewProxy()
	p.Dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	o, err := Learner{Fetch: c, Proxy: p}.Visit(t.Context(), path, "https://shop.test", nil, chromedp.IgnoreCertErrors, chromedp.NoSandbox)
	if err != nil {
		t.Fatal(err, o.Tried)
	}
	s := o.Recipe.Search
	if s.Method != "POST" || !strings.Contains(s.Body, spec.QueryMark) || len(o.Recipe.Before) != 1 || s.Headers["x-user-token"] != "" {
		t.Errorf("%+v", o.Recipe)
	}
	if !slices.ContainsFunc(o.Sample, func(i spec.ResultItem) bool { return i.Price == "45000" }) {
		t.Error(o.Sample)
	}
}

// The browser may tell the cookies of an answer before the request that got it: the session is found all the same.
func TestSessionIsFoundInAnyOrder(t *testing.T) {
	const site = "https://shop.test"
	sent := func(id network.RequestID, path string) any {
		return &network.EventRequestWillBeSent{RequestID: id, Type: network.ResourceTypeFetch, Request: &network.Request{Method: "GET", URL: site + path}}
	}
	moved := func(id network.RequestID, path string) any {
		e := sent(id, path).(*network.EventRequestWillBeSent)
		e.RedirectResponse = &network.Response{Status: 302}
		return e
	}
	headers := func(id network.RequestID, names ...string) any {
		e := &network.EventResponseReceivedExtraInfo{RequestID: id, Headers: network.Headers{}}
		for _, n := range names {
			e.Headers[n] = "x"
		}
		return e
	}
	end := func(id network.RequestID) any { return &network.EventLoadingFinished{RequestID: id} }
	for name, c := range map[string]struct {
		events []any
		want   string // the call that gave the session
	}{
		"request first":          {[]any{sent("1", "/session"), headers("1", "set-cookie"), end("1")}, "/session"},
		"cookies first":          {[]any{headers("1", "Set-Cookie"), sent("1", "/session"), end("1")}, "/session"},
		"cookies of a redirect":  {[]any{sent("1", "/start"), headers("1"), headers("1", "set-cookie"), moved("1", "/session"), end("1")}, "/session"},
		"all of it first":        {[]any{headers("1"), sent("1", "/start"), headers("1", "set-cookie"), moved("1", "/session"), end("1")}, "/session"},
		"no cookies":             {[]any{headers("1", "date"), sent("1", "/session"), end("1")}, ""},
		"cookies of another one": {[]any{headers("2", "set-cookie"), sent("1", "/session"), end("1")}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := &watcher{open: map[network.RequestID]*seen{}, early: map[network.RequestID]bool{}, probe: "morral"}
			for _, e := range c.events {
				w.on(e)
			}
			got := w.openings(&seen{step: Step{URL: site + "/api/search"}, order: 100})
			if c.want == "" {
				if len(got) != 1 {
					t.Error(got)
				}
				return
			}
			if len(got) != 2 || len(got[1]) != 1 || got[1][0].URL != site+c.want {
				t.Error(got)
			}
		})
	}
}

// A shop whose search has an address like many others is told by its page, and nothing is searched to know it.
func TestShortcutNamesThePlatform(t *testing.T) {
	_, c := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Error("it asked for", r.URL)
		}
		fmt.Fprint(w, `<script>LS.store = { id : 1 };</script><form action="/search/"><input type="search" name="q"></form>`+menu)
	})
	l := &Learner{Fetch: c}
	o, err := l.Shortcut(t.Context(), "https://shop.test", nil)
	if err != nil || o.Recipe.Platform != "tiendanube" || o.Recipe.Search.URL != "https://shop.test/search/?q={query}" || o.Recipe.Check("shop.test") != nil {
		t.Error(o.Recipe, err)
	}
}
