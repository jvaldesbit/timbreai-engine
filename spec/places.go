package spec

import (
	"embed"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"golang.org/x/text/language"
)

// City is a place shops know by a code and its coordinates. Code is what they take there as the postal code, which in some
// countries is the one of the municipality.
type City struct {
	Key  string  `json:"key"` // how definitions and tools name it: new_town
	Name string  `json:"name"`
	Code string  `json:"code,omitempty"`
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
	// Region is the state, the province or the department, as the addresses of its country write it.
	Region string `json:"region,omitempty"`
}

// Department is the Region.
//
// Deprecated: use Region.
func (c City) Department() string { return c.Region }

// Places are what the engine has to know of a country besides how it writes: its main cities, the units its people use
// and the kinds of site that only it has. Each country is one file of spec/places.
type Places struct {
	Country string `json:"country"` // two letters
	Units   Units  `json:"units,omitempty"`
	// Categories go after CatalogCategories.
	Categories []string `json:"categories,omitempty"`
	Cities     []City   `json:"cities"`
	Note       string   `json:"note,omitempty"` // for who edits the file: what is not sure in it
}

//go:embed places/*.json
var placeFiles embed.FS

var allPlaces = sync.OnceValue(func() (out []Places) {
	list, err := placeFiles.ReadDir("places")
	if err != nil {
		panic(err)
	}
	for _, f := range list {
		raw, err := placeFiles.ReadFile("places/" + f.Name())
		if err != nil {
			panic(err)
		}
		p, err := ParsePlaces(raw)
		if err != nil || strings.ToLower(p.Country)+".json" != f.Name() {
			panic(fmt.Sprint(f.Name(), ": ", err)) // embedded: a test reads them
		}
		out = append(out, p)
	}
	return out
})

func (p Places) copied() Places {
	p.Cities, p.Categories = append([]City{}, p.Cities...), slices.Clone(p.Categories)
	return p
}

// PlaceFiles are the ones that come with the engine, one for each country.
func PlaceFiles() (out []Places) {
	for _, p := range allPlaces() {
		out = append(out, p.copied())
	}
	return out
}

// PlacesOf is the file of a country, or one with only its name when the engine has none.
func PlacesOf(country string) Places {
	country = strings.ToUpper(country)
	for _, p := range allPlaces() {
		if p.Country == country {
			return p.copied()
		}
	}
	return Places{Country: country, Cities: []City{}}
}

// CitiesOf are the cities that come with the engine for a country, or none. Settings.Cities takes yours.
func CitiesOf(country string) []City { return PlacesOf(country).Cities }

// CategoriesOf are the categories of a site in a country: CatalogCategories and the ones that only it has.
func CategoriesOf(country string) []string {
	out := slices.Clone(CatalogCategories)
	for _, c := range PlacesOf(country).Categories {
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// ParsePlaces reads the file of a country, with the same words as the ones that come with the engine.
func ParsePlaces(raw []byte) (p Places, err error) {
	if err = Decode(raw, MaxRule, &p); err != nil {
		return p, err
	}
	if r, err := language.ParseRegion(p.Country); err != nil || len(p.Country) != 2 || p.Country != strings.ToUpper(p.Country) || !r.IsCountry() {
		return p, fmt.Errorf("country: %q is not the two letters of a country", p.Country)
	}
	if !p.Units.known() {
		return p, fmt.Errorf("units: there is no %q", p.Units)
	}
	if len(p.Cities) == 0 {
		return p, errors.New("cities: at least one")
	}
	return p, checkCities(p.Cities)
}

func checkCities(list []City) error {
	for i, c := range list {
		if c.Key == "" || c.Name == "" || slices.ContainsFunc(list[:i], func(o City) bool { return o.Key == c.Key }) {
			return fmt.Errorf("cities: %q has no key or no name, or comes twice", c.Key)
		}
		if c.Key == Everywhere {
			return fmt.Errorf("cities: %q is not a city: a definition says it to serve all of them", c.Key)
		}
		if c.Lat < -90 || c.Lat > 90 || c.Lng < -180 || c.Lng > 180 {
			return fmt.Errorf("cities: %q is not on the map", c.Key)
		}
	}
	return nil
}

// Everywhere is what a definition serves when it is the whole country and not some cities.
const Everywhere = "everywhere"

// CheckServes tells what is wrong with the cities that a site says it serves.
func CheckServes(list []string) error {
	for i, k := range list {
		if k == "" || k != CleanLine(k) || len(k) > 80 || slices.Contains(list[:i], k) {
			return fmt.Errorf("serves: %q is not the key of a city, or comes twice", k)
		}
		if k == Everywhere && len(list) > 1 {
			return fmt.Errorf("serves: %q goes alone", Everywhere)
		}
	}
	if len(list) > 200 {
		return fmt.Errorf("serves: up to 200 cities, or %q", Everywhere)
	}
	return nil
}

// ServesCity tells whether the site says that it serves a city, by its key. One that says nothing does not.
func (s CatalogSite) ServesCity(key string) bool {
	return slices.Contains(s.Serves, Everywhere) || slices.Contains(s.Serves, key)
}
