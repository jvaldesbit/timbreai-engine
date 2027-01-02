// Package scan looks at a page nobody described: it says which rows of data the page publishes and where each field is, and
// writes a draft of the definition that reads them.
//
// It reads what the server sends, as it comes: JSON inside the page, structured data (JSON-LD and microdata) and tables. It
// opens no browser and uses no language model. The same page always gives the same answer.
//
// What a page asks for once its scripts run is read by Explored, from what the browser package saw.
//
// What the fields mean is a guess, made with hints.json and the words of the engine. A draft is for a person to review: nothing here adds
// it to an engine.
package scan

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/internal/charset"
	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Page is what one page publishes.
type Page struct {
	Address string         `json:"address"` // after redirects
	Name    string         `json:"name"`    // of the site, as the page writes it
	Title   string         `json:"title"`
	Built   []detect.Match `json:"built"` // what the site is built with
	Found   []Records      `json:"found"` // the most promising first
	Notes   []string       `json:"notes"` // what was there and could not be read

	hints       *Hints
	at          *url.URL
	body        []byte
	charset     string // the encoding its address and its forms are in, when it is not UTF-8
	description string
	calls       []*asked // the ones that brought its data, when a browser explored it
}

// Records are rows that have the same fields.
type Records struct {
	Source spec.DefinitionRequest `json:"source"`          // how the page is read; its url is left out
	Type   string                 `json:"type,omitempty"`  // what the page says each one is, such as a type of schema.org
	Title  string                 `json:"title,omitempty"` // of the table
	Call   string                 `json:"call,omitempty"`  // what the page asked for to get them, when a browser explored it: GET shop.test/api/list
	Each   []string               `json:"each"`            // as in a definition: the lists to open
	Where  []string               `json:"where,omitempty"`
	Count  int                    `json:"count"`
	Fields []Field                `json:"fields"`

	path []string // where they are in an answer of JSON, as in browser.Verdict
	call *asked
}

// Field is one piece of data of a row.
type Field struct {
	Name   string `json:"name"`
	Path   string `json:"path"` // the expression that reads it
	Kind   string `json:"kind"` // text | html | number | boolean | date | url
	List   bool   `json:"list,omitempty"`
	Have   int    `json:"have"`   // how many rows have it
	Sample string `json:"sample"` // from the first row that has it

	values   []string
	distinct int
}

// Client asks for a page as an engine with those settings does later: with its name, and for its language and country, on
// which what some sites answer depends.
func Client(s spec.Settings) detect.Getter {
	s = s.Filled()
	c := fetch.New()
	c.UserAgent = s.UserAgent
	return client{c, map[string]string{"Accept": "text/html", "Accept-Language": s.AcceptLanguage()}}
}

type client struct {
	*fetch.Client
	headers map[string]string
}

func (c client) Get(ctx context.Context, address string) (*fetch.Response, error) {
	return c.Send(ctx, fetch.Request{Method: http.MethodGet, URL: address, Headers: c.headers}, nil)
}

// Site opens one address, once, and reads what it publishes. A page that refuses is left alone.
func Site(ctx context.Context, g detect.Getter, address string) (*Page, error) {
	return DefaultHints().Site(ctx, g, address)
}

// Site is the function Site with these hints.
func (h *Hints) Site(ctx context.Context, g detect.Getter, address string) (*Page, error) {
	address = strings.TrimSpace(address)
	if rest, ok := strings.CutPrefix(address, "http://"); ok {
		address = rest
	}
	if !strings.HasPrefix(address, "https://") {
		address = "https://" + address
	}
	if err := spec.OfficialPage(address); err != nil {
		return nil, err
	}
	res, err := g.Get(ctx, address)
	if err != nil {
		return nil, err
	}
	switch {
	case res.Status == 401 || res.Status == 403 || res.Status == 429:
		return nil, fmt.Errorf("the site refused with %d: leave it alone", res.Status)
	case res.Status != 200:
		return nil, fmt.Errorf("the site answered %d", res.Status)
	case res.Truncated:
		return nil, errors.New("the page is too big for the engine to read")
	}
	p, err := h.Read(res.URL, res.Header, res.Body)
	if err == nil {
		p.charset = charset.Form("", res.Charset)
	}
	return p, err
}

// Read is Site for a page that is already here, in UTF-8: see fetch.Text.
func Read(at *url.URL, header http.Header, body []byte) (*Page, error) {
	return DefaultHints().Read(at, header, body)
}

