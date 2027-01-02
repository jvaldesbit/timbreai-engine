package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

func TestTheAnswerOfAnEventStream(t *testing.T) {
	const a, b = `{"jsonrpc":"2.0","id":1,"result":{"n":1}}`, `{"jsonrpc":"2.0","id":1,"result":{"n":2}}`
	const no, said = `{"jsonrpc":"2.0","id":1,"error":{"code":-1}}`, `{"jsonrpc":"2.0","id":1,"result":{"isError":true}}`
	for name, c := range map[string]struct {
		kind, raw, want string
		failed          bool
	}{
		"json as it is":         {"application/json", `{"data":1}`, `{"data":1}`, false},
		"a list as it is":       {"application/json", `[1]`, `[1]`, false},
		"json that says no":     {"application/json", no, no, true},
		"a tool that says no":   {"application/json", said, said, true},
		"one event":             {"text/event-stream", "event: message\ndata: " + a + "\n\n", a, false},
		"the last answer":       {"Text/Event-Stream; charset=utf-8", "data:" + a + "\r\n\r\n: ping\r\n\r\ndata:" + b + "\r\n\r\n", b, false},
		"notices around it":     {"text/event-stream", "data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/message\"}\n\ndata: " + a + "\n\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"ping\",\"id\":7}\n\n", a, false},
		"in several lines":      {"text/event-stream", "\ufeffid: 1\ndata: {\"jsonrpc\":\"2.0\",\ndata: \"result\":{}}\n\n", "{\"jsonrpc\":\"2.0\",\n\"result\":{}}", false},
		"without its last line": {"text/event-stream", "data: " + a, a, false},
		"cut in a second one":   {"text/event-stream", "data: " + a + "\n\ndata: {\"jsonrpc\":\"2.0\",\"res", a, false},
		"a stream that says no": {"text/event-stream", "data: " + no + "\n\n", no, true},
	} {
		got, failed, err := rpcAnswer(c.kind, []byte(c.raw))
		if err != nil || string(got) != c.want || failed != c.failed {
			t.Errorf("%s: %q %v %v", name, got, failed, err)
		}
	}
	for _, raw := range []string{"", ": ping\n\n", "data: {\"jsonrpc\":\"2.0\",\"method\":\"ping\"}\n\n", "data: {\"jsonrpc\""} {
		if got, _, err := rpcAnswer("text/event-stream", []byte(raw)); err == nil {
			t.Errorf("%q gave %q", raw, got)
		}
	}
}

type rounds func(*http.Request) (*http.Response, error)

func (f rounds) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// answering has a short time limit, so the tests that use it do not run in parallel.
func answering(t *testing.T, max int, f func(*http.Request) (int, string, io.ReadCloser)) mapping.World {
	t.Helper()
	g, err := NewCoreForTest(shop.Shop{})
	if err != nil {
		t.Fatal(err)
	}
	g.Fetch = &fetch.Client{Max: max, HTTP: &http.Client{Timeout: 300 * time.Millisecond, Transport: rounds(func(r *http.Request) (*http.Response, error) {
		status, kind, body := f(r)
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {kind}}, Body: body, Request: r}, nil
	})}}
	return g.World()
}

// Only a request for data with a body says that it takes an event stream. The others ask as they always did.
func TestWhatEachRequestAccepts(t *testing.T) {
	var got string
	w := answering(t, 0, func(r *http.Request) (int, string, io.ReadCloser) {
		got = r.Method + " " + r.Header.Get("Accept")
		return 200, "application/json", io.NopCloser(strings.NewReader(`{}`))
	})
	for want, r := range map[string]mapping.Request{
		"POST application/json, text/event-stream": {URL: "https://shop.test/a", Body: []byte(`{}`)},
		"GET application/json":                     {URL: "https://shop.test/b"},
		"GET text/html":                            {URL: "https://shop.test/c", Page: true},
		"POST text/html":                           {URL: "https://shop.test/d", Page: true, Body: []byte(`{}`)},
	} {
		if _, err := w.Ask(t.Context(), r); err != nil || got != want {
			t.Errorf("%q, not %q: %v", got, want, err)
		}
	}
}

// open is a stream that says something and stays open until who asked leaves.
type open struct {
	io.Reader
	ctx context.Context
}

func (o open) Read(p []byte) (int, error) {
	if n, err := o.Reader.Read(p); err == nil {
		return n, nil
	}
	<-o.ctx.Done()
	return 0, o.ctx.Err()
}
func (open) Close() error { return nil }

func TestAStreamIsBounded(t *testing.T) {
	const a = `{"jsonrpc":"2.0","id":1,"result":{}}`
	w := answering(t, 0, func(r *http.Request) (int, string, io.ReadCloser) {
		return 200, "text/event-stream", open{strings.NewReader("data: " + a + "\n\n"), r.Context()}
	})
	began := time.Now()
	if got, err := w.Ask(t.Context(), mapping.Request{URL: "https://shop.test/a", Body: []byte(`{}`)}); err != nil || string(got) != a || time.Since(began) > 5*time.Second {
		t.Errorf("%q %v after %v", got, err, time.Since(began))
	}
	w = answering(t, 100, func(*http.Request) (int, string, io.ReadCloser) {
		return 200, "text/event-stream", io.NopCloser(strings.NewReader(strings.Repeat("data: "+a+"\n\n", 9)))
	})
	if got, err := w.Ask(t.Context(), mapping.Request{URL: "https://shop.test/a", Body: []byte(`{}`)}); !errors.Is(err, spec.ErrActionFailed) {
		t.Errorf("%q %v", got, err)
	}
}

// A no of an entrance can be for a moment, such as its limit of visits: it is not kept like an answer.
func TestAFailureIsNotKept(t *testing.T) {
	asked := 0
	w := answering(t, 0, func(*http.Request) (int, string, io.ReadCloser) {
		if asked++; asked == 1 {
			return 200, "application/json", io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","error":{"code":-1}}`))
		}
		return 200, "application/json", io.NopCloser(strings.NewReader(fmt.Sprintf(`{"jsonrpc":"2.0","result":%d}`, asked)))
	})
	for _, want := range []string{"error", `"result":2`, `"result":2`} {
		if got, err := w.Ask(t.Context(), mapping.Request{URL: "https://shop.test/a", Body: []byte(`{}`), Keep: time.Minute}); err != nil || !strings.Contains(string(got), want) {
			t.Errorf("%s %v, not %s", got, err, want)
		}
	}
}

func TestASiteThatAsksToWait(t *testing.T) {
	for status, wait := range map[int]bool{401: false, 403: false, 429: true} {
		w := answering(t, 0, func(*http.Request) (int, string, io.ReadCloser) {
			return status, "text/plain", io.NopCloser(strings.NewReader(""))
		})
		_, err := w.Ask(t.Context(), mapping.Request{URL: "https://shop.test/a"})
		var e *spec.Error
		if !errors.Is(err, spec.ErrSiteRefused) || !errors.As(err, &e) || e.Wait != wait {
			t.Error(status, err)
		}
	}
	if spec.ErrSiteRefused.Wait {
		t.Error("the shared error changed")
	}
}
