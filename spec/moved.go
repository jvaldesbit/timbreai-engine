package spec

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
)

// oldServes is what serves was called when the engine only knew one city: true meant that the site names it. It is still
// read, as that city in serves, so the definitions somebody keeps go on working while they change. It goes away in the
// version after the next one.
const oldServes = "bogota"

// OldFields tells what a definition still writes the old way, and how to write it. The engine reads it all the same.
func OldFields(raw []byte) (out []string) {
	var x map[string]json.RawMessage
	if !bytes.Contains(raw, []byte(oldServes)) || json.Unmarshal(raw, &x) != nil {
		return nil
	}
	if v, ok := x[oldServes]; ok {
		now := `take it out`
		if string(v) == "true" {
			now = `write "serves": ["` + oldServes + `"]`
		}
		out = append(out, oldServes+": it is going away: "+now)
	}
	return out
}

// moved writes a definition as it is written now. Anything else stays as it is.
func moved(raw []byte, out any) ([]byte, error) {
	if !bytes.Contains(raw, []byte(`"`+oldServes+`"`)) || !isDefinition(reflect.TypeOf(out)) {
		return raw, nil
	}
	var x map[string]json.RawMessage
	if json.Unmarshal(raw, &x) != nil || x[oldServes] == nil {
		return raw, nil // the strict reader says what is wrong with it
	}
	var named bool
	if err := json.Unmarshal(x[oldServes], &named); err != nil {
		return nil, errors.New(oldServes + ": it was true or false, and now it is serves")
	}
	if _, both := x["serves"]; both {
		return nil, errors.New(oldServes + ": it is now serves, which is there too: take it out")
	}
	delete(x, oldServes)
	if named {
		x["serves"] = json.RawMessage(`["` + oldServes + `"]`)
	}
	return json.Marshal(x)
}

// isDefinition is true for a Definition and for a type of a program that has one inside.
func isDefinition(t reflect.Type) bool {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return false
	}
	if t == reflect.TypeFor[Definition]() {
		return true
	}
	for f := range t.Fields() {
		if f.Anonymous && isDefinition(f.Type) {
			return true
		}
	}
	return false
}
