package openapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
)

func served(t *testing.T) http.Handler {
	t.Helper()
	e, err := engine.New()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../examples/definitions/swiftparcel.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON(raw); err != nil {
		t.Fatal(err)
	}
	return Handler(e, Options{Version: "1", Server: "https://acme.example/v1/"})
}

func get(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestDocumentDescribesWhatIsServed(t *testing.T) {
	code, doc := get(t, served(t), "GET", "/openapi.json", "")
	paths, _ := doc["paths"].(map[string]any)
	if code != 200 || doc["openapi"] != "3.1.0" || len(paths) != 3 {
		t.Fatalf("got %d %v", code, doc)
	}
	if s := doc["servers"].([]any)[0].(map[string]any)["url"]; s != "https://acme.example/v1" {
		t.Fatalf("server: %v", s)
	}
}

func TestSitesAndActions(t *testing.T) {
	h := served(t)
	code, out := get(t, h, "GET", "/sites", "")
	if code != 200 || len(out["sites"].([]any)) != 1 {
		t.Fatalf("sites: %d %v", code, out)
	}
	code, out = get(t, h, "GET", "/sites/swiftparcel.example/actions", "")
	actions, _ := out["actions"].([]any)
	if code != 200 || len(actions) == 0 || actions[0].(map[string]any)["action"] != "track_shipment" {
		t.Fatalf("actions: %d %v", code, out)
	}
}

func TestProblemsAreSaidInWords(t *testing.T) {
	h := served(t)
	if code, out := get(t, h, "POST", "/sites/swiftparcel.example/actions/nothing", `{}`); code < 400 || out["message"] == nil {
		t.Fatalf("unknown action: %d %v", code, out)
	}
	if code, _ := get(t, h, "POST", "/sites/swiftparcel.example/actions/track_shipment", `{bad`); code != 400 {
		t.Fatalf("bad body: %d", code)
	}
	if code, _ := get(t, h, "DELETE", "/sites", ""); code != http.StatusMethodNotAllowed {
		t.Fatalf("delete: %d", code)
	}
}
