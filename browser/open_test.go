package browser

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// A program works on a page of its own and learns what the page sent after its button.
func TestOpenWithBrowser(t *testing.T) {
	path := os.Getenv("BROWSER_PATH")
	if path == "" {
		t.Skip("BROWSER_PATH is not set")
	}
	srv, _ := shop(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/closed":
			w.WriteHeader(http.StatusForbidden)
		case "/vote":
			w.WriteHeader(http.StatusConflict)
		default:
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<p>Welcome</p><button onclick="fetch('/vote',{method:'POST'}).then(()=>{x.textContent='An error: try again'})">Vote</button><p id=x></p>`)
		}
	})
	p := NewProxy()
	p.Dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	l := Learner{Proxy: p}
	opts := []chromedp.ExecAllocatorOption{chromedp.IgnoreCertErrors, chromedp.NoSandbox}
	lines := func(p *Page) []string {
		out, err := chromedp.Run(p.Tab(), chromedp.Evaluate[[]string](LinesScript))
		if err != nil {
			t.Error(err)
		}
		return out
	}
	until := func(ok func() bool) bool {
		for range 40 {
			if ok() {
				return true
			}
			time.Sleep(200 * time.Millisecond)
		}
		return false
	}
	err := l.Open(t.Context(), path, "https://shop.test/", func(p *Page) error {
		if !until(func() bool { return len(lines(p)) == 2 }) || p.Refused() != nil {
			return errors.New("it did not open")
		}
		before := lines(p)
		p.Follow()
		if ok, err := p.Press("Nothing like it"); ok || err != nil {
			t.Error(ok, err)
		}
		if ok, err := p.Press("vote"); !ok || err != nil {
			t.Error(ok, err)
		}
		if !until(func() bool { return Complains(News(before, lines(p))) }) {
			t.Error("nothing new:", lines(p))
		}
		if left, busy, status := p.Sent(); !left || busy || status != http.StatusConflict {
			t.Error(left, busy, status)
		}
		return nil
	}, opts...)
	if err != nil {
		t.Fatal(err)
	}
	mine := errors.New("mine")
	err = l.Open(t.Context(), path, "https://shop.test/closed", func(p *Page) error {
		if !until(func() bool { return errors.Is(p.Refused(), ErrRefused) }) {
			t.Error("a closed door looked open")
		}
		return mine
	}, opts...)
	if !errors.Is(err, mine) {
		t.Error(err)
	}
}

func TestSearchWithoutAnEngine(t *testing.T) {
	_, c := shop(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		reply(w, map[string]any{"products": find(r.URL.Query().Get("q"))})
	})
	l := Learner{Fetch: c}
	r := spec.Recipe{Site: "https://shop.test", Probe: "camisa", Search: Step{Method: "GET", URL: "https://shop.test/api?q={query}"}}
	if res, err := l.Search(t.Context(), "shop.test", r, "morral"); err != nil || len(res.Items) != 3 {
		t.Error(res, err)
	}
	if res, err := l.Search(t.Context(), "shop.test", r, "nevera"); err != nil || len(res.Items) != 0 {
		t.Error("nothing found is not a change of the site", res, err)
	}
	r.Search.URL = "https://shop.test/gone?q={query}"
	if _, err := l.Search(t.Context(), "shop.test", r, "morral"); !spec.ErrSiteChanged.Is(err) {
		t.Error(err)
	}
}

func TestAskTheService(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mine" || r.Header.Get("Authorization") != "Bearer token" {
			t.Error(r.URL.Path)
		}
		w.WriteHeader(status)
		fmt.Fprint(w, `{"a":1}`)
	}))
	e := New(srv.URL, "token")
	var out struct{ A int }
	if err := e.Ask(t.Context(), "/mine", nil, &out); err != nil || out.A != 1 {
		t.Error(out, err)
	}
	for code, want := range map[int]error{http.StatusServiceUnavailable: spec.ErrBusy, http.StatusForbidden: spec.ErrSiteRefused, http.StatusBadGateway: spec.ErrPageUnreadable, http.StatusInternalServerError: ErrStarted} {
		status = code
		if err := e.Ask(t.Context(), "/mine", nil, &out); !errors.Is(err, want) {
			t.Error(code, err)
		}
	}
	status = http.StatusBadRequest
	if err := e.Ask(t.Context(), "/mine", nil, &out); err == nil || errors.Is(err, ErrStarted) || !strings.Contains(err.Error(), "400") {
		t.Error("it did not begin", err)
	}
	srv.Close()
	if err := e.Ask(t.Context(), "/mine", nil, &out); !spec.ErrBusy.Is(err) {
		t.Error("it never got there", err)
	}
}
