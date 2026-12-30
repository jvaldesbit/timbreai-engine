package ucp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/text/language"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

const maxBody = 256 << 10

// Operation is something that an agent can do with a capability. It is written once and served over the two transports, after
// reading who asks and agreeing on the capabilities with it. This is how a program adds its cart or its checkout.
type Operation struct {
	Capability string // one of the profile. An agent that does not have it cannot use the operation
	Tool       string // its name over MCP, such as create_checkout

	Method string // over REST, such as POST
	Path   string // after the endpoint, as http.ServeMux writes it: /checkout-sessions/{id}
	Status int    // when it went well over REST: 200 without it

	// Payload is the argument that has the body of REST: "checkout" for the ones of a checkout. The other arguments over REST
	// are the parts of the path between braces.
	Payload string

	// What an agent is told over MCP to decide if it asks the person first. They are hints of that protocol, and with the last
	// two in nil it thinks the worst: that it can destroy something, and that it reaches the world outside.
	ReadOnly    bool  // it changes nothing
	Idempotent  bool  // doing it twice is like doing it once
	Destructive *bool // it can undo or delete something. false for one that only adds, such as a new cart
	OpenWorld   *bool // it deals with others besides this server, such as the shops

	// Describe says what it is over MCP, in the language of the voice.
	Describe func(spec.Voice) Description
	// Do gives the fields of the answer. What it puts in "ucp" goes next to what the server says there, such as the
	// payment_handlers of a checkout. Give an *Error for what the agent has to know; what any other error says is not shown.
	Do func(context.Context, *Call) (map[string]any, error)
}

// Description is what an agent reads of a tool before using it.
type Description struct {
	Title, Text string
	// Payload is the JSON Schema of the argument with that name, and Arguments the ones of the others: all of them are needed.
	Payload   map[string]any
	Arguments map[string]any
}

// Call is one use of an operation.
type Call struct {
	Transport Transport
	Agent     string // the address of the profile of who asks. Anybody can write one: it is not proof of who it is
	// Capabilities are the ones both sides have, with their version.
	Capabilities map[string]string
	// Arguments are the ones of MCP, or the body and the parts of the path of REST, by the same names.
	Arguments map[string]json.RawMessage
	// Meta is what came about the call and not in it: "idempotency-key" when there is one, and over MCP all that the agent said.
	Meta   map[string]any
	Header http.Header
}

// Read puts an argument in v. It gives an *Error when it is missing or is not like v.
func (c *Call) Read(name string, v any) error {
	raw, ok := c.Arguments[name]
	if ok && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		err := json.Unmarshal(raw, v)
		if err == nil {
			return nil
		}
		if e := (*json.UnmarshalTypeError)(nil); errors.As(err, &e) && e.Field != "" {
			name += "." + e.Field
		}
	}
	return &Error{Status: http.StatusBadRequest, Code: invalidRequest, field: name}
}

// Error is why an operation did not do what it was asked. There are two kinds, as the protocol has them. With a Status, the
// request could not be attended to. Without it, it was, and this is the answer: what was asked for does not exist or cannot be.
type Error struct {
	Status      int    // of HTTP, or 0
	Code        string // for the program: not_found
	Content     string // for the person, in the language of the call
	Severity    string // "unrecoverable" without it. Only when there is no Status
	ContinueURL string // where a person can go on. Optional
	RetryAfter  int    // seconds, when it is worth trying later

	field    string // the argument that is wrong, when Content is still to be said
	greeting bool   // it is about who asks, before the operation
}

func (e *Error) Error() string { return e.Code + ": " + e.Content }

const invalidRequest = "invalid_request"

// invalid is a request with something wrong in one of its fields.
func invalid(field string) error {
	return &Error{Status: http.StatusBadRequest, Code: invalidRequest, field: field}
}

func (s *Server) say(ctx context.Context, key string, args spec.Args) string {
	return s.settings.Voice(ctx).Say(spec.Phrase{Key: key, Args: args})
}

// do is a call from beginning to end, however it came. The answer has all its fields.
func (s *Server) do(ctx context.Context, op Operation, c *Call) (object, *Error) {
	active, err := s.negotiate(ctx, c.Agent)
	var out object
	if err == nil {
		if active[op.Capability] == "" {
			err = &Error{Code: "capabilities_incompatible", Content: s.say(ctx, "ucp.capabilities_incompatible", spec.Args{"capability": op.Capability}), ContinueURL: s.o.Home}
		} else {
			c.Capabilities = active
			out, err = op.Do(ctx, c)
		}
	}
	about := object{"version": Version, "status": "success"}
	if active != nil {
		about["capabilities"] = s.relevant(op.Capability, active)
	}
	if err == nil {
		out = maps.Clone(out)
		if out == nil {
			out = object{}
		}
		more, _ := out["ucp"].(map[string]any)
		for k, v := range more {
			if about[k] == nil {
				about[k] = v
			}
		}
		out["ucp"] = about
		return out, nil
	}
	e := s.explain(ctx, err)
	if e.Status != 0 {
		return nil, e
	}
	about["status"] = "error"
	out = object{"ucp": about, "messages": []object{{"type": "error", "code": e.Code, "content": e.Content, "severity": cmp.Or(e.Severity, "unrecoverable")}}}
	if e.ContinueURL != "" {
		out["continue_url"] = e.ContinueURL
	}
	return out, nil
}

