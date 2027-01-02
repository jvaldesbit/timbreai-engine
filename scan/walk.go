package scan

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	deepest   = 14
	mostRows  = 2000 // looked at to describe a list
	mostSets  = 400
	mostParts = 60
	mostEach  = 6
)

// levels name the lists that a read opens, from the outside in.
var levels = [mostEach]string{"x", "y", "z", "u", "v", "w"}

var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var reservedWords = []string{"in", "not", "and", "or", "matches", "contains", "startsWith", "endsWith", "let", "if", "else", "nil", "true", "false"}

func quote(s string) string {
	raw, _ := json.Marshal(s) // only to escape what does not print
	return "'" + strings.ReplaceAll(strings.ReplaceAll(string(raw[1:len(raw)-1]), `\"`, `"`), "'", `\'`) + "'"
}

func member(of, key string) string {
	if identifier.MatchString(key) && !slices.Contains(reservedWords, key) {
		return of + "." + key
	}
	return of + "[" + quote(key) + "]"
}

type walker struct {
	page *Page
	from spec.DefinitionRequest
	sets int
}

func split(vals []any) (objects []map[string]any, lists [][]any) {
	for _, v := range vals {
		switch x := v.(type) {
		case map[string]any:
			objects = append(objects, x)
		case []any:
			lists = append(lists, x)
		}
	}
	return objects, lists
}

// visit looks for lists of things that have fields. vals are the values that expr has, one for each row of the lists
// already open: the same list inside many rows is only one. path is where that is, as in browser.Verdict.
func (w *walker) visit(vals []any, expr string, each, path []string, deep int) {
	if deep > deepest || w.sets > mostSets {
		return
	}
	objects, lists := split(vals)
	if len(lists) > len(objects) {
		var all []any
		for _, l := range lists {
			all = append(all, l[:min(len(l), mostRows)]...)
			if len(all) >= mostRows {
				break
			}
		}
		w.open(all, expr, each, path, deep)
		return
	}
	if len(objects) == 0 {
		return
	}
	var all []any
	for _, m := range objects {
		if keyed(m) {
			for _, k := range slices.Sorted(maps.Keys(m)) {
				all = append(all, m[k])
			}
		}
	}
	if len(all) > 0 {
		w.open(all, fmt.Sprintf("map(sort(keys(%s)), %s[#])", expr, expr), each, path, deep)
		return
	}
	for _, k := range keysOf(objects) {
		var inside []any
		for _, m := range objects {
			if v := m[k]; v != nil {
				inside = append(inside, v)
			}
		}
		w.visit(inside, member(expr, k), each, append(slices.Clone(path), k), deep+1)
	}
}

// open takes a list as rows, and goes on inside them.
func (w *walker) open(all []any, expr string, each, path []string, deep int) {
	rows, _ := split(all)
	if len(rows)*2 < len(all) || len(rows) == 0 || len(each) == mostEach {
		return
	}
	name := levels[len(each)]
	each = append(slices.Clone(each), expr+" as "+name)
	w.sets++
	if len(rows) > 1 {
		w.add(rows, name, each, path)
	}
	inside := make([]any, len(rows))
	for i, m := range rows {
		inside[i] = m
	}
	w.within(inside, name, each, append(slices.Clone(path), "*"), deep)
}

func (w *walker) within(rows []any, name string, each, path []string, deep int) {
	objects, _ := split(rows)
	for _, k := range keysOf(objects) {
		var vals []any
		for _, m := range objects {
			if v := m[k]; v != nil {
				vals = append(vals, v)
			}
		}
		w.visit(vals, member(name, k), each, append(slices.Clone(path), k), deep+1)
	}
}

// add keeps the rows, apart by type when the data says that they are of several.
func (w *walker) add(rows []map[string]any, name string, each, path []string) {
	const mark = "__typename"
	by := map[string][]map[string]any{}
	for _, m := range rows {
		kind, _ := m[mark].(string)
		by[kind] = append(by[kind], m)
	}
	for _, kind := range slices.Sorted(maps.Keys(by)) {
		if len(by[kind]) < 2 {
			continue
		}
		r := Records{Source: w.from, Type: kind, Each: each, Count: len(by[kind]), Fields: fieldsOf(by[kind], name), path: path}
		if len(by) > 1 {
			r.Where = []string{member(name, mark) + " == " + quote(kind)}
			if kind == "" {
				r.Where = []string{member(name, mark) + " == nil"}
			}
		}
		if r.solid() > 1 {
			w.page.Found = append(w.page.Found, r)
		}
	}
}

