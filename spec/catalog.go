package spec

import (
	"slices"
	"strings"
)

// CatalogSite is a public website we try every day. Being here says nothing about its owner: it is
// not a customer and does not endorse us.
type CatalogSite struct {
	Domain   string `json:"domain"`
	Address  string `json:"address"` // host that opens: some shops only answer with www
	Name     string `json:"name"`
	Category string `json:"category"`
	// Serves are the keys of the cities it says it serves, or only Everywhere. Empty when it does not say.
	Serves  []string `json:"serves"`
	Example string   `json:"example"` // something a person would search there. Empty when the site has no search
	// Sells are search words, in the language of its people, for what it mostly has. People do not see them.
	Sells string `json:"sells"`
	// General shops have a bit of everything, so they are asked when few others match.
	General bool `json:"general"`
	// Country and Currency are the ones its definition says. Empty when they are the ones of the engine.
	Country  string `json:"country,omitempty"`
	Currency string `json:"currency,omitempty"`
	// Login is what a person saw on its page, for sites whose platform does not say.
	Login []LoginMethod `json:"login"`

	Color       string `json:"color"`        // of its brand, such as #dc0000; empty when unknown
	Logo        string `json:"logo"`         // path of its icon; empty when it has none
	AccountPage string `json:"account_page"` // where it asks for the password, when the account is read page by page
}

// Searches is true for a shop whose search is learned. It can have tools of its own too. It is false for a site read only as its
// definition says, such as a public office.
func (s CatalogSite) Searches() bool { return s.Example != "" }

// CatalogCategories are the ones a site can have in any country, in an engine whose Settings have no Categories: it copies
// them when it is made, with the ones that only its country has. See CategoriesOf. People see them translated.
var CatalogCategories = []string{"banking", "beauty", "books", "entertainment", "fashion", "food", "gifts", "government", "groceries", "hardware", "health", "home", "insurance", "laundry", "music", "pensions", "pets", "pharmacy", "restaurants", "services", "shipping", "sports", "stationery", "technology", "toys", "travel", "utilities", "vehicles", "workshops"}

// CategoryWords are the words of DefaultVocabulary for each category, in every language, with a space between them.
//
// Deprecated: use Vocabulary.CategoryWords, which also has the ones of a program.
var CategoryWords = func() map[string]string {
	out := map[string]string{}
	all := slices.Clone(CatalogCategories)
	for _, p := range PlaceFiles() {
		all = append(all, p.Categories...)
	}
	for _, c := range all {
		out[c] = strings.Join(DefaultVocabulary().CategoryWords(c), " ")
	}
	return out
}()
