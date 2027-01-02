package engine_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/mcp"
	"github.com/jvaldesbit/timbreai-engine/openapi"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// staysSite is a made-up site of places to stay. %s is where it says its currency, and then the reads of its rooms.
const staysSite = `{"site":"stays.test","name":"Stays","category":"travel","home":"https://stays.test/",%s"reads":{
	"stays":[{"request":{"url":"https://stays.test/api/search?q={escape(place)}&in={check_in}&out={check_out}&n={nights}&g={guests}"},"each":["root as s"],
		"fields":{"id":"s.id","name":"s.name","kind":"s.kind","area":"s.area","stars":"s.stars","night":"amount(s.night)","total":"amount(s.total)","taxes":"s.taxes",
			"included":"s.included","cancellation":"s.cancel","free":"s.free","sold_out":"s.full","url":"=https://stays.test/stay/{key(s.id)}"}}],
	"stay":[{"request":{"url":"https://stays.test/api/stay/{key(after(pathof(stay), '/stay/'))}"},"absent":true,"each":["[root] as s"],
		"fields":{"id":"s.id","name":"s.name","address":"s.address","services":"s.services","arrive_from":"ampm(s.from)","leave_by":"ampm(s.until)","cancellation":"s.cancel",
			"rules":"s.rules","url":"=https://stays.test/stay/{key(s.id)}?in={check_in}&out={check_out}&g={guests}"}}]%s}}`

const staysRooms = `,"stay_rooms":[{"request":{"url":"https://stays.test/api/rooms?stay={id}&in={check_in}&out={check_out}&g={guests}"},"each":["root as r"],
	"fields":{"id":"r.id","name":"r.name","rate":"r.rate","beds":"r.beds","sleeps":"r.sleeps","night":"amount(r.night)","total":"amount(r.total)","taxes":"r.taxes",
		"included":"r.included","cancellation":"r.cancel","free":"r.free","url":"=https://stays.test/book/{key(r.id)}"}}]`

var staysPages = map[string]string{
	"/api/search?Green Bay": `[
		{"id":"inn","name":"Harbor Inn","kind":"Inn","area":"Old Port","stars":3,"night":"120.50","cancel":"Free until 2 days before","free":2},
		{"id":"lodge","name":"Pine Lodge","kind":"Lodge","area":"Hills","total":"300","taxes":"Taxes included","included":["Breakfast","Parking"]},
		{"id":"full","name":"Full House","kind":"Hostel","area":"Old Port","night":"10","full":true},
		{"id":"none","name":"Last Room","kind":"Hostel","area":"Old Port","night":"10","free":0},
		{"id":"ask","name":"Ask Us","kind":"Home","area":"Hills","included":"Kitchen"}]`,
	"/api/search?Taken": `[{"id":"full","name":"Full House","night":"10","full":true}]`,
	"/api/search?":      `[]`,
	"/api/stay/inn":     `{"id":"inn","name":"Harbor Inn","address":"1 Pier St","services":["Wifi"],"from":"15:00","until":"11:00","rules":"No parties"}`,
	"/api/rooms?": `[
		{"id":"d2","name":"Double","rate":"Flexible","beds":"1 double bed","sleeps":2,"total":"400","taxes":"+ 12% at the desk","included":["Breakfast"],"cancel":"Free until 2 days before","free":1},
		{"id":"d1","name":"Double","rate":"Saver","sleeps":2,"night":"100.25"},
		{"id":"s1","name":"Single","rate":"Saver","sleeps":1,"night":"50"}]`,
}

// staysServer answers as that site, over a real client, and remembers what it was asked.
func staysServer(t *testing.T) (*fetch.Client, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.RequestURI())
		mu.Unlock()
		at := r.URL.Path
		if r.URL.RawQuery != "" {
			at += "?" + r.URL.Query().Get("q")
		}
		page, ok := staysPages[at]
		if !ok && r.URL.RawQuery != "" {
			page, ok = staysPages[r.URL.Path+"?"]
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, page)
	}))
	t.Cleanup(srv.Close)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // a fake site
	tr.DialContext = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	return &fetch.Client{HTTP: &http.Client{Transport: tr}}, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string{}, asked...) }
}

func staysEngine(t *testing.T, country, rooms string, s spec.Settings) (*engine.Engine, func() []string) {
	t.Helper()
	web, asked := staysServer(t)
	e, err := engine.NewForTest(engine.WithSender(web), engine.WithSettings(s))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON(fmt.Appendf(nil, staysSite, country, rooms)); err != nil {
		t.Fatal(err)
	}
	return e, asked
}

