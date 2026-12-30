// Package detect tells what a website is built with, from one look at its home page: the shop system
// (Shopify, VTEX, WooCommerce, Tiendanube, Magento...), the site builder, the CMS or the framework.
//
// Signatures are data, in signatures.json. A site built with a system the engine has a platform file
// for is Readable: it can be searched without writing a definition.
package detect

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

//go:embed signatures.json
var builtin []byte

// Signature is what gives a system away. Every word is searched without regard to case.
type Signature struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`              // commerce | builder | cms | framework
	HTML    []string `json:"html,omitempty"`    // text in the page
	Headers []string `json:"headers,omitempty"` // "name" or "name: value", by prefix of the name
	Cookies []string `json:"cookies,omitempty"` // prefix of the name of a cookie the site sets
}

// Match is one system found, with what gave it away.
type Match struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Evidence []string `json:"evidence"`
	// Readable says that the engine has a platform file for it, so the site needs no definition.
	Readable bool `json:"readable"`
}

// Signatures are the ones that come with the engine. Append yours and pass them to Page.
func Signatures() []Signature {
	var out []Signature
	_ = json.Unmarshal(builtin, &out)
	return out
}

func readable() map[string]bool {
	out := map[string]bool{}
	for _, p := range spec.RuleFiles().Platforms {
		out[p.Name] = true
	}
	return out
}

// Page looks at one answer of a site. The systems with more evidence come first, shop systems before the rest.
func Page(header http.Header, body []byte, sigs []Signature) []Match {
	if sigs == nil {
		sigs = Signatures()
	}
	page := strings.ToLower(string(body))
	can := readable()
	out := []Match{}
	for _, s := range sigs {
		m := Match{ID: s.ID, Name: s.Name, Kind: s.Kind, Readable: can[s.ID]}
		for _, w := range s.HTML {
			if strings.Contains(page, strings.ToLower(w)) {
				m.Evidence = append(m.Evidence, "page: "+w)
			}
		}
		for _, w := range s.Headers {
			name, value, _ := strings.Cut(strings.ToLower(w), ":")
			name, value = strings.TrimSpace(name), strings.TrimSpace(value)
			for k, vs := range header {
				if !strings.HasPrefix(strings.ToLower(k), name) {
					continue
				}
				if value == "" || strings.Contains(strings.ToLower(strings.Join(vs, " ")), value) {
					m.Evidence = append(m.Evidence, "header: "+w)
					break
				}
			}
		}
		for _, w := range s.Cookies {
			for _, c := range header.Values("Set-Cookie") {
				if strings.HasPrefix(strings.ToLower(c), strings.ToLower(w)) {
					m.Evidence = append(m.Evidence, "cookie: "+w)
					break
				}
			}
		}
		if len(m.Evidence) > 0 {
			out = append(out, m)
		}
	}
	rank := map[string]int{"commerce": 0, "builder": 1, "cms": 2, "framework": 3}
	sort.SliceStable(out, func(i, j int) bool {
		if rank[out[i].Kind] != rank[out[j].Kind] {
			return rank[out[i].Kind] < rank[out[j].Kind]
		}
		return len(out[i].Evidence) > len(out[j].Evidence)
	})
	return out
}

// Getter is what fetch.Client gives: one public page, as any visitor sees it.
type Getter interface {
	Get(ctx context.Context, url string) (*fetch.Response, error)
}

// Site opens the home page of a domain once and tells what it is built with.
func Site(ctx context.Context, g Getter, domain string) ([]Match, error) {
	domain = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(domain), "https://"), "http://"), "/")
	res, err := g.Get(ctx, "https://"+domain+"/")
	if err != nil {
		return nil, err
	}
	return Page(res.Header, res.Body, nil), nil
}