// explain gives the failure as it is said to who asks, and hides what nobody wrote for them.
func (s *Server) explain(ctx context.Context, err error) *Error {
	var e *Error
	if !errors.As(err, &e) {
		slog.ErrorContext(ctx, "ucp operation failed", "error", err)
		return &Error{Status: http.StatusInternalServerError, Code: "internal_error", Content: s.say(ctx, "error.failed", nil)}
	}
	if e.field != "" && e.Content == "" {
		x := *e
		x.Content = s.say(ctx, "ucp.invalid_request", spec.Args{"field": e.field})
		return &x
	}
	return e
}

// inLanguage puts in the context the language that the agent asks for: the one in the call, or the one of the header.
func inLanguage(ctx context.Context, payload json.RawMessage, h http.Header) context.Context {
	var ask struct {
		Context struct {
			Language string `json:"language"`
		} `json:"context"`
	}
	_ = json.Unmarshal(payload, &ask) // whoever reads the payload tells what is wrong in it
	want := ask.Context.Language
	if want == "" {
		if tags, _, err := language.ParseAcceptLanguage(cut(h.Get("Accept-Language"), 200)); err == nil && len(tags) > 0 && tags[0] != language.Und {
			want = tags[0].String()
		}
	}
	if tag, err := language.Parse(cut(want, 40)); want == "" || err != nil || tag == language.Und {
		return ctx
	}
	return spec.WithLanguage(ctx, want)
}

func cut(s string, n int) string { return s[:min(len(s), n)] }

// The header is a dictionary of structured fields: profile="https://…", and others that do not matter here.
var agentHeader = regexp.MustCompile(`(?:^|,)\s*profile="([^"\\]*)"`)

var pathPart = regexp.MustCompile(`\{([a-zA-Z_]\w*)(?:\.\.\.)?\}`)

func (s *Server) overREST(op Operation) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := &Call{Transport: REST, Arguments: map[string]json.RawMessage{}, Meta: map[string]any{}, Header: r.Header}
		if m := agentHeader.FindStringSubmatch(strings.Join(r.Header.Values("UCP-Agent"), ", ")); m != nil {
			c.Agent = m[1]
		}
		if key := r.Header.Get("Idempotency-Key"); key != "" {
			c.Meta["idempotency-key"] = key
		}
		for _, m := range pathPart.FindAllStringSubmatch(op.Path, -1) {
			c.Arguments[m[1]], _ = json.Marshal(r.PathValue(m[1]))
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		ctx := inLanguage(r.Context(), body, r.Header)
		switch {
		case err != nil:
			s.refuse(ctx, w, &Error{Status: http.StatusRequestEntityTooLarge, Code: "request_too_large", Content: s.say(ctx, "ucp.request_too_large", nil)})
			return
		case len(bytes.TrimSpace(body)) > 0 && !json.Valid(body):
			s.refuse(ctx, w, s.explain(ctx, invalid(cmp.Or(op.Payload, "body"))))
			return
		case len(bytes.TrimSpace(body)) > 0 && op.Payload != "":
			c.Arguments[op.Payload] = body
		}
		out, bad := s.do(ctx, op, c)
		if bad != nil {
			s.refuse(ctx, w, bad)
			return
		}
		status := http.StatusOK
		if out["ucp"].(object)["status"] == "success" {
			status = cmp.Or(op.Status, status)
		}
		write(ctx, w, status, out)
	})
}

func (s *Server) refuse(ctx context.Context, w http.ResponseWriter, e *Error) {
	if e.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(e.RetryAfter))
	}
	write(ctx, w, e.Status, e.data())
}

func (e *Error) data() object {
	out := object{"code": e.Code, "content": e.Content}
	if e.ContinueURL != "" {
		out["continue_url"] = e.ContinueURL
	}
	return out
}

