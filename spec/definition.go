package spec

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"reflect"
	"slices"
	"strings"
)

// Definition is all we keep about a site, as data that the engine interprets: how it is listed, how it looks, what a
// person can do on its official pages and how it is read. It carries no code and no keys, and no header but the ones of DefinitionHeader. Which tools it gets
// comes from the rows it can give: see Toolset.
type Definition struct {
	Site     string   `json:"site"`
	Name     string   `json:"name"`
	Category string   `json:"category"`
	Address  string   `json:"address,omitempty"` // host that opens, when it is not the bare domain
	Also     []string `json:"also,omitempty"`    // other domains people type for it
	Hidden   bool     `json:"hidden,omitempty"`  // it is kept, but not listed
	// Serves are the cities where the site has its places or takes its things, by the keys of the engine, or only
	// "everywhere" for its whole country. Without it, nobody knows.
	Serves []string `json:"serves,omitempty"`
	// Country is the one whose way of writing numbers the site follows, in two letters, and Currency the one of its prices,
	// in three. Without them, the ones of the engine.
	Country  string `json:"country,omitempty"`
	Currency string `json:"currency,omitempty"`
	// Channel is the sales channel to buy in, for a shop that has several.
	Channel string `json:"channel,omitempty"`

	General bool `json:"general,omitempty"`
	// Example is a search that works, for a shop whose search is learned. With Reads too, it has the tools of its platform and the
	// ones that Reads give, which go first. Empty for a site that only has what this definition says.
	Example string        `json:"example,omitempty"`
	Sells   string        `json:"sells,omitempty"`
	Login   []LoginMethod `json:"login,omitempty"`
	Color   string        `json:"color,omitempty"`
	Logo    string        `json:"logo,omitempty"`
	// AccountPage is where a person signs in, when their agent reads the account page by page.
	AccountPage string `json:"account_page,omitempty"`

	Home       string                `json:"home,omitempty"`
	Procedures []DefinitionProcedure `json:"procedures,omitempty"`

	Note   string            `json:"note,omitempty"` // what an agent should know about this site
	Prices string            `json:"prices,omitempty"`
	Near   bool              `json:"near,omitempty"` // its places cost one visit at most, so other answers carry their address
	Reads  map[string][]Read `json:"reads,omitempty"`
	// Inputs is what the inputs of its tools can be here: by tool, and then by input.
	Inputs map[string]map[string]DefinitionInput `json:"inputs,omitempty"`
	// Tries is what the daily check asks each tool, when no tool can tell the others what is worth asking on this site.
	Tries map[string][]map[string]string `json:"tries,omitempty"`
}

// DefinitionProcedure is something a person can do at a public office, a fund or a restaurant, on its official page.
type DefinitionProcedure struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
	URL     string `json:"url"`               // where the person does it
	Source  string `json:"source,omitempty"`  // public page to read instead, when URL does not let programs in
	Booking string `json:"booking,omitempty"` // official page to get an appointment, if it takes them
}

// Listing is how the site stands in the catalog.
func (d Definition) Listing() CatalogSite {
	address := d.Address
	if address == "" {
		address = d.Site
	}
	return CatalogSite{Domain: d.Site, Address: address, Name: d.Name, Category: d.Category, Serves: append([]string{}, d.Serves...), Example: d.Example, Sells: d.Sells, Country: d.Country, Currency: d.Currency,
		General: d.General, Login: d.Login, Color: d.Color, Logo: d.Logo, AccountPage: d.AccountPage}
}

// SameReading is true when only its listing or its looks change, so the site has nothing new to prove.
func (d Definition) SameReading(o Definition) bool {
	return d.Home == o.Home && d.Prices == o.Prices && d.Near == o.Near &&
		d.Country == o.Country && d.Currency == o.Currency && d.Channel == o.Channel &&
		slices.Equal(d.Serves, o.Serves) && reflect.DeepEqual(d.Inputs, o.Inputs) &&
		slices.Equal(d.Procedures, o.Procedures) && reflect.DeepEqual(d.Reads, o.Reads) && reflect.DeepEqual(d.Tries, o.Tries)
}

