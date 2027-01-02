package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/mcp"
	"github.com/jvaldesbit/timbreai-engine/openapi"
	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// pharmacy is a shop on a known platform whose definition, the one of the examples, adds its branches and its shifts.
// It is asked in a test server, and remembers what for.
type pharmacy struct {
	srv   *httptest.Server
	asked []string
}

const pharmacyItem = "https://pharmacy.test/product/"

func openPharmacy(t *testing.T) *pharmacy {
	t.Helper()
	p := &pharmacy{}
	answers := map[string]string{
		"/wp-json/wc/store/v1/products?slug=soap":   `[{"id":7,"type":"simple","name":"Soap","permalink":"` + pharmacyItem + `soap/","is_in_stock":true,"prices":{"price":"1250","regular_price":"1250","currency_code":"PEN","currency_minor_unit":2}}]`,
		"/wp-json/wc/store/v1/products?slug=gone":   `[]`,
		"/wp-json/wc/store/v1/products?slug=cream":  `[{"id":8,"type":"simple","name":"Cream","permalink":"` + pharmacyItem + `cream/","is_in_stock":true,"prices":{"price":"900","regular_price":"900","currency_code":"PEN","currency_minor_unit":2}}]`,
		"/wp-json/wc/store/v1/products?slug=lotion": `[{"id":20,"type":"variable","name":"Lotion","permalink":"` + pharmacyItem + `lotion/","is_in_stock":true,"prices":{"price":"1000","regular_price":"1000","currency_code":"PEN","currency_minor_unit":2}}]`,
		"/wp-json/wc/store/v1/products?type=variation&parent=20&per_page=40&orderby=price&order=asc": `[
			{"id":21,"type":"variation","variation":"100 ml","is_in_stock":true,"prices":{"price":"1000","regular_price":"1000","currency_code":"PEN","currency_minor_unit":2}},
			{"id":22,"type":"variation","variation":"200 ml","is_in_stock":true,"prices":{"price":"1800","regular_price":"1800","currency_code":"PEN","currency_minor_unit":2}}]`,
		"/api/locales?producto=7": `{"locales":[
			{"id":1,"nombre":"Centro","ciudad":"Trujillo","distrito":"Centro","direccion":"Jr. Uno 1","telefono":"044 100","horario":"8:00-22:00","stock":4},
			{"id":2,"nombre":"Mar","ciudad":"Trujillo","direccion":"Av. Dos 2","stock":0},
			{"id":3,"nombre":"Norte","ciudad":"Trujillo","direccion":"Av. Tres 3"},
			{"id":4,"nombre":"Sur","ciudad":"Lima","direccion":"Av. Cuatro 4","stock":9},
			{"id":5,"nombre":"Plaza","ciudad":"Cusco","direccion":"Av. Cinco 5","stock":0}]}`,
		"/api/locales?producto=8":        `{"locales":[{"id":1,"nombre":"Centro","ciudad":"Trujillo"}]}`,
		"/api/locales?producto=22":       `{"locales":[{"id":1,"nombre":"Centro","ciudad":"Trujillo","stock":1}]}`,
		"/api/turnos?fecha=2099-12-30":   `{"turnos":[{"botica":"Luna","ciudad":"Trujillo","direccion":"Jr. Seis 6","telefono":"044 200","abre":"20:00","cierra":"08:00"},{"botica":"Ayer","ciudad":"Trujillo","abre":"08:00","cierra":"20:00"}]}`,
		"/api/turnos?fecha=2099-12-31":   `{"turnos":[{"botica":"Sol","ciudad":"Trujillo","abre":"08:00","cierra":"20:00"},{"botica":"Estrella","ciudad":"Trujillo","abre":"20:00","cierra":"08:00"},{"botica":"Siempre","ciudad":"Lima","abre":"00:00","cierra":"24:00"},{"botica":"Callada","ciudad":"Arequipa"}]}`,
		"/api/turnos?fecha=2100-01-01":   `{"turnos":[]}`,
		"/api/turnos?fecha=" + todayIs(): `{"turnos":[{"botica":"Hoy","ciudad":"Lima","abre":"7:00 AM","cierra":"7:00 AM"}]}`,
	}
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := answers[r.URL.RequestURI()]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(p.srv.Close)
	return p
}

