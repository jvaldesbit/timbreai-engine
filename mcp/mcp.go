// Package mcp serves an engine to AI agents over the Model Context Protocol, as a plain http.Handler.
//
// It gives three tools: list_sites, explore_site and use_site_action. Every one only reads.
package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Options name the server to the agents that connect.
type Options struct {
	Name    string // "timbreai-engine" without it
	Version string
	// Instructions is what an agent reads when it connects, before the usual words about how to use the tools.
	Instructions string
}

type (
	siteIn struct {
		Site string `json:"site"`
	}
	useIn struct {
		Site   string         `json:"site"`
		Action string         `json:"action"`
		Input  map[string]any `json:"input,omitempty"`
	}
	action struct {
		Action      string `json:"action"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Input       any    `json:"input"`
		Output      any    `json:"output"`
	}
	exploreOut struct {
		Site    string   `json:"site"`
		Actions []action `json:"actions"`
	}
	listed struct {
		Site     string `json:"site"`
		Name     string `json:"name"`
		Category string `json:"category"`
	}
	listOut struct {
		Sites []listed `json:"sites"`
	}
	useOut struct {
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	}
)

// Handler serves the engine, in its language. For an agent that speaks another, put spec.WithLanguage in the context of its
// request before it gets here. Mount it where you like: http.Handle("/mcp", mcp.Handler(e, mcp.Options{})).
func Handler(e *engine.Engine, o Options) http.Handler {
	if o.Name == "" {
		o.Name = "timbreai-engine"
	}
	cache, known := sdk.NewSchemaCache(), &sync.Map{}
	return sdk.NewStreamableHTTPHandler(func(r *http.Request) *sdk.Server {
		return build(e, o, cache, known, e.Voice(r.Context()), spec.LanguageOf(r.Context()))
	}, &sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
}

// described is the schema of a type with what the fields of some of its objects are.
func described[T any](about map[string]string) *jsonschema.Schema {
	x, err := jsonschema.For[T](nil)
	if err != nil {
		panic(err) // the types above: a test makes them
	}
	for at, words := range about {
		to := x
		for _, k := range strings.Split(at, ".") {
			if to.Items != nil {
				to = to.Items
			}
			to = to.Properties[k]
		}
		to.Description = words
	}
	return x
}

// schemas are what the tools take and give, described in one language.
type schemas struct{ site, use, explored *jsonschema.Schema }

// schemasIn makes the ones of each language once: the cache of the server keeps every schema it sees.
func schemasIn(known *sync.Map, say func(string) string) schemas {
	site, name, input, takes, gives := say("input.site"), say("input.action"), say("input.input"), say("output.input"), say("output.output")
	key := strings.Join([]string{site, name, input, takes, gives}, "\n")
	if x, ok := known.Load(key); ok {
		return x.(schemas)
	}
	x, _ := known.LoadOrStore(key, schemas{
		site:     described[siteIn](map[string]string{"site": site}),
		use:      described[useIn](map[string]string{"site": site, "action": name, "input": input}),
		explored: described[exploreOut](map[string]string{"actions.input": takes, "actions.output": gives}),
	})
	return x.(schemas)
}

func build(e *engine.Engine, o Options, cache *sdk.SchemaCache, known *sync.Map, voice spec.Voice, lang string) *sdk.Server {
	no := false
	say := func(key string) string { return voice.Say(spec.Phrase{Key: "mcp." + key}) }
	// The language of a call is the one of the request that brought it.
	in := func(ctx context.Context) context.Context { return spec.WithLanguage(ctx, lang) }
	shape := schemasIn(known, say)
	srv := sdk.NewServer(&sdk.Implementation{Name: o.Name, Version: o.Version}, &sdk.ServerOptions{
		Instructions: strings.TrimSpace(o.Instructions + "\n\n" + say("usage")), SchemaCache: cache,
		Capabilities: &sdk.ServerCapabilities{Tools: &sdk.ToolCapabilities{}}})

	sdk.AddTool(srv, &sdk.Tool{Name: "list_sites", Annotations: &sdk.ToolAnnotations{Title: say("list_sites.title"), ReadOnlyHint: true, OpenWorldHint: &no},
		Description: say("list_sites")},
		func(context.Context, *sdk.CallToolRequest, struct{}) (*sdk.CallToolResult, listOut, error) {
			out := listOut{Sites: []listed{}}
			for _, s := range e.Sites() {
				out.Sites = append(out.Sites, listed{s.Domain, s.Name, s.Category})
			}
			sort.Slice(out.Sites, func(i, j int) bool { return out.Sites[i].Site < out.Sites[j].Site })
			return nil, out, nil
		})

	sdk.AddTool(srv, &sdk.Tool{Name: "explore_site", Annotations: &sdk.ToolAnnotations{Title: say("explore_site.title"), ReadOnlyHint: true},
		InputSchema:  shape.site,
		OutputSchema: shape.explored,
		Description:  say("explore_site")},
		func(ctx context.Context, _ *sdk.CallToolRequest, ask siteIn) (*sdk.CallToolResult, exploreOut, error) {
			out := exploreOut{Site: ask.Site, Actions: []action{}}
			tools, err := e.Tools(in(ctx), ask.Site)
			if err != nil {
				return nil, out, explain(voice, err)
			}
			for _, t := range tools {
				out.Actions = append(out.Actions, action{t.Name, t.Title, t.Description, t.Input, t.Output})
			}
			return nil, out, nil
		})

	sdk.AddTool(srv, &sdk.Tool{Name: "use_site_action", Annotations: &sdk.ToolAnnotations{Title: say("use_site_action.title"), ReadOnlyHint: true},
		InputSchema: shape.use,
		Description: say("use_site_action")},
		func(ctx context.Context, _ *sdk.CallToolRequest, ask useIn) (*sdk.CallToolResult, useOut, error) {
			given := map[string]string{}
			for k, v := range ask.Input {
				given[k] = fmt.Sprint(v)
			}
			res, err := e.Use(in(ctx), ask.Site, ask.Action, given)
			if err != nil {
				return nil, useOut{}, explain(voice, err)
			}
			if res.Data == nil {
				res.Data = map[string]any{}
			}
			return nil, useOut{Message: res.Message, Data: res.Data}, nil
		})
	return srv
}

// explain keeps what a person may read and hides the rest, which can quote a page.
func explain(voice spec.Voice, err error) error {
	var e *spec.Error
	if !errors.As(err, &e) {
		slog.Error("mcp tool failed", "error", err)
		return errors.New(voice.Say(spec.Phrase{Key: "error.failed"}))
	}
	if x, ok := voice.Explain(e).(*spec.Error); ok {
		e = x
	}
	if len(e.Fields) == 0 {
		return errors.New(e.Message)
	}
	parts := make([]string, 0, len(e.Fields))
	for k, v := range e.Fields {
		parts = append(parts, k+": "+v)
	}
	sort.Strings(parts)
	return errors.New(e.Message + " " + strings.Join(parts, "; "))
}
