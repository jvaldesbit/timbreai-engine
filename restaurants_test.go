package engine_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/mcp"
	"github.com/jvaldesbit/timbreai-engine/openapi"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

func init() {
	maps.Copy(trialPages, map[string]string{
		"https://lanternablu.example/api/menu": `{"sezioni":[{"nome":"Primi","piatti":[{"nome":"Ribollita","descrizione":"Zuppa di pane e cavolo nero","prezzo":"9,50 €","diete":["vegano"],"allergeni":["glutine"]}]},
			{"nome":"Vini","piatti":[{"nome":"Rosso della casa","formati":[{"nome":"Calice","prezzo":"4,00 €"},{"nome":"Bottiglia","prezzo":"1.018,00 €"}]}]}]}`,
		"https://lanternablu.example/api/sedi": `{"sedi":[{"id":"centro","nome":"Centro","indirizzo":"Via dei Pini 1","orari":"12:00-23:00","telefono":"055 0100","prenotazioni":true,"massimo":8},{"id":"mercato","nome":"Mercato","indirizzo":"Piazza Nuova 2","orari":"12:00-15:00","prenotazioni":false}]}`,
	})
}

// kitchen is the site table.test, on a test server that keeps the addresses it was asked for.
type kitchen struct {
	srv   *httptest.Server
	mu    sync.Mutex
	asked []string
}

const tableMenu = `{"sections":[
	{"menu":"Lunch","name":"Starters","dishes":[
		{"name":"Tomato soup","text":"With basil","price":6.5,"diet":["vegan","gluten-free"],"allergens":["celery"],"sold_out":false},
		{"name":"Nut bread","price":3,"diet":"vegetarian","allergens":[]}]},
	{"menu":"Dinner","name":"Starters","dishes":[{"name":"Oysters","text":"Price of the day","sold_out":true}]},
	{"menu":"Dinner","name":"Mains","dishes":[{"name":"Stew","price":18.25,"allergens":["milk"]}]}]}`

const tableBranches = `{"branches":[
	{"id":"harbor","name":"Harbor","address":"1 Pier St","hours":"Mon-Sun 12:00-22:00","phone":"555 0100","books":true,"least":2,"most":10},
	{"id":"market","name":"Market","address":"2 Hall Rd","hours":"Mon-Fri 9:00-15:00","books":false,"says":"First come, first served"},
	{"id":"Old Mill","name":"Mill","address":"3 Mill Ln","hours":"Sat 12:00-16:00","books":true}]}`

func openKitchen(t *testing.T, menu string) *kitchen {
	t.Helper()
	k := &kitchen{}
	k.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		k.mu.Lock()
		k.asked = append(k.asked, r.Method+" "+r.Host+r.URL.Path)
		k.mu.Unlock()
		body, ok := map[string]string{"/menu.json": menu, "/branches.json": tableBranches}[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(k.srv.Close)
	return k
}

// Send takes to the test server what goes to the site, which is the only host there is.
func (k *kitchen) Send(ctx context.Context, r fetch.Request, _ http.CookieJar) (*fetch.Response, error) {
	u, err := url.Parse(r.URL)
	if err != nil {
		return nil, err
	}
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, k.srv.URL+u.RequestURI(), nil)
	if err != nil {
		return nil, err
	}
	q.Host = u.Host
	res, err := http.DefaultClient.Do(q)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	return &fetch.Response{URL: u, Status: res.StatusCode, Header: res.Header, Body: raw}, err
}

func (k *kitchen) requests() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := k.asked
	k.asked = nil
	return out
}

