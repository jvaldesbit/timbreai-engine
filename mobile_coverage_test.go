package engine_test

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

func init() {
	trialPages["https://ondaclara.example/api/cobertura"] = `{"lugares":[
		{"distrito":"Arequipa","departamento":"Arequipa","codigo_postal":"04001","con_senal":true,"redes":[{"red":"5G","estado":"parcial","detalle":"Solo el centro"},{"red":"4G LTE","estado":"total"},{"red":"2G","estado":"sin"}],"actualizado":"2026-12-01"},
		{"distrito":"Yanahuara","departamento":"Arequipa","codigo_postal":"04013","redes":[{"red":"4G","estado":"total"}]}]}`
}

const coverageSite = `{"site":"carrier.test","name":"Carrier","category":"technology","home":"https://carrier.test/",%s"reads":{"mobile_coverage":[{"request":{"url":"https://carrier.test/where?q={escape(place)}"},"each":["root as c"],
	"fields":{"place":"c.name","region":"c.region","postal_code":"c.code","covered":"c.covered","partial":"c.partial","generations":"c.nets","note":"c.note","updated":"c.updated","map_url":"=https://carrier.test/{c.map ? 'map' : nil}"}}]}}`

const coveragePage = `[
	{"name":"Green Bay","region":"North","code":"54301","covered":true,"nets":[{"name":"5G+","partial":true,"note":"Downtown"},{"name":"5G","covered":false},"4G LTE",{"name":"3g","covered":false},{"name":"6G"}],"note":"Outdoors","updated":"2026-12-01","map":true},
	{"name":"Springfield","region":"North","covered":false},
	{"name":"Springfield","region":"South","nets":"4G"},
	{"name":"Quiet Hill","region":"South"},
	{"name":"Lake Quiet","region":"East","nets":[{"name":"5G","covered":false}]},
	{"name":"Station","region":"East","code":"K1A 0B1","partial":true}]`

// coverageEngine reads that carrier from a map, and tells what it was asked.
func coverageEngine(t *testing.T, country, page string) (*engine.Engine, *[]fetch.Request) {
	t.Helper()
	asked := &[]fetch.Request{}
	e, err := engine.New(engine.WithSender(town{map[string]string{"https://carrier.test/where": page}, asked}), engine.WithSettings(spec.Settings{Country: "US"}))
	if err != nil {
		t.Fatal(err)
	}
	if country != "" {
		country = `"country":"` + country + `",`
	}
	if err := e.AddJSON(fmt.Appendf(nil, coverageSite, country)); err != nil {
		t.Fatal(err)
	}
	return e, asked
}

func TestMobileCoverageOfAPlace(t *testing.T) {
	e, asked := coverageEngine(t, "US", coveragePage)
	res, _ := askPlans(t, e, "check_mobile_coverage", map[string]any{"place": " green  bay "})
	if got := (*asked)[0].URL; got != "https://carrier.test/where?q=green%20bay" {
		t.Error("it asked", got)
	}
	sameJSON(t, "coverage", res.Data, `{"place":"green bay","places":[{"place":"Green Bay","region":"North","postal_code":"54301","coverage":"yes","generations":[{"generation":"5G","coverage":"partial","note":"5G+: Downtown"},
		{"generation":"4G","coverage":"yes","note":"4G LTE"},{"generation":"3G","coverage":"no","note":"3g"},{"generation":"2G","coverage":"not_told","note":null},{"generation":"6G","coverage":"not_told","note":null}],
		"note":"Outdoors","updated":"2026-12-01","map_url":"https://carrier.test/map","url":null}]}`)
	says(t, res.Message, []string{"not a promise for one address", "never as no coverage", "do not ask them for it"}, []string{"several places"})

	for _, x := range []struct{ place, want, says string }{
		{"54301", "Green Bay North yes", ""},
		{"k1a0b1", "Station East partial", ""},
		{"Springfield", "Springfield North no, Springfield South yes", "several places"},
		{"Springfield South", "Springfield South yes", ""},
		{"Quiet Hill", "Quiet Hill South not_told", "never as no coverage"},
		// That it has no 5G does not say that it has nothing.
		{"Lake Quiet", "Lake Quiet East not_told", "never as no coverage"},
	} {
		res, _ := askPlans(t, e, "check_mobile_coverage", map[string]any{"place": x.place})
		var got []string
		list, _ := res.Data["places"].([]any)
		for _, p := range list {
			p := p.(map[string]any)
			got = append(got, fmt.Sprint(p["place"], " ", p["region"], " ", p["coverage"]))
		}
		if strings.Join(got, ", ") != x.want || !strings.Contains(res.Message, x.says) {
			t.Error(x, got, res.Message)
		}
	}

	// A place that the site does not name is not one without coverage, and a short word is not in every name.
	for _, place := range []string{"Elsewhere", "Ba"} {
		if res, raw := askPlans(t, e, "check_mobile_coverage", map[string]any{"place": place}); res.Data != nil || strings.Count(raw, "never as no coverage") < 2 || !strings.Contains(raw, "Quiet Hill") {
			t.Error(place, raw)
		}
	}
	// A row without a name is of the place that was asked for, and an empty answer says nothing.
	e, _ = coverageEngine(t, "", `[{"nets":["4G"]}]`)
	res, _ = askPlans(t, e, "check_mobile_coverage", map[string]any{"place": "Elsewhere"})
	if p := res.Data["places"].([]any)[0].(map[string]any); p["place"] != "Elsewhere" || p["coverage"] != "yes" {
		t.Error(p)
	}
	e, _ = coverageEngine(t, "", `[]`)
	if res, raw := askPlans(t, e, "check_mobile_coverage", map[string]any{"place": "Elsewhere"}); res.Data != nil || !strings.Contains(raw, "publishes nothing for that place") {
		t.Error(raw)
	}
}

