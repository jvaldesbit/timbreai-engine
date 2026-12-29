package mapping

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
)

// cell is one place of a drawing made of lines: line counts from the front, and x goes from left to right. Two cells
// are side by side when they are in the same block and their columns follow each other.
type cell struct {
	row, label, kind    string
	line, block, column int
	x                   float64
	free, special       bool // special ones are only offered when somebody looks for them
}

func cells(v any) []cell {
	var out []cell
	for _, x := range list(v) {
		n := func(k string) float64 { f, _ := number(at(x, k)); return f }
		out = append(out, cell{Text(at(x, "row")), Text(at(x, "label")), Text(at(x, "kind")), int(n("line")), int(n("block")), int(n("column")), n("x"), yes(at(x, "free")), yes(at(x, "special"))})
	}
	slices.SortStableFunc(out, func(a, b cell) int { return cmp.Or(cmp.Compare(a.line, b.line), cmp.Compare(a.x, b.x)) })
	return out
}

const mostGroups = 3

// together looks for n free cells side by side of the same kind: the best of each line, near the middle and at the
// depth asked for, from 0 at the front to 1 at the back.
func together(in []any) (any, error) {
	sorted := cells(in[0])
	size, ok := number(in[1])
	depth, deep := number(in[2])
	if !ok || !deep {
		return nil, errors.New("together needs a list, how many and how deep")
	}
	n := int(size)
	if n < 1 || len(sorted) < n {
		return []any{}, nil
	}
	lines, left, right := sorted[len(sorted)-1].line, sorted[0].x, sorted[0].x
	for _, s := range sorted {
		left, right = min(left, s.x), max(right, s.x)
	}
	middle, wide := (left+right)/2, max(right-left, 1)
	type group struct {
		names []any
		kind  string
		line  int
		cost  float64
	}
	best := map[int]group{}
	for i := 0; i+n <= len(sorted); i++ {
		run := sorted[i : i+n]
		x := group{line: run[0].line, kind: run[0].kind}
		ok := true
		for k, s := range run {
			ok = ok && s.free && !s.special && s.line == x.line && s.kind == x.kind && s.block == run[0].block && s.column == run[0].column+k
			x.names = append(x.names, s.row+s.label)
		}
		if !ok {
			continue
		}
		x.cost = math.Abs((run[0].x+run[n-1].x)/2-middle)/wide + math.Abs(float64(x.line)/float64(max(lines, 1))-depth)
		if old, have := best[x.line]; !have || x.cost < old.cost {
			best[x.line] = x
		}
	}
	var rows []group
	for _, x := range best {
		rows = append(rows, x)
	}
	slices.SortFunc(rows, func(a, b group) int { return cmp.Or(cmp.Compare(a.cost, b.cost), cmp.Compare(b.line, a.line)) })
	out := []any{}
	for _, x := range rows[:min(len(rows), mostGroups)] {
		out = append(out, map[string]any{"names": x.names, "kind": x.kind})
	}
	return out, nil
}

// drawing writes the cells as text, one line for each row, all aligned: a label is a free one, XX a taken one and a gap
// is a gap. The front carries its name when it has one, and goes last when below is true.
func drawing(in []any) (any, error) {
	sorted, front := cells(in[0]), Text(in[1])
	out := []any{}
	if len(sorted) == 0 {
		return out, nil
	}
	left, step := sorted[0].x, math.Inf(1)
	for i, s := range sorted {
		left = min(left, s.x)
		if i > 0 && sorted[i-1].line == s.line && s.x-sorted[i-1].x > 0.01 {
			step = min(step, s.x-sorted[i-1].x)
		}
	}
	if front != "" {
		out = append(out, front)
	}
	const widest = 80
	for i := 0; i < len(sorted); {
		row, used := fmt.Sprintf("%-2s|", sorted[i].row), 0
		for line := sorted[i].line; i < len(sorted) && sorted[i].line == line; i++ {
			place := 0
			if !math.IsInf(step, 1) {
				place = int(math.Round((sorted[i].x - left) / step))
			}
			for ; used < min(place, widest); used++ {
				row += "   "
			}
			mark := "XX"
			if sorted[i].free {
				mark = sorted[i].label
			}
			row += fmt.Sprintf(" %2s", mark)
			used++
		}
		out = append(out, row)
	}
	if yes(in[2]) {
		slices.Reverse(out)
	}
	return out, nil
}