const (
	tableDishes = `"dishes":[{"request":{"url":"https://table.test/menu.json"},"each":["root.sections as s","s.dishes as d"],"fields":{"menu":"s.menu","section":"s.name","name":"d.name",
		"description":"d.text","price":"d.price","dietary":"d.diet","allergens":"d.allergens","available":"d.sold_out == nil ? nil : !d.sold_out","menu_url":"=https://table.test/menu"}}]`
	tablePlaces = `"places":[{"request":{"url":"https://table.test/branches.json"},"each":["root.branches as b"],"fields":{"id":"b.id","name":"b.name","address":"b.address","hours":"b.hours","phone":"b.phone"}}]`
	tableBooks  = `"table_booking":[{"request":{"url":"https://table.test/branches.json"},"each":["root.branches as b"],"fields":{"branch":"b.name","bookable":"b.books",
		"booking_url":"=https://table.test/book/{key(b.id)}","phone":"b.phone","least_people":"b.least","most_people":"b.most","note":"b.says"}}]`
)

func seated(t *testing.T, k *kitchen, where string, reads ...string) *engine.Engine {
	t.Helper()
	e, err := engine.NewForTest(engine.WithSender(k), engine.WithSettings(spec.Settings{Country: "US", Language: "en"}))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON([]byte(`{"site":"table.test","name":"Table","category":"restaurants",` + where + `"home":"https://table.test/","reads":{` + strings.Join(reads, ",") + `}}`)); err != nil {
		t.Fatal(err)
	}
	return e
}