// Read is the function Read with these hints.
func (h *Hints) Read(at *url.URL, header http.Header, body []byte) (*Page, error) {
	if at == nil || at.Hostname() == "" {
		return nil, errors.New("the page needs its whole address")
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	p := &Page{Address: at.String(), Built: h.Detector.Page(header, body), Found: []Records{}, Notes: []string{}, hints: h, at: at, body: body}
	p.about(doc)

	p.read(body)
	p.sort()
	return p, nil
}

// read looks for rows in an answer, whatever it is.
func (p *Page) read(body []byte) {
	sources := mapping.Sources(body)
	if text := bytes.TrimSpace(body); len(text) > 0 && (text[0] == '{' || text[0] == '[') {
		sources = []spec.DefinitionRequest{{}} // it is an answer of data, not a page
	}
	for _, from := range sources {
		root, err := mapping.ReadPage(from, body)
		if err != nil {
			p.Notes = append(p.Notes, called(from)+": it is not plain JSON, so it cannot be read")
			continue
		}
		if packed(root) {
			p.Notes = append(p.Notes, called(from)+": its data is packed by the framework of the page, in a way the engine does not read")
			continue
		}
		switch from.Format {
		case "tables":
			p.tables(from, root)
		case "jsonld", "microdata":
			p.things(from, root)
		default:
			w := walker{page: p, from: from}
			w.visit([]any{root}, "root", nil, nil, 0)
		}
	}
}

// sort leaves the most promising rows first.
func (p *Page) sort() {
	ignore := p.hints.Ignore
	p.Found = slices.DeleteFunc(p.Found, func(r Records) bool { return len(r.Fields) == 0 })
	slices.SortStableFunc(p.Found, func(a, b Records) int { return b.worth(ignore) - a.worth(ignore) })
	p.Found = distinctOnes(p.Found)
	if len(p.Found) > mostFound {
		p.Found = p.Found[:mostFound]
	}
}

const mostFound = 40

func (p *Page) about(doc *html.Node) {
	meta := map[string]string{}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		a := map[string]string{}
		for _, x := range n.Attr {
			a[x.Key] = x.Val
		}
		switch {
		case n.Data == "title" && p.Title == "" && n.FirstChild != nil && n.Parent.Data == "head":
			p.Title = spec.CleanLine(n.FirstChild.Data)
		case n.Data == "meta":
			if k := strings.ToLower(a["property"] + a["name"]); meta[k] == "" {
				meta[k] = spec.CleanLine(a["content"])
			}
		}
	}
	p.Name, p.description = meta["og:site_name"], meta["description"]
	if p.Name != "" {
		return
	}
	root, _ := mapping.ReadPage(spec.DefinitionRequest{Format: "jsonld"}, p.body)
	things, _ := root.([]any)
	for _, kind := range p.hints.Names {
		for _, x := range things {
			m, _ := x.(map[string]any)
			if s, ok := m["name"].(string); ok && slices.Contains(kinds(m), kind) {
				p.Name = spec.CleanLine(s)
				return
			}
		}
	}
	// The end of a title is often the site: it is when its address says the same.
	host := strings.Split(spec.BareDomain(p.at.Hostname()), ".")
	squash := func(s string) string { return strings.Join(strings.Fields(spec.Fold(s)), "") }
	for _, s := range titleParts.Split(p.Title, -1) {
		if x := squash(s); len(x) > 2 && slices.Contains(host, x) {
			p.Name = strings.TrimSpace(s)
		}
	}
}

var titleParts = regexp.MustCompile(`\s+[-|–—·:]\s+|\s*[｜：]\s*`)

// worth puts first what most looks like the data of the page: many rows with many fields, better if the page says what
// they are.
func (r Records) worth(ignore []string) int {
	n := int(10*math.Sqrt(float64(min(r.Count, 1000)))) * min(r.solid(), 10)
	switch {
	case slices.Contains(ignore, r.Type):
		return n / 100
	case r.Source.Format == "jsonld" || r.Source.Format == "microdata":
		return n*2 + 20
	case r.Source.Format == "tables" && strings.Contains(r.Fields[0].Path, ".of["):
		return n * 2
	}
	return n
}

// solid counts the fields that most rows have.
func (r Records) solid() (n int) {
	for _, f := range r.Fields {
		if f.Have*2 >= r.Count {
			n++
		}
	}
	return n
}

// distinctOnes leaves out the same rows found twice, such as a list that a page carries in two places of its data.
func distinctOnes(list []Records) (out []Records) {
	seen := map[string]bool{}
	for _, r := range list {
		var b strings.Builder
		fmt.Fprint(&b, r.Count)
		for _, f := range r.Fields {
			fmt.Fprintf(&b, "|%s=%d:%s", f.Name, f.Have, strings.Join(f.values, ","))
		}
		if !seen[b.String()] {
			seen[b.String()] = true
			out = append(out, r)
		}
	}
	return out
}

func called(r spec.DefinitionRequest) string {
	return strings.TrimSpace(map[string]string{"": "json", "jsonld": "JSON-LD"}[r.Format] + map[bool]string{true: r.Format}[r.Format != "" && r.Format != "jsonld"] + " " + spec.CleanLine(r.Key))
}
