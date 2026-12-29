package spec

type PageLink struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

// AccountPage is a page seen from inside an account.
type AccountPage struct {
	URL   string     `json:"url"`
	Title string     `json:"title"`
	Text  string     `json:"text"`
	Links []PageLink `json:"links"`
}
