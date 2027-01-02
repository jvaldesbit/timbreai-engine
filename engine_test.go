package engine_test

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
)

// pages answers as the site of the example would, so the test never leaves the machine.
type pages map[string]string

func (p pages) Send(_ context.Context, r fetch.Request, _ http.CookieJar) (*fetch.Response, error) {
	u, _ := url.Parse(r.URL)
	body, ok := p[r.URL]
	if !ok {
		return &fetch.Response{URL: u, Status: 404, Header: http.Header{}}, nil
	}
	return &fetch.Response{URL: u, Status: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: []byte(body)}, nil
}

func example(t *testing.T) *engine.Engine {
	t.Helper()
	raw, err := os.ReadFile("examples/definitions/swiftparcel.example.json")
	if err != nil {
		t.Fatal(err)
	}
	e, err := engine.New(engine.WithSender(pages{
		"https://swiftparcel.example/api/shipments/SP123456":        `{"shipment":{"state":"In transit","summary":"Left the sorting center","last_place":"Springfield","updated_at":"2026-01-05","origin":"Shelbyville","destination":"Capital City","eta":"2026-01-07"}}`,
		"https://swiftparcel.example/api/shipments/SP123456/events": `{"events":[{"at":"2026-01-04","code":"Picked up","text":"The carrier has it","place":"Shelbyville"},{"at":"2026-01-05","code":"In transit","text":"Left the sorting center","place":"Springfield"}]}`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON(raw); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestASiteGetsTheToolsItCanAnswer(t *testing.T) {
	t.Parallel()
	tools, err := example(t).Tools(t.Context(), "https://www.swiftparcel.example/")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, x := range tools {
		names = append(names, x.Name)
	}
	if got := strings.Join(names, " "); got != "track_shipment" {
		t.Fatal("tools:", got)
	}
}

func TestAToolReadsTheSite(t *testing.T) {
	t.Parallel()
	res, err := example(t).Use(t.Context(), "swiftparcel.example", "track_shipment", map[string]string{"number": "sp-123456"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Data["status"] != "In transit" || res.Data["found"] != true || res.Data["tracking_url"] != "https://swiftparcel.example/track?number=SP123456" {
		t.Fatalf("%+v", res.Data)
	}
	if events, _ := res.Data["events"].([]any); len(events) != 2 {
		t.Fatalf("events: %+v", res.Data["events"])
	}
}

func TestAShipmentThatIsNotThere(t *testing.T) {
	t.Parallel()
	res, err := example(t).Use(t.Context(), "swiftparcel.example", "track_shipment", map[string]string{"number": "SP000000"})
	if err != nil || res.Data["found"] != false {
		t.Fatalf("%+v %v", res.Data, err)
	}
}

func TestUnknownSitesAndTools(t *testing.T) {
	t.Parallel()
	e := example(t)
	if _, err := e.Tools(t.Context(), "nobody.example"); err == nil {
		t.Error("a site without a definition gave tools")
	}
	if _, err := e.Use(t.Context(), "swiftparcel.example", "get_free_seats", nil); err == nil {
		t.Error("a carrier sold seats")
	}
}

func TestAWrongDefinitionIsRefused(t *testing.T) {
	t.Parallel()
	e := example(t)
	bad := `{"site":"other.example","name":"Other","category":"shipping","home":"https://other.example","reads":{"tracking":[{"request":{"url":"https://elsewhere.example/x"},"each":["[root] as x"],"fields":{"status":"x.s"}}]}}`
	if err := e.AddJSON([]byte(bad)); err == nil {
		t.Error("it took a definition that asks another site")
	}
}
