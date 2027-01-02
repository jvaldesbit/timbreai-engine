package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"

	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

func asks(id, url string, h network.Headers) *network.EventRequestWillBeSent {
	return &network.EventRequestWillBeSent{RequestID: network.RequestID(id), Type: network.ResourceTypeFetch, Request: &network.Request{Method: "GET", URL: url, Headers: h}}
}

func recorderForTest() *Recorder {
	r := newRecorder(context.Background())
	r.most = mostCalls
	return r
}

func TestRecordingKeepsNoSecrets(t *testing.T) {
	r := recorderForTest()
	r.on(asks("1", "https://shop.test/api", network.Headers{"Accept": "application/json", "Authorization": "hush-1", "Cookie": "a=hush-2",
		"X-Api-Key": "hush-3", "X-Csrf-Token": "hush-4", "Referer": "https://shop.test/?t=hush-5", "X-Channel": "hush-6"}))
	r.on(&network.EventResponseReceivedExtraInfo{RequestID: "1", Headers: network.Headers{"Set-Cookie": "a=hush-7"}})
	r.on(&network.EventResponseReceived{RequestID: "1", Type: network.ResourceTypeFetch, Response: &network.Response{Status: 200, MimeType: "application/json",
		Headers: network.Headers{"Content-Type": "application/json; charset=utf-8", "X-Session": "hush-8"}}})
	got := r.Recording()
	raw, err := json.Marshal(got)
	if err != nil || strings.Contains(string(raw), "hush") {
		t.Fatal(string(raw), err)
	}
	c := got.Calls[0]
	if strings.Join(c.Withheld, " ") != "authorization cookie referer x-api-key x-channel x-csrf-token" || len(c.Headers) != 1 || c.Headers["accept"] == "" {
		t.Errorf("%+v", c)
	}
	if !c.SetsCookies || c.Status != 200 || c.ContentType != "application/json; charset=utf-8" {
		t.Errorf("%+v", c)
	}
}

func TestRecordingHasLimits(t *testing.T) {
	r := recorderForTest()
	r.on(asks("long", "https://shop.test/"+strings.Repeat("a", mostAddress), nil))
	r.on(asks("own", "data:text/plain,hello", nil))
	image := asks("image", "https://shop.test/a.png", nil)
	image.Type = network.ResourceTypeImage
	r.on(image)
	for i := range mostCalls + 5 {
		r.on(asks(fmt.Sprint(i), "https://shop.test/api", nil))
	}
	got := r.Recording()
	if len(got.Calls) != mostCalls || got.Dropped != 6 || got.Calls[0].Order != 4 {
		t.Error(len(got.Calls), got.Dropped, got.Calls[0].Order)
	}

	all := 0
	for range 100 {
		s := &seen{status: 200, content: "application/json", size: mostSample + 10}
		use := r.take(s, nil)
		if use == nil {
			continue
		}
		use([]byte(strings.Repeat("a", mostSample-1) + "ñandú blanco"))
		if s.whole || len(s.sample) != mostSample-1 {
			t.Fatal(s.whole, len(s.sample))
		}
		all += len(s.sample)
	}
	if all == 0 || all > mostSamples {
		t.Error("samples of", all)
	}
	r.samples = 0
	for _, s := range []*seen{{status: 200, content: "image/png"}, {status: 500, content: "text/html"}, {status: 200, content: "text/html", size: mostRead + 1}} {
		if r.take(s, nil) != nil {
			t.Errorf("%+v", s)
		}
	}
}

func TestCookiesBefore(t *testing.T) {
	r := Recording{Calls: []Call{{Order: 1, SetsCookies: true}, {Order: 3}, {Order: 4, SetsCookies: true}, {Order: 6}, {Order: 7, SetsCookies: true}}}
	if got := r.CookiesBefore(6); len(got) != 2 || got[0].Order != 1 || got[1].Order != 4 {
		t.Error(got)
	}
}