var pharmacyNow = time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)

func todayIs() string { return pharmacyNow.Format(time.DateOnly) }

func (p *pharmacy) Send(ctx context.Context, r fetch.Request, _ http.CookieJar) (*fetch.Response, error) {
	u, err := url.Parse(r.URL)
	if err != nil || u.Host != "pharmacy.test" {
		return nil, fmt.Errorf("it left the site: %s", r.URL)
	}
	p.asked = append(p.asked, u.RequestURI())
	method := http.MethodGet
	if len(r.Body) > 0 {
		method = http.MethodPost
	}
	q, err := http.NewRequestWithContext(ctx, method, p.srv.URL+u.RequestURI(), bytes.NewReader(r.Body))
	if err != nil {
		return nil, err
	}
	res, err := p.srv.Client().Do(q)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	return &fetch.Response{URL: u, Status: res.StatusCode, Header: res.Header, Body: body}, err
}

func pharmacyDefinition(t *testing.T) string {
	t.Helper()
	return strings.ReplaceAll(readExample(t, "boticadelpuerto.example"), "boticadelpuerto.example", "pharmacy.test")
}

var pharmacyRecipe = spec.Recipe{Site: "https://pharmacy.test", Search: spec.Step{Method: "GET", URL: "https://pharmacy.test/wp-json/wc/store/v1/products?search={query}"}, Probe: "soap", Platform: "woocommerce"}