// Nothing of a person has where to go: not in what the tools ask, not in what a site is given, not in what it answers.
func TestNoPersonalDataInMobile(t *testing.T) {
	sets := spec.ToolsetFiles()
	set := sets[slices.IndexFunc(sets, func(x spec.Toolset) bool { return x.Kind == "mobile" })]
	inputs := map[string][]string{
		"list_mobile_plans":     {"kind", "data_gb", "max_price", "destination", "days"},
		"get_mobile_plan":       {"plan"},
		"check_mobile_coverage": {"place"},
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
		if p.Name != "check_mobile_coverage" {
			continue
		}
		for l, never := range map[string]string{"en": "never send the address, the location, the phone number", "es": "nunca envíes la dirección, la ubicación, el número de teléfono", "pt": "nunca envie o endereço, a localização, o número de telefone"} {
			if !strings.Contains(p.Description+p.Texts[l].Description, never) {
				t.Error(l, "does not say what not to send")
			}
		}
	}
	shape := set.Reads["mobile_coverage"]
	if !slices.Equal(shape.Given, []string{"place"}) || !slices.Equal(shape.Fields, []string{"place", "region", "postal_code", "covered", "partial", "generations", "note", "updated", "url", "map_url"}) {
		t.Error("coverage is given", shape.Given, "and has", shape.Fields)
	}

	// What looks like the data of someone stops before the site is asked.
	e, asked := coverageEngine(t, "", coveragePage)
	for _, x := range []string{
		"Calle 10 # 5-20", "Av. Arequipa 1234", "221B Baker Street", "12 Elm Street", "Elm Street 12", "Carrera 7 No 12-34, Bogotá", "大阪市北区1-2-3", "Rua Azul, 45", "12 District Road", "9 de Julio 1234",
		"ana@mail.test", "ana＠mail.test", "ana (at) mail.test", "ana%40mail.test", "https://maps.test/ana", "+1 555 010 0199", "3001234567", "555-010-0199", "1.032.456.789", "١٠٣٢٤٥٦٧٨٩",
		"-12.0464, -77.0428", "born 12/03/1980", "D02 X285", "54301-1234", "110111", "555-0199", "1500001", "28013 Madrid", "①②③", "★", strings.Repeat("long ", 20),
	} {
		if res, raw := askPlans(t, e, "check_mobile_coverage", map[string]any{"place": x}); res.Data != nil || strings.Count(raw, "Write only the name of a city") < 2 {
			t.Error(x, raw)
		}
	}
	if len(*asked) > 0 {
		t.Error("it visited the site:", *asked)
	}
	// The names and the codes of public places go through, as they were written.
	e, asked = coverageEngine(t, "US", `[{"nets":["4G"]}]`)
	for _, place := range []string{
		"São Paulo", "大阪市北区", "54301", "111 22", "00-950", "LV-1010", "1012 AB", "SW1A 1AA", "K1A 0B1", "C1425",
		"Zona 10", "Guatemala, zona 10", "16e arrondissement", "Quận 1", "25 de Mayo", "Colonia 20 de Noviembre",
		"01310-100", "1000-001",
	} {
		*asked = nil
		res, raw := askPlans(t, e, "check_mobile_coverage", map[string]any{"place": place})
		if res.Data == nil || len(*asked) == 0 {
			t.Error(place, raw)
			continue
		}
		u, err := url.Parse((*asked)[0].URL)
		if err != nil || u.Query().Get("q") != place {
			t.Error(place, "the site was asked", u)
		}
	}
	// An input that the tool does not have goes nowhere.
	e, asked = coverageEngine(t, "", coveragePage)
	askPlans(t, e, "check_mobile_coverage", map[string]any{"place": "Green Bay", "address": "12 Elm Street", "phone": "3001234567"})
	for _, r := range *asked {
		if r.URL != "https://carrier.test/where?q=Green%20Bay" || r.Body != nil {
			t.Error("the site was told", r.URL)
		}
	}
}

func TestTheExampleOfCoverage(t *testing.T) {
	g := coreIn(t, spec.Settings{Country: "PE", Language: "es"}, town{trialPages, &[]fetch.Request{}}, readExample(t, "ondaclara.example"))
	r, _ := g.Known("ondaclara.example")
	for l, want := range map[string]string{
		"en": "5G: partial · 4G: yes · 3G: not told · 2G: no",
		"es": "5G: parcial · 4G: sí · 3G: no lo dice · 2G: no",
		"pt": "5G: parcial · 4G: sim · 3G: não informa · 2G: não",
	} {
		res, err := g.Use(spec.WithLanguage(t.Context(), l), r, "check_mobile_coverage", map[string]string{"place": "arequipa"})
		if err != nil {
			t.Fatal(err)
		}
		if x := res.Lines[l]; len(x) != 1 || x[0].Title != "Arequipa, 04001, Arequipa" || x[0].Detail != want || x[0].Href != "https://ondaclara.example/cobertura" {
			t.Errorf("%s: %+v", l, x)
		}
	}
}