// With a real browser: a page that is no shop, and asks for its data in every way a page does.
func TestRecordWithBrowser(t *testing.T) {
	path := os.Getenv("BROWSER_PATH")
	if path == "" {
		t.Skip("BROWSER_PATH is not set")
	}
	srv, _ := shop(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/session":
			http.SetCookie(w, &http.Cookie{Name: "guest", Value: "hush", Path: "/"})
			reply(w, "ok")
		case "/old":
			http.Redirect(w, r, "/stations", http.StatusFound)
		case "/stations":
			raw, _ := io.ReadAll(r.Body)
			reply(w, map[string]any{"page": r.FormValue("page"), "sent": string(raw)})
		case "/big":
			reply(w, strings.Repeat("ñ", mostSample))
		case "/a.png":
			w.Header().Set("Content-Type", "image/png")
			fmt.Fprint(w, "x")
		case "/gone":
			w.WriteHeader(http.StatusNotFound)
		case "/frame":
			fmt.Fprint(w, `<p>An ad</p>`)
		case "/refused":
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `<p>No</p>`)
		default:
			fmt.Fprint(w, `<img src="/a.png"><button onclick="read(fetch('/stations?page=2'))">Next</button><script>const read=f=>f.then(r=>r.text());(async()=>{
await read(fetch('/session'));
await read(fetch('/stations?page=1',{method:'POST',headers:{'content-type':'application/json','x-key':'hush'},body:JSON.stringify({city:'bogota'})}));
await new Promise(ok=>{const x=new XMLHttpRequest();x.onload=ok;x.open('GET','/old');x.send()});
await read(fetch('/big'));await read(fetch('/gone'));await read(fetch('/a.png'));
document.body.append(Object.assign(document.createElement('iframe'),{src:'https://other.test/frame'}));
})()</script>`)
		}
	})
	p := NewProxy()
	p.Dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	l := Learner{Proxy: p}
	opts := []chromedp.ExecAllocatorOption{chromedp.IgnoreCertErrors, chromedp.NoSandbox}

	before, start := 0, time.Now()
	rec, err := l.Record(t.Context(), path, "https://shop.test/", func(p *Page, r *Recorder) error {
		before = len(r.Recording().Calls)
		if ok, err := p.Press("next"); !ok || err != nil {
			t.Error(ok, err)
		}
		return r.Settle(t.Context())
	}, opts...)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 2*recordTime {
		t.Error("it was never quiet:", took)
	}
	raw, _ := json.MarshalIndent(rec, "", " ")
	if strings.Contains(strings.ReplaceAll(string(raw), "'x-key':'hush'", ""), "hush") || rec.Page != "https://shop.test/" || rec.Status != 200 || rec.Dropped != 0 {
		t.Error(rec.Page, rec.Status, rec.Dropped)
	}
	var got []Call
	frames := 0
	for _, c := range rec.Calls {
		if c.Frame {
			frames++
			if c.URL != "https://other.test/frame" || c.Kind != "document" || c.Status != 200 {
				t.Errorf("%+v", c)
			}
			continue
		}
		got = append(got, c)
	}
	if frames != 1 {
		t.Error("frames:", frames)
	}
	want := []string{"document GET /", "fetch GET /session", "fetch POST /stations?page=1", "xhr GET /old", "xhr GET /stations", "fetch GET /big", "fetch GET /gone", "fetch GET /a.png", "fetch GET /stations?page=2"}
	if len(got) != len(want) || before != len(rec.Calls)-1 {
		t.Fatal(before, string(raw[:min(len(raw), 6000)]))
	}
	for i, c := range got {
		if s := c.Kind + " " + c.Method + " " + strings.TrimPrefix(c.URL, "https://shop.test"); s != want[i] || c.Error != "" {
			t.Error(s, c.Error, "and not", want[i])
		}
		if c.SetsCookies != (i == 1) {
			t.Error("cookies of", want[i], c.SetsCookies)
		}
	}
	if c := got[0]; !c.Whole || !strings.Contains(c.Sample, "iframe") || c.Status != 200 {
		t.Errorf("%+v", c)
	}
	if c := got[2]; c.Body != `{"city":"bogota"}` || c.BodyMissing || !strings.Contains(c.Sample, "bogota") || !c.Whole || c.Headers["content-type"] != "application/json" || !strings.Contains(strings.Join(c.Withheld, " "), "x-key") {
		t.Errorf("%+v", c)
	}
	if c := got[3]; !c.Redirected || c.Status != http.StatusFound || c.Sample != "" {
		t.Errorf("%+v", c)
	}
	if c := got[5]; c.Whole || len(c.Sample) == 0 || len(c.Sample) > mostSample || c.Size < 2*mostSample {
		t.Error(c.Whole, len(c.Sample), c.Size)
	}
	if got[6].Status != http.StatusNotFound || got[7].Sample != "" || got[7].ContentType != "image/png" {
		t.Errorf("%+v %+v", got[6], got[7])
	}
	if c := rec.CookiesBefore(got[2].Order); len(c) != 1 || c[0].URL != "https://shop.test/session" {
		t.Error(c)
	}

	rec, err = l.Record(t.Context(), path, "https://shop.test/refused", func(*Page, *Recorder) error {
		t.Error("went on with a page that refused")
		return nil
	}, opts...)
	if !errors.Is(err, ErrRefused) || len(rec.Calls) != 0 {
		t.Error(rec, err)
	}
}

// The end of a frame of another site may be told elsewhere, and is not waited for. Anything else is.
func TestQuiet(t *testing.T) {
	r := recorderForTest()
	page := asks("1", "https://shop.test/", nil)
	page.Type, page.FrameID = network.ResourceTypeDocument, "main"
	r.on(page)
	quiet := func() bool { r.last = time.Time{}; return r.quiet() }
	if quiet() {
		t.Error("the page is on its way")
	}
	r.on(&network.EventLoadingFailed{RequestID: "1", ErrorText: "net::ERR_FAILED"})
	if !quiet() {
		t.Error("it ended")
	}
	frame := asks("2", "https://other.test/", nil)
	frame.Type, frame.FrameID = network.ResourceTypeDocument, "inside"
	r.on(frame)
	if quiet() {
		t.Error("nobody answered yet")
	}
	r.on(&network.EventResponseReceived{RequestID: "2", Type: network.ResourceTypeDocument, Response: &network.Response{Status: 200}})
	if !quiet() {
		t.Error("the frame was answered")
	}
	if got := r.Recording().Calls; got[0].Frame || got[0].Error == "" || !got[1].Frame {
		t.Errorf("%+v", got)
	}
}
