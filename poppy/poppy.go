// Package poppy lets personal agents find an engine from a domain, through the Personal Agent Protocol
// (Poppy), version 1.0. Spec: https://personalagentprotocol.org/docs/spec
//
// An agent that is asked about a site looks for /.well-known/poppy.json on that site's own domain. The
// document says who the organization is and where its APIs for agents are, so the agent goes to them
// instead of opening pages in a browser.
package poppy

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Path is where agents look for the document.
const Path = "/.well-known/poppy.json"

// Version of the protocol this package writes.
const Version = "1.0"

// API is one way for an agent to reach the organization.
type API struct {
	Type        string `json:"type"` // "mcp" or "openapi"
	URL         string `json:"url"`  // https only
	Description string `json:"description"`
}

type Organization struct {
	Name   string `json:"name"`
	Domain string `json:"domain"`
}

// Auth with Disabled says that agents need no sign-in.
type Auth struct {
	Disabled bool `json:"disabled"`
}

// Web with Disabled asks agents to use the APIs instead of opening the pages in a browser.
type Web struct {
	Disabled bool `json:"disabled,omitempty"`
}

// Document is what is served at Path.
type Document struct {
	ProtocolVersion string       `json:"protocol_version"`
	Organization    Organization `json:"organization"`
	Auth            *Auth        `json:"auth,omitempty"`
	APIs            []API        `json:"apis,omitempty"`
	Web             Web          `json:"web"`
}

// Options describe who publishes the document.
type Options struct {
	Name string // of the organization
	// Domain that serves the document, without scheme: a document only speaks for the host that serves it.
	Domain string
	APIs   []API
	// Browser lets agents also open the pages. Without it they are asked to use the APIs only.
	Browser bool
}

// MCP describes an engine served with the mcp package at url. Without a description it has the one of MCPFor in English.
func MCP(url, description string) API {
	if description == "" {
		return MCPFor(spec.Voice{}, url)
	}
	return API{Type: "mcp", URL: url, Description: description}
}

// MCPFor describes an engine served with the mcp package at url, in its words: give it the Voice of the engine.
func MCPFor(voice spec.Voice, url string) API {
	return API{Type: "mcp", URL: url, Description: voice.Say(spec.Phrase{Key: "poppy.mcp"})}
}

// OpenAPIFor describes an engine served with the openapi package, whose document is at url, in its words.
func OpenAPIFor(voice spec.Voice, url string) API {
	return API{Type: "openapi", URL: url, Description: voice.Say(spec.Phrase{Key: "poppy.openapi"})}
}

// New writes the document, or says what the protocol does not allow.
func New(o Options) (Document, error) {
	domain := strings.ToLower(strings.TrimSpace(o.Domain))
	if o.Name == "" || domain == "" {
		return Document{}, errors.New("poppy: name and domain are required")
	}
	if strings.ContainsAny(domain, "/:@ ") {
		return Document{}, errors.New("poppy: domain is a host name, without scheme, port or path")
	}
	if len(o.APIs) == 0 {
		return Document{}, errors.New("poppy: at least one API is required")
	}
	for _, a := range o.APIs {
		u, err := url.Parse(a.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return Document{}, errors.New("poppy: the URL of an API must be https: " + a.URL)
		}
		if a.Type == "" || a.Description == "" {
			return Document{}, errors.New("poppy: an API needs a type and a description: " + a.URL)
		}
	}
	return Document{
		ProtocolVersion: Version,
		Organization:    Organization{Name: o.Name, Domain: domain},
		APIs:            append([]API(nil), o.APIs...),
		Web:             Web{Disabled: !o.Browser},
	}, nil
}

// Handler serves the document. Mount it at Path, on the domain the document names.
func Handler(d Document) http.Handler {
	body, _ := json.Marshal(d)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		_, _ = w.Write(body)
	})
}
