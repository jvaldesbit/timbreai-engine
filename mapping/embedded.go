package mapping

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// ReadPage gives what a request names root when raw is the answer: what each of its formats reads. Nothing is asked.
func ReadPage(r spec.DefinitionRequest, raw []byte) (any, error) {
	read, _, err := format(r, spec.DefaultVocabulary())
	if err != nil {
		return nil, err
	}
	return read(raw)
}

const maxSources = 60

// Sources are the ways to read the data that a page carries, each one ready to be the request of a read once it has its
// url. They come in the same order for the same page.
func Sources(raw []byte) (out []spec.DefinitionRequest) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	add := func(format, key string) {
		r := spec.DefinitionRequest{Format: format, Key: key}
		if len(out) < maxSources && !slices.ContainsFunc(out, func(x spec.DefinitionRequest) bool { return x.Format == r.Format && x.Key == r.Key }) {
			out = append(out, r)
		}
	}
	var named []string
	var plain []*html.Node // data without an id
	seen := map[string]bool{}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case hasAttribute(n, "itemscope"):
			seen["microdata"] = true
		case n.Data == "table":
			seen["tables"] = true
		case n.Data == "script" && kindOf(n) == "application/ld+json":
			seen["jsonld"] = true
		case n.Data == "script" && kindOf(n) == "application/json":
			if id := attribute(n, "id"); id != "" && !strings.HasPrefix(id, "script[") {
				named = append(named, id)
			} else {
				plain = append(plain, n)
			}
		}
	}
	for _, f := range []string{"jsonld", "microdata", "tables"} {
		if seen[f] {
			add(f, "")
		}
	}
	for _, id := range named {
		add("script", id)
	}
	for _, n := range plain {
		if key := selectorOf(doc, n); key != "" {
			add("script", key)
		}
	}
	for _, a := range assigned(doc) {
		add("state", a.name)
	}
	for _, m := range listKey.FindAllSubmatch(pushedData(raw), -1) {
		add("next", string(m[1]))
	}
	return out
}

var listKey = regexp.MustCompile(`"([A-Za-z_][A-Za-z0-9_]*)":\[\{`)

func kindOf(n *html.Node) string {
	kind, _, _ := strings.Cut(attribute(n, "type"), ";")
	return strings.ToLower(strings.TrimSpace(kind))
}

func hasAttribute(n *html.Node, key string) bool {
	return slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == key })
}

var plainName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
var plainValue = regexp.MustCompile(`^[A-Za-z0-9_./:-]{1,80}$`)

// selectorOf tells apart a script that has no id by an attribute that no other script has.
func selectorOf(doc, n *html.Node) string {
	var tries []string
	for _, a := range n.Attr {
		if a.Key != "type" && a.Key != "nonce" && a.Key != "id" && plainName.MatchString(a.Key) {
			tries = append(tries, "script["+a.Key+"]")
			if plainValue.MatchString(a.Val) {
				tries = append(tries, fmt.Sprintf("script[%s=%q]", a.Key, a.Val))
			}
		}
	}
	for _, s := range append(tries, `script[type="application/json"]`) {
		if css, err := cascadia.Compile(s); err == nil && len(css.MatchAll(doc)) == 1 {
			return s
		}
	}
	return ""
}

// scriptOf reads the JSON of the script whose id is key, or of the first one that key selects when it is written as
// script[attribute].
func scriptOf(key string) (func([]byte) (any, error), error) {
	is := func(n *html.Node) bool { return n.Data == "script" && attribute(n, "id") == key }
	if strings.HasPrefix(key, "script[") {
		css, err := cascadia.Compile(key)
		if err != nil {
			return nil, fmt.Errorf("key: %w", err)
		}
		is = css.Match
	}
	return func(raw []byte) (any, error) {
		doc, err := html.Parse(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		for n := range doc.Descendants() {
			if n.Type == html.ElementNode && is(n) && n.FirstChild != nil {
				var out any
				err := json.Unmarshal([]byte(n.FirstChild.Data), &out)
				return out, err
			}
		}
		return nil, errNotCarried
	}, nil
}

var errNotCarried = errors.New("the page does not carry it")

type assignment struct {
	name string
	data any
}

// Data that a script leaves in a variable: window.NAME = {…}, var NAME = […] or NAME = JSON.parse("…"). A dotted name needs no
// window when it starts a statement: App.NAME = {…}.
var assigns = regexp.MustCompile(`(?:\b(?:window|self|globalThis)(?:\.([A-Za-z_$][\w$]*(?:\.[A-Za-z_$][\w$]*)*)|\[["']([\w$.:-]+)["']\])|\b(?:var|let|const)\s+([A-Za-z_$][\w$]*)|(?:^|[;{}\n])\s*([A-Za-z_$][\w$]*(?:\.[A-Za-z_$][\w$]*)+))\s*=\s*(JSON\.parse\(\s*)?["{\[]`)

func assigned(doc *html.Node) (out []assignment) {
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "script" || n.FirstChild == nil || strings.Contains(kindOf(n), "json") {
			continue
		}
		code := n.FirstChild.Data
		for _, m := range assigns.FindAllStringSubmatchIndex(code, -1) {
			name := ""
			for i := 2; i <= 8; i += 2 {
				if m[i] >= 0 {
					name = code[m[i]:m[i+1]]
				}
			}
			for _, global := range []string{"window.", "self.", "globalThis."} { // the last form can also have it
				name = strings.TrimPrefix(name, global)
			}
			inText := m[10] >= 0
			if (code[m[1]-1] == '"') != inText {
				continue
			}
			var data any
			x := json.NewDecoder(strings.NewReader(code[m[1]-1:]))
			if x.Decode(&data) != nil {
				continue // code, not data
			}
			if s, ok := data.(string); ok && json.Unmarshal([]byte(s), &data) != nil {
				continue
			}
			if size := len(list(data)); size > 0 {
				out = append(out, assignment{name, data})
			} else if m, ok := data.(map[string]any); ok && len(m) > 0 {
				out = append(out, assignment{name, data})
			}
		}
	}
	return out
}

