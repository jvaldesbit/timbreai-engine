// Package openapi serves an engine over plain HTTP, with an OpenAPI 3.1 document that describes it,
// for agents and programs that do not speak MCP. Every call only reads.
//
//	GET  {prefix}/openapi.json
//	GET  {prefix}/sites
//	GET  {prefix}/sites/{site}/actions
//	POST {prefix}/sites/{site}/actions/{action}     {"input": {...}}
package openapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Options describe the server in its document.
type Options struct {
	Title   string // "timbreai-engine" without it
	Version string
	// Server is the public address where the handler is mounted, for example https://acme.com/v1.
	Server string
}

const maxBody = 64 << 10

type object = map[string]any

// Handler serves the engine, in its language. For an agent that speaks another, put spec.WithLanguage in the context of its
// request before it gets here. Mount it under a prefix: mux.Handle("/v1/", http.StripPrefix("/v1", openapi.Handler(e, o))).
func Handler(e *engine.Engine, o Options) http.Handler {
	if o.Title == "" {
		o.Title = "timbreai-engine"
	}
	if o.Version == "" {
		o.Version = "0"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, r *http.Request) {
		doc, _ := json.Marshal(DocumentFor(e.Voice(r.Context()), o))
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		_, _ = w.Write(doc)
	})
	mux.HandleFunc("GET /sites", func(w http.ResponseWriter, _ *http.Request) {
		out := []object{}
		for _, s := range e.Sites() {
			out = append(out, object{"site": s.Domain, "name": s.Name, "category": s.Category})
		}
		sort.Slice(out, func(i, j int) bool { return out[i]["site"].(string) < out[j]["site"].(string) })
		write(w, http.StatusOK, object{"sites": out})
	})
	mux.HandleFunc("GET /sites/{site}/actions", func(w http.ResponseWriter, r *http.Request) {
		tools, err := e.Tools(r.Context(), r.PathValue("site"))
		if err != nil {
			fail(w, e.Voice(r.Context()), err)
			return
		}
		out := []object{}
		for _, t := range tools {
			out = append(out, object{"action": t.Name, "title": t.Title, "description": t.Description, "input": t.Input, "output": t.Output})
		}
		write(w, http.StatusOK, object{"site": r.PathValue("site"), "actions": out})
	})
	mux.HandleFunc("POST /sites/{site}/actions/{action}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Input map[string]any `json:"input"`
		}
		body := http.MaxBytesReader(w, r.Body, maxBody)
		if err := json.NewDecoder(body).Decode(&in); err != nil && !errors.Is(err, io.EOF) { // an action may take no input
			fail(w, e.Voice(r.Context()), spec.ErrBadRequest)
			return
		}
		given := map[string]string{}
		for k, v := range in.Input {
			given[k] = fmt.Sprint(v)
		}
		res, err := e.Use(r.Context(), r.PathValue("site"), r.PathValue("action"), given)
		if err != nil {
			fail(w, e.Voice(r.Context()), err)
			return
		}
		if res.Data == nil {
			res.Data = object{}
		}
		write(w, http.StatusOK, object{"message": res.Message, "data": res.Data})
	})
	return mux
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// fail keeps what a person may read and hides the rest, which can quote a page.
func fail(w http.ResponseWriter, voice spec.Voice, err error) {
	var e *spec.Error
	if !errors.As(err, &e) {
		slog.Error("openapi call failed", "error", err)
		write(w, http.StatusBadGateway, object{"code": "failed", "message": voice.Say(spec.Phrase{Key: "error.failed"})})
		return
	}
	if x, ok := voice.Explain(e).(*spec.Error); ok {
		e = x
	}
	code := http.StatusUnprocessableEntity
	switch e.Code {
	case "not_found":
		code = http.StatusNotFound
	case "bad_request":
		code = http.StatusBadRequest
	}
	out := object{"code": e.Code, "message": e.Message}
	if len(e.Fields) > 0 {
		out["fields"] = e.Fields
	}
	write(w, code, out)
}

// Document is DocumentFor in the language of the default settings.
//
// Deprecated: use DocumentFor, with the Voice of an engine.
func Document(o Options) object {
	return DocumentFor(spec.Settings{}.Voice(context.Background()), o)
}

// DocumentFor is the OpenAPI 3.1 description of what Handler serves, in the words of a voice.
func DocumentFor(voice spec.Voice, o Options) object {
	say := func(key string) string { return voice.Say(spec.Phrase{Key: "openapi." + key}) }
	site := object{"name": "site", "in": "path", "required": true, "schema": object{"type": "string"},
		"description": say("site")}
	problem := object{"description": say("problem"),
		"content": object{"application/json": object{"schema": object{"$ref": "#/components/schemas/Problem"}}}}
	answer := func(desc, ref string) object {
		return object{"description": desc, "content": object{"application/json": object{"schema": object{"$ref": "#/components/schemas/" + ref}}}}
	}
	doc := object{
		"openapi": "3.1.0",
		"info": object{"title": o.Title, "version": o.Version,
			"description": say("about")},
		"paths": object{
			"/sites": object{"get": object{"operationId": "listSites", "summary": say("list_sites"),
				"responses": object{"200": answer(say("sites"), "Sites")}}},
			"/sites/{site}/actions": object{"get": object{"operationId": "exploreSite", "summary": say("explore_site"),
				"parameters": []object{site},
				"responses":  object{"200": answer(say("actions"), "Actions"), "404": problem}}},
			"/sites/{site}/actions/{action}": object{"post": object{"operationId": "useSiteAction", "summary": say("use_action"),
				"parameters": []object{site, {"name": "action", "in": "path", "required": true, "schema": object{"type": "string"},
					"description": say("action")}},
				"requestBody": object{"content": object{"application/json": object{"schema": object{"type": "object",
					"properties": object{"input": object{"type": "object", "additionalProperties": true, "description": say("input")}}}}}},
				"responses": object{"200": answer(say("answer"), "Answer"), "400": problem, "404": problem, "422": problem, "502": problem}}},
		},
		"components": object{"schemas": object{
			"Sites": object{"type": "object", "properties": object{"sites": object{"type": "array", "items": object{"type": "object",
				"properties": object{"site": object{"type": "string"}, "name": object{"type": "string"}, "category": object{"type": "string"}}}}}},
			"Actions": object{"type": "object", "properties": object{"site": object{"type": "string"}, "actions": object{"type": "array", "items": object{"type": "object",
				"properties": object{"action": object{"type": "string"}, "title": object{"type": "string"}, "description": object{"type": "string"},
					"input": object{"type": "array", "items": object{"type": "object"}}, "output": object{"type": "array", "items": object{"type": "object"}}}}}}},
			"Answer": object{"type": "object", "properties": object{"message": object{"type": "string"}, "data": object{"type": "object", "additionalProperties": true}}},
			"Problem": object{"type": "object", "properties": object{"code": object{"type": "string"}, "message": object{"type": "string"},
				"fields": object{"type": "object", "additionalProperties": object{"type": "string"}}}},
		}},
	}
	if s := strings.TrimRight(o.Server, "/"); s != "" {
		doc["servers"] = []object{{"url": s}}
	}
	return doc
}
