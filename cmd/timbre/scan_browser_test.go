package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/browser"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/scan"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

func TestTheDraftOfAnExploredPage(t *testing.T) {
	e, err := engine.New()
	if err != nil {
		t.Fatal(err)
	}
	seen := func(_ *engine.Engine, h *scan.Hints, _ string) (*scan.Page, error) {
		x := browser.Exploration{Data: []browser.DataCall{{Order: 2, Orders: []int{2}}}}
		x.Recording.Calls = []browser.Call{{Order: 1, Kind: "document", Method: "GET", URL: "https://shop.test/", Sample: "<title>Talks</title>", Whole: true},
			{Order: 2, Kind: "fetch", Method: "GET", URL: "https://shop.test/talks", Sample: `[{"title":"Bees","room":"A"},{"title":"Ants","room":"B"}]`, Whole: true}}
		return h.Explored(x)
	}
	file := filepath.Join(t.TempDir(), "draft.json")
	if err := scanPage(e, seen, detect.Detector{}, "shop.test", file, 1, false); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	d, err := spec.ParseDefinition(raw)
	if err != nil || e.Check(d) != nil || !strings.Contains(string(raw), "https://shop.test/talks") {
		t.Error(err, string(raw))
	}
	if err := scanPage(e, seen, detect.Detector{}, "shop.test", file, 0, true); err == nil {
		t.Error("it took the place of a file")
	}
}

func TestABrowserOpensOnlyPublicPages(t *testing.T) {
	e, err := engine.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{"https://127.0.0.1/", "http://shop.test:8080/", "localhost"} {
		if _, err := exploring(e, scan.DefaultHints(), at); err == nil {
			t.Error("it opened", at)
		}
	}
}
