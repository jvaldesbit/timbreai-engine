package engine_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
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

func init() {
	maps.Copy(trialPages, map[string]string{
		"https://entradasdelsur.example/api/eventos?": `{"eventos":[{"nombre":"La casa vacía","tipo":"Teatro","slug":"la-casa-vacia","artistas":["Compañía del Río"],"desde":"$ 8.000","hasta":"$ 22.500",
			"recinto":{"nombre":"Teatro del Río","ciudad":"Valdivia","direccion":"Calle Uno 10"},"funciones":[{"id":1,"inicio":"2027-01-08T20:00:00-03:00","agotada":true},{"id":2,"inicio":"2027-01-09T20:00:00-03:00","agotada":false}]}]}`,
		"https://entradasdelsur.example/api/evento/": `{"id":7,"nombre":"La casa vacía","tipo":"Teatro","slug":"la-casa-vacia","edades":"Mayores de 12","recinto":{"nombre":"Teatro del Río","ciudad":"Valdivia","direccion":"Calle Uno 10"},
			"funciones":[{"id":1,"inicio":"2027-01-08T20:00:00-03:00","agotada":true},{"id":2,"inicio":"2027-01-09T20:00:00-03:00","agotada":false}]}`,
		"https://entradasdelsur.example/api/evento/7/funcion/2/": `{"localidades":[{"nombre":"Platea","numerada":true,"precio":"$ 20.000","cargo":"$ 2.500"},{"nombre":"Galería","precio":"$ 8.000","cargo":"$ 1.000"}]}`,
	})
}

// ticketSite is a made-up site that sells tickets. It says its currency, and then come the reads of its tickets and of its dates.
const ticketSite = `{"site":"tickets.test","name":"Tickets","category":"entertainment","home":"https://tickets.test/",%[1]s"reads":{
	"event_dates":[%[3]s],
	"event":[{"request":{"url":"https://tickets.test/api/event/{key(after(pathof(event), '/event/'))}"},"absent":true,"each":["root.dates as d"],
		"fields":{"id":"root.id","date_id":"d.id","name":"root.name","kind":"root.kind","description":"root.text","ages":"root.ages","organizer":"root.by","day":"d.day","clock":"d.at","last_day":"d.last","venue":"d.venue","city":"d.city",
			"address":"d.address","price_from":"amount(root.low)","price_to":"amount(root.high)","fees":"root.fees","status":"d.status","sold_out":"d.out","url":"=https://tickets.test/event/{key(root.slug)}?date={key(d.id)}"}}]%[2]s}}`

// ticketDates asks that site in another way when there is a city, as an address takes no empty value.
const ticketDates = `{"when":"city == ''","request":{"url":"https://tickets.test/api/search?from={from}&until={until}"},` + dateFields + `},
	{"when":"city != ''","request":{"url":"https://tickets.test/api/search?city={escape(city)}&from={from}&until={until}"},` + dateFields + `}`

const dateFields = `"each":["root as e"],
	"fields":{"name":"e.name","kind":"e.kind","about":"e.with","day":"e.day","clock":"e.at","last_day":"e.last","venue":"e.venue","city":"e.city","price_from":"amount(e.low)","price_to":"amount(e.high)",
		"free_entry":"e.free","status":"e.status","sold_out":"e.out","url":"=https://tickets.test/event/{key(e.slug)}"}`

const ticketSections = `,"event_tickets":[{"request":{"url":"https://tickets.test/api/tickets?event={id}&date={date_id}&day={day}"},"each":["root as s"],
	"fields":{"name":"s.name","kind":"s.kind","day":"s.day","price":"amount(s.price)","fee":"amount(s.fee)","total":"amount(s.total)","fees":"s.fees","free_entry":"s.free","left":"s.left","sold_out":"s.out"}}]`

