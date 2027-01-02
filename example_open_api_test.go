package engine_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/mcp"
	"github.com/jvaldesbit/timbreai-engine/openapi"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	vanMeta = `"meta":{"total":%d,"currency":"GBP","distance_unit":"mi"}`
	vanOne  = `{"id":"kv-1","make":"Heron","model":"Cargo 2","year":2021,"mileage":42000,"price_minor":1249950,"listed_at":"2026-12-20T09:00:00Z","dealer_id":"d-7"%s}`
)

func init() {
	trialPages["https://kestrelvans.example/v1/vans?"] = `{` + fmt.Sprintf(vanMeta, 1) + `,"vans":[` + fmt.Sprintf(vanOne, "") + `]}`
	trialPages["https://kestrelvans.example/v1/vans/kv-1"] = `{` + fmt.Sprintf(vanMeta, 1) + `,"van":` + fmt.Sprintf(vanOne, "") + `}`
}

// openAPI is the made-up site of the example, on a test server: it filters by make, pages by offset and limit, and has 23
// vans, of which the last three are of another make.
func openAPI(t *testing.T) (*engine.Engine, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	var vans []map[string]any
	for i := range 23 {
		maker := "Heron"
		if i >= 20 {
			maker = "Wren"
		}
		vans = append(vans, map[string]any{"id": fmt.Sprint("kv-", i+1), "make": maker, "model": fmt.Sprint("Cargo ", i+1), "year": 2021, "mileage": 42000 + i, "price_minor": 1249950 + 100*i, "listed_at": "2026-12-20T09:00:00Z", "dealer_id": "d-7"})
	}
	meta := map[string]any{"currency": "GBP", "distance_unit": "mi"}
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, x map[string]any) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(x); err != nil {
			t.Error(err)
		}
	}
	mux.HandleFunc("GET /v1/vans", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		found := slices.DeleteFunc(slices.Clone(vans), func(v map[string]any) bool { return q.Has("make") && v["make"] != q.Get("make") })
		offset, _ := strconv.Atoi(q.Get("offset"))
		limit, _ := strconv.Atoi(q.Get("limit"))
		from := min(offset, len(found))
		answer(w, map[string]any{"meta": meta, "total": len(found), "vans": found[from:min(from+limit, len(found))]})
	})
	mux.HandleFunc("GET /v1/vans/{id}", func(w http.ResponseWriter, r *http.Request) {
		i := slices.IndexFunc(vans, func(v map[string]any) bool { return v["id"] == r.PathValue("id") })
		if i < 0 {
			http.NotFound(w, r)
			return
		}
		answer(w, map[string]any{"meta": meta, "van": vans[i]})
	})
	mux.HandleFunc("GET /v1/dealers/d-7", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"id": "d-7", "name": "Kestrel North", "town": "Leeds"})
	})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.RequestURI())
		mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // a fake site
	tr.DialContext = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	e, err := engine.New(engine.WithSender(&fetch.Client{HTTP: &http.Client{Transport: tr}}), engine.WithSettings(spec.Settings{Country: "US"}))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON([]byte(readExample(t, "kestrelvans.example"))); err != nil {
		t.Fatal(err)
	}
	return e, func() []string { mu.Lock(); defer mu.Unlock(); out := asked; asked = nil; return out }
}

// askOpenAPI asks the engine, and then over MCP and over plain HTTP: the three have to answer the same.
func askOpenAPI(t *testing.T, e *engine.Engine, tool string, in map[string]string) map[string]any {
	t.Helper()
	res, err := e.Use(t.Context(), "kestrelvans.example", tool, in)
	if err != nil {
		t.Fatal(tool, in, err)
	}
	raw, _ := json.Marshal(res.Data)
	var direct map[string]any
	if err := json.Unmarshal(raw, &direct); err != nil {
		t.Fatal(err)
	}
	input, _ := json.Marshal(in)
	var plain struct{ Data map[string]any }
	said := askIn(t.Context(), openapi.Handler(e, openapi.Options{Server: "https://agents.test", Version: "1"}), http.MethodPost, "/sites/kestrelvans.example/actions/"+tool, `{"input":`+string(input)+`}`)
	if err := json.Unmarshal([]byte(said), &plain); err != nil || !reflect.DeepEqual(plain.Data, direct) {
		t.Error("openapi answers something else:", said, err)
	}
	var over struct {
		Result struct{ StructuredContent struct{ Data map[string]any } }
	}
	said = askIn(t.Context(), mcp.Handler(e, mcp.Options{Version: "1"}), http.MethodPost, "/",
		fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"use_site_action","arguments":{"site":"kestrelvans.example","action":%q,"input":%s}}}`, tool, input))
	if err := json.Unmarshal([]byte(said), &over); err != nil || !reflect.DeepEqual(over.Result.StructuredContent.Data, direct) {
		t.Error("mcp answers something else:", said, err)
	}
	return direct
}

func TestTheExampleOfAnOpenAPI(t *testing.T) {
	e, asked := openAPI(t)
	first := func(want string) {
		t.Helper()
		if got := cmp.Or(strings.Join(slices.Compact(asked()), " "), "nothing"); !strings.HasPrefix(got, want) {
			t.Errorf("it asked %s, not %s", got, want)
		}
	}

	// A page of the tool is an offset of the API.
	all := askOpenAPI(t, e, "search_vehicles", map[string]string{})
	first("/v1/vans?offset=0&limit=20")
	if all["listings_found"] != 20.0 {
		t.Error(all["listings_found"])
	}
	rest := askOpenAPI(t, e, "search_vehicles", map[string]string{"page": "2"})
	first("/v1/vans?offset=20&limit=20")
	if got := titlesIn(rest["listings"]); got != "Wren Cargo 21, Wren Cargo 22, Wren Cargo 23" {
		t.Error(got)
	}

	// The filter goes to the API, and the tool looks at the price of what came.
	wrens := askOpenAPI(t, e, "search_vehicles", map[string]string{"make": "Wren", "max_price": "12520"})
	first("/v1/vans?make=Wren&offset=0&limit=20")
	list := wrens["listings"].([]any)
	if len(list) != 1 {
		t.Fatal(wrens)
	}
	// The money and the unit are the ones that the site says, in an engine of another country.
	one := list[0].(map[string]any)
	if one["price"] != "12519.50" && one["price"] != "12519.5" || one["currency"] != "GBP" || one["distance"] != 42020.0 || one["distance_unit"] != "mi" {
		t.Error(one)
	}

	// The link of a row is what the next tool is given: its id goes in the address of the record, and the dealer that the
	// record names goes in the one after it.
	van := askOpenAPI(t, e, "get_vehicle", map[string]string{"vehicle": one["url"].(string)})
	first("/v1/vans/kv-21 /v1/dealers/d-7")
	if van["title"] != "Wren Cargo 21" || van["seller"] != "Kestrel North" || van["city"] != "Leeds" || van["currency"] != "GBP" || van["distance_unit"] != "mi" {
		t.Error(van)
	}
	_, err := e.Use(t.Context(), "kestrelvans.example", "get_vehicle", map[string]string{"vehicle": "https://kestrelvans.example/vans/kv-99"})
	var no *spec.Error
	if !errors.As(err, &no) || !strings.Contains(no.Fields["input.vehicle"], "no listing there") {
		t.Error("a van that is not there:", err)
	}
}
