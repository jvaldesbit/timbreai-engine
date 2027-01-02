// Package detect tells what a website is built with, from one look at its home page: the shop system
// (Shopify, VTEX, WooCommerce, Tiendanube, Magento...), the site builder, the CMS or the framework.
//
// Signatures are data, in signatures.json. They tell what a site is made with, which is not yet a shop: a site builder also
// makes sites that sell nothing. A system the engine has a platform file for is Supported, and the site is Readable, without
// writing a definition, when its page also has one of the signs of that file.
package detect

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/internal/sight"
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
	// Supported says that the engine has a platform file for the system, with the same name. It says nothing of this site.
	Supported bool `json:"supported"`
	// Readable says that this site is one that file reads, so it needs no definition, though one can add to it: the page has one
	// of the signs of its learn, which are the ones the learner goes by. Of a file without signs, every site of the system is.
	// The signs are the ones of a home page: another page of the same shop may have none.
	Readable bool `json:"readable"`
}

// Signatures are the ones that come with the engine. Append yours and pass them to Page.
func Signatures() []Signature {
	var out []Signature
	_ = json.Unmarshal(builtin, &out)
	return out
}

// ParseSignatures reads a file such as signatures.json: a list of them.
func ParseSignatures(raw []byte) ([]Signature, error) {
	var out []Signature
	if err := spec.Decode(raw, spec.MaxRule, &out); err != nil {
		return nil, err
	}
	for i, s := range out {
		if s.ID == "" || s.Name == "" || s.Kind == "" || len(s.HTML)+len(s.Headers)+len(s.Cookies) == 0 || slices.Contains(slices.Concat(s.HTML, s.Headers, s.Cookies), "") {
			return nil, fmt.Errorf("signature %d: it needs id, name, kind and something to recognize it by", i+1)
		}
	}
	return out, nil
}

// Detector tells systems apart for an engine with rules of its own. The zero one is the engine as it comes.
type Detector struct {
	Signatures []Signature     // without any (nil), the ones of Signatures
	Platforms  []spec.Platform // the ones that can be read; without any (nil), the ones that come with the engine
}

// For is the Detector of an engine with these rules, as engine.Engine.Rules gives them. It also names the systems of more: one
// with the id of another takes its place.
func For(r spec.Rules, more ...Signature) Detector {
	sigs := Signatures()
	for _, s := range more {
		sigs = append(slices.DeleteFunc(sigs, func(o Signature) bool { return o.ID == s.ID }), s)
	}
	return Detector{Signatures: sigs, Platforms: append([]spec.Platform{}, r.Platforms...)}
}

// supported are the platform files by their names. An id can have hyphens, and the name of a rule cannot: there it has _ instead.
func (d Detector) supported() map[string]spec.Platform {
	out := map[string]spec.Platform{}
	for _, p := range sight.Platforms(d.Platforms) {
		out[fileName(p.Name)] = p
	}
	return out
}

// reads tells whether a page is of a site that a platform file reads.
func reads(p spec.Platform, page []byte) bool {
	return p.Learn == nil || len(p.Learn.Signs) == 0 || p.Learn.In(page)
}

func fileName(id string) string { return strings.ReplaceAll(id, "-", "_") }

// Page looks at one answer of a site. The systems with more evidence come first, shop systems before the rest. Supported
// and Readable go by the platforms of the engine as it comes: a Detector knows the ones of others.
func Page(header http.Header, body []byte, sigs []Signature) []Match {
	return Detector{Signatures: sigs}.Page(header, body)
}

// Page is the function Page for the engine of this Detector.
func (d Detector) Page(header http.Header, body []byte) []Match {
	sigs := d.Signatures
	if sigs == nil {
		sigs = Signatures()
	}
	page := strings.ToLower(string(body))
	files := d.supported()
	out := []Match{}
	for _, s := range sigs {
		m := Match{ID: s.ID, Name: s.Name, Kind: s.Kind}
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
			if p, ok := files[fileName(s.ID)]; ok {
				m.Supported, m.Readable = true, reads(p, body)
			}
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

// Site opens the home page of a domain once and tells what it is built with. Supported and Readable go by the platforms
// of the engine as it comes: a Detector knows the ones of others.
func Site(ctx context.Context, g Getter, domain string) ([]Match, error) {
	return Detector{}.Site(ctx, g, domain)
}

// Site is the function Site for the engine of this Detector.
func (d Detector) Site(ctx context.Context, g Getter, domain string) ([]Match, error) {
	domain = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(domain), "https://"), "http://"), "/")
	res, err := g.Get(ctx, "https://"+domain+"/")
	if err != nil {
		return nil, err
	}
	return d.Page(res.Header, res.Body), nil
}
