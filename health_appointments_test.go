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
		"https://clinicadelceibo.example/api/profesionales": `{"profesionales":[{"id":4,"slug":"ana-rios","nombre":"Dra. Ana Ríos","especialidades":["Pediatría"],"idiomas":["Español","Italiano"],"consulta":"$ 42.500,00",
			"coberturas":["Plan Aurora"],"sedes":[{"nombre":"Sede Centro","ciudad":"Rosario","direccion":"Calle Uno 10","presencial":true,"video":true}]}]}`,
		"https://clinicadelceibo.example/api/estudios": `{"estudios":[{"id":9,"slug":"glucemia","nombre":"Glucemia","area":"Laboratorio","precio":"$ 8.300,50","sedes":[{"nombre":"Sede Centro","ciudad":"Rosario","direccion":"Calle Uno 10"}]}]}`,
		"https://clinicadelceibo.example/api/ficha/": `{"id":9,"slug":"glucemia","nombre":"Glucemia","tipo":"Estudio","especialidades":"Laboratorio","minutos":10,"preparacion":["Ayuno de 8 horas"],"llevar":["Orden médica"],
			"precio":"$ 8.300,50","sedes":[{"nombre":"Sede Centro","ciudad":"Rosario","direccion":"Calle Uno 10","presencial":true,"video":false}]}`,
		"https://clinicadelceibo.example/api/turnos/9": `{"turnos":[{"inicio":"2027-01-04T08:30:00-03:00","fin":"2027-01-04T08:40:00-03:00","sede":"Sede Centro","video":false,"libre":true},
			{"inicio":"2027-01-04T08:00:00-03:00","fin":"2027-01-04T08:10:00-03:00","sede":"Sede Centro","video":false,"libre":false}]}`,
	})
}

// clinicSite is a made-up clinic. It says its currency, and then come the reads of what each service needs and of its free times.
const clinicSite = `{"site":"clinic.test","name":"Clinic","category":"health","home":"https://clinic.test/",%s"reads":{
	"care_options":[
		{"when":"specialty == ''","request":{"url":"https://clinic.test/api/search"},` + clinicOptions + `},
		{"when":"specialty != ''","request":{"url":"https://clinic.test/api/search?what={escape(specialty)}"},` + clinicOptions + `}]%s}}`

const clinicOptions = `"each":["root as o"],"fields":{"id":"o.id","name":"o.name","kind":"o.kind","specialties":"o.specialties","languages":"o.languages","venue":"o.venue","city":"o.city","address":"o.address",
	"in_person":"o.here","video":"o.video","price":"amount(o.price)","free_of_charge":"o.free","plans":"o.plans","url":"=https://clinic.test/service/{key(o.id)}","booking_url":"=https://clinic.test/book/{key(o.book)}"}`

const clinicService = `,"care_service":[{"request":{"url":"https://clinic.test/api/service/{key(after(pathof(service), '/service/'))}"},"absent":true,"each":["root.venues as v"],
	"fields":{"id":"root.id","name":"root.name","kind":"root.kind","specialties":"root.specialties","description":"root.text","duration":"root.takes","preparation":"root.before","documents":"root.bring","results":"root.results",
		"venue":"v.name","venue_id":"v.id","city":"v.city","address":"v.address","phone":"v.phone","in_person":"v.here","video":"v.video","price":"amount(v.price)","plans":"v.plans","booking_url":"=https://clinic.test/book/{key(root.id)}"}}]`

const clinicSlots = `,"care_slots":[
	{"when":"venue_id == nil","request":{"url":"https://clinic.test/api/slots/{key(after(pathof(service), '/service/'))}?from={from}&until={until}"},` + clinicTimes + `},
	{"when":"venue_id != nil","request":{"url":"https://clinic.test/api/slots/{id}?from={from}&until={until}&venue={venue_id}"},` + clinicTimes + `}]`

const clinicTimes = `"each":["root as s"],"fields":{"day":"s.day","clock":"s.at","until":"s.end","professional":"s.who","venue":"s.venue","in_person":"s.here","video":"s.video","price":"amount(s.price)","left":"s.left","free":"s.free",
	"url":"=https://clinic.test/book/{key(s.id)}"}`