// servedTo uses a tool through both ways in, which have to give the same, and returns it as an agent gets it.
func servedTo(t *testing.T, e *engine.Engine, tool string, in map[string]string) (data map[string]any, message string) {
	t.Helper()
	type answer struct {
		Message string
		Data    map[string]any
	}
	var byMCP struct {
		Result struct {
			IsError           bool
			StructuredContent answer
		}
	}
	var plain answer
	if in == nil {
		in = map[string]string{}
	}
	args, _ := json.Marshal(map[string]any{"site": "table.test", "action": tool, "input": in})
	raw := askIn(t.Context(), mcp.Handler(e, mcp.Options{Name: "x", Version: "1"}), http.MethodPost, "/", fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"use_site_action","arguments":%s}}`, args))
	if err := json.Unmarshal([]byte(raw), &byMCP); err != nil || byMCP.Result.IsError {
		t.Fatal(raw, err)
	}
	body, _ := json.Marshal(map[string]any{"input": in})
	raw = askIn(t.Context(), openapi.Handler(e, openapi.Options{}), http.MethodPost, "/sites/table.test/actions/"+tool, string(body))
	if err := json.Unmarshal([]byte(raw), &plain); err != nil || plain.Data == nil {
		t.Fatal(raw, err)
	}
	if !reflect.DeepEqual(plain, byMCP.Result.StructuredContent) {
		t.Errorf("%s: openapi gives %v and mcp %v", tool, plain, byMCP.Result.StructuredContent)
	}
	return plain.Data, plain.Message
}

func same(t *testing.T, got any, want string) {
	t.Helper()
	var w any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, w) {
		raw, _ := json.Marshal(got)
		t.Errorf("got %s\nnot %s", raw, want)
	}
}

func refusedInput(t *testing.T, e *engine.Engine, tool, input, value string) string {
	t.Helper()
	_, err := e.Use(t.Context(), "table.test", tool, map[string]string{input: value})
	x, ok := err.(*spec.Error)
	if !ok {
		t.Fatal(tool, input, value, err)
	}
	return x.Fields["input."+input]
}

func TestTheMenuOfARestaurant(t *testing.T) {
	t.Parallel()
	k := openKitchen(t, tableMenu)
	e := seated(t, k, `"country":"DE","currency":"EUR",`, tableDishes)
	data, message := servedTo(t, e, "get_menu", nil)
	same(t, data, `{"currency":"EUR","menu_url":"https://table.test/menu","total":4,"sections":[
		{"menu":"Lunch","name":"Starters","dishes":[
			{"name":"Tomato soup","size":"","description":"With basil","price":"6.5","dietary":["vegan","gluten-free"],"allergens":["celery"],"available":true,"url":null},
			{"name":"Nut bread","size":"","description":"","price":"3","dietary":["vegetarian"],"allergens":null,"available":null,"url":null}]},
		{"menu":"Dinner","name":"Starters","dishes":[{"name":"Oysters","size":"","description":"Price of the day","price":null,"dietary":null,"allergens":null,"available":false,"url":null}]},
		{"menu":"Dinner","name":"Mains","dishes":[{"name":"Stew","size":"","description":"","price":"18.25","dietary":null,"allergens":["milk"],"available":null,"url":null}]}]}`)
	for _, want := range []string{"does not publish the price", "does not mean that it has none"} {
		if !strings.Contains(message, want) {
			t.Errorf("%q does not say %q", message, want)
		}
	}
	if strings.Contains(message, "find_offices") {
		t.Error("it names a tool that the site does not have:", message)
	}
	for _, got := range k.requests() {
		if got != "GET table.test/menu.json" {
			t.Error("asked", got)
		}
	}

	for _, x := range []struct{ section, query, dishes string }{
		{"starters", "", "Tomato soup, Nut bread, Oysters"},
		{"Dinner", "", "Oysters, Stew"},
		{"lunch starters", "", "Tomato soup, Nut bread"},
		{"main", "", "Stew"},
		{"", "VEGAN", "Tomato soup"},
		{"", "basil tomato", "Tomato soup"},
		{"", "milk", ""}, // what a dish has to be avoided for is not what people look for
		{"dinner", "vegan", ""},
	} {
		res, err := e.Use(t.Context(), "table.test", "get_menu", map[string]string{"section": x.section, "query": x.query})
		if err != nil {
			t.Error(x, err)
			continue
		}
		var names []string
		for _, l := range res.Lines["en"] {
			if l.Href == "" {
				names = append(names, l.Title)
			}
		}
		if got := strings.Join(names, ", "); got != x.dishes || (got == "") != strings.Contains(res.Message, "No dish has those words") {
			t.Error(x, got, res.Message)
		}
	}
	if got := refusedInput(t, e, "get_menu", "section", "desserts"); got != "Choose one of these: Lunch Starters; Dinner Starters; Dinner Mains." {
		t.Error(got)
	}
}

// The prices have the currency of the site and its decimals, whatever the country of the engine.
func TestTheCurrencyOfAMenu(t *testing.T) {
	t.Parallel()
	for _, x := range []struct{ where, currency, price string }{
		{``, "USD", "1800.25"}, {`"country":"CO",`, "COP", "1800"}, {`"country":"JP",`, "JPY", "1800"}, {`"country":"CO","currency":"USD",`, "USD", "1800.25"},
	} {
		e := seated(t, openKitchen(t, `{"sections":[{"dishes":[{"name":"Rice","price":1800.25}]}]}`), x.where, tableDishes)
		data, _ := servedTo(t, e, "get_menu", nil)
		same(t, data["sections"], `[{"menu":"","name":"","dishes":[{"name":"Rice","size":"","description":"","price":"`+x.price+`","dietary":null,"allergens":null,"available":null,"url":null}]}]`)
		if data["currency"] != x.currency {
			t.Error(x, data["currency"])
		}
		if got := refusedInput(t, e, "get_menu", "section", "soups"); !strings.Contains(got, "does not divide its menu") {
			t.Error(got)
		}
	}
}

func TestALongMenu(t *testing.T) {
	t.Parallel()
	var dishes []string
	for i := range 130 {
		dishes = append(dishes, fmt.Sprintf(`{"name":"Dish %d","price":1,"allergens":["milk"]}`, i))
	}
	e := seated(t, openKitchen(t, `{"sections":[{"name":"All","dishes":[`+strings.Join(dishes, ",")+`]}]}`), "", tableDishes)
	data, message := servedTo(t, e, "get_menu", nil)
	list := data["sections"].([]any)[0].(map[string]any)["dishes"].([]any)
	if len(list) != 100 || data["total"] != 130.0 || message != "These are 100 of 130: use section or query to see the others. Sections: All." {
		t.Error(len(list), data["total"], message)
	}
}

func TestWhetherATableCanBeBooked(t *testing.T) {
	t.Parallel()
	k := openKitchen(t, tableMenu)
	e := seated(t, k, "", tableBooks)
	data, message := servedTo(t, e, "check_table_booking", nil)
	same(t, data, `{"branches":[
		{"name":"Harbor","bookable":true,"booking_url":"https://table.test/book/harbor","phone":"555 0100","least_people":2,"most_people":10,"note":""},
		{"name":"Market","bookable":false,"booking_url":null,"phone":null,"least_people":null,"most_people":null,"note":"First come, first served"},
		{"name":"Mill","bookable":true,"booking_url":null,"phone":null,"least_people":null,"most_people":null,"note":""}]}`)
	for _, want := range []string{"Nothing is booked", "instead of guessing a link", "takes no bookings"} {
		if !strings.Contains(message, want) {
			t.Errorf("%q does not say %q", message, want)
		}
	}
	for _, got := range k.requests() {
		if got != "GET table.test/branches.json" {
			t.Error("asked", got)
		}
	}
	res, err := e.Use(t.Context(), "table.test", "check_table_booking", map[string]string{"branch": "market"})
	if err != nil || len(res.Data["branches"].([]any)) != 1 || strings.Contains(res.Message, "Nothing is booked") {
		t.Error(res, err)
	}
	if got := refusedInput(t, e, "check_table_booking", "branch", "airport"); got != "Choose one of these: Harbor; Market; Mill." {
		t.Error(got)
	}
}

// A restaurant that books on the page of another company writes that address whole, and it is for every branch.
func TestATableBookedElsewhere(t *testing.T) {
	t.Parallel()
	e := seated(t, openKitchen(t, tableMenu), "", `"table_booking":[{"request":{"url":"https://table.test/branches.json"},"each":["[root] as r"],"fields":{"bookable":"true","booking_url":"=https://bookings.test/table"}}]`)
	data, _ := servedTo(t, e, "check_table_booking", map[string]string{"branch": "Harbor"})
	same(t, data, `{"branches":[{"name":"","bookable":true,"booking_url":"https://bookings.test/table","phone":null,"least_people":null,"most_people":null,"note":""}]}`)
}

// The branches and the hours are the ones of find_offices, on the same site, and the other tools say so.
func TestARestaurantWithBranches(t *testing.T) {
	t.Parallel()
	e := seated(t, openKitchen(t, tableMenu), "", tableDishes, tableBooks, tablePlaces)
	if got := namesOf(t, e, "table.test"); !slices.Equal(sorted(got...), sorted("get_menu", "check_table_booking", "find_offices")) {
		t.Error(got)
	}
	offices, _ := servedTo(t, e, "find_offices", map[string]string{"area": "harbor"})
	one := offices["offices"].([]any)[0].(map[string]any)
	tables, message := servedTo(t, e, "check_table_booking", map[string]string{"branch": one["name"].(string)})
	if one["hours"] != "Mon-Sun 12:00-22:00" || tables["branches"].([]any)[0].(map[string]any)["name"] != "Harbor" || !strings.Contains(message, "find_offices") {
		t.Error(one, tables, message)
	}
	if _, message := servedTo(t, e, "get_menu", nil); !strings.Contains(message, "find_offices") {
		t.Error(message)
	}
}

// The example reads its prices as its country writes them, and one dish with two sizes.
func TestTheExampleOfARestaurant(t *testing.T) {
	t.Parallel()
	g := coreIn(t, spec.Settings{Country: "US"}, town{trialPages, &[]fetch.Request{}}, readExample(t, "lanternablu.example"))
	res, err := ask(t, g, "lanternablu.example", "get_menu", map[string]string{"section": "vini"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range res.Lines["en"] {
		got = append(got, l.Title+" "+l.Side)
	}
	if want := []string{"Rosso della casa Calice EUR 4", "Rosso della casa Bottiglia EUR 1,018", "See the menu on the official page "}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}