func stateOf(raw []byte, key string) (any, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	for _, a := range assigned(doc) {
		if a.name == key {
			return a.data, nil
		}
	}
	return nil, errNotCarried
}

// linkedData gives the things a page describes in its application/ld+json scripts, one by one.
func linkedData(raw []byte) (any, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	out := []any{}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "script" || kindOf(n) != "application/ld+json" || n.FirstChild == nil {
			continue
		}
		if data, err := looseJSON(n.FirstChild.Data); err == nil {
			out = things(out, data, 0)
		}
	}
	return out, nil
}

var wrapping = regexp.MustCompile(`^\s*(?://)?\s*(?:<!--|<!\[CDATA\[|/\*\s*<!\[CDATA\[\s*\*/)|(?://)?\s*(?:-->|\]\]>|/\*\s*\]\]>\s*\*/)\s*;?\s*$`)

// looseJSON forgives what is most often wrong in these scripts: a comment around them and line breaks inside a text.
func looseJSON(s string) (out any, err error) {
	if err = json.Unmarshal([]byte(s), &out); err == nil {
		return out, nil
	}
	s = strings.Map(func(r rune) rune {
		if r < ' ' {
			return ' '
		}
		return r
	}, wrapping.ReplaceAllString(s, ""))
	err = json.Unmarshal([]byte(s), &out)
	return out, err
}

// things opens what only holds others, such as a graph or a list, and gives each thing with its @type as a list of short
// names. The trail of a page is not opened: its steps are not what the page is about.
func things(out []any, v any, deep int) []any {
	if deep > 8 || len(out) >= maxRows {
		return out
	}
	for _, x := range list(v) {
		out = things(out, x, deep+1)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return out
	}
	kinds := shortKinds(m["@type"])
	inside, _ := m["item"].(map[string]any)
	if len(kinds) > 0 && len(shortKinds(inside["@type"])) == 0 {
		one := make(map[string]any, len(m))
		for k, x := range m {
			one[k] = x
		}
		one["@type"] = kinds
		out = append(out, one)
	}
	if slices.Contains(kinds, any("BreadcrumbList")) {
		return out
	}
	for _, k := range []string{"@graph", "itemListElement", "item", "mainEntity"} {
		out = things(out, m[k], deep+1)
	}
	return out
}

func shortKinds(v any) []any {
	out := []any{}
	all := list(v)
	if s, ok := v.(string); ok {
		for _, x := range strings.Fields(s) {
			all = append(all, x)
		}
	}
	for _, x := range all {
		s := Text(x)
		if s = s[strings.LastIndexAny(s, "/#")+1:]; s != "" {
			out = append(out, s)
		}
	}
	return out
}

// microdata gives the same as linkedData for a page that marks its own text with itemscope and itemprop.
func microdata(raw []byte) (any, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	out := []any{}
	var walk func(n *html.Node, in map[string]any)
	walk = func(n *html.Node, in map[string]any) {
		for c := range n.ChildNodes() {
			if c.Type != html.ElementNode {
				continue
			}
			inside, props := in, strings.Fields(attribute(c, "itemprop"))
			var is any
			if hasAttribute(c, "itemscope") {
				inside = map[string]any{}
				if kinds := shortKinds(attribute(c, "itemtype")); len(kinds) > 0 {
					inside["@type"] = kinds
				}
				if id := attribute(c, "itemid"); id != "" {
					inside["@id"] = id
				}
				is = inside
			} else if len(props) > 0 {
				is = propertyOf(c)
			}
			walk(c, inside)
			if in == nil || len(props) == 0 {
				if hasAttribute(c, "itemscope") {
					out = things(out, inside, 0)
				}
				continue
			}
			for _, p := range props {
				switch have := in[p].(type) {
				case nil:
					in[p] = is
				case []any:
					in[p] = append(have, is)
				default:
					in[p] = []any{have, is}
				}
			}
		}
	}
	walk(doc, nil)
	return out, nil
}

