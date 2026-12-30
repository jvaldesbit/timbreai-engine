package mapping

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

func TestToolsetsCompile(t *testing.T) {
	if _, err := CompileTools(spec.RuleFiles().Toolsets); err != nil {
		t.Fatal(err)
	}
}

func TestSitesCompile(t *testing.T) {
	tools, err := CompileTools(spec.RuleFiles().Toolsets)
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob("../examples/definitions/*.json")
	for _, file := range files {
		name := filepath.Base(file)
		raw, _ := os.ReadFile(file)
		d, err := spec.ParseDefinition(raw)
		if err != nil {
			t.Fatal(name, err)
		}
		s, err := tools.Site(d.Site, Scope{}, d.Reads)
		if err != nil {
			t.Error(name, err)
			continue
		}
		if len(d.Reads) > 0 && len(tools.Offers(s)) == 0 {
			t.Error(name, "gives no tool")
		}
	}
}

func TestOneOfTheOptions(t *testing.T) {
	tools, err := CompileTools([]spec.Toolset{{Kind: "a", Tools: []spec.ToolProgram{{SiteTool: spec.SiteTool{Name: "pick_one",
		Input:  []spec.ActionField{{Name: "place", Type: "select", Required: true, Options: []spec.Option{{Value: "santa_marta", Label: "Santa Marta"}}}},
		Output: []spec.ToolOutput{{Name: "place", Type: "text"}, {Name: "piece", Type: "text"}}},
		Rules: map[string]spec.InputRule{"place": {As: "option", Say: "Choose one."}},
		Ways:  []spec.ToolWay{{Return: map[string]string{"place": "asked.place.label", "piece": "escape(asked.place.label + ' / é')"}}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := tools.Site("a.co", Scope{}, nil)
	for _, typed := range []string{"santa_marta", "santa marta"} {
		if res, err := tools.Run(t.Context(), nil, s, "pick_one", map[string]string{"place": typed}, time.Now()); err != nil || fmt.Sprint(res.Data) != "map[piece:Santa%20Marta%20%2F%20%C3%A9 place:Santa Marta]" {
			t.Error(typed, res.Data, err)
		}
	}
	if _, err := tools.Run(t.Context(), nil, s, "pick_one", map[string]string{"place": "mars"}, time.Now()); err == nil {
		t.Error("it took a city that is not in the list")
	}
}

// An invented trade that changes something, to try what the engine imposes on all of them.
