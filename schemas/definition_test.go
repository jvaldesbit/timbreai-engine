package schemas_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
)

func TestDefinitionSchema(t *testing.T) {
	readJSON := func(t *testing.T, path string, target any) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, target); err != nil {
			t.Fatal(err)
		}
	}

	var schema jsonschema.Schema
	readJSON(t, "definition.schema.json", &schema)
	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("../examples/definitions/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("find example definitions: %v (found %d)", err, len(files))
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			var definition any
			readJSON(t, file, &definition)
			if err := resolved.Validate(definition); err != nil {
				t.Fatal(err)
			}
		})
	}

	for _, input := range []string{
		`{"site":"shop.example","name":"Example Shop","category":" "}`,
		`{"site":"shop.example","name":"Example Shop","category":"technology","bogota":true}`,
		`{"site":"shop.example","name":"Example Shop","category":"technology","reads":{"products":[{"each":[],"fields":{}}]}}`,
		`{"site":"shop.example","name":"Example Shop","category":"technology","reads":{"products":[{"each":["root as row"],"fields":{},"request":{"url":"https://shop.example","formt":"json"}}]}}`,
	} {
		var definition any
		if err := json.Unmarshal([]byte(input), &definition); err != nil {
			t.Fatal(err)
		}
		if err := resolved.Validate(definition); err == nil {
			t.Errorf("schema accepted invalid definition %s", input)
		}
	}
}
