package mapping

import (
	"fmt"
	"testing"
)

func TestLinesOfPageInsideForm(t *testing.T) {
	got, err := Lines([]byte(`<nav><li>Menu</li></nav><form><main></main><h1>Paz y salvo</h1><p>Lleva la cédula</p></form><footer><p>Pie</p></footer>`))
	if err != nil || fmt.Sprint(got) != "[Paz y salvo Lleva la cédula]" {
		t.Error(got, err)
	}
}
