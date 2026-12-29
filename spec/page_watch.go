package spec

// PageWatch opens a public page and keeps the answers the page itself receives from an address.
type PageWatch struct {
	Page    string   `json:"page"`
	Answers string   `json:"answers"`         // how the address of those answers begins
	Until   string   `json:"until,omitempty"` // what the last answer has in it: a page may receive its data bit by bit
	Press   []string `json:"press"`           // what to press after the first answer, by its text: each one may bring another
}

type PageAnswer struct {
	URL  string `json:"url"`
	Body string `json:"body"`
}
