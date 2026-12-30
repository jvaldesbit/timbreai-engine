package poppy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDocumentIsServed(t *testing.T) {
	d, err := New(Options{Name: "Acme", Domain: "Acme.example", APIs: []API{MCP("https://acme.example/mcp", "")}})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	Handler(d).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, Path, nil))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	var got Document
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ProtocolVersion != "1.0" || got.Organization.Domain != "acme.example" || !got.Web.Disabled ||
		len(got.APIs) != 1 || got.APIs[0].Type != "mcp" || got.APIs[0].Description == "" {
		t.Fatalf("unexpected document: %+v", got)
	}
}

func TestOnlyReads(t *testing.T) {
	d, _ := New(Options{Name: "Acme", Domain: "acme.example", APIs: []API{MCP("https://acme.example/mcp", "")}})
	rec := httptest.NewRecorder()
	Handler(d).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, Path, nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestRefusesWhatTheProtocolForbids(t *testing.T) {
	ok := []API{MCP("https://acme.example/mcp", "")}
	for name, o := range map[string]Options{
		"no name":       {Domain: "acme.example", APIs: ok},
		"no domain":     {Name: "Acme", APIs: ok},
		"domain is URL": {Name: "Acme", Domain: "https://acme.example", APIs: ok},
		"no APIs":       {Name: "Acme", Domain: "acme.example"},
		"plain http":    {Name: "Acme", Domain: "acme.example", APIs: []API{MCP("http://acme.example/mcp", "")}},
		"no type":       {Name: "Acme", Domain: "acme.example", APIs: []API{{URL: "https://acme.example/mcp", Description: "x"}}},
	} {
		if _, err := New(o); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
