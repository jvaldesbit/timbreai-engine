package mapping

import (
	"reflect"
	"testing"
)

// A script can leave its data in a dotted name without window, as a statement of its own.
func TestStateInADottedName(t *testing.T) {
	data := map[string]any{"a": "b"}
	for name, c := range map[string]struct {
		code string
		want any
	}{
		"after another statement":   {`App = window.App || {}; App.data = {"a":"b"};`, data},
		"at the start":              {`App.data={"a":"b"}`, data},
		"on a line of its own":      {"boot()\n  App.data = {\"a\":\"b\"}", data},
		"inside a block":            {`if (x) {App.data = {"a":"b"}}`, data},
		"with window":               {`x();window.App.data = {"a":"b"}`, data},
		"with window inside a call": {`f(window.App.data = {"a":"b"})`, data},
		"after one that is code":    {`App.data = {a: b()}; App.data = {"a":"b"}`, data},
		"after one of another name": {`App.more.data = {"c":1};App.data = {"a":"b"}`, data},
		"a list":                    {`App.data = [1]`, []any{1.0}},
		"a text with JSON":          {`App.data = JSON.parse("{\"a\":\"b\"}")`, data},
		"a number":                  {`App.data = 5`, nil},
		"a text":                    {`App.data = "a"`, nil},
		"a name":                    {`App.data = other`, nil},
		"an empty object":           {`App.data = {}`, nil},
		"cut":                       {`App.data = {"a":"b"`, nil},
		"cut before its value":      {`App.data = `, nil},
		"inside a text":             {`var s = 'App.data = {"a":"b"}'`, nil},
		"inside an escaped text":    {`var s = "x; App.data = {\"a\":\"b\"}"`, nil},
		"inside a comment":          {`// App.data = {"a":"b"}`, nil},
		"compared":                  {`App.data == {"a":"b"}`, nil},
		"the end of a longer name":  {`My.App.data = {"a":"b"}`, nil},
		"what a function gives":     {`get().App.data = {"a":"b"}`, nil},
		"a name without a dot":      {`data = {"a":"b"}`, nil},
	} {
		got, err := stateOf([]byte(`<script>`+c.code+`</script>`), "App.data")
		if !reflect.DeepEqual(got, c.want) || (err == nil) != (c.want != nil) {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
}
