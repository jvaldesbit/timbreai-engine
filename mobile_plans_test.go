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
		"https://ondaclara.example/api/planes": `{"planes":[
			{"slug":"clara-30","nombre":"Clara 30","tipo":"Pospago","esim":true,"precio":"S/ 39.90","precio_regular":"S/ 49.90","promocion":"Por 6 meses","datos":"30 GB","al_agotar":"Sigue a 256 kbps","minutos":"Ilimitados","red":"5G","permanencia_meses":0},
			{"slug":"chip-7","nombre":"Chip 7","tipo":"Prepago","precio":"S/ 5.00","datos":"500 MB","minutos":"100","vigencia_dias":7,"apps_sin_consumo":["Mensajes"]}]}`,
		"https://ondaclara.example/api/esim-viajes": `{"paquetes":[{"slug":"viaje-sur","nombre":"Viaje Sur","precio":"USD 12.00","datos":"5 GB","dias":15,"paises":["Chile","Argentina"]}]}`,
		"https://ondaclara.example/api/plan/clara-30": `{"slug":"clara-30","nombre":"Clara 30","tipo":"Pospago","esim":true,"precio":"S/ 39.90","precio_regular":"S/ 49.90","promocion":"Por 6 meses","datos":"30 GB","al_agotar":"Sigue a 256 kbps",
			"minutos":"Ilimitados","red":"5G","permanencia_meses":0,"condiciones":["Solo líneas nuevas"],"letra_pequena":"Precio con débito automático."}`,
	})
}

// planSite is a made-up carrier. What it says of its country and its currency comes first.
const planSite = `{"site":"carrier.test","name":"Carrier","category":"technology","home":"https://carrier.test/",%s"reads":{
	"plans":[{"when":"destination == ''","request":{"url":"https://carrier.test/api/plans?kind={either(kind, 'all')}&gb={data_gb}&top={max_price}&days={days}"},` + planRows + `}},
		{"when":"destination != ''","request":{"url":"https://carrier.test/api/plans?to={escape(destination)}&days={days}"},` + planRows + `}}],
	"plan":[{"request":{"url":"https://carrier.test/api/plan/{key(either(after(pathof(plan), '/plan/'), plan))}"},"absent":true,` + planRows + `,
		"description":"p.text","extra_data":"p.extra","activation":"p.start","conditions":"p.terms","fine_print":"p.small","terms_url":"=https://carrier.test/terms/{key(p.id)}"}}]}}`

const planRows = `"each":["root as p"],"fields":{"id":"p.id","name":"p.name","kind":"p.kind","esim":"p.esim","price":"amount(p.price)","regular_price":"amount(p.was)","price_note":"p.note","taxes":"p.taxes","currency":"p.money","free":"p.free",
	"charged":"p.every","data":"p.data","data_gb":"p.gb","unlimited_data":"p.endless","after_data":"p.after","minutes":"p.min","unlimited_minutes":"p.talk","messages":"p.sms","valid_days":"p.lasts","free_apps":"p.apps",
	"included":"p.with","roaming":"p.abroad","network":"p.net","contract":"p.contract","contract_months":"p.months","destinations":"p.where","url":"=https://carrier.test/plan/{key(p.id)}","port_url":"=https://carrier.test/{p.ports ? 'port' : nil}"`

const planBasic = `{"id":"basic","name":"Basic","kind":"postpaid","esim":true,"price":"20.50","was":"25","note":"For 6 months","taxes":"Plus taxes","every":"monthly","data":"10 gigas","gb":10,"after":"Slows down to 128 kbps","min":300,"talk":false,
	"sms":"100","apps":["Chat"],"with":"Voicemail","abroad":"In 20 countries","net":"5G","contract":"12 months","months":12,"ports":true%s}`

var planPages = map[string]string{
	"/api/plans": `[` + fmt.Sprintf(planBasic, "") + `,
		{"id":"endless","name":"Endless","kind":"postpaid","esim":false,"price":"45","every":"monthly","endless":true,"months":0},
		{"id":"week","name":"Week pack","kind":"prepaid","price":"4","every":"once","data":"500 megas","gb":0.5,"lasts":7},
		{"id":"quiet","name":"Quiet","price":"0"},
		{"id":"gift","name":"Gift","kind":"prepaid","free":true,"gb":1,"lasts":3,"every":"once"},
		{"id":"trip","name":"Trip","kind":"travel","esim":true,"price":"9","every":"once","gb":5,"lasts":15,"where":["Northland","Southland"]},
		{"id":"isle","name":"Isle daily","kind":"travel","esim":true,"price":"2","every":"daily","gb":3,"where":["Northland Islands","Guava"]},
		{"id":"euro","name":"Foreign money","kind":"travel","esim":true,"price":"3","money":"eur","every":"once","gb":8,"lasts":30,"where":["Southland"]},
		{"id":"nowhere","name":"Nowhere said","kind":"travel","esim":true,"price":"8","every":"once","gb":5,"lasts":10}]`,
	"/api/plan/basic": `[` + fmt.Sprintf(planBasic, `,"text":"For one line.","extra":"3 per gigabyte","start":"The same day","terms":["New lines only","Automatic payment"],"small":"Prices change each year."`) + `]`,
	"/api/plan/quiet": `[{"id":"quiet","name":"Quiet","price":"0"}]`,
	// This one answers any id with the whole list, or with another plan.
	"/api/plan/trip":  `[{"id":"basic","name":"Basic"},{"id":"trip","name":"Trip","kind":"travel","endless":true}]`,
	"/api/plan/other": `[{"id":"basic","name":"Basic"}]`,
	"/api/plan/none":  `[]`,
}

