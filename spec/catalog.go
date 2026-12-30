package spec

import "strings"

// CatalogSite is a public website we try every day. Being here says nothing about its owner: it is
// not a customer and does not endorse us.
type CatalogSite struct {
	Domain   string `json:"domain"`
	Address  string `json:"address"` // host that opens: some shops only answer with www
	Name     string `json:"name"`
	Category string `json:"category"`
	Bogota   bool   `json:"bogota"`  // its own page names the city
	Example  string `json:"example"` // something a person would search there. Empty when the site has no search
	// Sells are search words, in the language of its people, for what it mostly has. People do not see them.
	Sells string `json:"sells"`
	// General shops have a bit of everything, so they are asked when few others match.
	General bool `json:"general"`
	// Login is what a person saw on its page, for sites whose platform does not say.
	Login []LoginMethod `json:"login"`

	Color       string `json:"color"`        // of its brand, such as #dc0000; empty when unknown
	Logo        string `json:"logo"`         // path of its icon; empty when it has none
	AccountPage string `json:"account_page"` // where it asks for the password, when the account is read page by page
}

// Searches is false for a site read with tools of its own, such as a public office.
func (s CatalogSite) Searches() bool { return s.Example != "" }

// CatalogCategories are the ones a site can have in an engine whose Settings have no Categories: it copies them when it is
// made. People see them translated.
var CatalogCategories = []string{"banking", "beauty", "books", "entertainment", "family_funds", "fashion", "food", "gifts", "government", "groceries", "hardware", "health", "home", "insurance", "laundry", "music", "pensions", "pets", "pharmacy", "restaurants", "services", "shipping", "sports", "stationery", "technology", "toys", "travel", "utilities", "vehicles", "workshops"}

// CategoryWords are the words of DefaultVocabulary for each category, in every language, with a space between them.
//
// Deprecated: use Vocabulary.CategoryWords, which also has the ones of a program.
var CategoryWords = func() map[string]string {
	out := map[string]string{}
	for _, c := range CatalogCategories {
		out[c] = strings.Join(DefaultVocabulary().CategoryWords(c), " ")
	}
	return out
}()