func keysOf(objects []map[string]any) []string {
	all := map[string]bool{}
	for _, m := range objects {
		for k := range m {
			all[k] = true
		}
	}
	return slices.Sorted(maps.Keys(all))
}

// keyed is true for an object that is a list by another name: many alike things, each under its id.
func keyed(m map[string]any) bool {
	if len(m) < 3 {
		return false
	}
	times, inside := map[string]int{}, 0
	for _, v := range m {
		x, ok := v.(map[string]any)
		if !ok {
			return false
		}
		if len(x) > 0 {
			inside++
		}
		for k := range x {
			times[k]++
		}
	}
	shared := 0
	for _, n := range times {
		if n*10 >= len(m)*8 {
			shared++
		}
	}
	return inside == len(m) && shared >= 2
}

// packed is true for data written as one flat list where each value is the place of another.
func packed(root any) bool {
	all, _ := root.([]any)
	if len(all) < 3 {
		return false
	}
	places := func(vals ...any) bool {
		for _, v := range vals {
			if n, ok := v.(float64); !ok || n != float64(int(n)) || n >= float64(len(all)) {
				return false
			}
		}
		return len(vals) > 0
	}
	objects, pointing := 0, 0
	for _, v := range all {
		if m, ok := v.(map[string]any); ok && len(m) > 0 {
			objects++
			if places(slices.Collect(maps.Values(m))...) {
				pointing++
			}
		}
	}
	_, first := all[0].(map[string]any)
	_, wrapped := all[0].([]any)
	return (first || wrapped) && objects > 0 && objects < len(all) && pointing == objects
}

func kinds(m map[string]any) (out []string) {
	all, _ := m["@type"].([]any)
	for _, x := range all {
		out = append(out, mapping.Text(x))
	}
	return out
}

// things groups what the page describes by what it says that they are.
func (p *Page) things(from spec.DefinitionRequest, root any) {
	all, _ := root.([]any)
	by := map[string][]map[string]any{}
	var order []string
	for _, x := range all {
		m, _ := x.(map[string]any)
		for _, kind := range kinds(m) {
			if by[kind] == nil {
				order = append(order, kind)
			}
			by[kind] = append(by[kind], m)
		}
	}
	for _, kind := range order {
		p.Found = append(p.Found, Records{Source: from, Type: kind, Each: []string{"root as x"}, Where: []string{quote(kind) + " in x['@type']"},
			Count: len(by[kind]), Fields: fieldsOf(by[kind], "x")})
	}
}

// tables puts together the ones that have the same columns.
func (p *Page) tables(from spec.DefinitionRequest, root any) {
	all, _ := root.([]any)
	type group struct {
		at      int
		title   string
		columns []string
		rows    []map[string]any
	}
	var groups []*group
	for i, x := range all {
		t := x.(map[string]any)
		var columns []string
		for _, c := range t["columns"].([]any) {
			columns = append(columns, mapping.Text(c))
		}
		rows, _ := split(t["rows"].([]any))
		if j := slices.IndexFunc(groups, func(g *group) bool { return len(columns) > 0 && slices.Equal(g.columns, columns) }); j >= 0 {
			groups[j].rows = append(groups[j].rows, rows...)
			continue
		}
		groups = append(groups, &group{i, mapping.Text(t["title"]), columns, rows})
	}
	for _, g := range groups {
		r := Records{Source: from, Title: g.title, Count: len(g.rows), Each: []string{"root as x", "x.rows as y"}}
		if len(g.columns) == 0 {
			r.Each = []string{fmt.Sprintf("root[%d].rows as y", g.at)}
		}
		used := []string{}
		width := len(g.rows[0]["cells"].([]any))
		if width < 2 {
			continue
		}
		for c := range min(width, mostParts) {
			name, path := fmt.Sprintf("column %d", c+1), fmt.Sprintf("y.cells[%d]", c)
			if c < len(g.columns) && g.columns[c] != "" {
				if name = g.columns[c]; !slices.Contains(used, name) {
					path = "y.of[" + quote(name) + "]"
					used = append(used, name)
				}
			}
			cells, links := make([]any, len(g.rows)), make([]any, len(g.rows))
			for i, row := range g.rows {
				cells[i], links[i] = row["cells"].([]any)[c], row["links"].([]any)[c]
			}
			if f, ok := describe(cells, name, path); ok {
				r.Fields = append(r.Fields, f)
			}
			if f, ok := describe(links, name+" link", fmt.Sprintf("y.links[%d]", c)); ok {
				f.Kind = "url"
				r.Fields = append(r.Fields, f)
			}
		}
		if len(used) > 0 {
			var others [][]string
			for _, o := range groups {
				if o != g {
					others = append(others, o.columns)
				}
			}
			r.Where = apart(used, len(g.columns), others)
		}
		if r.Count > 1 {
			p.Found = append(p.Found, r)
		}
	}
}

