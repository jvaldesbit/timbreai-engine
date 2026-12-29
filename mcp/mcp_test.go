package mcp_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/mcp"
)

func call(t *testing.T, srv *httptest.Server, body string) map[string]any {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, srv.URL, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(string(raw))
	}
	result, _ := out["result"].(map[string]any)
	return result
}

func TestAnAgentSeesTheSitesAndTheirActions(t *testing.T) {
	e, err := engine.New()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile("../examples/definitions/swiftparcel.example.json")
	if err := e.AddJSON(raw); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(mcp.Handler(e, mcp.Options{Version: "test"}))
	defer srv.Close()

	tools, _ := call(t, srv, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)["tools"].([]any)
	if len(tools) != 3 {
		t.Fatal("tools:", tools)
	}
	got := call(t, srv, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"explore_site","arguments":{"site":"swiftparcel.example"}}}`)
	raw, _ = json.Marshal(got["structuredContent"])
	if !strings.Contains(string(raw), `"action":"track_shipment"`) {
		t.Fatal(string(raw))
	}
	got = call(t, srv, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"explore_site","arguments":{"site":"nobody.example"}}}`)
	if got["isError"] != true {
		t.Fatal("an unknown site was explored:", got)
	}
}
