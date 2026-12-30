package browser

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Two learners that share a client name themselves apart and read the price of their own country.
func TestLearnersDoNotShareTheirSettings(t *testing.T) {
	var mu sync.Mutex
	names := map[string]bool{}
	_, c := shop(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		names[r.UserAgent()] = true
		mu.Unlock()
		fmt.Fprint(w, `{"products":[{"title":"Green tea","price":0,"price_CO":9000,"price_MX":45,"url":"/tea"}]}`)
	})
	e := New("", "")
	e.learner.Fetch = c
	r := spec.Recipe{Site: "https://shop.test", Probe: "tea", Search: Step{Method: "GET", URL: "https://shop.test/find?q={query}"}}
	var wg sync.WaitGroup
	for country, want := range map[string]string{"CO": "9000", "MX": "45"} {
		mine := e.With(spec.Settings{Country: country, UserAgent: "from-" + country})
		wg.Go(func() {
			if res, err := mine.Search(t.Context(), "shop.test", r, "tea"); err != nil || res.Items[0].Price != want {
				t.Error(country, res, err)
			}
		})
	}
	wg.Wait()
	if len(names) != 2 || !names["from-CO"] || !names["from-MX"] {
		t.Error(names)
	}
	if c.UserAgent != "" {
		t.Error("the client they share changed its name:", c.UserAgent)
	}
}

// One browser serves two engines, one after the other: each visit goes with the name and the language of its own.
func TestSettingsWithBrowser(t *testing.T) {
	path := os.Getenv("BROWSER_PATH")
	if path == "" {
		t.Skip("BROWSER_PATH is not set")
	}
	var mu sync.Mutex
	var agent, asked string
	srv, _ := shop(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		agent, asked = r.UserAgent(), r.Header.Get("Accept-Language")
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<p>Welcome</p>`)
	})
	p := NewProxy()
	p.Dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	for _, s := range []spec.Settings{{Country: "MX", Language: "es", UserAgent: "first/1"}, {Country: "BR", Language: "pt", UserAgent: "second/2"}} {
		err := Learner{Proxy: p}.With(s).Open(t.Context(), path, "https://shop.test/", func(p *Page) error {
			speaks, err := chromedp.Run(p.Tab(), chromedp.Evaluate[string]("navigator.language"))
			if err != nil || speaks != s.Locale() {
				t.Error(speaks, err)
			}
			said, err := chromedp.Run(p.Tab(), chromedp.Evaluate[string]("navigator.userAgent"))
			if err != nil || !strings.HasSuffix(said, " "+s.UserAgent) || strings.Contains(said, "timbreai-engine") {
				t.Error(said, err)
			}
			return nil
		}, chromedp.IgnoreCertErrors, chromedp.NoSandbox)
		if err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		// Contains, not HasSuffix: a full Chrome also makes requests of its own, and adds a word of its own after our name.
		if !strings.Contains(agent, " "+s.UserAgent) || s.UserAgent == "second/2" && strings.Contains(agent, "first/1") {
			t.Error(agent)
		}
		if !strings.HasPrefix(asked, s.Locale()+","+s.Language) {
			t.Error(asked)
		}
		mu.Unlock()
	}
}