func pharmacyEngine(t *testing.T, p *pharmacy, s spec.Settings) *engine.Engine {
	t.Helper()
	e, err := engine.NewForTest(engine.WithSettings(s), engine.WithSender(p), engine.WithLearner(learning(pharmacyRecipe, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON([]byte(pharmacyDefinition(t))); err != nil {
		t.Fatal(err)
	}
	return e
}

// through uses a tool as an agent does, by each protocol, and gives what both answer.
func through(t *testing.T, e *engine.Engine, tool string, in map[string]string) (data map[string]any, message string) {
	t.Helper()
	input, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	type answer struct {
		Message string
		Data    map[string]any
	}
	var plain answer
	w := httptest.NewRecorder()
	openapi.Handler(e, openapi.Options{}).ServeHTTP(w, httptest.NewRequest("POST", "/sites/pharmacy.test/actions/"+tool, strings.NewReader(`{"input":`+string(input)+`}`)))
	if err := json.Unmarshal(w.Body.Bytes(), &plain); err != nil || w.Code != 200 {
		t.Fatal(tool, w.Code, w.Body.String(), err)
	}
	q := httptest.NewRequest("POST", "https://agents.test/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"use_site_action","arguments":{"site":"pharmacy.test","action":"`+tool+`","input":`+string(input)+`}}}`))
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("Accept", "application/json, text/event-stream")
	w = httptest.NewRecorder()
	mcp.Handler(e, mcp.Options{}).ServeHTTP(w, q)
	var said struct {
		Result struct{ StructuredContent answer }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &said); err != nil {
		t.Fatal(w.Body.String(), err)
	}
	if a, b := asJSON(t, plain), asJSON(t, said.Result.StructuredContent); a != b {
		t.Errorf("%s: openapi says %s and mcp %s", tool, a, b)
	}
	return plain.Data, plain.Message
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestAPharmacyIsAShopWithMore(t *testing.T) {
	t.Parallel()
	p := openPharmacy(t)
	e := pharmacyEngine(t, p, spec.Settings{Country: "PE"})
	if got := namesOf(t, e, "pharmacy.test"); !slices.Equal(sorted(got...), sorted(append([]string{"check_branch_stock", "find_pharmacies_on_duty"}, ofTheShop...)...)) {
		t.Error(got)
	}
	if got, _ := through(t, e, "get_product", map[string]string{"product": pharmacyItem + "soap/"}); got["product"].(map[string]any)["name"] != "Soap" {
		t.Error(got)
	}
	if got, _ := through(t, e, "search_site", map[string]string{"query": "soap"}); len(got["items"].([]any)) != 1 {
		t.Error(got)
	}
}

func TestWhichBranchesHaveAProduct(t *testing.T) {
	t.Parallel()
	p := openPharmacy(t)
	e := pharmacyEngine(t, p, spec.Settings{Country: "PE", Language: "en"})
	soap := pharmacyItem + "soap/"
	got, says := through(t, e, "check_branch_stock", map[string]string{"product": soap, "city": "trujillo"})
	if want := `{"branches":[{"address":"Jr. Uno 1","area":"Centro","branch":"Centro","city":"Trujillo","coordinates":null,"hours":"8:00-22:00","phone":"044 100","units":4,"url":null}],` +
		`"city":"trujillo","product":"Soap","unconfirmed":["Norte"],"variant":"7","without":["Mar"]}`; asJSON(t, got) != want {
		t.Error(asJSON(t, got))
	}
	if !strings.Contains(says, "reserves nothing") || !strings.Contains(says, "unconfirmed") {
		t.Error(says)
	}
	if !slices.Contains(p.asked, "/api/locales?producto=7") {
		t.Error("the id of the platform goes to the read of the definition:", p.asked)
	}
	for city, want := range map[string]string{"Cusco": "No branch in Cusco is shown with it. The site shows it in branches of: Trujillo, Lima", "Piura": "The site lists no branch in Piura. The site shows it"} {
		got, says := through(t, e, "check_branch_stock", map[string]string{"product": soap, "city": city})
		if len(got["branches"].([]any)) != 0 || !strings.HasPrefix(says, want) {
			t.Error(city, got, says)
		}
	}
	got, _ = through(t, e, "check_branch_stock", map[string]string{"product": pharmacyItem + "lotion/", "city": "Trujillo", "variant": "22"})
	if len(got["branches"].([]any)) != 1 || got["variant"] != "22" {
		t.Error(got)
	}
	for name, x := range map[string]struct{ product, city, variant, field, says string }{
		"no city":         {soap, "", "", "city", "which city"},
		"several options": {pharmacyItem + "lotion/", "Lima", "", "variant", "21 = 100 ml; 22 = 200 ml"},
		"no such option":  {pharmacyItem + "lotion/", "Lima", "99", "variant", "21 = 100 ml"},
		"no product":      {pharmacyItem + "gone/", "Lima", "", "product", "no product"},
		"another site":    {"https://other.test/soap", "Lima", "", "product", "of this site"},
	} {
		_, err := e.Use(t.Context(), "pharmacy.test", "check_branch_stock", map[string]string{"product": x.product, "city": x.city, "variant": x.variant})
		var no *spec.Error
		if !errors.As(err, &no) || !strings.Contains(no.Fields["input."+x.field], x.says) {
			t.Errorf("%s: %+v", name, err)
		}
	}
	// A site that says of no branch whether it has it cannot be read: it is not the same as none having it.
	if res, err := e.Use(t.Context(), "pharmacy.test", "check_branch_stock", map[string]string{"product": pharmacyItem + "cream/", "city": "Trujillo"}); !errors.Is(err, spec.ErrActionFailed) {
		t.Error(res, err)
	}
}

func TestWhichPharmaciesAreOnDuty(t *testing.T) {
	t.Parallel()
	p := openPharmacy(t)
	e := pharmacyEngine(t, p, spec.Settings{Country: "DE", Language: "en"}) // hours as 20:00
	for _, x := range []struct{ city, date, time, want, says string }{
		{"Trujillo", "2099-12-31", "", "Luna 20:00-08:00 2099-12-31, Sol 08:00-20:00 2099-12-31, Estrella 20:00-08:00 2100-01-01", "give it in time"},
		{"Trujillo", "2099-12-31", "2:00 AM", "Luna 20:00-08:00 2099-12-31", "suggest calling"},
		{"Trujillo", "2099-12-31", "08:00", "Sol 08:00-20:00 2099-12-31", "suggest calling"},
		{"Trujillo", "2099-12-31", "23:30", "Estrella 20:00-08:00 2100-01-01", "suggest calling"},
		{"trujillo", "2100-01-01", "03:00", "Estrella 20:00-08:00 2100-01-01", "suggest calling"},
		{"Trujillo", "2100-01-01", "12:00", "", "none at that hour"},
		{"Lima", "2099-12-31", "23:59", "Siempre 00:00-00:00 2100-01-01", "suggest calling"},
		{"Arequipa", "2099-12-31", "10:00", "Callada - ", "does not say at what hours"},
		{"Piura", "2099-12-31", "10:00", "", "It has the ones on duty in: Trujillo, Lima, Arequipa"},
		{"Trujillo", "2099-12-30", "21:00", "Luna 20:00-08:00 2099-12-31", "could not be read"},
	} {
		got, says := through(t, e, "find_pharmacies_on_duty", map[string]string{"city": x.city, "date": x.date, "time": x.time})
		var open []string
		for _, one := range got["pharmacies"].([]any) {
			f := one.(map[string]any)
			at := func(k string) string { s, _ := f[k].(string); return s }
			open = append(open, at("name")+" "+at("opens")+"-"+at("closes")+" "+at("closes_day"))
		}
		if strings.Join(open, ", ") != x.want || !strings.Contains(says, x.says) || got["date"] != x.date {
			t.Errorf("%+v: %v %s", x, open, says)
		}
	}
	if !slices.Contains(p.asked, "/api/turnos?fecha=2099-12-30") {
		t.Error("the night before counts:", p.asked)
	}
	if _, err := e.Use(t.Context(), "pharmacy.test", "find_pharmacies_on_duty", map[string]string{"city": "Lima", "date": "2020-01-01"}); err == nil {
		t.Error("that day has passed")
	}
}

// Without a city or a date they are the usual city of the site and today. One that closes when it opens never closes. And
// each language has its lines for people.
func TestAPharmacyOnDutyToday(t *testing.T) {
	t.Parallel()
	p := openPharmacy(t)
	g, err := engine.NewCoreForTest(shop.Shop{Fetch: p, Settings: spec.Settings{Country: "PE", Language: "pt"}})
	if err != nil {
		t.Fatal(err)
	}
	g.Now = func() time.Time { return pharmacyNow }
	d, err := spec.ParseDefinition([]byte(strings.Replace(pharmacyDefinition(t), `["lima", "trujillo"]`, `["lima"]`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Load(spec.RuleFiles(), []engine.Definition{engine.Plain{Definition: d}}); err != nil {
		t.Fatal(err)
	}
	if trial, err := g.Try(t.Context(), engine.Plain{Definition: d}); err != nil || len(trial.Answers) != 2 {
		t.Errorf("%+v %v", trial, err)
	}
	res, err := ask(t, g, "pharmacy.test", "find_pharmacies_on_duty", nil)
	if err != nil {
		t.Fatal(err)
	}
	one := res.Data["pharmacies"].([]any)[0].(map[string]any)
	if res.Data["city"] != "Lima" || one["opens"] != "7:00 AM" || one["closes"] != "7:00 AM" || one["closes_day"] != "2026-12-31" || !strings.Contains(res.Message, "plantão") {
		t.Error(res.Data, res.Message)
	}
	for _, l := range []string{"en", "es", "pt"} {
		if lines := res.Lines[l]; len(lines) != 2 || lines[0].Title != "Hoy" || lines[0].Side != "7:00 AM – 7:00 AM" || lines[1].Href != "https://pharmacy.test/turnos" {
			t.Error(l, lines)
		}
	}
}
