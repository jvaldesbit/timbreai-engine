// Package ucp serves the shops of an engine to shopping agents, over the Universal Commerce Protocol. It has the two
// capabilities of its catalog: searching products and looking them up. It sells nothing.
//
// Spec: https://ucp.dev/2026-08-25/specification/overview/
//
// A shopping agent reads the profile at /.well-known/ucp, which says where to ask and what can be asked, and then calls
// one of the two transports: REST or MCP. In every call it says where its own profile is, and only what both sides
// understand is used. A program that can sell, or that keeps carts, adds its own capabilities next to these: see Operation.
package ucp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/internal/money"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	// Version of the protocol this package speaks. It is the only one.
	Version = "2026-08-25"
	// Path is where agents look for the profile of a business.
	Path = "/.well-known/ucp"
	// MCPPath is where MCP is, after the path of Options.Endpoint.
	MCPPath = "/mcp"
	// AgentPath is where Server.AgentProfile is, after the path of Options.Endpoint.
	AgentPath = "/agent.json"

	// Search and Lookup are the capabilities of this package.
	Search = "dev.ucp.shopping.catalog.search"
	Lookup = "dev.ucp.shopping.catalog.lookup"
)

// Transport is a way to call the operations.
type Transport string

// The transports of this package.
const (
	REST Transport = "rest"
	MCP  Transport = "mcp"
)

type object = map[string]any

// Options say who serves, and what it does besides the catalog.
type Options struct {
	// Endpoint is the public address of the server, such as https://acme.com/ucp. REST is under it and MCP is at its /mcp.
	// It has to be https, but for a server that only this machine reaches.
	Endpoint string
	Name     string // "timbreai-engine" without it
	Version  string // of your program
	// Instructions is what an agent reads when it connects over MCP, before the usual words about how to use the tools.
	Instructions string
	// Home is a page for people, for an agent that could not do what it wanted here. Optional.
	Home string
	// Transports are both without it. The profile only says the ones that are here.
	Transports []Transport
	// Shops are domains to serve besides the ones that have a definition. The engine needs a learner for them. Only New
	// uses it: a Catalog of yours knows its shops.
	Shops []string
	// ShopFilter is the name of the filter with which an agent chooses shops by their domain: "shops" without it.
	ShopFilter string
	// CategoryHelp says over MCP which values the filter categories takes. Optional.
	CategoryHelp string
	// Currency, in three letters, is the one of a price filter that comes without context.currency. Without it that filter is not
	// used, and the answer says so: an amount without a currency means nothing.
	Currency string
	// PageSize is how many products a search gives when the agent does not say: 10 without it. MaxPageSize is the most it gives
	// whatever the agent says: 50 without it, or PageSize when that is more.
	PageSize, MaxPageSize int
	// Profiles reads the profile of an agent, at the address it says. Without it, they are read from public https addresses
	// only, never following a redirect. One of yours decides which addresses are good, such as those of the agents you know.
	// An *Error of it reaches the agent as it is and is asked again in the next call: give it a Status. Any other error says
	// that the profile did not open, and is kept for a minute.
	Profiles func(ctx context.Context, address string) ([]byte, error)

	// Capabilities are the ones that you add, by their name, and Operations what can be done with them.
	Capabilities map[string]Capability
	Operations   []Operation
	// PaymentHandlers go in the profile as they are, by their name: each has the list that the protocol describes.
	PaymentHandlers map[string]any
	// Keys are the public keys, as JWK, with which others check what you sign.
	Keys []map[string]any
}

// Server answers at Path and at everything under Options.Endpoint. It is an http.Handler, and safe for many goroutines.
type Server struct {
	o            Options
	catalog      Catalog
	settings     spec.Settings
	base         string // the path of the endpoint
	capabilities map[string]Capability
	operations   []Operation
	platforms    platforms
	agent        []byte
	mux          *http.ServeMux
}

// New serves the shops of an engine: the ones of its definitions and the ones of Options.Shops. It speaks as the engine
// does. Whatever limits you want on who calls, and how much, go in a handler before it.
//
//	s, err := ucp.New(e, ucp.Options{Endpoint: "https://acme.com/ucp"})
//	s.Mount(http.DefaultServeMux)
func New(e *engine.Engine, o Options) (*Server, error) {
	if len(o.Shops) > 0 && !e.Learns() {
		return nil, fmt.Errorf("ucp: shops: %w", errNoLearner)
	}
	return NewFor(FromEngine(e, o.Shops...), e.Settings(), o)
}