var ticketPages = map[string]string{
	"/api/search": `[
		{"name":"River Songs","kind":"Concert","with":"Ana Mora, U2 Tribute","slug":"river-songs","day":"2099-03-02","at":"20:00","venue":"Green Hall","city":"Green Bay","low":"40.50","high":"120","out":false},
		{"name":"River Songs","kind":"Concert","with":"Ana Mora, U2 Tribute","slug":"river-songs","day":"2099-03-01","at":"8:30 PM","venue":"Green Hall","city":"Green Bay","low":"35","high":"90","out":true},
		{"name":"The Long Show","kind":"Exhibition","slug":"long-show","day":"2098-01-01","last":"2099-12-31","venue":"City Museum","city":"Green Bay","free":true},
		{"name":"Cup Final","kind":"Sports","slug":"cup-final","day":"2099-03-01","at":"15:00","venue":"North Field","city":"Oak Town","low":"25","status":"Postponed"},
		{"name":"Open Talk","kind":"Talk","slug":"open-talk","day":"2099-03-03","venue":"Library","city":"Oak Town","low":"0"},
		{"name":"Much Later","kind":"Talk","slug":"much-later","day":"2099-08-01","city":"Green Bay"},
		{"name":"No day yet","kind":"Talk","slug":"no-day","city":"Green Bay"}]`,
	"/api/event/river-songs": `{"id":"77","slug":"river-songs","name":"River Songs","kind":"Concert","text":"Songs of the river.","ages":"12+","by":"Green Shows","low":"35","high":"120","dates":[
		{"id":"d2","day":"2099-03-02","at":"21:00","venue":"Green Hall","city":"Green Bay","address":"1 Pier St","out":false},
		{"id":"d1","day":"2099-03-01","at":"20:30","venue":"Green Hall","city":"Green Bay","address":"1 Pier St","out":true},
		{"id":"d0","day":"2020-03-01","at":"20:30","venue":"Green Hall","city":"Green Bay"},
		{"id":"d3","day":"2099-03-02","at":"16:00","venue":"Oak House","city":"Oak Town","address":"2 Hall Rd","status":"New venue"}]}`,
	"/api/event/long-show": `{"id":"9","slug":"long-show","name":"The Long Show","fees":"No fees","dates":[{"id":"run","day":"2020-01-01","last":"2099-12-31","venue":"City Museum"}]}`,
	"/api/event/gone":      `{"id":"8","slug":"gone","name":"Gone","dates":[{"id":"old","day":"2020-01-01"}]}`,
	"/api/event/soon":      `{"id":"6","slug":"soon","name":"Soon","dates":[{"id":"x"}]}`,
	"/api/tickets?d3": `[
		{"name":"Stalls","kind":"Numbered","price":"100","fee":"12.50","left":4},
		{"name":"Balcony","price":"40.50"},
		{"name":"Box","price":"30","total":"33","left":0},
		{"name":"Stage","price":0},
		{"name":"Another day","day":"2099-03-01","price":"1"}]`,
	"/api/tickets?d1":  `[{"name":"Stalls","price":"100","fee":"0","out":true}]`,
	"/api/tickets?run": `[{"name":"Entrance","free":true}]`,
	"/api/event/quiet": `{"id":"5","slug":"quiet","name":"Quiet","dates":[{"id":"q","day":"2099-05-01"}]}`,
	"/api/tickets?q":   `[]`,
}

// ticketEngine reads that site from a test server, over a real client, and tells what the site was asked.
func ticketEngine(t *testing.T, site string, s spec.Settings) (*engine.Engine, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.RequestURI())
		mu.Unlock()
		at := r.URL.Path
		if x := r.URL.Query().Get("date"); x != "" {
			at += "?" + x
		}
		page, ok := ticketPages[at]
		if !ok {
			http.NotFound(w, r)
			return
		}
		kind := "application/json"
		if strings.HasPrefix(page, "<") {
			kind = "text/html; charset=utf-8"
		}
		w.Header().Set("Content-Type", kind)
		fmt.Fprint(w, page)
	}))
	t.Cleanup(srv.Close)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // a fake site
	tr.DialContext = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	e, err := engine.NewForTest(engine.WithSender(&fetch.Client{HTTP: &http.Client{Transport: tr}}), engine.WithSettings(s))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON([]byte(site)); err != nil {
		t.Fatal(err)
	}
	return e, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string{}, asked...) }
}

type ticketAnswer struct {
	Message string         `json:"message"`
	Data    map[string]any `json:"data"`
}