func write(ctx context.Context, w http.ResponseWriter, status int, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		slog.ErrorContext(ctx, "ucp answer could not be written", "error", err)
		status, raw = http.StatusInternalServerError, []byte(`{"code":"internal_error"}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

// overMCP serves the operations as tools. The protocol wants the status of HTTP to say the same as the error of JSON-RPC, so
// the answer waits for it.
func (s *Server) overMCP(cache *sdk.SchemaCache) http.Handler {
	type key struct{}
	at, _ := url.Parse(s.o.Endpoint)
	h := sdk.NewStreamableHTTPHandler(func(r *http.Request) *sdk.Server {
		tell, _ := r.Context().Value(key{}).(*statusWriter)
		return s.tools(r, tell, cache)
	}, &sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxBody,
		DisableLocalhostProtection: !loopback(at.Hostname())}) // a public one can be behind a proxy of its own machine
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tell := &statusWriter{ResponseWriter: w}
		h.ServeHTTP(tell, r.WithContext(context.WithValue(r.Context(), key{}, tell)))
	})
}

type statusWriter struct {
	http.ResponseWriter
	mu   sync.Mutex
	bad  *Error
	sent bool
}

func (w *statusWriter) fail(e *Error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.bad = e
}

func (w *statusWriter) WriteHeader(status int) {
	w.mu.Lock()
	bad := w.bad
	first := !w.sent
	w.sent = true
	w.mu.Unlock()
	if first && status == http.StatusOK && bad != nil {
		status = bad.Status
		if bad.RetryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(bad.RetryAfter))
		}
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.sent {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Server) tools(r *http.Request, tell *statusWriter, cache *sdk.SchemaCache) *sdk.Server {
	in := inLanguage(r.Context(), nil, r.Header)
	voice, lang := s.settings.Voice(in), spec.LanguageOf(in)
	srv := sdk.NewServer(&sdk.Implementation{Name: s.o.Name, Version: s.o.Version}, &sdk.ServerOptions{SchemaCache: cache,
		Instructions: strings.TrimSpace(s.o.Instructions + "\n\n" + voice.Say(spec.Phrase{Key: "ucp.usage", Args: spec.Args{"example": s.o.Endpoint + AgentPath}})),
		Capabilities: &sdk.ServerCapabilities{Tools: &sdk.ToolCapabilities{}}})
	for _, op := range s.operations {
		about := op.Describe(voice)
		srv.AddTool(&sdk.Tool{Name: op.Tool, Title: about.Title, Description: about.Text, InputSchema: about.schema(op.Payload),
			Annotations: &sdk.ToolAnnotations{Title: about.Title, ReadOnlyHint: op.ReadOnly, IdempotentHint: op.Idempotent, DestructiveHint: op.Destructive, OpenWorldHint: op.OpenWorld}},
			func(ctx context.Context, ask *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
				c := &Call{Transport: MCP, Arguments: map[string]json.RawMessage{}, Meta: map[string]any{}, Header: r.Header}
				ctx = spec.WithLanguage(requested{ctx, r.Context()}, lang)
				var bad *Error
				if err := json.Unmarshal(ask.Params.Arguments, &c.Arguments); err != nil && len(ask.Params.Arguments) > 0 {
					bad = s.explain(ctx, invalid("arguments"))
				}
				var out object
				if bad == nil {
					_ = json.Unmarshal(c.Arguments["meta"], &c.Meta) // without an agent in it, the call says so
					if agent, ok := c.Meta["ucp-agent"].(map[string]any); ok {
						c.Agent, _ = agent["profile"].(string)
					}
					ctx = inLanguage(ctx, c.Arguments[op.Payload], r.Header)
					out, bad = s.do(ctx, op, c)
				}
				if bad != nil {
					tell.fail(bad)
					return nil, bad.rpc()
				}
				raw, err := json.Marshal(out)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", op.Tool, err)
				}
				return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: string(raw)}}, StructuredContent: json.RawMessage(raw)}, nil
			})
	}
	return srv
}

// requested is the context of a call over MCP, which ends on its own, with what the handlers before put in the one of the request.
type requested struct {
	context.Context
	request context.Context
}

func (c requested) Value(key any) any {
	if v := c.Context.Value(key); v != nil {
		return v
	}
	return c.request.Value(key)
}

func (d Description) schema(payload string) object {
	properties := object{"meta": object{"type": "object", "required": []string{"ucp-agent"}, "properties": object{
		"ucp-agent": object{"type": "object", "required": []string{"profile"}, "properties": object{"profile": object{"type": "string"}}}}}}
	needed := []string{"meta"}
	for name, shape := range d.Arguments {
		properties[name] = shape
		needed = append(needed, name)
	}
	if payload != "" && d.Payload != nil {
		properties[payload] = d.Payload
		needed = append(needed, payload)
	}
	return object{"type": "object", "properties": properties, "required": needed}
}

// rpc is the same error for JSON-RPC, with the numbers of the protocol.
func (e *Error) rpc() error {
	code := int64(jsonrpc.CodeInvalidParams)
	if e.greeting {
		code = -32001
	}
	switch e.Status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests, http.StatusServiceUnavailable:
		code = -32000
	case http.StatusInternalServerError:
		code = jsonrpc.CodeInternalError
	}
	data := e.data()
	if e.RetryAfter > 0 {
		data["retry_after"] = e.RetryAfter
	}
	raw, _ := json.Marshal(data)
	return &jsonrpc.Error{Code: code, Message: e.Content, Data: raw}
}