// Read is one request and how its answer becomes rows. Its expressions name root, the answer; the values its caller
// gives; and what the parts before them called something.
type Read struct {
	When   string `json:"when,omitempty"`   // it is only asked when this holds
	Absent bool   `json:"absent,omitempty"` // a page that is not there means that there are no rows
	// Fallback is another way to the rows of the read before it: it is only asked when that one could not be read. One that
	// was read and has no rows is an answer, and a site that asks for fewer visits (Error.Wait) is left alone.
	Fallback bool               `json:"fallback,omitempty"`
	Request  DefinitionRequest  `json:"request,omitzero"` // without it, the rows come from what the caller gives
	Also     []DefinitionDetail `json:"also,omitempty"`   // more requests the rows need, each one after the other
	Let      []DefinitionLet    `json:"let,omitempty"`    // values worked out once, before the rows
	Each     []string           `json:"each"`             // the lists to open, from the outside in: "root.data as m"
	Where    []string           `json:"where,omitempty"`  // only the rows that meet all of these
	Detail   *DefinitionDetail  `json:"detail,omitempty"` // one more request for each row
	Fields   map[string]string  `json:"fields"`           // an expression or, after "=", a text with some inside braces
}

// DefinitionRequest is a GET, or a POST when it has a body.
type DefinitionRequest struct {
	URL    string            `json:"url"`
	Method string            `json:"method,omitempty"` // only for what changes something in an account
	Body   map[string]any    `json:"body,omitempty"`
	Format string            `json:"format,omitempty"`  // json without it. See the formats of the engine
	Key    string            `json:"key,omitempty"`     // which piece of the page, in the formats that ask for it
	Marks  []string          `json:"marks,omitempty"`   // html: "name = css selector", from the outside in; the last one makes the rows
	Keep   int               `json:"keep,omitempty"`    // seconds an answer is good for; ten minutes without it
	MaxMiB int               `json:"max_mib,omitempty"` // for a page that can have more than the 2 MiB read of any answer: how many, from 3 to 8
	Header *DefinitionHeader `json:"header,omitempty"`  // also, with a body: a value that a page of this read prints for any visitor
	Watch  *DefinitionBrowse `json:"watch,omitempty"`   // the page only shows its data once it runs: our browser opens it
}

// DefinitionBrowse opens a page as any visitor and reads what the page itself receives from Answers. We never call that
// address ourselves.
type DefinitionBrowse struct {
	Answers string `json:"answers"`
	Until   string `json:"until,omitempty"` // what the last answer has in it, when they come bit by bit
	Press   string `json:"press,omitempty"` // the texts to press, as a list
}

type DefinitionDetail struct {
	Request  DefinitionRequest `json:"request"`
	When     string            `json:"when,omitempty"`   // it is only asked when this holds
	Except   []string          `json:"except,omitempty"` // codes of a no that only mean that there is none
	As       string            `json:"as"`
	Optional bool              `json:"optional,omitempty"` // without it there are rows all the same
}

type DefinitionLet struct {
	As    string `json:"as"`
	Value string `json:"value"`
}

const MaxDefinition = 48 << 10

// ParseDefinition refuses the words it does not know, so a typo never passes for a field that is missing.
func ParseDefinition(raw []byte) (d Definition, err error) {
	return d, Decode(raw, MaxDefinition, &d)
}

// Decode reads one JSON value of at most that many bytes and refuses the words that out does not know. It is how
// definitions, toolsets and platforms are read, for a program that adds fields of its own to one of them.
func Decode(raw []byte, most int, out any) error {
	if len(raw) > most {
		return errors.New("too long")
	}
	raw, err := moved(raw, out)
	if err != nil {
		return err
	}
	x := json.NewDecoder(bytes.NewReader(raw))
	x.DisallowUnknownFields()
	if err := x.Decode(out); err != nil {
		return err
	}
	if _, err := x.Token(); !errors.Is(err, io.EOF) {
		return errors.New("one definition at a time")
	}
	return nil
}

// DefinitionTrial is what a definition read from the real site. Tried is false when there was nothing to read:
// publishing a shop does not search it, and the daily check does before it is listed.
type DefinitionTrial struct {
	Tried      bool        `json:"tried"`
	Procedures int         `json:"procedures"` // how many of its official pages opened
	Pages      int         `json:"pages"`      // of how many
	Answers    []ToolTrial `json:"answers"`    // the tools the engine tried
	Results    int         `json:"results"`    // what the example search found
	Tools      int         `json:"tools"`      // how many tools of its own answered
	TookMs     int64       `json:"took_ms"`
}

// OfficialPage refuses an address that is not a public page. Some offices attend at another port.
func OfficialPage(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.Contains(u.Hostname(), ".") || net.ParseIP(u.Hostname()) != nil || len(address) > 1000 {
		return errors.New("write a whole https address")
	}
	return nil
}
