package browser

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// The page asks with half an address the first time, as a real one does.
func TestWatchWithBrowser(t *testing.T) {
	path := os.Getenv("BROWSER_PATH")
	if path == "" {
		t.Skip("BROWSER_PATH is not set")
	}
	for _, c := range []struct {
		name    string
		empty   int32 // how many times it opens without data
		status  int
		want    []string
		refused bool
	}{
		{"second try", 1, 200, []string{"24", "25"}, false},
		{"blocked", 0, 403, nil, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var opened atomic.Int32
			srv, _ := shop(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/times/bogota" {
					fmt.Fprintf(w, `{"day":%q}`, r.FormValue("d"))
					return
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(c.status)
				city := "bogota"
				if opened.Add(1) <= c.empty {
					city = "undefined"
				}
				fmt.Fprintf(w, `<ul><li class="day--selected"><span>24 dic. 2026</span></li><li><span onclick="fetch('/times/%[1]s?d=25')">25 dic. 2026</span></li></ul><script>fetch('/times/%[1]s?d=24')</script>`, city)
			})
			p := NewProxy()
			p.Dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
			}
			job := spec.PageWatch{Page: "https://shop.test/", Answers: "https://shop.test/times/bogota", Press: []string{"24 dic 2026", "25 dic 2026", "26 dic 2026"}}
			got, err := Learner{Proxy: p}.Watch(t.Context(), path, job, chromedp.IgnoreCertErrors, chromedp.NoSandbox)
			if c.refused != (err != nil) || len(got) != len(c.want) {
				t.Fatal(got, err)
			}
			for i, d := range c.want {
				if got[i].Body != fmt.Sprintf(`{"day":%q}`, d) {
					t.Error(got[i])
				}
			}
		})
	}
	for name, last := range map[string]string{"in pieces": `{"state":"done"}`, "nothing": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var asked atomic.Int32
			srv, _ := shop(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path != "/trips":
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					fmt.Fprint(w, `<script>const ask=()=>fetch('/trips').then(r=>r.ok?r.json():{state:'done'}).then(x=>x.state=='done'||setTimeout(ask,50));ask()</script>`)
				case last == "":
					w.WriteHeader(404)
				case asked.Add(1) < 3:
					fmt.Fprint(w, `{"state":"pending"}`)
				default:
					fmt.Fprint(w, last)
				}
			})
			p := NewProxy()
			p.Dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
			}
			got, err := Learner{Proxy: p}.Watch(t.Context(), path, spec.PageWatch{Page: "https://shop.test/", Answers: "https://shop.test/trips", Until: `"state":"done"`}, chromedp.IgnoreCertErrors, chromedp.NoSandbox)
			if err != nil || last == "" && len(got) != 0 || last != "" && (len(got) == 0 || got[len(got)-1].Body != last) {
				t.Fatal(got, err)
			}
		})
	}
	if _, err := (Learner{Proxy: NewProxy()}).Watch(t.Context(), path, spec.PageWatch{Page: "https://shop.test/", Answers: "http://x"}); err == nil {
		t.Error("only https answers")
	}
}