var clinicPages = map[string]string{
	"/api/search": `[
		{"id":"ana","book":"ana","name":"Dr. Ana Mora","kind":"Doctor","specialties":["Pediatrics","Allergy"],"languages":"English","venue":"North House","city":"Green Bay","address":"1 Pier St","here":true,"video":false,"price":"80.50","plans":["Plan Blue","Plan Red"]},
		{"id":"ana","book":"ana","name":"Dr. Ana Mora","kind":"Doctor","specialties":["Pediatrics","Allergy"],"languages":"English","venue":"South House","city":"Oak Town","address":"2 Hall Rd","here":true,"video":true,"price":"95","plans":"Plan Blue"},
		{"id":"leo","name":"Leo Park","kind":"Dentist","specialties":"Dentistry","venue":"North House","city":"Green Bay","price":"0"},
		{"id":"blood","book":"blood","name":"Blood count","kind":"Exam","specialties":"Laboratory","venue":"North House","city":"Green Bay","here":true,"video":false,"free":true,"plans":[]}]`,
	"/api/service/ana": `{"id":"ana","name":"Dr. Ana Mora","kind":"Doctor","specialties":["Pediatrics"],"venues":[
		{"id":"n1","name":"North House","city":"Green Bay","address":"1 Pier St","here":true,"video":false,"price":"80.50","plans":["Plan Blue"]},
		{"id":"s1","name":"South House","city":"Oak Town","address":"2 Hall Rd","here":true,"video":true}]}`,
	"/api/service/blood": `{"id":"blood","name":"Blood count","kind":"Exam","specialties":"Laboratory","text":"Counts the cells of the blood.","takes":"10 min","before":"Do not eat for 8 hours","bring":["Order of the doctor","Identity document"],"results":"The next day",
		"venues":[{"name":"North House","city":"Green Bay","address":"1 Pier St","phone":"555 0100","here":true,"video":false,"price":"20","plans":["Plan Blue"]}]}`,
	"/api/slots/ana": `[
		{"id":"b","day":"2099-03-03","at":"14:00","end":"14:20","venue":"North House","here":true,"video":false,"price":"80.50"},
		{"id":"a","day":"2099-03-02","at":"9:30 AM","venue":"North House","who":"Dr. Ana Mora","left":2},
		{"id":"c","day":"2099-03-02","at":"8:00","venue":"North House","free":false},
		{"id":"d","day":"2099-03-02","at":"8:20","venue":"North House","left":0},
		{"id":"e","day":"2099-03-02","venue":"North House","here":false,"video":true},
		{"id":"f","day":"2099-03-02","at":"10:00","venue":"South House"},
		{"id":"g","day":"2099-04-02","at":"10:00","venue":"North House"}]`,
	"/api/slots/blood": `[]`,
}

// clinicEngine reads that site from a test server, over a real client, and tells what the site was asked.
func clinicEngine(t *testing.T, says, reads string, s spec.Settings) (*engine.Engine, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.RequestURI())
		mu.Unlock()
		page, ok := clinicPages[r.URL.Path]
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
	if err := e.AddJSON(fmt.Appendf(nil, clinicSite, says, reads)); err != nil {
		t.Fatal(err)
	}
	return e, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string{}, asked...) }
}

type clinicAnswer struct {
	Message string         `json:"message"`
	Data    map[string]any `json:"data"`
}

