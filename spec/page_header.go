package spec

import "slices"

// DefinitionHeader is a header whose value the site prints in its own page for any visitor, such as the identifier that the
// public API of its storefront asks for. It is not for a key that a person was given: nothing here can hold one.
type DefinitionHeader struct {
	Name string `json:"name"` // one of the headers that PageHeader takes
	From string `json:"from"` // the page that prints it, by its name in this read: root, or one of also
	Like string `json:"like"` // a regular expression for the whole value, which begins with fixed letters
}

// pageHeaders are the only ones that can be sent. A name is added here when the documentation of its system says that the value
// identifies the site and is no secret. None that signs in, keeps a session or says where a request goes can be here.
var pageHeaders = []string{
	"sw-access-key", // https://developer.shopware.com/docs/concepts/api/store-api.html
}

// PageHeader tells if a header can take its value from a page of the site. The names are written in lower case.
func PageHeader(name string) bool { return slices.Contains(pageHeaders, name) }
