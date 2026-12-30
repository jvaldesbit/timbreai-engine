package spec

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/language"
)

// Settings are who asks and from where. Each engine has its own, fixed when it is made, so two of them in one program can
// serve different countries. What is left empty takes its default then.
type Settings struct {
	// Country is the one of the people the engine serves, in two letters: CO, MX, DE. It decides how money
	// and hours are written, and how the prices of a site that does not say its own are read, and shops are told it. Without it, the variable Country.
	Country string
	// Language is the one of those people, without the country: es, pt, zh-Hant. Without it, the variable Language.
	Language string
	// Zone is where their days begin and end. UTC without it: time.LoadLocation gives the one of a city.
	Zone *time.Location
	// UserAgent is how the engine names itself to the sites: your program and a way to reach you. Without it, the HTTP
	// client uses its own name, which is fetch.UserAgent unless you gave it another.
	UserAgent string
	// AgentProfile is the address of the UCP profile of whoever runs the engine. Without it, the variable AgentProfile.
	AgentProfile string
	// Categories are the only ones a definition can have. Without them, CategoriesOf the country.
	Categories []string
	// Cities are the ones people can ask about in the tools that need one. Nil takes CitiesOf the country. With none, a
	// tool takes any text or a postal code in their place, and find_stores is not offered.
	Cities []City
	// DefaultCity is the key of the one that a tool takes when nobody says a city and the site does not serve only one.
	// Without it, the tool asks.
	DefaultCity string
	// Units are the ones people write weights and sizes in. Without them, the ones of the country, which are Metric unless
	// its file says other.
	Units Units
	// SearchHosts are the companies that run the search box of other people's sites: a recipe can ask them, and nobody else
	// outside its site. Without them, the variable SearchHosts.
	SearchHosts []string
	// Vocabulary has the words that the engine looks for in pages, in every language it understands. Nil takes
	// DefaultVocabulary. Language does not choose among them, except for what depends on who asks: the things to try in a
	// shop and the plural of what somebody writes.
	Vocabulary *Vocabulary
	// Messages are what the engine says, in every language it speaks. Language chooses among them, unless a call asks for
	// another: see WithLanguage. Nil takes DefaultMessages.
	Messages *Messages
	// Functions are the ones of the program that definitions, toolsets and platforms can call in their expressions, besides
	// those of the engine.
	Functions []Function
	// ProductPages is where a product opens, by bare domain, for shops whose search only gives its short name and id:
	// "/product/{pid}/{slug}".
	ProductPages map[string]string

	filled bool // nothing is left to take from the variables below
}

// Function is one that expressions can call. It takes from Least to Most values. It must be pure: it gets values and returns
// one, and never reaches the network, the disk or the clock.
type Function struct {
	Name        string
	Least, Most int
	Do          func(in []any) (any, error)
}

// Before there were Settings these were read while the engine worked. Now they are read once for each engine: it copies them
// when it is made, if its Settings do not say, and changing them later does not change it. The functions that take no
// Settings, all deprecated, read them each time. Set them before anything else, such as in an init, or better use Settings.
var (
	// AgentProfile is empty: shops that speak UCP, such as the ones on Shopify, ask for one. Publish your own.
	AgentProfile = ""
	Country      = "US"
	Language     = "en"
)