// askClinic asks over MCP and over plain HTTP, which have to answer the same. The text is what both said.
func askClinic(t *testing.T, e *engine.Engine, tool string, in map[string]any) (clinicAnswer, string) {
	t.Helper()
	input, _ := json.Marshal(in)
	plain := askIn(t.Context(), openapi.Handler(e, openapi.Options{Server: "https://agents.test", Version: "1"}), http.MethodPost, "/sites/clinic.test/actions/"+tool, `{"input":`+string(input)+`}`)
	over := askIn(t.Context(), mcp.Handler(e, mcp.Options{Version: "1"}), http.MethodPost, "/",
		fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"use_site_action","arguments":{"site":"clinic.test","action":%q,"input":%s}}}`, tool, input))
	var a clinicAnswer
	var b struct {
		Result struct {
			IsError           bool
			StructuredContent clinicAnswer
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

const clinicInDollars = `"country":"US","currency":"USD",`

func TestSearchHealthServices(t *testing.T) {
	t.Parallel()
	e, asked := clinicEngine(t, clinicInDollars, clinicService+clinicSlots, spec.Settings{Country: "US"})
	res, _ := askClinic(t, e, "search_health_services", map[string]any{"city": "green bay"})
	if got := asked()[0]; got != "/api/search" {
		t.Error("it asked", got)
	}
	sameJSON(t, "options", res.Data, `{"city":"green bay","currency":"USD","options_found":3,"site_url":"https://clinic.test/","options":[
		{"name":"Dr. Ana Mora","kind":"Doctor","specialties":["Pediatrics","Allergy"],"languages":["English"],"venues_found":1,"url":"https://clinic.test/service/ana","booking_url":"https://clinic.test/book/ana","venues":[
			{"venue":"North House","city":"Green Bay","area":null,"address":"1 Pier St","phone":null,"in_person":true,"video":false,"price":"80.5","price_note":null,"free_of_charge":null,"plans":["Plan Blue","Plan Red"],"booking_url":"https://clinic.test/book/ana"}]},
		{"name":"Leo Park","kind":"Dentist","specialties":["Dentistry"],"languages":null,"venues_found":1,"url":"https://clinic.test/service/leo","booking_url":"https://clinic.test/service/leo","venues":[
			{"venue":"North House","city":"Green Bay","area":null,"address":null,"phone":null,"in_person":null,"video":null,"price":null,"price_note":null,"free_of_charge":null,"plans":null,"booking_url":null}]},
		{"name":"Blood count","kind":"Exam","specialties":["Laboratory"],"languages":null,"venues_found":1,"url":"https://clinic.test/service/blood","booking_url":"https://clinic.test/book/blood","venues":[
			{"venue":"North House","city":"Green Bay","area":null,"address":null,"phone":null,"in_person":true,"video":false,"price":null,"price_note":null,"free_of_charge":true,"plans":null,"booking_url":"https://clinic.test/book/blood"}]}]}`)
	says(t, res.Message, []string{"Nothing is booked", "get_health_service", "get_appointment_slots", "gives no price", "without plans", "without in_person and video"}, []string{"does not publish its free times"})

	// The venues of one professional come together.
	res, _ = askClinic(t, e, "search_health_services", map[string]any{"specialty": "pediatrics"})
	if got := asked(); !slices.Contains(got, "/api/search?what=pediatrics") {
		t.Error("it asked", got)
	}
	list := res.Data["options"].([]any)
	if len(list) != 1 || len(list[0].(map[string]any)["venues"].([]any)) != 2 {
		t.Error(list)
	}
	says(t, res.Message, nil, []string{"gives no price", "without plans", "without in_person and video"})

	for _, x := range []struct {
		in    map[string]any
		names []string
		says  string
	}{
		{map[string]any{"query": "mora english"}, []string{"Dr. Ana Mora"}, "Nothing is booked"},
		{map[string]any{"query": "north", "mode": "video"}, []string{"Leo Park"}, "without in_person and video"}, // it does not say that it is not
		{map[string]any{"specialty": "allergy", "city": "Green Bay", "mode": "video"}, nil, "does not offer them that way"},
		{map[string]any{"specialty": "cardiology"}, nil, "Its specialties: Pediatrics, Allergy, Dentistry, Laboratory"},
		{map[string]any{"city": "Nowhere"}, nil, "It has some in: Green Bay, Oak Town"},
	} {
		res, _ := askClinic(t, e, "search_health_services", x.in)
		var names []string
		for _, o := range res.Data["options"].([]any) {
			names = append(names, o.(map[string]any)["name"].(string))
		}
		if !slices.Equal(names, x.names) || res.Data["site_url"] != "https://clinic.test/" {
			t.Error(x.in, names, res.Data["site_url"])
		}
		says(t, res.Message, []string{x.says}, nil)
	}
	if _, raw := askClinic(t, e, "search_health_services", map[string]any{"mode": "by pigeon"}); strings.Count(raw, "Choose in_person or video") < 2 {
		t.Error(raw)
	}
}

func TestWhatAHealthServiceNeeds(t *testing.T) {
	t.Parallel()
	e, asked := clinicEngine(t, clinicInDollars, clinicService, spec.Settings{Country: "US"})
	res, _ := askClinic(t, e, "get_health_service", map[string]any{"service": "https://clinic.test/service/blood"})
	if got := asked()[0]; got != "/api/service/blood" {
		t.Error("it asked", got)
	}
	sameJSON(t, "service", res.Data, `{"name":"Blood count","kind":"Exam","specialties":["Laboratory"],"description":"Counts the cells of the blood.","duration":"10 min","preparation":["Do not eat for 8 hours"],
		"documents":["Order of the doctor","Identity document"],"results":"The next day","currency":"USD","venues_found":1,"booking_url":"https://clinic.test/book/blood","venues":[
			{"venue":"North House","city":"Green Bay","area":null,"address":"1 Pier St","phone":"555 0100","in_person":true,"video":false,"price":"20","price_note":null,"free_of_charge":null,"plans":["Plan Blue"],"booking_url":"https://clinic.test/book/blood"}]}`)
	says(t, res.Message, []string{"as the site writes it", "do not ask for them", "does not publish its free times"}, []string{"does not say a preparation", "gives no price", "without plans"})

	res, _ = askClinic(t, e, "get_health_service", map[string]any{"service": "https://clinic.test/service/ana"})
	if _, there := res.Data["preparation"]; there || res.Data["venues_found"] != 2.0 {
		t.Error(res.Data)
	}
	says(t, res.Message, []string{"that does not mean that there is none", "which documents to bring", "gives no price", "without plans"}, []string{"as the site writes it", "do not ask for them"})

	for service, want := range map[string]string{"https://clinic.test/service/gone": "has nothing there", "https://other.test/service/ana": "as search_health_services returns it", "Dr. Ana Mora": "as search_health_services returns it"} {
		if res, raw := askClinic(t, e, "get_health_service", map[string]any{"service": service}); res.Data != nil || strings.Count(raw, want) < 2 {
			t.Error(service, raw)
		}
	}
	if slices.ContainsFunc(asked(), func(s string) bool { return strings.Contains(s, "slots") }) {
		t.Error("it asked", asked())
	}
}

func TestFreeAppointmentTimes(t *testing.T) {
	t.Parallel()
	e, asked := clinicEngine(t, clinicInDollars, clinicService+clinicSlots, spec.Settings{Country: "US"})
	in := map[string]any{"service": "https://clinic.test/service/ana", "venue": "north house", "from_date": "2099-03-02", "to_date": "2099-03-31"}
	res, _ := askClinic(t, e, "get_appointment_slots", in)
	if got := asked(); !slices.Contains(got, "/api/slots/ana?from=2099-03-02&until=2099-03-31&venue=n1") {
		t.Error("it asked", got)
	}
	// The ones taken, of another venue or of another day do not come, and a day without an hour goes after the ones with it.
	sameJSON(t, "slots", res.Data, `{"name":"Dr. Ana Mora","from_date":"2099-03-02","to_date":"2099-03-31","currency":"USD","slots_found":3,"booking_url":"https://clinic.test/book/ana","days":[{"date":"2099-03-02","slots":2},{"date":"2099-03-03","slots":1}],"slots":[
		{"date":"2099-03-02","time":"9:30 AM","until":null,"professional":"Dr. Ana Mora","venue":"North House","address":"1 Pier St","in_person":null,"video":null,"price":null,"free_of_charge":null,"places_left":2,"url":"https://clinic.test/book/a"},
		{"date":"2099-03-02","time":null,"until":null,"professional":null,"venue":"North House","address":"1 Pier St","in_person":false,"video":true,"price":null,"free_of_charge":null,"places_left":null,"url":"https://clinic.test/book/e"},
		{"date":"2099-03-03","time":"2:00 PM","until":"2:20 PM","professional":null,"venue":"North House","address":"1 Pier St","in_person":true,"video":false,"price":"80.5","free_of_charge":null,"places_left":null,"url":"https://clinic.test/book/b"}]}`)
	says(t, res.Message, []string{"Nothing is held", "does not say at what time", "gives no price"}, []string{"of today", "without in_person"})

	in["mode"] = "in_person"
	res, _ = askClinic(t, e, "get_appointment_slots", in)
	if res.Data["slots_found"] != 2.0 {
		t.Error(res.Data)
	}
	says(t, res.Message, []string{"without in_person and video"}, nil)

	// This site counts by venue, so it needs one.
	for _, venue := range []string{"", "West"} {
		if res, raw := askClinic(t, e, "get_appointment_slots", map[string]any{"service": in["service"], "venue": venue}); res.Data != nil || strings.Count(raw, "Choose one of these: North House, South House.") < 2 {
			t.Error(venue, raw)
		}
	}
	res, _ = askClinic(t, e, "get_appointment_slots", map[string]any{"service": "https://clinic.test/service/blood", "from_date": "2099-03-02"})
	if res.Data["to_date"] != "2099-03-08" || res.Data["booking_url"] != "https://clinic.test/book/blood" || len(res.Data["slots"].([]any)) != 0 {
		t.Error(res.Data)
	}
	says(t, res.Message, []string{"no free time between 2099-03-02 and 2099-03-08", "does not mean"}, []string{"Nothing is held"})
	if res, raw := askClinic(t, e, "get_appointment_slots", map[string]any{"service": "https://clinic.test/service/gone"}); res.Data != nil || strings.Count(raw, "has nothing there") < 2 {
		t.Error(raw)
	}
}

// A site that only gives its free times has them without the rest.
func TestFreeTimesWithoutTheService(t *testing.T) {
	t.Parallel()
	e, _ := clinicEngine(t, clinicInDollars, clinicSlots, spec.Settings{Country: "US"})
	in := map[string]any{"service": "https://clinic.test/service/ana", "from_date": "2099-03-02", "to_date": "2099-03-02"}
	res, _ := askClinic(t, e, "get_appointment_slots", in)
	if res.Data["slots_found"] != 3.0 || res.Data["booking_url"] != in["service"] {
		t.Error(res.Data)
	}
	in["venue"] = "South"
	if res, _ = askClinic(t, e, "get_appointment_slots", in); res.Data["slots_found"] != 1.0 {
		t.Error(res.Data)
	}
	in["venue"] = "West"
	res, _ = askClinic(t, e, "get_appointment_slots", in)
	says(t, res.Message, []string{"It has free times in: ", "South House"}, nil)
}

func TestTheDaysOfAnAppointment(t *testing.T) {
	t.Parallel()
	e, asked := clinicEngine(t, "", clinicService+clinicSlots, spec.Settings{})
	for _, x := range []struct{ from, to, field, want string }{
		{"2099-03-02", "2099-03-01", "to_date", "cannot go before"},
		{"2020-03-02", "2099-03-02", "from_date", "That day has passed."},
		{"", "2020-03-02", "to_date", "cannot go before"},
		{"2099-03-01", "2099-04-01", "to_date", "31 days at most"},
		{"2099-02-30", "", "from_date", "2026-12-31"},
	} {
		res, raw := askClinic(t, e, "get_appointment_slots", map[string]any{"service": "https://clinic.test/service/ana", "from_date": x.from, "to_date": x.to})
		if res.Data != nil || strings.Count(raw, x.want) < 2 || strings.Count(raw, x.field) < 2 {
			t.Error(x, raw)
		}
	}
	if len(asked()) > 0 {
		t.Error("it visited the site:", asked())
	}
}

// Nothing of a patient has where to go: not in what the tools ask, not in what a site is given, not in what it answers.
func TestNoPersonalDataInHealth(t *testing.T) {
	t.Parallel()
	var set spec.Toolset
	for _, x := range spec.ToolsetFiles() {
		if x.Kind == "health" {
			set = x
		}
	}
	inputs := map[string][]string{
		"search_health_services": {"specialty", "city", "query", "mode"},
		"get_health_service":     {"service"},
		"get_appointment_slots":  {"service", "venue", "from_date", "to_date", "mode"},
	}
	if len(set.Tools) != len(inputs) || len(set.Does) > 0 {
		t.Fatal("another tool, or one that changes something: say here what it asks")
	}
	sensitive := spec.DefaultVocabulary().Sensitive
	for _, p := range set.Tools {
		var names []string
		for _, f := range p.Input {
			names = append(names, f.Name)
			for _, s := range []string{f.Name, f.Label, p.Texts["es"].Fields[f.Name], p.Texts["pt"].Fields[f.Name]} {
				if s == "" || sensitive(s) {
					t.Errorf("%s asks for %q", p.Name, s)
				}
			}
		}
		if !slices.Equal(names, inputs[p.Name]) || p.Effect != "read" || p.Login {
			t.Error(p.Name, names, p.Effect, p.Login)
		}
		for l, never := range map[string]string{"en": "never send a name, a document, symptoms, a diagnosis", "es": "nunca envíes un nombre, un documento, síntomas, un diagnóstico", "pt": "nunca envie um nome, um documento, sintomas, um diagnóstico"} {
			if text := p.Description + p.Texts[l].Description; !strings.Contains(text, never) {
				t.Error(p.Name, l, "does not say what not to send")
			}
		}
	}
	given := map[string][]string{"care_options": {"specialty", "city", "query"}, "care_service": {"service"}, "care_slots": {"service", "id", "venue_id", "from", "until"}}
	for kind, shape := range set.Reads {
		if !slices.Equal(shape.Given, given[kind]) {
			t.Error(kind, "is given", shape.Given)
		}
		for _, f := range shape.Fields {
			if strings.Contains(f, "patient") || sensitive(f) && f != "documents" { // the ones to bring, by their kind
				t.Error(kind, "has", f)
			}
		}
	}

	// What looks like the data of someone stops before the site is asked.
	e, asked := clinicEngine(t, clinicInDollars, clinicService+clinicSlots, spec.Settings{Country: "US"})
	for _, x := range []string{"1032456789", "1.032.456.789", "ana@mail.test", "born 12/03/1980", "+1 555 010 0199", "١٠٣٢٤٥٦٧"} {
		for _, field := range []string{"specialty", "city", "query"} {
			if res, raw := askClinic(t, e, "search_health_services", map[string]any{field: x}); res.Data != nil || strings.Count(raw, "nothing of the patient goes here") < 2 {
				t.Error(field, x, raw)
			}
		}
		if res, raw := askClinic(t, e, "get_appointment_slots", map[string]any{"service": "https://clinic.test/service/ana", "venue": x}); res.Data != nil || strings.Count(raw, "nothing of the patient goes here") < 2 {
			t.Error("venue", x, raw)
		}
	}
	if len(asked()) > 0 {
		t.Error("it visited the site:", asked())
	}
	// An input that no tool has goes nowhere.
	askClinic(t, e, "search_health_services", map[string]any{"specialty": "covid 19 test", "patient": "Jane Roe", "symptoms": "fever"})
	for _, s := range asked() {
		if strings.Contains(s, "Jane") || strings.Contains(s, "fever") {
			t.Error("the site was told", s)
		}
	}
}

// The prices are in the currency of the site, whatever the country of the engine.
func TestTheCurrencyOfAHealthService(t *testing.T) {
	t.Parallel()
	for _, x := range []struct{ says, country, currency, price string }{
		{`"country":"JP",`, "US", "JPY", "80"},
		{`"currency":"EUR",`, "MX", "EUR", "80.5"},
		{"", "US", "USD", "80.5"},
	} {
		e, _ := clinicEngine(t, x.says, "", spec.Settings{Country: x.country})
		res, _ := askClinic(t, e, "search_health_services", map[string]any{"query": "Mora", "city": "Green Bay"})
		venue := res.Data["options"].([]any)[0].(map[string]any)["venues"].([]any)[0].(map[string]any)
		if res.Data["currency"] != x.currency || venue["price"] != x.price {
			t.Error(x, res.Data["currency"], venue)
		}
		says(t, res.Message, []string{"does not publish its free times"}, []string{"get_health_service", "get_appointment_slots"})
	}
}

func TestTheExampleOfAClinic(t *testing.T) {
	t.Parallel()
	raw := readExample(t, "clinicadelceibo.example")
	g := coreIn(t, spec.Settings{Country: "AR", Language: "es"}, town{trialPages, &[]fetch.Request{}}, raw)
	d, err := spec.ParseDefinition([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := g.Try(t.Context(), engine.Plain{Definition: d}); err != nil || len(out.Answers) != 3 {
		t.Error("the three tools should answer:", out, err)
	}
	res, err := ask(t, g, "clinicadelceibo.example", "search_health_services", map[string]string{"specialty": "pediatria"})
	if err != nil {
		t.Fatal(err)
	}
	if x := res.Lines["es"]; len(x) != 1 || x[0].Title != "Dra. Ana Ríos" || !strings.Contains(x[0].Detail, "por video") || !strings.Contains(x[0].Side, "42.500") || x[0].Href != "https://clinicadelceibo.example/turnos/ana-rios" {
		t.Errorf("%+v", x)
	}
	says(t, res.Message, []string{"No se reserva nada"}, nil)
	res, err = ask(t, g, "clinicadelceibo.example", "get_health_service", map[string]string{"service": "https://clinicadelceibo.example/estudio/glucemia"})
	if err != nil {
		t.Fatal(err)
	}
	if x := res.Lines["es"]; len(x) != 5 || x[0].Detail != "Ayuno de 8 horas" || res.Data["currency"] != "ARS" {
		t.Errorf("%+v %v", x, res.Data)
	}
	// In the engine of the tests today is 2026-12-30, and the week reaches the 5th.
	res, err = ask(t, g, "clinicadelceibo.example", "get_appointment_slots", map[string]string{"service": "https://clinicadelceibo.example/estudio/glucemia"})
	if err != nil || res.Data["slots_found"] != 1 || res.Data["to_date"] != "2027-01-05" {
		t.Error(res.Data, err)
	}
}