// apart tells a table from the others of the page by some of its columns, so a new column does not break the read.
func apart(used []string, width int, others [][]string) (where []string) {
	for i, name := range used {
		where = append(where, quote(name)+" in x.columns")
		others = slices.DeleteFunc(others, func(o []string) bool { return !slices.Contains(o, name) })
		if i > 0 && len(others) == 0 {
			return where
		}
	}
	if len(others) > 0 {
		where = append(where, fmt.Sprintf("len(x.columns) == %d", width))
	}
	return where
}

// fieldsOf describes what the rows have inside, with the path to each piece from the row.
func fieldsOf(rows []map[string]any, name string) (out []Field) {
	var into func(vals []any, name, path string, deep int)
	into = func(vals []any, name, path string, deep int) {
		if len(out) >= mostParts || deep > 6 {
			return
		}
		objects, lists := split(vals)
		simple := 0
		for _, v := range vals {
			switch v.(type) {
			case string, float64, bool:
				simple++
			}
		}
		switch {
		case simple > 0 && simple >= len(objects) && simple >= len(lists):
			if f, ok := describe(vals, name, path); ok {
				out = append(out, f)
			}
		case len(lists) > len(objects):
			firsts, texts := make([]any, len(vals)), make([]any, len(vals))
			plain := true
			for i, v := range vals {
				if l, _ := v.([]any); len(l) > 0 {
					firsts[i] = l[0]
					var parts []string
					for _, x := range l {
						s := mapping.Text(x)
						plain = plain && s != ""
						parts = append(parts, s)
					}
					texts[i] = strings.Join(parts, ", ")
				}
			}
			if !plain {
				into(firsts, name, path+"[0]", deep+1)
				return
			}
			if f, ok := describe(texts, name, path); ok {
				one, _ := describe(firsts, name, path)
				f.List, f.Kind, f.values = true, one.Kind, one.values
				out = append(out, f)
			}
		case len(objects) > 0 && deep < 4:
			for _, k := range keysOf(objects) {
				if strings.HasPrefix(k, "@") && k != "@id" || strings.HasPrefix(k, "__") {
					continue
				}
				inside := make([]any, len(vals))
				for i, v := range vals {
					m, _ := v.(map[string]any)
					inside[i] = m[k]
				}
				under := k
				if name != "" {
					under = name + "." + k
				}
				into(inside, under, member(path, k), deep+1)
			}
		}
	}
	vals := make([]any, len(rows))
	for i, m := range rows {
		vals[i] = m
	}
	into(vals, "", name, 0)
	return out
}

var (
	dated  = regexp.MustCompile(`^\d{4}-\d\d-\d\d([T ]|$)`)
	marked = regexp.MustCompile(`<[a-zA-Z/][^>]*>|&[a-z]+;|&#\d+;`)
	linked = regexp.MustCompile(`^(https?:)?//[^\s]+$|^/[^\s]*$`)
)

func describe(vals []any, name, path string) (Field, bool) {
	f := Field{Name: spec.CleanLine(name), Path: path}
	votes, different := map[string]int{}, map[string]bool{}
	for _, v := range vals {
		s := strings.TrimSpace(mapping.Text(v))
		if s == "" {
			continue
		}
		if f.Have++; f.Have == 1 {
			f.Sample = spec.Truncate(spec.CleanLine(s), 100)
		}
		different[s] = true
		if len(f.values) < 50 {
			f.values = append(f.values, spec.Truncate(s, 500))
		}
		kind := "text"
		if _, ok := v.(bool); ok {
			kind = "boolean"
		} else if _, err := strconv.ParseFloat(s, 64); err == nil {
			kind = "number"
		} else if dated.MatchString(s) {
			kind = "date"
		} else if linked.MatchString(s) {
			kind = "url"
		} else if marked.MatchString(s) {
			kind = "html"
		}
		votes[kind]++
	}
	f.distinct = len(different)
	for _, k := range []string{"html", "text", "url", "date", "number", "boolean"} { // the least particular one when they tie
		if votes[k] > votes[f.Kind] {
			f.Kind = k
		}
	}
	if votes["html"] > 0 && f.Kind == "text" {
		f.Kind = "html"
	}
	return f, f.Have > 0
}
