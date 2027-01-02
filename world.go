package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// world is what the engine can reach: public pages, through what this package already keeps of them.
type world struct{ g *Core }

// World is what the tools of the Core can reach, for a program that runs a tool itself with mapping.Tools.Run. It reads
// public pages and refuses the requests marked Own and the ones with a Method: those are for the World of the program.
func (g *Core) World() mapping.World { return world{g} }

func (w world) Ask(ctx context.Context, r mapping.Request) ([]byte, error) {
	if r.Own || r.Method != "" {
		return nil, spec.ErrActionFailed // the engine only reads what is public: it has no permission of anybody
	}
	q := getJSON(r.URL)
	q.Max = r.Max
	q.Headers["Accept-Language"] = w.g.settings.AcceptLanguage()
	if r.Page {
		q.Headers["Accept"] = "text/html"
	}
	if r.Body != nil {
		q.Method, q.Body, q.Headers["Content-Type"] = http.MethodPost, r.Body, "application/json"
		if !r.Page {
			q.Headers["Accept"] = "application/json, text/event-stream" // an entrance that speaks MCP over HTTP refuses who does not take both
		}
	}
	if r.Header.Name != "" {
		if r.Body == nil || !spec.PageHeader(r.Header.Name) {
			return nil, spec.ErrActionFailed // only a request with a body is never sent on to another address
		}
		q.Headers[r.Header.Name] = r.Header.Value()
	}
	return w.g.askFor(ctx, q, r.Header, r.Keep)
}

func (w world) Watch(ctx context.Context, job spec.PageWatch, keep time.Duration) (list []spec.PageAnswer, err error) {
	raw, err := json.Marshal(job)
	if err != nil {
		return nil, err
	}
	key := "watch " + string(raw)
	if body, ok := w.g.kept(key); ok && json.Unmarshal(body, &list) == nil {
		return list, nil
	}
	if w.g.Browser == nil {
		return nil, spec.ErrPageUnreadable
	}
	if list, err = w.g.Browser.Watch(ctx, job); err != nil {
		return nil, err
	}
	if body, err := json.Marshal(list); err == nil && len(list) > 0 {
		w.g.put(key, body, keep)
	}
	return list, nil
}

func getJSON(address string) fetch.Request {
	return fetch.Request{Method: http.MethodGet, URL: address, Headers: map[string]string{"Accept": "application/json"}}
}