// Filled gives the same settings with the defaults in what is empty. It shares nothing that can change with the ones it came
// from. Settings that are already filled read no variable again.
func (s Settings) Filled() Settings {
	if s.Country == "" {
		s.Country = Country
	}
	s.Country = strings.ToUpper(s.Country)
	if s.Language == "" {
		s.Language = Language
	}
	if s.AgentProfile == "" && !s.filled {
		s.AgentProfile = AgentProfile
	}
	if s.Zone == nil {
		s.Zone = time.UTC
	}
	if len(s.Categories) == 0 {
		s.Categories = CategoriesOf(s.Country)
	}
	s.Categories = slices.Clone(s.Categories)
	if s.Cities == nil {
		s.Cities = CitiesOf(s.Country)
	}
	s.Cities = slices.Clone(s.Cities)
	if s.Units == "" {
		s.Units = cmp.Or(PlacesOf(s.Country).Units, Metric)
	}
	if s.SearchHosts == nil {
		s.SearchHosts = SearchHosts
	}
	s.SearchHosts = slices.Clone(s.SearchHosts)
	if s.Vocabulary == nil {
		s.Vocabulary = DefaultVocabulary()
	}
	if s.Messages == nil {
		s.Messages = DefaultMessages()
	}
	s.Functions, s.ProductPages = slices.Clone(s.Functions), maps.Clone(s.ProductPages)
	s.filled = true
	return s
}

var functionName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var plainLanguage = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z][a-z]{3})?$`)

// Check tells what is wrong with settings that are Filled.
func (s Settings) Check() error {
	if r, err := language.ParseRegion(s.Country); err != nil || len(s.Country) != 2 || !r.IsCountry() {
		return fmt.Errorf("country: %q is not the two letters of a country, such as MX", s.Country)
	}
	if _, err := language.Parse(s.Language); err != nil || !plainLanguage.MatchString(s.Language) {
		return fmt.Errorf("language: %q is not a language without its country, such as es", s.Language)
	}
	for _, x := range []string{s.UserAgent, s.AgentProfile} {
		if strings.ContainsFunc(x, func(r rune) bool { return r < ' ' || r > '~' }) {
			return errors.New("user agent or agent profile: only plain letters, in one line")
		}
	}
	for i, c := range s.Categories {
		if c == "" || c != CleanLine(c) || slices.Contains(s.Categories[:i], c) {
			return fmt.Errorf("categories: %q is empty, is not clean or comes twice", c)
		}
	}
	if err := checkCities(s.Cities); err != nil {
		return err
	}
	if _, ok := s.City(s.DefaultCity); s.DefaultCity != "" && !ok {
		return fmt.Errorf("default city: %q is not the key of one of the cities", s.DefaultCity)
	}
	if !s.Units.known() {
		return fmt.Errorf("units: there is no %q", s.Units)
	}
	for _, h := range s.SearchHosts {
		if h != strings.ToLower(h) || !strings.Contains(h, ".") || strings.ContainsAny(h, "/:* ") || strings.HasPrefix(h, ".") {
			return fmt.Errorf("search hosts: %q is not a bare domain", h)
		}
	}
	for i, f := range s.Functions {
		if !functionName.MatchString(f.Name) || f.Do == nil || f.Least < 0 || f.Most < f.Least || slices.ContainsFunc(s.Functions[:i], func(o Function) bool { return o.Name == f.Name }) {
			return fmt.Errorf("functions: %q is not a name, comes twice, does nothing or takes a wrong number of values", f.Name)
		}
	}
	for site, path := range s.ProductPages {
		if site != BareDomain(site) || !strings.HasPrefix(path, "/") {
			return fmt.Errorf("product pages: %q is not a bare domain, or its path does not start with /", site)
		}
	}
	return nil
}

// Locale is the language and the country together: es-CO.
func (s Settings) Locale() string { return s.Language + "-" + s.Country }

// AcceptLanguage is the header that asks for that language: es-CO,es.
func (s Settings) AcceptLanguage() string { return s.Locale() + "," + s.Language }

// City finds one of the cities by its key.
func (s Settings) City(key string) (City, bool) {
	i := slices.IndexFunc(s.Cities, func(c City) bool { return c.Key == key })
	if i < 0 {
		return City{}, false
	}
	return s.Cities[i], true
}

// CityName is how people read a city that a definition names by its key.
func (s Settings) CityName(key string) string {
	if c, ok := s.City(key); ok {
		return c.Name
	}
	return strings.ReplaceAll(key, "_", " ")
}