// askTickets asks over MCP and over plain HTTP, which have to answer the same. The text is what both said.
func askTickets(t *testing.T, e *engine.Engine, tool string, in map[string]any) (ticketAnswer, string) {
	t.Helper()
	input, _ := json.Marshal(in)
	plain := askIn(t.Context(), openapi.Handler(e, openapi.Options{Server: "https://agents.test", Version: "1"}), http.MethodPost, "/sites/tickets.test/actions/"+tool, `{"input":`+string(input)+`}`)
	over := askIn(t.Context(), mcp.Handler(e, mcp.Options{Version: "1"}), http.MethodPost, "/",
		fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"use_site_action","arguments":{"site":"tickets.test","action":%q,"input":%s}}}`, tool, input))
	var a ticketAnswer
	var b struct {
		Result struct {
			IsError           bool
			StructuredContent ticketAnswer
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

func namesIn(list any) (out []string) {
	rows, _ := list.([]any)
	for _, x := range rows {
		out = append(out, x.(map[string]any)["name"].(string))
	}
	return out
}

const inDollars = `"country":"US","currency":"USD",`

func TestSearchEvents(t *testing.T) {
	t.Parallel()
	e, asked := ticketEngine(t, fmt.Sprintf(ticketSite, inDollars, ticketSections, ticketDates), spec.Settings{Country: "US"})
	res, _ := askTickets(t, e, "search_events", map[string]any{"city": "green bay", "from_date": "2099-03-01", "to_date": "2099-03-31"})
	if got := asked()[0]; got != "/api/search?city=green%20bay&from=2099-03-01&until=2099-03-31" {
		t.Error("it asked", got)
	}
	// The dates of an event come together, and a run that began before is still on.
	sameJSON(t, "events", res.Data, `{"city":"green bay","from_date":"2099-03-01","to_date":"2099-03-31","currency":"USD","events":[
		{"name":"River Songs","kind":"Concert","dates":[{"date":"2099-03-01","last_date":null,"time":"8:30 PM","status":null,"sold_out":true},{"date":"2099-03-02","last_date":null,"time":"8:00 PM","status":null,"sold_out":false}],
			"dates_found":2,"venue":"Green Hall","city":"Green Bay","area":null,"address":null,"price_from":"35","price_to":"120","free_entry":null,"sold_out":false,"url":"https://tickets.test/event/river-songs"},
		{"name":"The Long Show","kind":"Exhibition","dates":[{"date":"2098-01-01","last_date":"2099-12-31","time":null,"status":null,"sold_out":null}],
			"dates_found":1,"venue":"City Museum","city":"Green Bay","area":null,"address":null,"price_from":null,"price_to":null,"free_entry":true,"sold_out":null,"url":"https://tickets.test/event/long-show"}]}`)
	says(t, res.Message, []string{"Nothing is held", "get_event", "fees may be added"}, []string{"gives no price"})

	days := func(more map[string]any) map[string]any {
		in := map[string]any{"from_date": "2099-03-01", "to_date": "2099-03-31"}
		maps.Copy(in, more)
		return in
	}
	for _, x := range []struct {
		in      map[string]any
		names   string
		yes, no []string
	}{
		{days(nil), "[Cup Final River Songs The Long Show Open Talk]", []string{"do not suppose that they are free"}, nil},
		{days(map[string]any{"query": "ana mora"}), "[River Songs]", nil, []string{"none with those words"}},
		{days(map[string]any{"query": "U2"}), "[River Songs]", nil, nil},
		{days(map[string]any{"query": "north field"}), "[Cup Final]", nil, nil},
		{days(map[string]any{"query": "opera", "city": "Oak Town"}), "[]", []string{"none with those words", "The site calls them: Sports, Talk"}, []string{"Nothing is held", "list_movies"}},
		{days(map[string]any{"city": "Elsewhere"}), "[]", []string{"no events in Elsewhere", "It has some in: ", "Oak Town"}, []string{"Nothing is held"}},
		{map[string]any{"from_date": "2099-03-02", "to_date": "2099-03-02", "query": "concert"}, "[River Songs]", nil, nil},
		{map[string]any{"from_date": "2100-03-01"}, "[]", []string{"between 2100-03-01 and 2101-03-01"}, []string{"Nothing is held"}},
	} {
		res, _ := askTickets(t, e, "search_events", x.in)
		if got := fmt.Sprint(namesIn(res.Data["events"])); got != x.names {
			t.Error(x.in, got)
		}
		says(t, res.Message, x.yes, x.no)
	}
}

func TestTheDaysOfAnEvent(t *testing.T) {
	t.Parallel()
	e, asked := ticketEngine(t, fmt.Sprintf(ticketSite, "", ticketSections, ticketDates), spec.Settings{})
	for _, x := range []struct {
		tool        string
		in          map[string]any
		field, want string
	}{
		{"search_events", map[string]any{"from_date": "2099-03-02", "to_date": "2099-03-01"}, "to_date", "cannot go before the first one"},
		{"search_events", map[string]any{"to_date": "2020-03-01"}, "to_date", "cannot go before the first one"},
		{"search_events", map[string]any{"from_date": "2020-03-01", "to_date": "2099-03-01"}, "from_date", "That day has passed."},
		{"search_events", map[string]any{"from_date": "2099-02-30"}, "from_date", "2026-12-31"},
		{"get_event", map[string]any{"event": "https://tickets.test/event/river-songs", "date": "2020-03-01"}, "date", "That day has passed."},
		{"get_event", map[string]any{"event": "https://other.test/event/river-songs"}, "event", "as search_events returns it"},
		{"get_event", map[string]any{"event": "River Songs"}, "event", "as search_events returns it"},
	} {
		if res, raw := askTickets(t, e, x.tool, x.in); res.Data != nil || strings.Count(raw, x.want) < 2 || strings.Count(raw, x.field) < 2 {
			t.Error(x, raw)
		}
	}
	if len(asked()) > 0 {
		t.Error("it visited the site:", asked())
	}
}

func TestGetAnEvent(t *testing.T) {
	t.Parallel()
	e, asked := ticketEngine(t, fmt.Sprintf(ticketSite, inDollars, ticketSections, ticketDates), spec.Settings{Country: "US"})
	in := map[string]any{"event": "https://tickets.test/event/river-songs"}
	// The next date is sold out, so it tells the tickets of the one after it, at the venue of that one.
	res, _ := askTickets(t, e, "get_event", in)
	if got := asked(); len(got) < 2 || got[0] != "/api/event/river-songs" || got[1] != "/api/tickets?event=77&date=d3&day=2099-03-02" {
		t.Error("it asked", got)
	}
	tickets, dates := res.Data["tickets"], res.Data["dates"]
	delete(res.Data, "tickets")
	delete(res.Data, "dates")
	sameJSON(t, "event", res.Data, `{"name":"River Songs","kind":"Concert","description":"Songs of the river.","ages":"12+","organizer":"Green Shows","venue":"Oak House","city":"Oak Town","address":"2 Hall Rd",
		"date":"2099-03-02","time":"4:00 PM","status":"New venue","sold_out":false,"price_from":"35","price_to":"120","currency":"USD","buy_url":"https://tickets.test/event/river-songs?date=d3"}`)
	sameJSON(t, "dates", dates, `[
		{"date":"2099-03-01","last_date":null,"time":"8:30 PM","venue":"Green Hall","city":"Green Bay","status":null,"sold_out":true},
		{"date":"2099-03-02","last_date":null,"time":"4:00 PM","venue":"Oak House","city":"Oak Town","status":"New venue","sold_out":null},
		{"date":"2099-03-02","last_date":null,"time":"9:00 PM","venue":"Green Hall","city":"Green Bay","status":null,"sold_out":false}]`)
	sameJSON(t, "tickets", tickets, `[
		{"name":"Balcony","kind":null,"price":"40.5","fee":null,"total":null,"fees":null,"free_entry":null,"left":null,"sold_out":null,"url":null},
		{"name":"Stalls","kind":"Numbered","price":"100","fee":"12.5","total":"112.5","fees":null,"free_entry":null,"left":4,"sold_out":false,"url":null},
		{"name":"Stage","kind":null,"price":null,"fee":null,"total":null,"fees":null,"free_entry":null,"left":null,"sold_out":null,"url":null},
		{"name":"Box","kind":null,"price":"30","fee":null,"total":"33","fees":null,"free_entry":null,"left":0,"sold_out":true,"url":null}]`)
	says(t, res.Message, []string{"Nothing is held", "buy_url", "given 3 times", "New venue", "without total", "without price or total"}, []string{"sold out."})

	in["date"] = "2099-03-01"
	res, _ = askTickets(t, e, "get_event", in)
	if res.Data["sold_out"] != true || res.Data["time"] != "8:30 PM" {
		t.Error(res.Data)
	}
	says(t, res.Message, []string{"shows it as sold out."}, []string{"without total"})
	in["date"], in["time"] = "2099-03-02", "21:00"
	// The tickets of that one cannot be read: the rest still comes.
	res, _ = askTickets(t, e, "get_event", in)
	if _, there := res.Data["tickets"]; there || res.Data["venue"] != "Green Hall" || res.Data["sold_out"] != false {
		t.Error(res.Data)
	}
	says(t, res.Message, []string{"could not be read now"}, []string{"does not publish its sections"})

	for _, x := range []struct{ field, value, want string }{
		{"time", "22:00", "Its times: 4:00 PM, 9:00 PM"},
		{"date", "2099-03-05", "Its days: 2099-03-01, 2099-03-02"},
		{"event", "https://tickets.test/event/nothing", "has no event there"},
	} {
		in[x.field] = x.value
		if res, raw := askTickets(t, e, "get_event", in); res.Data != nil || strings.Count(raw, x.want) < 2 {
			t.Error(x, raw)
		}
	}
}

// What an event does not say is told as unknown, and never as free, sold out or for sale.
func TestWhatAnEventDoesNotSay(t *testing.T) {
	t.Parallel()
	e, _ := ticketEngine(t, fmt.Sprintf(ticketSite, inDollars, ticketSections, ticketDates), spec.Settings{Country: "US"})
	for _, x := range []struct {
		event, date string
		sold, buy   any
		yes, no     []string
	}{
		{"gone", "", nil, nil, []string{"have passed"}, []string{"Nothing is held", "buy_url"}},
		{"soon", "", nil, "https://tickets.test/event/soon?date=x", []string{"does not say its date yet"}, []string{"sold out.", "Nothing is held"}},
		{"quiet", "2099-05-01", nil, "https://tickets.test/event/quiet?date=q", []string{"lists no tickets", "does not mean that it is sold out"}, []string{"The site shows it as sold out.", "Nothing is held"}},
		{"long-show", "2099-05-01", nil, "https://tickets.test/event/long-show?date=run", []string{"Nothing is held"}, []string{"without price", "without total", "for another"}},
	} {
		res, _ := askTickets(t, e, "get_event", map[string]any{"event": "https://tickets.test/event/" + x.event, "date": x.date})
		if day, _ := res.Data["date"].(string); day != x.date || res.Data["sold_out"] != x.sold || res.Data["buy_url"] != x.buy {
			t.Error(x.event, res.Data)
		}
		says(t, res.Message, x.yes, x.no)
	}

	e, _ = ticketEngine(t, fmt.Sprintf(ticketSite, inDollars, "", ticketDates), spec.Settings{Country: "US"})
	res, _ := askTickets(t, e, "get_event", map[string]any{"event": "https://tickets.test/event/river-songs"})
	if _, there := res.Data["tickets"]; there || res.Data["price_from"] != "35" || res.Data["price_to"] != "120" {
		t.Error(res.Data)
	}
	says(t, res.Message, []string{"does not publish its sections"}, []string{"could not be read"})
}

// The prices are in the currency of the site, whatever the country of the engine.
func TestTheCurrencyOfAnEvent(t *testing.T) {
	t.Parallel()
	for _, x := range []struct{ says, country, currency, low, total string }{
		{`"country":"JP",`, "US", "JPY", "40", "112"},
		{`"currency":"EUR",`, "MX", "EUR", "40.5", "112.5"},
		{"", "US", "USD", "40.5", "112.5"},
	} {
		e, _ := ticketEngine(t, fmt.Sprintf(ticketSite, x.says, ticketSections, ticketDates), spec.Settings{Country: x.country})
		res, _ := askTickets(t, e, "search_events", map[string]any{"query": "river", "from_date": "2099-03-02", "to_date": "2099-03-02"})
		if one := res.Data["events"].([]any)[0].(map[string]any); res.Data["currency"] != x.currency || one["price_from"] != x.low {
			t.Error(x, res.Data["currency"], one)
		}
		res, _ = askTickets(t, e, "get_event", map[string]any{"event": "https://tickets.test/event/river-songs"})
		if one := res.Data["tickets"].([]any)[1].(map[string]any); res.Data["currency"] != x.currency || one["total"] != x.total {
			t.Error(x, res.Data["currency"], one)
		}
	}
}

// A page that describes its events with schema.org is enough, and its hours stay the ones of the venue.
func TestEventsThatAPageDescribes(t *testing.T) { // not in parallel: it adds a page to the ones of every test
	ticketPages["/agenda"] = `<html><script type="application/ld+json">[{"@type":"MusicEvent","name":"Night of Strings","startDate":"2099-03-01T20:00:00+09:00","url":"https://tickets.test/event/strings",
		"location":{"name":"Small Hall","address":{"addressLocality":"Green Bay","streetAddress":"3 Mill Ln"}},"offers":{"lowPrice":"15","highPrice":"45","availability":"https://schema.org/SoldOut"}}]</script></html>`
	e, _ := ticketEngine(t, `{"site":"tickets.test","name":"Tickets","category":"entertainment","currency":"USD","home":"https://tickets.test/","reads":{"event_dates":[{"request":{"url":"https://tickets.test/agenda","format":"jsonld"},
		"each":["root as e"],"where":["e.startDate != nil"],"fields":{"name":"e.name","day":"before(e.startDate, 'T')","clock":"cut(after(e.startDate, 'T'), 5)","venue":"e.location.name","city":"e.location.address.addressLocality",
		"address":"e.location.address.streetAddress","price_from":"amount(e.offers.lowPrice)","price_to":"amount(e.offers.highPrice)","sold_out":"e.offers.availability == nil ? nil : e.offers.availability endsWith 'SoldOut'","url":"=https://tickets.test/event/{key(after(pathof(e.url), '/event/'))}"}}]}}`, spec.Settings{Country: "US"})
	res, _ := askTickets(t, e, "search_events", map[string]any{"city": "Green Bay", "from_date": "2099-03-01"})
	sameJSON(t, "events", res.Data["events"], `[{"name":"Night of Strings","kind":null,"dates":[{"date":"2099-03-01","last_date":null,"time":"8:00 PM","status":null,"sold_out":true}],"dates_found":1,"venue":"Small Hall","city":"Green Bay",
		"area":null,"address":"3 Mill Ln","price_from":"15","price_to":"45","free_entry":null,"sold_out":true,"url":"https://tickets.test/event/strings"}]`)
	says(t, res.Message, nil, []string{"get_event"})
}

// A site with both trades keeps its movies in their own tools.
func TestEventsNextToMovies(t *testing.T) {
	t.Parallel()
	movies := ticketDates + `],"movies":[{"request":{"url":"https://tickets.test/api/movies"},"each":["root as m"],"fields":{"id":"m.id","title":"m.title"}}`
	e, asked := ticketEngine(t, fmt.Sprintf(ticketSite, inDollars, "", movies), spec.Settings{Country: "US"})
	res, _ := askTickets(t, e, "search_events", map[string]any{"query": "the last picture", "from_date": "2099-03-01"})
	says(t, res.Message, []string{"use list_movies"}, nil)
	for _, x := range asked() {
		if strings.Contains(x, "movies") {
			t.Error("it asked", x)
		}
	}
}

func TestTheExampleOfAnEvent(t *testing.T) {
	t.Parallel()
	g := coreIn(t, spec.Settings{Country: "CL", Language: "es"}, town{trialPages, &[]fetch.Request{}}, readExample(t, "entradasdelsur.example"))
	d, err := spec.ParseDefinition([]byte(readExample(t, "entradasdelsur.example")))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := g.Try(t.Context(), engine.Plain{Definition: d}); err != nil || len(out.Answers) != 2 {
		t.Error("both tools should answer:", out, err)
	}
	found, err := ask(t, g, "entradasdelsur.example", "search_events", map[string]string{"query": "compañia", "city": "valdivia"})
	if err != nil {
		t.Fatal(err)
	}
	if x := found.Lines["es"]; len(x) != 1 || !strings.Contains(x[0].Side, "8.000") || !strings.Contains(x[0].Side, "22.500") {
		t.Errorf("%+v", x)
	}
	res, err := ask(t, g, "entradasdelsur.example", "get_event", map[string]string{"event": "https://entradasdelsur.example/evento/la-casa-vacia"})
	if err != nil {
		t.Fatal(err)
	}
	if one := res.Data["tickets"].([]any)[0].(map[string]any); one["name"] != "Galería" || one["total"] != "9000" || res.Data["currency"] != "CLP" || res.Data["date"] != "2027-01-09" {
		t.Error(res.Data)
	}
	if x := res.Lines["es"]; len(x) != 4 || x[1].Title != "Galería (General)" || x[3].Href == "" {
		t.Errorf("%+v", x)
	}
	for l, word := range map[string]string{"en": "Nothing is held", "es": "No hay nada apartado", "pt": "Nada está reservado"} {
		r, _ := g.Known("entradasdelsur.example")
		res, err := g.Use(spec.WithLanguage(t.Context(), l), r, "get_event", map[string]string{"event": "https://entradasdelsur.example/evento/la-casa-vacia"})
		if err != nil || !strings.Contains(res.Message, word) {
			t.Error(l, err, res.Message)
		}
	}
}