// planEngine reads that carrier from a test server, over a real client, and tells what it was asked.
func planEngine(t *testing.T, says string, s spec.Settings) (*engine.Engine, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.Method+" "+r.URL.RequestURI())
		mu.Unlock()
		page, ok := planPages[r.URL.Path]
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
	e, err := engine.NewForTest(engine.WithSender(&fetch.Client{HTTP: &http.Client{Transport: tr}}), engine.WithSettings(s))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON([]byte(fmt.Sprintf(planSite, says))); err != nil {
		t.Fatal(err)
	}
	return e, func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(asked) }
}

type planAnswer struct {
	Message string         `json:"message"`
	Data    map[string]any `json:"data"`
}

// askPlans asks over MCP and over plain HTTP, which have to answer the same. The text is what both said.
func askPlans(t *testing.T, e *engine.Engine, tool string, in map[string]any) (planAnswer, string) {
	t.Helper()
	input, _ := json.Marshal(in)
	plain := askIn(t.Context(), openapi.Handler(e, openapi.Options{Server: "https://agents.test", Version: "1"}), http.MethodPost, "/sites/carrier.test/actions/"+tool, `{"input":`+string(input)+`}`)
	over := askIn(t.Context(), mcp.Handler(e, mcp.Options{Version: "1"}), http.MethodPost, "/",
		fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"use_site_action","arguments":{"site":"carrier.test","action":%q,"input":%s}}}`, tool, input))
	var a planAnswer
	var b struct {
		Result struct {
			IsError           bool
			StructuredContent planAnswer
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

const planMoney = `"country":"US","currency":"USD",`

func TestListMobilePlans(t *testing.T) {
	t.Parallel()
	e, asked := planEngine(t, planMoney, spec.Settings{Country: "US"})
	res, _ := askPlans(t, e, "list_mobile_plans", map[string]any{"kind": "postpaid", "data_gb": 5, "max_price": 30})
	if got := asked()[0]; got != "GET /api/plans?kind=postpaid&gb=5&top=30&days=0" {
		t.Error("it asked", got)
	}
	sameJSON(t, "plans", res.Data, `{"kind":"postpaid","plans":[{"id":"basic","name":"Basic","kind":"postpaid","esim":true,"price":"20.5","regular_price":"25","currency":"USD","charged":"monthly","price_for_days":null,"free":null,
		"price_note":"For 6 months","taxes":"Plus taxes","data":"10 gigas","data_gb":10,"unlimited_data":null,"after_data":"Slows down to 128 kbps","minutes":"300","unlimited_minutes":false,"messages":"100","unlimited_messages":null,
		"valid_days":null,"free_apps":["Chat"],"included":["Voicemail"],"roaming":"In 20 countries","network":"5G","contract":"12 months","contract_months":12,"destinations":null,"destinations_total":null,
		"buy_url":"https://carrier.test/plan/basic","port_url":"https://carrier.test/port","url":"https://carrier.test/plan/basic"}]}`)
	says(t, res.Message, []string{"Nothing is ordered", "never as unlimited", "get_mobile_plan", "Others may fit", "Quiet"}, []string{"Unlimited data can", "same rate", "another currency"})

	for _, x := range []struct {
		in      map[string]any
		names   string
		yes, no []string
	}{
		// The cheapest first, then the ones in other money and the ones without a price.
		{map[string]any{}, "[Gift Isle daily Week pack Nowhere said Trip Basic Endless Foreign money Quiet]", []string{"same rate", "another currency", "Unlimited data can"}, []string{"Others may fit"}},
		{map[string]any{"kind": "esim"}, "[Isle daily Nowhere said Trip Basic Foreign money]", []string{"Others may fit", "Week pack", "Quiet"}, []string{"Endless"}},
		{map[string]any{"kind": "travel", "max_price": 8}, "[Isle daily Nowhere said]", []string{"a price in USD): Foreign money, Quiet."}, nil},
		{map[string]any{"data_gb": 9}, "[Basic Endless]", []string{"Others may fit", "Quiet"}, nil},
		{map[string]any{"kind": "travel", "data_gb": 100}, "[]", []string{"There are 4 of those, but none"}, []string{"Nothing is ordered"}},
		// Days: what renews lasts, and a pack has to.
		{map[string]any{"days": 10, "kind": "prepaid"}, "[]", []string{"none that the site shows"}, nil},
		{map[string]any{"days": 10, "kind": "postpaid"}, "[Basic Endless]", nil, nil},
		// A place by its whole name first, and by a part of it only when no plan has the whole.
		{map[string]any{"destination": "northland", "days": 10}, "[Trip]", []string{"Others may fit", "Nowhere said"}, []string{"Isle daily"}},
		{map[string]any{"destination": "Islands"}, "[Isle daily]", nil, nil},
		{map[string]any{"destination": "Gu"}, "[]", []string{"names Gu among", "Northland Islands, Guava"}, []string{"Nothing is ordered"}},
		{map[string]any{"destination": "Southland"}, "[Trip Foreign money]", []string{"another currency"}, nil},
	} {
		res, _ := askPlans(t, e, "list_mobile_plans", x.in)
		if got := fmt.Sprint(namesIn(res.Data["plans"])); got != x.names {
			t.Error(x.in, got)
		}
		says(t, res.Message, x.yes, x.no)
	}
}

// A daily price counts for all the days, in what it costs and against the ceiling.
func TestAPlanChargedByDay(t *testing.T) {
	t.Parallel()
	e, asked := planEngine(t, planMoney, spec.Settings{Country: "US"})
	in := map[string]any{"destination": "Guava", "days": 5, "max_price": 10}
	res, _ := askPlans(t, e, "list_mobile_plans", in)
	one := res.Data["plans"].([]any)[0].(map[string]any)
	if one["price"] != "2" || one["price_for_days"] != "10" || one["charged"] != "daily" || !reflect.DeepEqual(one["destinations"], []any{"Guava"}) || one["destinations_total"] != 2.0 {
		t.Error(one)
	}
	if got := asked()[0]; got != "GET /api/plans?to=Guava&days=5" {
		t.Error("it asked", got)
	}
	says(t, res.Message, []string{"the daily price for 5 days"}, nil)
	in["days"] = 6
	if res, _ = askPlans(t, e, "list_mobile_plans", in); len(res.Data["plans"].([]any)) != 0 {
		t.Error(res.Data)
	}
}

func TestGetAMobilePlan(t *testing.T) {
	t.Parallel()
	e, asked := planEngine(t, planMoney, spec.Settings{Country: "US"})
	for _, id := range []string{"basic", "https://carrier.test/plan/basic"} {
		res, _ := askPlans(t, e, "get_mobile_plan", map[string]any{"plan": id})
		sameJSON(t, "plan", res.Data, `{"id":"basic","name":"Basic","kind":"postpaid","esim":true,"price":"20.5","regular_price":"25","currency":"USD","charged":"monthly","price_note":"For 6 months","taxes":"Plus taxes",
			"data":"10 gigas","data_gb":10,"after_data":"Slows down to 128 kbps","minutes":"300","unlimited_minutes":false,"messages":"100","free_apps":["Chat"],"included":["Voicemail"],"roaming":"In 20 countries","network":"5G",
			"contract":"12 months","contract_months":12,"buy_url":"https://carrier.test/plan/basic","port_url":"https://carrier.test/port","url":"https://carrier.test/plan/basic","description":"For one line.",
			"extra_data":"3 per gigabyte","activation":"The same day","conditions":["New lines only","Automatic payment"],"fine_print":"Prices change each year.","terms_url":"https://carrier.test/terms/basic"}`)
		says(t, res.Message, []string{"Nothing is ordered", "does not say here: valid_days.", "fine print that matter"}, []string{"gives no conditions"})
	}
	if got := asked(); got[0] != "GET /api/plan/basic" || slices.ContainsFunc(got, func(x string) bool { return !strings.HasPrefix(x, "GET /api/plan/basic") }) {
		t.Error("it asked", got)
	}

	// What it does not say is unknown, a price of 0 too.
	res, _ := askPlans(t, e, "get_mobile_plan", map[string]any{"plan": "quiet"})
	sameJSON(t, "quiet", res.Data, `{"id":"quiet","name":"Quiet","currency":"USD","buy_url":"https://carrier.test/plan/quiet","url":"https://carrier.test/plan/quiet","terms_url":"https://carrier.test/terms/quiet"}`)
	says(t, res.Message, []string{"does not say here: price, charged, data, after_data, minutes, messages, valid_days, roaming, contract.", "gives no conditions"}, []string{"Unlimited data can"})

	// Of several rows, the one asked for.
	res, _ = askPlans(t, e, "get_mobile_plan", map[string]any{"plan": "trip"})
	if res.Data["name"] != "Trip" || res.Data["unlimited_data"] != true {
		t.Error(res.Data)
	}
	says(t, res.Message, []string{"Unlimited data can slow down", "price, charged, after_data"}, nil)
}

func TestWhatAPlanIsAskedWith(t *testing.T) {
	t.Parallel()
	e, asked := planEngine(t, planMoney, spec.Settings{Country: "US"})
	for _, x := range []struct {
		tool, field string
		value       any
		want        string
	}{
		{"list_mobile_plans", "kind", "landline", "Choose postpaid, prepaid, esim or travel."},
		{"list_mobile_plans", "days", 0, "days"},
		{"list_mobile_plans", "max_price", -5, "max_price"},
		{"list_mobile_plans", "data_gb", "lots", "data_gb"},
		{"get_mobile_plan", "plan", "https://other.test/plan/basic", "as list_mobile_plans returns it"},
	} {
		if res, raw := askPlans(t, e, x.tool, map[string]any{x.field: x.value}); res.Data != nil || strings.Count(raw, x.want) < 2 {
			t.Error(x, raw)
		}
	}
	if len(asked()) > 0 {
		t.Error("it visited the site:", asked())
	}
	for _, id := range []string{"none", "missing", "other"} {
		if res, raw := askPlans(t, e, "get_mobile_plan", map[string]any{"plan": id}); res.Data != nil || strings.Count(raw, "has no plan with that id") < 2 {
			t.Error(id, raw)
		}
	}
}

// The prices are in the currency of the site, whatever the country of the engine.
func TestTheCurrencyOfAPlan(t *testing.T) {
	t.Parallel()
	for _, x := range []struct{ says, country, currency, price string }{
		{`"country":"JP",`, "US", "JPY", "20"},
		{`"currency":"EUR",`, "MX", "EUR", "20.5"},
		{"", "US", "USD", "20.5"},
	} {
		e, _ := planEngine(t, x.says, spec.Settings{Country: x.country})
		res, _ := askPlans(t, e, "get_mobile_plan", map[string]any{"plan": "basic"})
		if res.Data["currency"] != x.currency || res.Data["price"] != x.price {
			t.Error(x, res.Data["currency"], res.Data["price"])
		}
	}
}

func TestTheExampleOfACarrier(t *testing.T) {
	t.Parallel()
	raw := readExample(t, "ondaclara.example")
	g := coreIn(t, spec.Settings{Country: "PE", Language: "es"}, town{trialPages, &[]fetch.Request{}}, raw)
	d, err := spec.ParseDefinition([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := g.Try(t.Context(), engine.Plain{Definition: d}); err != nil || len(out.Answers) != 2 {
		t.Error("both tools should answer:", out, err)
	}
	res, err := ask(t, g, "ondaclara.example", "list_mobile_plans", map[string]string{"destination": "chile", "days": "10"})
	if err != nil {
		t.Fatal(err)
	}
	if x := res.Data["plans"].([]any); len(x) != 1 || x[0].(map[string]any)["currency"] != "USD" || x[0].(map[string]any)["price"] != "12" {
		t.Error(res.Data)
	}
	res, err = ask(t, g, "ondaclara.example", "list_mobile_plans", map[string]string{"kind": "prepaid"})
	if err != nil {
		t.Fatal(err)
	}
	if x := res.Data["plans"].([]any); len(x) != 1 || x[0].(map[string]any)["data_gb"] != 0.5 {
		t.Error(res.Data)
	}
	if x := res.Lines["es"]; len(x) != 1 || x[0].Detail != "Prepago · 500 MB · minutos: 100 · 7 días" || !strings.Contains(x[0].Side, "5 un solo pago") {
		t.Errorf("%+v", x)
	}
	for l, word := range map[string]string{"en": "Nothing is ordered", "es": "No se pide nada", "pt": "Nada é pedido"} {
		r, _ := g.Known("ondaclara.example")
		res, err := g.Use(spec.WithLanguage(t.Context(), l), r, "get_mobile_plan", map[string]string{"plan": "clara-30"})
		if err != nil || !strings.Contains(res.Message, word) {
			t.Error(l, err, res.Message)
		}
		if x := res.Lines[l]; len(x) != 6 || x[0].Title != "Clara 30" || x[1].Title != "Solo líneas nuevas" || x[5].Href != "https://ondaclara.example/portabilidad" {
			t.Errorf("%s: %+v", l, x)
		}
	}
}
