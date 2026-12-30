package spec

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestTheFilesOfTheCountries(t *testing.T) {
	codes := map[string]*regexp.Regexp{"BR": regexp.MustCompile(`^\d{5}-\d{3}$`), "AR": regexp.MustCompile(`^\d{4}$`), "CL": regexp.MustCompile(`^\d{7}$`)}
	files := PlaceFiles()
	if len(files) < 9 {
		t.Fatal("there are only", len(files))
	}
	for _, p := range files {
		code := codes[p.Country]
		if code == nil {
			code = regexp.MustCompile(`^\d{5}$`)
		}
		for _, c := range p.Cities {
			if c.Key != strings.NewReplacer(" ", "_", "-", "_").Replace(Fold(c.Name)) || c.Region == "" || !code.MatchString(c.Code) || c.Lat == 0 || c.Lng == 0 {
				t.Errorf("%s: %+v", p.Country, c)
			}
		}
	}
	files[0].Cities[0].Name = "changed"
	if PlaceFiles()[0].Cities[0].Name == "changed" {
		t.Error("who reads the cities can change them")
	}
}

func TestARegionIsOfItsCountry(t *testing.T) {
	for country, want := range map[string]string{"CO": "Bolívar", "ES": "Murcia"} {
		c, ok := Settings{Country: country}.Filled().City("cartagena")
		if !ok || c.Region != want || c.Department() != want {
			t.Error(country, c)
		}
	}
	if mine := (City{Key: "cartagena", Name: "Cartagena"}); mine.Department() != "" {
		t.Error("a city of nobody is in", mine.Department())
	}
}

func TestWhatACountryBrings(t *testing.T) {
	for country, want := range map[string]struct {
		units  Units
		cities bool
		funds  bool
	}{"CO": {Metric, true, true}, "MX": {Metric, true, false}, "DE": {Metric, true, false}, "US": {Imperial, true, false}, "JP": {Metric, false, false}} {
		s := Settings{Country: country}.Filled()
		if err := s.Check(); err != nil || s.Units != want.units || len(s.Cities) > 0 != want.cities || slices.Contains(s.Categories, "family_funds") != want.funds {
			t.Error(country, s.Units, len(s.Cities), err)
		}
	}
	for want, raw := range map[string]string{
		"country":      `{"country":"mx","cities":[{"key":"a","name":"A"}]}`,
		"units":        `{"country":"MX","units":"stones","cities":[{"key":"a","name":"A"}]}`,
		"at least one": `{"country":"MX","cities":[]}`,
		"comes twice":  `{"country":"MX","cities":[{"key":"a","name":"A"},{"key":"a","name":"B"}]}`,
		"on the map":   `{"country":"MX","cities":[{"key":"a","name":"A","lat":91}]}`,
		"serve all":    `{"country":"MX","cities":[{"key":"everywhere","name":"A"}]}`,
		"unknown":      `{"country":"MX","towns":[]}`,
	} {
		if _, err := ParsePlaces([]byte(raw)); err == nil || !strings.Contains(err.Error(), want) {
			t.Error(want, err)
		}
	}
	for want, s := range map[string]Settings{"default city": {Country: "MX", DefaultCity: "bogota"}, "units": {Units: "stones"}, "search hosts": {SearchHosts: []string{"https://a.example"}}} {
		if err := s.Filled().Check(); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Error(want, err)
		}
	}
}

func TestTheOldNameOfServes(t *testing.T) {
	type mine struct {
		Definition
		Owner string `json:"owner"`
	}
	const start = `{"site":"a.example","name":"A","category":"home","example":"x"`
	for raw, want := range map[string]string{`,"bogota":true}`: "bogota", `,"bogota":false}`: "", `}`: "", `,"serves":["cali","chia"]}`: "cali chia", `,"serves":["everywhere"]}`: "everywhere"} {
		d, err := ParseDefinition([]byte(start + raw))
		if err != nil || strings.Join(d.Serves, " ") != want || d.Name != "A" {
			t.Error(raw, d.Serves, err)
		}
		if old := OldFields([]byte(start + raw)); len(old) > 0 != strings.Contains(raw, `"bogota":`) {
			t.Error(raw, old)
		}
	}
	var m mine
	if err := Decode([]byte(start+`,"owner":"me","bogota":true}`), MaxDefinition, &m); err != nil || m.Owner != "me" || len(m.Serves) != 1 {
		t.Error("a type with a definition inside:", m, err)
	}
	for _, raw := range []string{`,"bogota":true,"serves":["cali"]}`, `,"bogota":"yes"}`, `,"bogota":true,"other":1}`, `,"bogota":true}{}`} {
		if d, err := ParseDefinition([]byte(start + raw)); err == nil {
			t.Error("it took", raw, d)
		}
	}
	if _, err := ParseToolset([]byte(`{"kind":"a","bogota":true}`)); err == nil {
		t.Error("something else has the old field")
	}
}

func TestWhoAsksInACity(t *testing.T) {
	for want, x := range map[string]CatalogSite{"yes": {Serves: []string{"cali", "chia"}}, "yes too": {Serves: []string{Everywhere}}, "no": {Serves: []string{"chia"}}, "nobody knows": {}} {
		if got := x.ServesCity("cali"); got != strings.HasPrefix(want, "yes") {
			t.Error(want, got)
		}
	}
	for _, list := range [][]string{{""}, {"a", "a"}, {Everywhere, "a"}, {"a\nb"}} {
		if CheckServes(list) == nil {
			t.Error("it took", list)
		}
	}
}

func TestUnits(t *testing.T) {
	for _, x := range []struct {
		n        float64
		from, to string
		want     float64
		ok       bool
	}{{2, "kg", "lb", 4.409245, true}, {1, "in", "cm", 2.54, true}, {1, "mi", "km", 1.609344, true}, {3, "kg", "kg", 3, true}, {1, "kg", "cm", 0, false}, {1, "stone", "stone", 1, false}} {
		if got, ok := Convert(x.n, x.from, x.to); ok != x.ok || got != x.want {
			t.Error(x, got, ok)
		}
	}
	if Imperial.Of("kg") != "lb" || Metric.Of("in") != "cm" || Units("").Of("km") != "km" || Imperial.Of("cc") != "cc" {
		t.Error("units are mixed")
	}
}

func TestSearchCompaniesOfAnEngine(t *testing.T) {
	r := Recipe{Site: "https://shop.example", Probe: "x", Search: Step{Method: "GET", URL: "https://q.finder.example/s?q={query}"}}
	if r.Check("shop.example") == nil || r.CheckWith("shop.example", []string{"finder.example"}) != nil {
		t.Error("a host cannot add one")
	}
	if r.Search.URL = "https://a.algolia.net/?q={query}"; r.Check("shop.example") != nil {
		t.Error("it lost the usual ones")
	}
	if r.CheckWith("shop.example", nil) == nil {
		t.Error("an engine without any takes one")
	}
}