// NewFor is New for a program that chooses its shops, or keeps what they answer, on its own. The settings say the language, the
// messages and the name of who asks.
func NewFor(c Catalog, settings spec.Settings, o Options) (*Server, error) {
	o.Name, o.ShopFilter = cmp.Or(o.Name, "timbreai-engine"), cmp.Or(o.ShopFilter, "shops")
	if len(o.Transports) == 0 {
		o.Transports = []Transport{REST, MCP}
	}
	o.Endpoint = strings.TrimRight(o.Endpoint, "/")
	s := &Server{o: o, catalog: c, settings: settings.Filled(), mux: http.NewServeMux()}
	at, err := url.Parse(o.Endpoint)
	if err != nil || at.Host == "" || at.User != nil || at.RawQuery != "" || at.Fragment != "" ||
		at.Scheme != "https" && (at.Scheme != "http" || !loopback(at.Hostname())) {
		return nil, fmt.Errorf("ucp: endpoint: %q is not a public https address", o.Endpoint)
	}
	s.base = at.Path
	if home, err := url.Parse(o.Home); o.Home != "" && (err != nil || home.Scheme != "https" || home.Host == "") {
		return nil, fmt.Errorf("ucp: home: %q is not an https address", o.Home)
	}
	if o.Currency != "" && !money.Known(o.Currency) {
		return nil, fmt.Errorf("ucp: currency: %q is not one", o.Currency)
	}
	if o.PageSize < 0 || o.MaxPageSize < 0 || o.MaxPageSize > 0 && o.PageSize > o.MaxPageSize {
		return nil, errors.New("ucp: page size: it goes from 1 to the largest one")
	}
	s.o.MaxPageSize = cmp.Or(o.MaxPageSize, max(largestPage, o.PageSize))
	s.o.PageSize = cmp.Or(o.PageSize, min(usualPage, s.o.MaxPageSize))
	for _, t := range o.Transports {
		if t != REST && t != MCP {
			return nil, fmt.Errorf("ucp: transports: there is no %q", t)
		}
	}
	if err := s.join(); err != nil {
		return nil, fmt.Errorf("ucp: %w", err)
	}
	if err := s.route(); err != nil {
		return nil, err
	}
	return s, nil
}

// loopback tells a host that only this machine reaches.
func loopback(host string) bool {
	ip, err := netip.ParseAddr(host)
	return host == "localhost" || err == nil && ip.IsLoopback()
}

// join puts the capabilities of the program next to the ones of the catalog, and checks that all of them can be done.
func (s *Server) join() error {
	s.capabilities, s.operations = catalogCapabilities(), s.catalogOperations()
	for _, name := range slices.Sorted(maps.Keys(s.o.Capabilities)) {
		c := s.o.Capabilities[name]
		if _, taken := s.capabilities[name]; taken {
			return fmt.Errorf("capabilities: %s is already here", name)
		}
		if err := c.check(name); err != nil {
			return fmt.Errorf("capabilities: %s: %w", name, err)
		}
		s.capabilities[name] = c
	}
	for name, c := range s.capabilities {
		if len(c.Extends) > 0 && !slices.ContainsFunc(c.Extends, func(p string) bool { _, ok := s.capabilities[p]; return ok }) {
			return fmt.Errorf("capabilities: %s extends nothing that is here", name)
		}
	}
	for _, k := range s.o.Keys {
		for _, secret := range []string{"d", "p", "q", "dp", "dq", "qi", "oth", "k"} {
			if _, has := k[secret]; has {
				return errors.New("keys: one of them is private")
			}
		}
	}
	s.operations = append(s.operations, s.o.Operations...)
	for i, op := range s.operations {
		name := cmp.Or(op.Tool, op.Method+" "+op.Path)
		_, known := s.capabilities[op.Capability]
		switch {
		case !known:
			return fmt.Errorf("operations: %s: there is no capability %q", name, op.Capability)
		case op.Do == nil || op.Describe == nil:
			return fmt.Errorf("operations: %s: it needs Do and Describe", name)
		case slices.Contains(s.o.Transports, MCP) && op.Tool == "":
			return fmt.Errorf("operations: %s: it has no Tool. Without MCP in Transports it needs none", name)
		case slices.Contains(s.o.Transports, REST) && (op.Method == "" || !strings.HasPrefix(op.Path, "/")):
			return fmt.Errorf("operations: %s: it has no Method and Path. Without REST in Transports it needs none", name)
		case op.Tool != "" && slices.ContainsFunc(s.operations[:i], func(o Operation) bool { return o.Tool == op.Tool }):
			return fmt.Errorf("operations: there are two %s", op.Tool)
		}
	}
	return nil
}

func (s *Server) route() (err error) {
	defer func() { // two operations at one address, or one that is not well written
		if x := recover(); x != nil {
			err = fmt.Errorf("ucp: operations: %v", x)
		}
	}()
	profile, err := json.Marshal(s.profile())
	if err != nil {
		return fmt.Errorf("ucp: profile: %w", err)
	}
	if s.agent, err = json.Marshal(s.AgentProfile()); err != nil {
		return fmt.Errorf("ucp: profile: %w", err)
	}
	s.mux.Handle("GET "+Path, published(profile))
	s.mux.Handle("GET "+s.base+AgentPath, published(s.agent))
	if slices.Contains(s.o.Transports, MCP) {
		s.mux.Handle(s.base+MCPPath, s.overMCP(sdk.NewSchemaCache()))
	}
	if slices.Contains(s.o.Transports, REST) {
		for _, op := range s.operations {
			s.mux.Handle(op.Method+" "+s.base+op.Path, s.overREST(op))
		}
	}
	return nil
}

// ServeHTTP answers at Path, and at the path of Options.Endpoint and what is under it. The paths are the public ones: if
// something before it takes a prefix out, it has to be put back.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// Mount puts the server at the addresses that its profile says.
func (s *Server) Mount(mux *http.ServeMux) {
	mux.Handle(Path, s)
	mux.Handle(s.base+"/", s)
}

// published serves a document that anybody can keep for a while, as the protocol asks for.
func published(body []byte) http.Handler {
	tag := etag(body)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Type", "application/json")
		h.Set("Cache-Control", "public, max-age=300")
		h.Set("ETag", tag)
		h.Set("Access-Control-Allow-Origin", "*")
		http.ServeContent(w, r, "", noTime, bytes.NewReader(body))
	})
}
