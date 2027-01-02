package engine_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// notes is an engine with an invented site whose page and whose data say the same thing, read by a client like the default one.
func notes(t testing.TB, maxMiB int, answer http.HandlerFunc) (*engine.Engine, *fetch.Client) {
	t.Helper()
	srv := httptest.NewTLSServer(answer)
	t.Cleanup(srv.Close)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // an invented site
	tr.DialContext = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	web := &fetch.Client{HTTP: &http.Client{Transport: tr}}

	input := `"input":[{"name":"at","label":"At","type":"text","required":true}],"output":[{"name":"text","type":"text"}]`
	set, err := spec.ParseToolset([]byte(`{"kind":"notes",
		"reads":{"page":{"given":["at"],"fields":["text"],"need":["text"]},"data":{"given":["at"],"fields":["text"],"need":["text"]}},
		"tools":[
			{"name":"get_page","title":"Page","description":"What a page says.","effect":"read",` + input + `,
			 "ways":[{"steps":[{"as":"p","read":"page","with":{"at":"asked.at"}}],"return":{"text":"p[0].text"}}]},
			{"name":"get_data","title":"Data","description":"What the data says.","effect":"read",` + input + `,
			 "ways":[{"steps":[{"as":"p","read":"data","with":{"at":"asked.at"}}],"return":{"text":"p[0].text"}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	rules := spec.RuleFiles()
	rules.Toolsets = append(append([]spec.Toolset{}, rules.Toolsets...), set)
	e, err := engine.New(engine.WithSender(web), engine.WithRules(rules))
	if err != nil {
		t.Fatal(err)
	}
	read := func(r spec.DefinitionRequest) []spec.Read {
		return []spec.Read{{Request: r, Each: []string{"[root] as x"}, Fields: map[string]string{"text": "x.text"}}}
	}
	if err := e.Add(spec.Definition{Site: "notes.example", Name: "Notes", Category: "technology", Home: "https://notes.example/", Reads: map[string][]spec.Read{
		"page": read(spec.DefinitionRequest{URL: "https://notes.example/page/{at}", Format: "script", Key: "data", MaxMiB: maxMiB}),
		"data": read(spec.DefinitionRequest{URL: "https://notes.example/data/{at}"}),
	}}); err != nil {
		t.Fatal(err)
	}
	return e, web
}

// An answer as long as its address says, in bytes: /page/5000000.
func padded(asked *atomic.Int32) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		kind, size, _ := strings.Cut(strings.Trim(r.URL.Path, "/"), "/")
		start, end, as := `<style>`, `</style><script id="data" type="application/json">{"text":"here"}</script>`, "text/html; charset=utf-8"
		if kind == "data" {
			start, end, as = `{"text":"here","more":"`, `"}`, "application/json"
		}
		n, _ := strconv.Atoi(size)
		w.Header().Set("Content-Type", as)
		_, _ = io.WriteString(w, start+strings.Repeat("x", n-len(start)-len(end))+end)
	}
}

func TestAPageCanSayThatItIsLarger(t *testing.T) {
	t.Parallel()
	const mib = 1 << 20
	for name, c := range map[string]struct {
		declared, client int
		tool             string
		size             int
		read             bool
	}{
		"as always":                          {0, 0, "get_page", 2 * mib, true},
		"nobody said that it was larger":     {0, 0, "get_page", 2*mib + 1, false},
		"up to what it says":                 {3, 0, "get_page", 3 * mib, true},
		"not over what it says":              {3, 0, "get_page", 3*mib + 1, false},
		"up to the most":                     {8, 0, "get_page", 8 * mib, true},
		"never over the most":                {8, 0, "get_page", 8*mib + 1, false},
		"data is as always":                  {8, 0, "get_data", 2 * mib, true},
		"and a larger page does not help it": {8, 0, "get_data", 2*mib + 1, false},
		"the program has the last word":      {8, 4 * mib, "get_page", 5 * mib, false},
		"also to read more":                  {0, 4 * mib, "get_data", 4 * mib, true},
	} {
		t.Run(name, func(t *testing.T) {
			var asked atomic.Int32
			e, web := notes(t, c.declared, padded(&asked))
			web.Max = c.client
			in := map[string]string{"at": strconv.Itoa(c.size)}
			res, err := e.Use(t.Context(), "notes.example", c.tool, in)
			if c.read != (err == nil && res.Data["text"] == "here") || !c.read && !spec.ErrActionFailed.Is(err) {
				t.Fatalf("%+v %v", res.Data, err)
			}
			if !c.read || c.client != 0 {
				return
			}
			if _, err := e.Use(t.Context(), "notes.example", c.tool, in); err != nil || asked.Load() != 1 {
				t.Errorf("it was kept, and yet it was asked %d times: %v", asked.Load(), err)
			}
		})
	}
}

// What several readers at once take, with pages that differ in what they are made of:
//
//	go test -run '^$' -bench LargerPages -benchtime 3x .
//
// peak-MiB is the most that the heap had over what it had before, with the garbage that was not collected yet.
func BenchmarkLargerPages(b *testing.B) {
	for _, shape := range []struct{ name, start, each, end string }{
		{"styles", `<style>`, `.card{color:red} `, `</style><script id="data">{"text":"here"}</script>`},
		{"markup", ``, `<div class="card"><a href="/p/mug"><img src="/mug.jpg" alt="Mug"><span class="name">Mug</span></a><p>For coffee</p></div>`, `<script id="data">{"text":"here"}</script>`},
		{"data", `<script id="data">{"text":"here","all":[0`, `,{"id":"p-1","name":"Blue mug","price":40,"ok":true,"of":[1,3]}`, `]}</script>`},
		{"hostile-data", `<script id="data">{"text":"here","all":[0`, `,{}`, `]}</script>`},
		{"hostile-tags", ``, `<p>`, `<script id="data">{"text":"here"}</script>`},
	} {
		for _, mib := range []int{2, 4, 8} {
			room := mib<<20 - len(shape.start) - len(shape.end)
			page := []byte(shape.start + strings.Repeat(shape.each, room/len(shape.each)) + shape.end)
			for _, readers := range []int{1, 4, 8} {
				b.Run(fmt.Sprintf("%s/%dMiB/%dreaders", shape.name, mib, readers), func(b *testing.B) {
					declared := mib
					if mib == 2 {
						declared = 0
					}
					e, _ := notes(b, declared, func(w http.ResponseWriter, _ *http.Request) {
						w.Header().Set("Content-Type", "text/html; charset=utf-8")
						_, _ = io.Copy(w, bytes.NewReader(page))
					})
					var most uint64
					turn := 0
					for b.Loop() {
						turn++
						most = max(most, peak(func() {
							var all sync.WaitGroup
							for i := range readers {
								all.Go(func() {
									res, err := e.Use(b.Context(), "notes.example", "get_page", map[string]string{"at": fmt.Sprintf("%d-%d", turn, i)})
									if err != nil || res.Data["text"] != "here" {
										b.Error(res, err)
									}
								})
							}
							all.Wait()
						}))
					}
					b.ReportMetric(float64(most)/(1<<20), "peak-MiB")
				})
			}
		}
	}
}

func peak(do func()) uint64 {
	runtime.GC()
	heap := func() uint64 {
		s := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
		metrics.Read(s)
		return s[0].Value.Uint64()
	}
	before, most := heap(), uint64(0)
	done, seen := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(seen)
		for {
			most = max(most, heap())
			select {
			case <-done:
				return
			case <-time.After(time.Millisecond):
			}
		}
	}()
	do()
	close(done)
	<-seen
	return most - min(before, most)
}
