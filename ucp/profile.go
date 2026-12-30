package ucp

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	docs    = "https://ucp.dev/" + Version
	service = "dev.ucp.shopping"
	own     = "dev.ucp."
)

var noTime time.Time // the documents have a tag, and no date

func etag(body []byte) string { return fmt.Sprintf(`"%x"`, sha256.Sum256(body)) }

// Capability is something a business can do, as its profile says it.
type Capability struct {
	Version string `json:"version"` // the Version of this package, for the ones of the protocol
	Spec    string `json:"spec,omitempty"`
	// Schema is the address of its JSON Schema. Its domain has to be the one that the name of the capability says.
	Schema string `json:"schema"`
	// Extends are the capabilities that it adds something to. It is only used together with one of them.
	Extends []string `json:"extends,omitempty"`
	Config  any      `json:"config,omitempty"`
}

var (
	reverseDomain = regexp.MustCompile(`^[a-z](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9_-]*[a-z0-9_])?)+$`)
	date          = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

func (c Capability) check(name string) error {
	switch u, err := url.Parse(c.Spec); {
	case !reverseDomain.MatchString(name):
		return errors.New("its name is not a domain written backwards and what it is, such as com.example.gifts")
	case !date.MatchString(c.Version):
		return errors.New("its version is not a date, as YYYY-MM-DD")
	case strings.HasPrefix(name, own) && c.Version != Version:
		return errors.New("the ones of the protocol have its version, " + Version)
	case !ownedBy(name, c.Schema):
		return errors.New("its schema is not an https address of the domain that its name says")
	case c.Spec != "" && (err != nil || u.Scheme != "https" || u.Host == ""):
		return errors.New("its spec is not an https address")
	}
	return nil
}

// ownedBy tells if a schema is at the domain that owns a name, so nobody speaks in the name of others: ucp.dev for
// dev.ucp.shopping.cart.
func ownedBy(name, schema string) bool {
	u, err := url.Parse(schema)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	labels := strings.Split(strings.TrimSuffix(strings.ToLower(u.Hostname()), "."), ".")
	if len(labels) < 2 || strings.Trim(labels[len(labels)-1], "0123456789") == "" || strings.Contains(u.Host, "[") {
		return false // one label, or the number of a machine
	}
	slices.Reverse(labels)
	owner := strings.Join(labels, ".")
	return name == owner || strings.HasPrefix(name, owner+".")
}

func catalogCapabilities() map[string]Capability {
	return map[string]Capability{
		Search: {Version: Version, Spec: docs + "/specification/shopping/catalog/search", Schema: docs + "/schemas/shopping/catalog_search.json"},
		Lookup: {Version: Version, Spec: docs + "/specification/shopping/catalog/lookup", Schema: docs + "/schemas/shopping/catalog_lookup.json"},
	}
}

var transportSchemas = map[Transport]string{
	REST: docs + "/services/shopping/rest.openapi.json",
	MCP:  docs + "/services/shopping/mcp.openrpc.json",
}

func (s *Server) document(services []object) object {
	handlers := s.o.PaymentHandlers
	if handlers == nil {
		handlers = object{} // the protocol wants it, also with none
	}
	all := object{}
	for name, c := range s.capabilities {
		all[name] = []Capability{c}
	}
	out := object{"ucp": object{"version": Version, "services": object{service: services}, "capabilities": all, "payment_handlers": handlers}}
	if len(s.o.Keys) > 0 {
		out["keys"] = s.o.Keys
	}
	return out
}

// profile is the document at Path.
func (s *Server) profile() object {
	list := []object{}
	for _, t := range s.o.Transports {
		at := s.o.Endpoint
		if t == MCP {
			at += MCPPath
		}
		list = append(list, object{"version": Version, "spec": docs + "/specification/overview", "transport": t, "schema": transportSchemas[t], "endpoint": at})
	}
	return s.document(list)
}

// AgentProfile is the profile of an agent that understands all that this server does. It is served at AgentPath, and it is
// good for two things: to try the server, and as the spec.Settings.AgentProfile of the engine, because some shops only
// answer to who has one.
func (s *Server) AgentProfile() map[string]any {
	list := []object{}
	for _, t := range []Transport{REST, MCP} {
		list = append(list, object{"version": Version, "spec": docs + "/specification/overview", "transport": t, "schema": transportSchemas[t]})
	}
	return s.document(list)
}