func propertyOf(n *html.Node) any {
	if hasAttribute(n, "content") {
		return strings.TrimSpace(attribute(n, "content"))
	}
	key := map[string]string{"a": "href", "area": "href", "link": "href", "audio": "src", "embed": "src", "iframe": "src", "img": "src",
		"source": "src", "video": "src", "object": "data", "data": "value", "meter": "value", "time": "datetime"}[n.Data]
	if key != "" && hasAttribute(n, key) {
		return strings.TrimSpace(attribute(n, key))
	}
	return written(n)
}

const (
	maxColumns = 100
	maxCells   = 100000
)

// tablesOf gives each table of a page that has data: title, columns and rows. A row has cells, links (the address in each
// cell, or empty) and of, its cells by the name of their column. A cell that spans several places is in all of them.
func tablesOf(raw []byte) (any, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	out, title := []any{}, ""
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			title = written(n)
		case "table":
			if t := tableOf(n); t != nil {
				if t["title"] == "" {
					t["title"] = title
				}
				out = append(out, t)
			}
		}
	}
	return out, nil
}

type box struct {
	text, link string
	head       bool
}

func tableOf(table *html.Node) map[string]any {
	caption := ""
	var trs []*html.Node
	for n := range table.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "table":
			return nil // it only lays the page out
		case "caption":
			caption = written(n)
		case "tr":
			if n.Parent.Data != "tfoot" {
				trs = append(trs, n)
			}
		}
	}
	grid, cells := make([][]*box, len(trs)), 0
	widest := 0
	for y, tr := range trs {
		x := 0
		for n := range tr.ChildNodes() {
			if n.Type != html.ElementNode || n.Data != "td" && n.Data != "th" {
				continue
			}
			for x < len(grid[y]) && grid[y][x] != nil {
				x++
			}
			c := &box{text: written(n), head: n.Data == "th" || tr.Parent.Data == "thead"}
			for a := range n.Descendants() {
				if a.Type == html.ElementNode && a.Data == "a" && attribute(a, "href") != "" {
					c.link = strings.TrimSpace(attribute(a, "href"))
					break
				}
			}
			wide, tall := span(n, "colspan", maxColumns), span(n, "rowspan", len(trs)-y)
			if x+wide > maxColumns {
				return nil
			}
			if cells += wide * tall; cells > maxCells {
				return nil
			}
			for dy := range tall {
				for len(grid[y+dy]) < x+wide {
					grid[y+dy] = append(grid[y+dy], nil)
				}
				for dx := range wide {
					grid[y+dy][x+dx] = c
				}
			}
			x += wide
			widest = max(widest, x)
		}
	}
	top := 0
	for top < len(grid) && !slices.ContainsFunc(grid[top], func(c *box) bool { return c != nil && !c.head && c.text != "" }) {
		top++
	}
	columns := []any{}
	for x := range widest {
		var parts []string
		for y := range top {
			if x < len(grid[y]) && grid[y][x] != nil && !oneCell(grid[y], widest) && !slices.Contains(parts, grid[y][x].text) {
				parts = append(parts, grid[y][x].text)
			}
		}
		columns = append(columns, strings.TrimSpace(strings.Join(parts, " ")))
	}
	if !slices.ContainsFunc(columns, func(x any) bool { return x != "" }) {
		columns = []any{}
	}
	rows := []any{}
	for _, line := range grid[top:] {
		if oneCell(line, widest) || !slices.ContainsFunc(line, func(c *box) bool { return c != nil && !c.head }) {
			continue // a title among the rows, or the names of the columns again
		}
		texts, links, of := []any{}, []any{}, map[string]any{}
		for x := range widest {
			c := &box{}
			if x < len(line) && line[x] != nil {
				c = line[x]
			}
			texts, links = append(texts, c.text), append(links, c.link)
			if x < len(columns) {
				if k := Text(columns[x]); k != "" && of[k] == nil {
					of[k] = c.text
				}
			}
		}
		rows = append(rows, map[string]any{"cells": texts, "links": links, "of": of})
	}
	if len(rows) == 0 {
		return nil
	}
	return map[string]any{"title": caption, "columns": columns, "rows": rows}
}

// oneCell is true for a row that one cell fills, in a table that has more columns.
func oneCell(line []*box, widest int) bool {
	return widest > 1 && len(line) == widest && !slices.ContainsFunc(line, func(c *box) bool { return c != line[0] })
}

func span(n *html.Node, key string, most int) int {
	size := 0
	for _, r := range attribute(n, key) {
		if r < '0' || r > '9' || size > 1000 {
			break
		}
		size = size*10 + int(r-'0')
	}
	if key == "rowspan" && attribute(n, key) == "0" {
		size = most // to the end
	}
	return min(max(size, 1), most)
}
