package schemas_test

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// TestSchemaNamesWhatTheEngineReads fails when a field is added to a definition, or taken from it, and the schema is
// not told: an editor would then refuse what the engine takes, or offer what it refuses.
func TestSchemaNamesWhatTheEngineReads(t *testing.T) {
	raw, err := os.ReadFile("definition.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Defs       map[string]struct {
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	same := func(name string, in map[string]json.RawMessage, of any) {
		t.Helper()
		var want, got []string
		for f := range reflect.TypeOf(of).Fields() {
			if tag, _, _ := strings.Cut(f.Tag.Get("json"), ","); tag != "" && tag != "-" {
				want = append(want, tag)
			}
		}
		for k := range in {
			got = append(got, k)
		}
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(want, got) {
			t.Errorf("%s: the engine reads %v, the schema names %v", name, want, got)
		}
	}
	same("definition", schema.Properties, spec.Definition{})
	for name, of := range map[string]any{"procedure": spec.DefinitionProcedure{}, "read": spec.Read{}, "request": spec.DefinitionRequest{},
		"watch": spec.DefinitionBrowse{}, "detail": spec.DefinitionDetail{}, "let": spec.DefinitionLet{}} {
		same(name, schema.Defs[name].Properties, of)
	}
	var categories struct {
		Properties struct {
			Category struct {
				Enum []string `json:"enum"`
			} `json:"category"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &categories); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(categories.Properties.Category.Enum, spec.CatalogCategories) {
		t.Errorf("the categories of the schema are not those of the engine")
	}
}