type stayAnswer struct {
	Message string         `json:"message"`
	Data    map[string]any `json:"data"`
}

// useBoth asks over MCP and over plain HTTP, which have to answer the same.
func useBoth(t *testing.T, e *engine.Engine, tool string, in map[string]any) (stayAnswer, string) {
	t.Helper()
	input, _ := json.Marshal(in)
	plain := askIn(t.Context(), openapi.Handler(e, openapi.Options{Server: "https://agents.test", Version: "1"}), http.MethodPost, "/sites/stays.test/actions/"+tool, `{"input":`+string(input)+`}`)
	over := askIn(t.Context(), mcp.Handler(e, mcp.Options{Version: "1"}), http.MethodPost, "/",
		fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"use_site_action","arguments":{"site":"stays.test","action":%q,"input":%s}}}`, tool, input))
	var a stayAnswer
	var b struct {
		Result struct {
			IsError           bool
			StructuredContent stayAnswer
		}
	}
	if err := json.Unmarshal([]byte(plain), &a); err != nil {
		t.Fatal(plain)
	}
	if err := json.Unmarshal([]byte(over), &b); err != nil {
		t.Fatal(over)
	}
	if b.Result.IsError != (a.Data == nil) || !b.Result.IsError && !reflect.DeepEqual(a, b.Result.StructuredContent) {
		t.Fatalf("they do not answer the same:\n%s\n%s", plain, over)
	}
	return a, plain + over
}

func sameJSON(t *testing.T, what string, got any, want string) {
	t.Helper()
	var x any
	if err := json.Unmarshal([]byte(want), &x); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, x) {
		raw, _ := json.Marshal(got)
		t.Errorf("%s: %s", what, raw)
	}
}

func says(t *testing.T, message string, yes, no []string) {
	t.Helper()
	for _, x := range yes {
		if !strings.Contains(message, x) {
			t.Errorf("it does not say %q: %s", x, message)
		}
	}
	for _, x := range no {
		if strings.Contains(message, x) {
			t.Errorf("it says %q: %s", x, message)
		}
	}
}

func TestSearchStays(t *testing.T) {
	t.Parallel()
	e, asked := staysEngine(t, `"country":"US","currency":"USD",`, staysRooms, spec.Settings{Country: "US"})
	in := map[string]any{"place": "Green Bay", "check_in": "2099-02-27", "check_out": "2099-03-02", "guests": 2}
	res, _ := useBoth(t, e, "search_stays", in)
	if q, _ := url.Parse(asked()[0]); q.RawQuery != "q=Green%20Bay&in=2099-02-27&out=2099-03-02&n=3&g=2" {
		t.Error("it asked", asked())
	}
	// The cheapest stay goes first and the ones without a price last; what is taken does not come.
	sameJSON(t, "stays", res.Data, `{"place":"Green Bay","check_in":"2099-02-27","check_out":"2099-03-02","nights":3,"guests":2,"currency":"USD","stays":[
		{"name":"Pine Lodge","kind":"Lodge","area":"Hills","address":null,"stars":null,"score":null,"reviews":null,"price_per_night":"100","total":"300","estimated_total":null,
			"taxes":"Taxes included","included":["Breakfast","Parking"],"cancellation":null,"rooms_left":null,"url":"https://stays.test/stay/lodge"},
		{"name":"Harbor Inn","kind":"Inn","area":"Old Port","address":null,"stars":3,"score":null,"reviews":null,"price_per_night":"120.5","total":"361.5","estimated_total":true,
			"taxes":null,"included":null,"cancellation":"Free until 2 days before","rooms_left":2,"url":"https://stays.test/stay/inn"},
		{"name":"Ask Us","kind":"Home","area":"Hills","address":null,"stars":null,"score":null,"reviews":null,"price_per_night":null,"total":null,"estimated_total":null,
			"taxes":null,"included":["Kitchen"],"cancellation":null,"rooms_left":null,"url":"https://stays.test/stay/ask"}]}`)
	says(t, res.Message, []string{"Nothing is held", "get_stay", "estimated_total", "no price", "without taxes", "without cancellation"}, nil)

	in["query"] = "inn"
	res, _ = useBoth(t, e, "search_stays", in)
	if list, _ := res.Data["stays"].([]any); len(list) != 1 {
		t.Error("with words:", res.Data)
	}
	in["query"] = "castle"
	res, _ = useBoth(t, e, "search_stays", in)
	says(t, res.Message, []string{"none with those words"}, []string{"Nothing is held"})
	res, _ = useBoth(t, e, "search_stays", map[string]any{"place": "Taken", "check_in": "2099-02-27", "check_out": "2099-03-02", "guests": 2})
	says(t, res.Message, []string{"none free"}, []string{"Nothing is held", "none with those words"})
	res, _ = useBoth(t, e, "search_stays", map[string]any{"place": "Nowhere", "check_in": "2099-02-27", "check_out": "2099-03-02", "guests": 2})
	says(t, res.Message, []string{"No stays came out"}, []string{"Nothing is held", "none free"})
}

func TestGetAStay(t *testing.T) {
	t.Parallel()
	e, asked := staysEngine(t, `"country":"US","currency":"USD",`, staysRooms, spec.Settings{Country: "US"})
	in := map[string]any{"stay": "https://stays.test/stay/inn", "check_in": "2099-02-27", "check_out": "2099-03-02", "guests": 2}
	res, _ := useBoth(t, e, "get_stay", in)
	if got := asked(); len(got) < 2 || got[0] != "/api/stay/inn" || got[1] != "/api/rooms?stay=inn&in=2099-02-27&out=2099-03-02&g=2" {
		t.Error("it asked", got)
	}
	rooms := res.Data["rooms"]
	delete(res.Data, "rooms")
	sameJSON(t, "stay", res.Data, `{"name":"Harbor Inn","address":"1 Pier St","services":["Wifi"],"arrive_from":"3:00 PM","leave_by":"11:00 AM","rules":["No parties"],
		"check_in":"2099-02-27","check_out":"2099-03-02","nights":3,"guests":2,"currency":"USD","book_url":"https://stays.test/stay/inn?in=2099-02-27&out=2099-03-02&g=2"}`)
	// The single room does not take two people.
	sameJSON(t, "rooms", rooms, `[
		{"name":"Double","rate":"Saver","beds":null,"sleeps":2,"price_per_night":"100.25","total":"300.75","estimated_total":true,"taxes":null,"included":null,"cancellation":null,"rooms_left":null,"url":"https://stays.test/book/d1"},
		{"name":"Double","rate":"Flexible","beds":"1 double bed","sleeps":2,"price_per_night":"133.33","total":"400","estimated_total":null,"taxes":"+ 12% at the desk","included":["Breakfast"],
			"cancellation":"Free until 2 days before","rooms_left":1,"url":"https://stays.test/book/d2"}]`)
	says(t, res.Message, []string{"Nothing is held", "without cancellation", "without taxes"}, []string{"no price"})

	in["guests"] = 5
	res, _ = useBoth(t, e, "get_stay", in)
	says(t, res.Message, []string{"no room free"}, []string{"Nothing is held"})
	in["guests"] = 2
	for stay, want := range map[string]string{"https://stays.test/stay/gone": "has no stay there", "https://other.test/stay/inn": "as search_stays returns it", "Harbor Inn": "as search_stays returns it"} {
		in["stay"] = stay
		if res, raw := useBoth(t, e, "get_stay", in); res.Data != nil || strings.Count(raw, want) < 2 {
			t.Error(stay, raw)
		}
	}
}

// A site that does not publish its rooms still tells about the stay and where to book it.
func TestAStayWithoutRooms(t *testing.T) {
	t.Parallel()
	e, _ := staysEngine(t, `"currency":"USD",`, "", spec.Settings{})
	res, _ := useBoth(t, e, "get_stay", map[string]any{"stay": "https://stays.test/stay/inn", "check_in": "2099-02-27", "check_out": "2099-03-02", "guests": 2})
	if _, there := res.Data["rooms"]; there || res.Data["book_url"] != "https://stays.test/stay/inn?in=2099-02-27&out=2099-03-02&g=2" {
		t.Error(res.Data)
	}
	says(t, res.Message, []string{"does not publish its rooms"}, []string{"no room free"})
}

func TestTheDaysOfAStay(t *testing.T) {
	t.Parallel()
	e, asked := staysEngine(t, "", staysRooms, spec.Settings{})
	for _, x := range []struct{ in, out, field, want string }{
		{"2099-03-02", "2099-02-27", "check_out", "goes after the day they arrive"},
		{"2099-03-02", "2099-03-02", "check_out", "goes after the day they arrive"},
		{"2020-03-02", "2099-03-02", "check_in", "That day has passed."},
		{"2099-02-30", "2099-03-02", "check_in", "2026-12-31"},
		{"", "2099-03-02", "check_in", "Say the day they arrive"},
		{"2099-03-02", "", "check_out", "Say the day they arrive"},
	} {
		for tool, first := range map[string]string{"search_stays": "place", "get_stay": "stay"} {
			res, raw := useBoth(t, e, tool, map[string]any{first: "https://stays.test/stay/inn", "check_in": x.in, "check_out": x.out, "guests": 2})
			if res.Data != nil || strings.Count(raw, x.want) < 2 || strings.Count(raw, x.field) < 2 {
				t.Error(tool, x, raw)
			}
		}
	}
	for _, guests := range []any{nil, 0, 31} {
		if res, raw := useBoth(t, e, "search_stays", map[string]any{"place": "x", "check_in": "2099-03-01", "check_out": "2099-03-02", "guests": guests}); res.Data != nil {
			t.Error(guests, raw)
		}
	}
	if _, raw := useBoth(t, e, "search_stays", map[string]any{"check_in": "2099-03-01", "check_out": "2099-03-02", "guests": 2}); strings.Count(raw, "Say in which city") < 2 {
		t.Error(raw)
	}
	if len(asked()) > 0 {
		t.Error("it visited the site:", asked())
	}

	// Today is a day to arrive, in the engine of the tests it is 2026-12-30.
	g := coreIn(t, spec.Settings{Country: "ES"}, town{trialPages, &[]fetch.Request{}}, readExample(t, "posadasdelfaro.example"))
	for day, ok := range map[string]bool{"2026-12-29": false, "2026-12-30": true} {
		if _, err := ask(t, g, "posadasdelfaro.example", "search_stays", map[string]string{"place": "Costa Norte", "check_in": day, "check_out": "2026-12-31", "guests": "2"}); (err == nil) != ok {
			t.Error(day, err)
		}
	}
}

// The prices are in the currency of the site, whatever the country of the engine.
func TestTheCurrencyOfAStay(t *testing.T) {
	t.Parallel()
	for _, x := range []struct{ says, country, currency, night, total string }{
		{`"country":"JP",`, "US", "JPY", "120", "362"},
		{`"currency":"EUR",`, "MX", "EUR", "120.5", "361.5"},
		{"", "US", "USD", "120.5", "361.5"},
	} {
		e, _ := staysEngine(t, x.says, staysRooms, spec.Settings{Country: x.country})
		res, _ := useBoth(t, e, "search_stays", map[string]any{"place": "Green Bay", "check_in": "2099-02-27", "check_out": "2099-03-02", "guests": 2, "query": "Harbor"})
		one := res.Data["stays"].([]any)[0].(map[string]any)
		if res.Data["currency"] != x.currency || one["price_per_night"] != x.night || one["total"] != x.total {
			t.Error(x, res.Data["currency"], one)
		}
	}
}

func TestTheExampleOfAStay(t *testing.T) {
	t.Parallel()
	g := coreIn(t, spec.Settings{Country: "ES", Language: "es"}, town{trialPages, &[]fetch.Request{}}, readExample(t, "posadasdelfaro.example"))
	d, err := spec.ParseDefinition([]byte(readExample(t, "posadasdelfaro.example")))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := g.Try(t.Context(), engine.Plain{Definition: d}); err != nil || len(out.Answers) != 2 {
		t.Error("both tools should answer:", out, err)
	}
	res, err := ask(t, g, "posadasdelfaro.example", "get_stay", map[string]string{"stay": "https://posadasdelfaro.example/posada/casa-del-mar", "check_in": "2027-01-10", "check_out": "2027-01-12", "guests": "2"})
	if err != nil {
		t.Fatal(err)
	}
	if room := res.Data["rooms"].([]any)[0].(map[string]any); room["total"] != "1170" || room["price_per_night"] != "585" || res.Data["currency"] != "EUR" {
		t.Error(res.Data)
	}
	if x := res.Lines["es"]; len(x) != 2 || x[0].Title != "Doble (Flexible)" || !strings.Contains(x[0].Detail, "por noche") || x[1].Href == "" {
		t.Errorf("%+v", x)
	}
}
