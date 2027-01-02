package engine_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// town answers by the beginning of an address, and remembers what was asked.
type town struct {
	pages map[string]string
	asked *[]fetch.Request
}

func (w town) Send(_ context.Context, r fetch.Request, _ http.CookieJar) (*fetch.Response, error) {
	*w.asked = append(*w.asked, r)
	u, _ := url.Parse(r.URL)
	best := ""
	for at := range w.pages {
		if strings.HasPrefix(r.URL, at) && len(at) > len(best) {
			best = at
		}
	}
	if best == "" {
		return &fetch.Response{URL: u, Status: 404, Header: http.Header{}}, nil
	}
	return &fetch.Response{URL: u, Status: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: []byte(w.pages[best])}, nil
}

func coreIn(t *testing.T, s spec.Settings, w shop.Sender, defs ...string) *engine.Core {
	t.Helper()
	g, err := engine.NewCoreForTest(shop.Shop{Fetch: w, Settings: s})
	if err != nil {
		t.Fatal(err)
	}
	g.Now = func() time.Time { return time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC) }
	var list []engine.Definition
	for _, raw := range defs {
		d, err := spec.ParseDefinition([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		list = append(list, engine.Plain{Definition: d})
	}
	if err := g.Load(spec.RuleFiles(), list); err != nil {
		t.Fatal(err)
	}
	return g
}

func readExample(t *testing.T, site string) string {
	t.Helper()
	raw, err := os.ReadFile("examples/definitions/" + site + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func ask(t *testing.T, g *engine.Core, site, tool string, in map[string]string) (spec.ToolResult, error) {
	t.Helper()
	r, ok := g.Known(site)
	if !ok {
		t.Fatal(site, "is not known")
	}
	return g.Use(t.Context(), r, tool, in)
}

func field(t *testing.T, g *engine.Core, site, tool, name string) spec.ActionField {
	t.Helper()
	r, _ := g.Known(site)
	for _, x := range g.ToolsFor(t.Context(), r) {
		for _, f := range x.Input {
			if x.Name == tool && f.Name == name {
				return f
			}
		}
	}
	t.Fatal(site, tool, "does not take", name)
	return spec.ActionField{}
}

var trialPages = map[string]string{
	"https://prairieparcel.example/api/rates":        `{"rates":[{"service":"Ground","price":"$12.50","days":3,"billed_lb":5}]}`,
	"https://autobusesdelvalle.example/api/corridas": `{"corridas":[{"id":1,"fecha":"2026-12-31","sale":"07:30:00","llega":"12:15:00","minutos":285,"servicio":"Primera","precio":"$ 1,234.50","asientos":8}]}`,
	"https://lichtspielhaus.example/api/filme/7/":    `{"vorstellungen":[{"id":70,"kino":"Am Ufer","tag":"2026-12-31","beginn":"19:30:00","fassung":"OmU","saal":"Saal 2"}]}`,
	"https://lichtspielhaus.example/api/filme":       `{"filme":[{"id":7,"titel":"Der Fluss","slug":"der-fluss","genre":"Drama","dauer":96}]}`,
	"https://machiyakusho.example/api/offices":       `{"offices":[{"id":"1","ward":"北区","name":"北区役所","address":"扇町2-1-27","hours":"9:00–17:30","services":["住民票","パスポート"]},{"id":"2","ward":"中央区","name":"中央区役所","services":"住民票"}]}`,
	"https://posadasdelfaro.example/api/posadas?":    `{"posadas":[{"id":4,"slug":"casa-del-mar","nombre":"Casa del Mar","tipo":"Posada","zona":"Costa Norte","nota":8.9,"opiniones":120,"desde":"80,50 €","impuestos":"IVA incluido","libres":2}]}`,
	"https://posadasdelfaro.example/api/posada/":     `{"id":4,"slug":"casa-del-mar","nombre":"Casa del Mar","servicios":["Wifi","Desayuno"],"entrada_desde":"15:00","salida_hasta":"11:00"}`,
	"https://posadasdelfaro.example/api/posada/4/":   `{"habitaciones":[{"nombre":"Doble","camas":"1 cama doble","plazas":2,"libres":1,"tarifas":[{"id":41,"nombre":"Flexible","total":"1.170,00 €","impuestos":"IVA incluido","incluye":["Desayuno"],"cancelacion":"Gratis hasta 2 días antes"}]}]}`,
	"https://plazacentral.example/api/boletin":       `{"semana":"21 al 27 de diciembre","hasta":"2026-12-27","precios":[{"plaza":"Bogotá, Plaza del Sur","alimento":"Papa","promedio":"2.300","minimo":"2.000","maximo":"2.500","cambio":-3},{"plaza":"Medellín, Plaza del Norte","alimento":"Papa","promedio":"2.100","minimo":"1.900","maximo":"2.400","cambio":2}]}`,
}

// Every example passes in an engine of any country, and answers in the one of its own site.
func TestTheExamplesOfSeveralCountries(t *testing.T) {
	t.Parallel()
	files, _ := filepath.Glob("examples/definitions/*.json")
	countries, engines := map[string]bool{}, map[string]*engine.Engine{}
	for _, country := range []string{"CO", "MX", "DE", "US", "JP"} {
		var err error
		if engines[country], err = engine.NewForTest(engine.WithSettings(spec.Settings{Country: country})); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		d, err := spec.ParseDefinition(raw)
		if err != nil {
			t.Fatal(file, err)
		}
		if d.Site+".json" != filepath.Base(file) || !strings.HasSuffix(d.Site, ".example") {
			t.Error(file, "is not a made-up site with its own name")
		}
		for country, e := range engines {
			if err := e.Check(d); err != nil {
				t.Error(country, file, err)
			}
		}
		if countries[d.Country] = true; d.Country == "" || d.Example != "" {
			continue
		}
		g := coreIn(t, spec.Settings{Country: d.Country}, town{trialPages, &[]fetch.Request{}})
		if out, err := g.Try(t.Context(), engine.Plain{Definition: d}); err != nil || len(out.Answers) == 0 {
			t.Error(file, out, err)
		}
	}
	delete(countries, "")
	if len(countries) < 5 {
		t.Error("there are examples of only", len(countries), "countries")
	}
}

const carrier = `{"site":"carrier.example","name":"Carrier","category":"shipping","home":"https://carrier.example/",%s
	"reads":{"parcel_rates":[{"request":{"url":"https://carrier.example/r?a={escape(from.value)}&ar={from.region == nil ? '-' : escape(from.region)}&b={escape(to.label)}&w={weight}&l={length}&v={value}"},"each":["root as r"],"fields":{"name":"r.n","price":"r.p","billed":"r.b"}}]}}`

// The cities of a carrier are the ones of the engine or of the site, and a parcel is weighed as people there do.
func TestAParcelInEachCountry(t *testing.T) {
	t.Parallel()
	const own = `"inputs":{"quote_shipment":{"from":{"options":[{"value":"X1","label":"Depot One"}]},"weight":{"unit":"lb","most":70},"value":{"least":10,"most":900,"default":"50"},"length":{"default":"4"}}},`
	for _, x := range []struct {
		country, says   string
		in              map[string]string
		first, unit     string
		asked, billed   string
		tooHeavy, says2 string
	}{
		{"CO", "", map[string]string{"from": "Bogotá", "to": "medellin", "weight": "1.2"}, "bogota", "kg", "a=bogota&ar=Bogot%C3%A1%2C%20D.C.&b=Medell%C3%ADn&w=2&l=20&v=0", "3 kg", "", ""},
		{"MX", "", map[string]string{"from": "puebla", "to": "Mérida", "weight": "2"}, "ciudad_de_mexico", "kg", "a=puebla&ar=Puebla&b=M%C3%A9rida&w=2&l=20&v=0", "3 kg", "", ""},
		{"DE", "", map[string]string{"from": "köln", "to": "Berlin", "weight": "2", "value": "99.5"}, "berlin", "kg", "a=koln&ar=Nordrhein-Westfalen&b=Berlin&w=2&l=20&v=99.5", "3 kg", "", ""},
		{"US", "", map[string]string{"from": "boston", "to": "miami", "weight": "3", "length": "10"}, "new_york", "lb", "a=boston&ar=MA&b=Miami&w=2&l=26&v=0", "6.614 lb", "", ""},
		{"JP", "", map[string]string{"from": "大阪", "to": "札幌", "weight": "2"}, "", "kg", "a=%E5%A4%A7%E9%98%AA&ar=-&b=%E6%9C%AD%E5%B9%8C&w=2&l=20&v=0", "3 kg", "", ""},
		{"US", own, map[string]string{"from": "depot one", "to": "miami", "weight": "3"}, "X1", "lb", "a=X1&ar=-&b=Miami&w=3&l=4&v=50", "3 lb", "71", "Between 0.02 lb and 70 lb."},
		{"MX", own, map[string]string{"from": "X1", "to": "puebla", "weight": "2", "value": "20"}, "X1", "kg", "a=X1&ar=-&b=Puebla&w=5&l=4&v=20", "1.361 kg", "40", "Between 0.01 kg and 31.75 kg."},
	} {
		name := x.country + x.says
		asked := []fetch.Request{}
		g := coreIn(t, spec.Settings{Country: x.country}, town{map[string]string{"https://carrier.example/r?": `[{"n":"Box","p":10,"b":3}]`}, &asked}, fmt.Sprintf(carrier, x.says))
		from, weight := field(t, g, "carrier.example", "quote_shipment", "from"), field(t, g, "carrier.example", "quote_shipment", "weight")
		if x.first == "" && (from.Type != spec.FieldText || len(from.Options) > 0) || x.first != "" && (from.Type != spec.FieldSelect || from.Options[0].Value != x.first) {
			t.Error(name, "offers", from)
		}
		if weight.Unit != x.unit || weight.Label != "Weight ("+x.unit+")" {
			t.Error(name, weight)
		}
		res, err := ask(t, g, "carrier.example", "quote_shipment", x.in)
		if err != nil {
			t.Error(name, err)
			continue
		}
		if _, got, _ := strings.Cut(asked[0].URL, "?"); got != x.asked {
			t.Errorf("%s asked %s and not %s", name, got, x.asked)
		}
		if one := res.Data["options"].([]any)[0].(map[string]any); fmt.Sprint(one["billed_weight"], " ", one["weight_unit"]) != x.billed {
			t.Error(name, one)
		}
		if x.tooHeavy != "" {
			x.in["weight"] = x.tooHeavy
			_, err := ask(t, g, "carrier.example", "quote_shipment", x.in)
			if e, ok := err.(*spec.Error); !ok || e.Fields["input.weight"] != x.says2 {
				t.Errorf("%s: %+v", name, err)
			}
		}
		if _, err := ask(t, g, "carrier.example", "quote_shipment", map[string]string{"from": "", "to": "x", "weight": "1"}); err == nil {
			t.Error(name, "took a parcel that leaves from nowhere")
		}
		if es := toolset(g, "shipments").Tools[1].Texts["es"].Fields["weight"]; es != "Peso ("+x.unit+")" {
			t.Error(name, es)
		}
	}
}

func toolset(g *engine.Core, kind string) spec.Toolset {
	for _, x := range g.Toolsets() {
		if x.Kind == kind {
			return x
		}
	}
	return spec.Toolset{}
}

// A delivery goes to the postal code of the person, or to the one of a city of the engine.
func TestWhereADeliveryGoes(t *testing.T) {
	t.Parallel()
	product := `[{"productName":"Table","linkText":"table","items":[{"itemId":"1","name":"One","sellers":[{"sellerId":"1","sellerDefault":true,"commertialOffer":{"Price":100,"AvailableQuantity":3}}]}]}]`
	vtex := spec.Recipe{Site: "https://shop.example", Search: spec.Step{Method: "GET", URL: "https://shop.example/api/catalog_system/pub/products/search?ft={query}"}, Probe: "x"}
	for _, x := range []struct{ country, city, code, sent, says string }{
		{"CO", "bogota", "", `"country":"COL"`, `"postalCode":"11001"`},
		{"CO", "bogota", "110221", `"country":"COL"`, `"postalCode":"110221"`},
		{"MX", "", "06700", `"country":"MEX"`, `"postalCode":"06700"`},
		{"US", "boston", "", `"country":"USA"`, `"postalCode":"02108"`},
		{"DE", "", "10999", `"country":"DEU"`, `"postalCode":"10999"`},
		{"JP", "", "530-0001", `"country":"JPN"`, `"postalCode":"530-0001"`},
		{"JP", "", "", "", ""}, {"CO", "", "", "", ""}, {"MX", "atlantis", "06700", "", ""}, {"US", "", "x\"}", "", ""},
	} {
		asked := []fetch.Request{}
		g := coreIn(t, spec.Settings{Country: x.country}, town{map[string]string{"https://shop.example/api/catalog_system/": product,
			"https://shop.example/api/checkout/": `{"logisticsInfo":[{"slas":[{"name":"Home","shippingEstimate":"3bd","price":500,"deliveryChannel":"delivery"}]}]}`}, &asked})
		at := map[string]bool{}
		for _, tool := range g.ToolsFor(t.Context(), vtex) {
			for _, f := range tool.Input {
				if tool.Name == spec.ToolDelivery {
					at[f.Name] = f.Required
				}
			}
		}
		if must, ok := at["postal_code"]; !ok || must != (x.country == "JP") {
			t.Error(x.country, at)
		}
		res, err := g.Use(t.Context(), vtex, spec.ToolDelivery, map[string]string{"product": "https://shop.example/table/p", "city": x.city, "postal_code": x.code})
		if x.sent == "" {
			if err == nil {
				t.Error(x, "went", res)
			}
			continue
		}
		if err != nil {
			t.Error(x, err)
			continue
		}
		if body := string(asked[len(asked)-1].Body); !strings.Contains(body, x.sent) || !strings.Contains(body, x.says) {
			t.Error(x, body)
		}
	}
}

// The trial of a carrier goes between two cities of the engine, unless its definition says others.
func TestTheTrialOfACarrier(t *testing.T) {
	t.Parallel()
	for country, want := range map[string]string{"CO": "bogota medellin", "MX": "ciudad_de_mexico guadalajara", "DE": "berlin hamburg", "US": "new_york los_angeles", "JP": ""} {
		g := coreIn(t, spec.Settings{Country: country}, town{nil, &[]fetch.Request{}}, fmt.Sprintf(carrier, ""))
		got := ""
		if in := g.Tries("carrier.example", "quote_shipment", nil); len(in) > 0 {
			got = in[0]["from"] + " " + in[0]["to"]
		}
		if got != want {
			t.Error(country, got)
		}
	}
	g := coreIn(t, spec.Settings{Country: "US"}, town{nil, &[]fetch.Request{}}, readExample(t, "prairieparcel.example"))
	if in := g.Tries("prairieparcel.example", "quote_shipment", nil); len(in) != 1 || in[0]["from"] != "chicago" {
		t.Error(in)
	}
}

// The city of a cinema is the one its definition says, and nothing when it does not say one.
func TestTheCityOfACinema(t *testing.T) {
	t.Parallel()
	whole := readExample(t, "lichtspielhaus.example")
	for _, x := range []struct{ country, serves, city, says string }{
		{"DE", `["berlin"]`, "Berlin", "Shows in Berlin for the date given"},
		{"JP", `["osaka"]`, "osaka", "Shows in osaka for the date given"},
		{"CO", `["bogota"]`, "Bogotá", "Shows in Bogotá for the date given"},
		{"MX", `["ciudad_de_mexico"]`, "Ciudad de México", "Shows in Ciudad de México for the date given"},
		{"US", `["everywhere"]`, "", "Shows for the date given"},
		{"CO", `["bogota","cali"]`, "", "Shows for the date given"},
	} {
		s := spec.Settings{Country: x.country}
		if x.country == "CO" {
			s.DefaultCity = "bogota"
		}
		g := coreIn(t, s, town{trialPages, &[]fetch.Request{}}, strings.Replace(whole, `["berlin"]`, x.serves, 1))
		res, err := ask(t, g, "lichtspielhaus.example", "get_showtimes", map[string]string{"movie": "Der Fluss"})
		city, _ := res.Data["city"].(string)
		if err != nil || city != x.city || !strings.HasPrefix(res.Message, x.says) {
			t.Error(x, city, res.Message, err)
		}
	}
}

// Without a city, a tool takes the one of the site, then the one of the settings, and then it asks.
func TestTheDefaultCity(t *testing.T) {
	t.Parallel()
	whole := readExample(t, "plazacentral.example")
	for _, x := range []struct{ usual, serves, input, markets string }{
		{"", `["bogota"]`, "", "Bogotá, Plaza del Sur"},
		{"", `["medellin"]`, "", "Medellín, Plaza del Norte"},
		{"medellin", `["bogota","medellin"]`, "", "Medellín, Plaza del Norte"},
		{"medellin", `["everywhere"]`, "", "Medellín, Plaza del Norte"},
		{"medellin", `["bogota","cali"]`, "", ""},
		{"", `["bogota","medellin"]`, "", ""},
		{"", `["bogota","medellin"]`, `"default":"Plaza del Sur",`, "Bogotá, Plaza del Sur"},
	} {
		raw := strings.Replace(strings.Replace(whole, `["bogota", "medellin"]`, x.serves, 1), `"market": { `, `"market": { `+x.input, 1)
		g := coreIn(t, spec.Settings{Country: "CO", DefaultCity: x.usual}, town{trialPages, &[]fetch.Request{}}, raw)
		res, err := ask(t, g, "plazacentral.example", "get_wholesale_prices", nil)
		if x.markets == "" {
			if e, ok := err.(*spec.Error); !ok || !strings.Contains(e.Fields["input.market"], "Plaza del Norte") {
				t.Error(x, res, err)
			}
			continue
		}
		list, _ := res.Data["prices"].([]any)
		if err != nil || len(list) != 1 || list[0].(map[string]any)["market"] != x.markets {
			t.Error(x, list, err)
		}
	}
}

// What an office does is a list of services, whatever they are in its country.
func TestTheServicesOfAnOffice(t *testing.T) {
	t.Parallel()
	g := coreIn(t, spec.Settings{Country: "JP"}, town{trialPages, &[]fetch.Request{}}, readExample(t, "machiyakusho.example"))
	res, err := ask(t, g, "machiyakusho.example", "find_offices", nil)
	if err != nil {
		t.Fatal(err)
	}
	list := res.Data["offices"].([]any)
	if a, b := list[0].(map[string]any)["services"], list[1].(map[string]any)["services"]; !reflect.DeepEqual(a, []any{"住民票", "パスポート"}) || !reflect.DeepEqual(b, []any{"住民票"}) {
		t.Error(a, b)
	}
	if f := field(t, g, "machiyakusho.example", "find_offices", "area"); f.Example != "北区" {
		t.Error(f)
	}
}

// A site can take only some values for a text, and says so.
func TestASiteThatOnlyGoesToSomePlaces(t *testing.T) {
	t.Parallel()
	asked := []fetch.Request{}
	g := coreIn(t, spec.Settings{Country: "MX"}, town{trialPages, &asked}, readExample(t, "autobusesdelvalle.example"))
	if f := field(t, g, "autobusesdelvalle.example", "search_trips", "from"); f.Type != spec.FieldSelect || len(f.Options) != 3 {
		t.Error(f)
	}
	res, err := ask(t, g, "autobusesdelvalle.example", "search_trips", map[string]string{"from": "puebla", "to": "oaxaca", "date": "2026-12-31"})
	if err != nil || len(res.Data["trips"].([]any)) != 1 || !strings.Contains(asked[0].URL, "origen=pue&destino=") {
		t.Error(res, err, asked)
	}
	if _, err := ask(t, g, "autobusesdelvalle.example", "search_trips", map[string]string{"from": "mars", "to": "oax"}); err == nil {
		t.Error("it leaves from mars")
	}
}

func TestInputsThatDoNotPass(t *testing.T) {
	t.Parallel()
	e, err := engine.NewForTest()
	if err != nil {
		t.Fatal(err)
	}
	for want, says := range map[string]string{
		"there is no tool":  `{"fly":{"from":{"example":"x"}}}`,
		"does not take":     `{"quote_shipment":{"color":{"example":"x"}}}`,
		"cannot take":       `{"quote_shipment":{"weight":{"unit":"cm"}}}`,
		"least goes first":  `{"quote_shipment":{"weight":{"least":9,"most":3}}}`,
		"are of a number":   `{"quote_shipment":{"from":{"most":3}}}`,
		"comes twice":       `{"quote_shipment":{"from":{"options":[{"value":"a","label":"A"},{"value":"a","label":"B"}]}}}`,
		"default":           `{"quote_shipment":{"weight":{"most":3,"default":"4"}}}`,
		"cannot be written": `{"quote_shipment":{"from":{"default":"nowhere at all"}}}`,
	} {
		d, err := spec.ParseDefinition(fmt.Appendf(nil, carrier, `"inputs":`+says+`,`))
		if err != nil {
			t.Fatal(want, err)
		}
		if err := e.Check(d); err == nil || !strings.Contains(fmt.Sprint(err.(*spec.Error).Fields), want) {
			t.Error(want, err)
		}
	}
}
