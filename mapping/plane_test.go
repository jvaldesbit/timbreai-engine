package mapping

import (
	"reflect"
	"slices"
	"testing"
)

// room draws one, the front first: a dot is free, an x is taken and a space is a gap.
func room(lines ...string) (out []any) {
	for line, r := range lines {
		n := 0
		for column, c := range r {
			if c != ' ' {
				n++
				out = append(out, map[string]any{"row": string(rune('A' + line)), "label": Text(n), "kind": "General", "line": line, "column": column, "x": float64(column), "free": c == '.'})
			}
		}
	}
	return
}

func best(t *testing.T, cells []any, n int) (out [][]any) {
	t.Helper()
	v, err := together([]any{cells, n, 0.65})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range list(v) {
		out = append(out, x.(map[string]any)["names"].([]any))
	}
	return out
}

func TestTogether(t *testing.T) {
	if got := best(t, room("......", "..x...", "..  ..", "......"), 2); len(got) != 3 || !slices.Equal(got[0], []any{"D3", "D4"}) {
		t.Error(got)
	}
	if got := best(t, room("..x..", ".. .."), 3); len(got) != 0 {
		t.Error("crossed a taken one or a gap:", got)
	}
	if got := best(t, room(".x.x."), 1); len(got) != 1 || got[0][0] != "A3" {
		t.Error("the middle one is better:", got)
	}
}

// Letters may start at the back: the drawing must say so.
func TestDrawing(t *testing.T) {
	c := func(row, label string, line int, x float64, free bool) any {
		return map[string]any{"row": row, "label": label, "line": line, "x": x, "free": free}
	}
	cells := []any{c("A", "1", 1, 0, true), c("A", "2", 1, 1, true), c("A", "3", 1, 2, false), c("A", "4", 1, 3, true), c("B", "1", 0, 0, false), c("B", "10", 0, 3, true)}
	for below, want := range map[bool][]any{false: {"SCREEN", "B | XX       10", "A |  1  2 XX  4"}, true: {"A |  1  2 XX  4", "B | XX       10", "SCREEN"}} {
		if got, err := drawing([]any{cells, "SCREEN", below}); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q %v", got, err)
		}
	}
}
