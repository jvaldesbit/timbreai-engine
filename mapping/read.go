package mapping

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	maxEach    = 6
	maxRows    = 20000
	maxDetails = 40 // a read with a detail visits the site once for each row
	keep       = 10 * time.Minute
)

// World is all the engine can reach. What it gives is in UTF-8: see fetch.Text.
type World interface {
	Ask(ctx context.Context, r Request) ([]byte, error)
	Watch(ctx context.Context, w spec.PageWatch, keep time.Duration) ([]spec.PageAnswer, error)
}

type Request struct {
	URL  string
	Body []byte // a POST when there is one
	Page bool   // it is for people, not data
	Keep time.Duration
	Max  int // bytes that a page may have, when it says that they are more than usual: see fetch.Request
	// Own is a request for one person, from what Tools.Own added. It is asked once and its answer is not kept. A World
	// that has no permission of a person must refuse it.
	Own    bool
	Method string // only for what changes something; otherwise a GET, or a POST when there is a body
	// Header is empty in most. What keeps an answer that had one must not give it to a request with another value.
	Header Header
}

type reader struct {
	shape   spec.ReadShape
	absent  bool
	instead bool // only when the one before it could not be read
	when    value
	request request
	also    []extra
	let     []named
	each    []level
	detail  *extra
	fields  map[string]value
}

type (
	extra struct {
		request
		when     value
		header   *printed
		except   []string
		as       string
		optional bool
	}
	named struct {
		as string
		value
	}
	level struct {
		named
		keep []value // conditions that can already be told here
	}
	request struct {
		address value
		body    func(Scope) ([]byte, error)
		page    bool
		own     bool
		method  string
		keep    time.Duration
		max     int
		read    func([]byte) (any, error)
		answers string
		until   string
		press   value
	}
)

var name = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

var secret = regexp.MustCompile(`(?i)api[-_]?key|token|secret|passw|authorization|bearer|credential`)

// OwnAddress refuses an address that is not a plain page of the site.
func OwnAddress(site, s string) error {
	if m := whole.FindStringSubmatch(s); m != nil { // the whole path: what it says is checked when it is filled
		s = "https://" + m[1] + "/" + s[len(m[0])-1:]
	}
	u, err := url.Parse(hole.ReplaceAllString(s, "x"))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" {
		return errors.New("it must be a plain https address")
	}
	host, _, _ := strings.Cut(strings.TrimPrefix(s, "https://"), "/")
	if strings.ContainsAny(host, "{}") || !spec.OwnHost(site, u.Hostname()) {
		return errors.New("it must stay on the site")
	}
	return nil
}

// who tells what a request may do: read what is public, read inside an account, or change something there.
type who int

const (
	anybody who = iota
	person
	change
)

func (lang *dialect) compileRequest(site string, r spec.DefinitionRequest, names []string, as who) (out request, err error) {
	if out.own, out.method = as != anybody, r.Method; r.Method != "" && (as != change || !slices.Contains([]string{"POST", "DELETE"}, r.Method)) {
		return out, errors.New("method: only POST or DELETE, and only for what changes something in an account")
	}
	if as != anybody && (r.Watch != nil || r.Format != "" || r.Keep != 0) {
		return out, errors.New("inside an account there is no watch, format or keep")
	}
	if r.MaxMiB != 0 && (r.MaxMiB <= fetch.MaxBody>>20 || r.MaxMiB > fetch.MaxPage>>20) {
		return out, fmt.Errorf("max_mib: from %d to %d, and without it %d", fetch.MaxBody>>20+1, fetch.MaxPage>>20, fetch.MaxBody>>20)
	}
	if r.Header != nil {
		return out, errors.New("header: only for the requests of also, after the page that prints its value")
	}
	if r.URL == "" && r.Body == nil && r.Watch == nil && r.Format == "" {
		return out, nil
	}
	if err := OwnAddress(site, r.URL); err != nil {
		return out, err
	}
	raw, err := json.Marshal(r.Body)
	if err != nil {
		return out, err
	}
	if secret.MatchString(r.URL) || secret.Match(raw) {
		return out, errors.New("a definition holds no keys")
	}
	if out.address, err = lang.template(r.URL, names); err != nil {
		return out, err
	}
	if out.keep = keep; r.Keep != 0 {
		if out.keep = time.Duration(r.Keep) * time.Second; r.Keep < 5 || out.keep > keep {
			return out, errors.New("keep: from 5 to 600 seconds")
		}
	}
	if out.max = r.MaxMiB << 20; out.max > 0 && (r.Watch != nil || r.Format == "" || r.Format == "json") {
		return out, errors.New("max_mib: only for the formats that read a page")
	}
	if r.Watch != nil {
		// A page often receives its data from another host of the same company: we only listen to it.
		if u, e := url.Parse(r.Watch.Answers); e != nil || u.Scheme != "https" || u.Host == "" || r.Body != nil || r.Format != "" {
			return out, errors.New("watch: answers must be an https address, and the page has no body or format")
		}
		if len(r.Watch.Until) > 100 {
			return out, errors.New("watch: until is a short text")
		}
		out.answers, out.until = r.Watch.Answers, r.Watch.Until
		if r.Watch.Press != "" {
			out.press, _, err = lang.expression(r.Watch.Press, names)
		}
		return out, err
	}
	if out.read, out.page, err = format(r, lang.who.Vocabulary); err != nil || r.Body == nil {
		return out, err
	}
	out.body, err = lang.bodyOf(r.Body, names)
	return out, err
}

// bodyOf fills the values of a body. The ones that are a whole hole keep their type.
func (lang *dialect) bodyOf(fixed map[string]any, names []string) (func(Scope) ([]byte, error), error) {
	fill, err := lang.filler(fixed, names)
	return func(sc Scope) ([]byte, error) {
		body, err := fill(sc)
		if err != nil {
			return nil, err
		}
		return json.Marshal(body)
	}, err
}

func (lang *dialect) filler(fixed map[string]any, names []string) (func(Scope) (map[string]any, error), error) {
	var err error
	filled := map[string]value{}
	inside := map[string]func(Scope) (map[string]any, error){}
	for k, v := range fixed {
		s, _ := v.(string)
		if deep, ok := v.(map[string]any); ok {
			if inside[k], err = lang.filler(deep, names); err != nil {
				return nil, err
			}
		} else if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
			if filled[k], _, err = lang.expression(s[1:len(s)-1], names); err != nil {
				return nil, err
			}
		} else if strings.ContainsAny(Text(v), "{}") {
			return nil, errors.New("a value of the body is one hole or none")
		}
	}
	return func(sc Scope) (map[string]any, error) {
		body := maps.Clone(fixed)
		for k, v := range filled {
			var err error
			if body[k], err = v(sc); err != nil {
				return nil, err
			}
		}
		for k, f := range inside {
			var err error
			if body[k], err = f(sc); err != nil {
				return nil, err
			}
		}
		return body, nil
	}, nil
}

func (r request) ask(ctx context.Context, w World, sc Scope) (any, error) {
	out, _, err := r.carry(ctx, w, sc, Header{})
	return out, err
}

// carry asks with a header, and also gives what the site answered as it came.
func (r request) carry(ctx context.Context, w World, sc Scope, h Header) (out any, raw []byte, err error) {
	if r.address == nil {
		return nil, nil, nil // it works with what it was given
	}
	v, err := r.address(sc)
	if err != nil || Text(v) == "" {
		return nil, nil, spec.ErrActionFailed
	}
	if r.answers != "" {
		out, err = r.watch(ctx, w, Text(v), sc)
		return out, nil, err
	}
	q := Request{Header: h, URL: Text(v), Page: r.page, Keep: r.keep, Max: r.max, Own: r.own, Method: r.method}
	if r.body != nil {
		if q.Body, err = r.body(sc); err != nil {
			return nil, nil, spec.ErrActionFailed
		}
	}
	if raw, err = w.Ask(ctx, q); err != nil {
		return nil, nil, err
	}
	if len(raw) > fetch.MaxBody {
		select {
		case opening <- struct{}{}:
			defer func() { <-opening }()
		case <-ctx.Done():
			return nil, nil, spec.ErrActionFailed
		}
	}
	if out, err = r.read(raw); err != nil {
		return nil, nil, spec.ErrActionFailed
	}
	return out, raw, nil
}

// opening is for the pages over fetch.MaxBody: only two are parsed at once in the whole program, because the tree of a page
// made of nothing but short tags takes forty times what the page weighs. It is not held while a site answers.
var opening = make(chan struct{}, 2)

func (r request) watch(ctx context.Context, w World, page string, sc Scope) (any, error) {
	job := spec.PageWatch{Page: page, Answers: r.answers, Until: r.until}
	if r.press != nil {
		v, err := r.press(sc)
		if err != nil {
			return nil, spec.ErrActionFailed
		}
		for _, x := range list(v) {
			job.Press = append(job.Press, Text(x))
		}
	}
	got, err := w.Watch(ctx, job, r.keep)
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, a := range got {
		u, err := url.Parse(a.URL)
		var data any
		if err != nil || json.Unmarshal([]byte(a.Body), &data) != nil {
			return nil, spec.ErrActionFailed
		}
		query := map[string]any{}
		for k := range u.Query() {
			query[k] = u.Query().Get(k)
		}
		out = append(out, map[string]any{"query": query, "data": data})
	}
	return out, nil
}

// format is how the text of an answer becomes something to name: root.
//
//	json    the answer itself
//	script  the JSON a page carries in the <script> whose id is key, or that key selects: script[data-list]
//	state   the JSON a page leaves in the variable called key, without window: window.KEY = {…}
//	next    the lists called key that a page of Next.js carries, joined
//	jsonld  the things a page describes in JSON-LD, one by one; "@type" is a list of short names
//	microdata  the same, for a page that marks them with itemprop
//	tables  its tables: {title, columns, rows}, and each row {cells, links, of}
//	html    {text, rows}: the elements each mark selects
//	lines   what the main part of a page says, line by line
func format(r spec.DefinitionRequest, words *spec.Vocabulary) (read func([]byte) (any, error), page bool, err error) {
	if (r.Format == "script" || r.Format == "state" || r.Format == "next") != (r.Key != "") {
		return nil, false, errors.New("key: script, state and next need it, and the others do not take it")
	}
	if len(r.Marks) > 0 && r.Format != "html" {
		return nil, false, errors.New("marks: only for html")
	}
	switch r.Format {
	case "", "json":
		return func(raw []byte) (out any, err error) { return out, json.Unmarshal(raw, &out) }, false, nil
	case "script":
		read, err := scriptOf(r.Key)
		return read, true, err
	case "state":
		return func(raw []byte) (any, error) { return stateOf(raw, r.Key) }, true, nil
	case "jsonld":
		return linkedData, true, nil
	case "microdata":
		return microdata, true, nil
	case "tables":
		return tablesOf, true, nil
	case "next":
		return func(raw []byte) (any, error) { return nextLists(raw, r.Key) }, true, nil
	case "lines":
		return func(raw []byte) (any, error) { return linesWith(words, raw) }, true, nil
	case "html":
		marks, err := compileMarks(r.Marks)
		return marks.read, true, err
	}
	return nil, false, fmt.Errorf("format: there is no %q", r.Format)
}

var pushed = regexp.MustCompile(`self\.__next_f\.push\(\[1,("(?:[^"\\]|\\.)*")\]\)`)

func pushedData(raw []byte) []byte {
	var data bytes.Buffer
	for _, m := range pushed.FindAllSubmatch(raw, -1) {
		var s string
		if json.Unmarshal(m[1], &s) == nil {
			data.WriteString(s)
		}
	}
	return data.Bytes()
}

func nextLists(raw []byte, key string) (any, error) {
	mark, out := []byte(`"`+key+`":[`), []any{}
	for rest := pushedData(raw); ; {
		i := bytes.Index(rest, mark)
		if i < 0 {
			break
		}
		rest = rest[i+len(mark)-1:]
		var some []any
		if json.NewDecoder(bytes.NewReader(rest)).Decode(&some) == nil {
			out = append(out, some...)
		}
	}
	if len(out) == 0 {
		return nil, errNotCarried
	}
	return out, nil
}

type mark struct {
	name string
	css  cascadia.Selector
}

type marks []mark

func compileMarks(from []string) (out marks, err error) {
	for _, s := range from {
		as, css, ok := strings.Cut(s, " = ")
		if !ok || !name.MatchString(as) || slices.ContainsFunc(out, func(m mark) bool { return m.name == as }) {
			return nil, fmt.Errorf("marks: %q needs a new name, as in \"day = .tab\"", s)
		}
		x, err := cascadia.Compile(css)
		if err != nil {
			return nil, fmt.Errorf("marks: %w", err)
		}
		out = append(out, mark{as, x})
	}
	return out, nil
}

// read walks the page once. The last mark makes a row, which carries the element that each of the others had last: a
// title before a table is the title of its rows. A new one empties the ones inside it.
func (m marks) read(raw []byte) (any, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	rows := []any{}
	now := map[string]any{}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		for i, x := range m {
			if !x.css.Match(n) {
				continue
			}
			for _, inner := range m[i:] {
				delete(now, inner.name)
			}
			now[x.name] = element(n)
			if i == len(m)-1 {
				rows = append(rows, maps.Clone(now))
			}
		}
	}
	return map[string]any{"text": written(doc), "rows": rows}, nil
}

// element is what an expression sees of one: its text, its attributes and the texts of its innermost elements.
func element(n *html.Node) map[string]any {
	attributes := map[string]any{}
	for _, a := range n.Attr {
		attributes[strings.ReplaceAll(a.Key, "-", "_")] = a.Val
	}
	lines := []any{}
	for x := range n.Descendants() {
		if x.Type != html.ElementNode {
			continue
		}
		leaf := true
		for c := range x.ChildNodes() {
			leaf = leaf && c.Type != html.ElementNode
		}
		if s := written(x); leaf && s != "" {
			lines = append(lines, s)
		}
	}
	return map[string]any{"text": written(n), "attr": attributes, "lines": lines}
}

func cellsOf(s string) (any, error) {
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return nil, err
	}
	out := []any{}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "tr" {
			continue
		}
		row := []any{}
		for c := range n.Descendants() {
			if c.Type == html.ElementNode && (c.Data == "td" || c.Data == "th") {
				row = append(row, written(c))
			}
		}
		out = append(out, row)
	}
	return out, nil
}

func attribute(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func written(n *html.Node) string {
	var b strings.Builder
	for x := range n.Descendants() {
		if x.Type == html.TextNode && x.Parent.Data != "script" && x.Parent.Data != "style" {
			b.WriteString(x.Data + " ")
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// compileRead checks a read and leaves it ready.
func (lang *dialect) compileRead(site string, r spec.Read, shape spec.ReadShape, as who) (out reader, err error) {
	out.shape, out.absent, out.instead = shape, r.Absent, r.Fallback
	names := append([]string{"root", "today"}, shape.Given...)
	fresh := func(as string) error {
		if !name.MatchString(as) || slices.Contains(names, as) {
			return fmt.Errorf("%q is not a new name", as)
		}
		names = append(names, as)
		return nil
	}
	if r.When != "" {
		if out.when, _, err = lang.expression(r.When, names[1:]); err != nil {
			return out, fmt.Errorf("when: %w", err)
		}
	}
	if out.request, err = lang.compileRequest(site, r.Request, names[1:], as); err != nil {
		return out, fmt.Errorf("request: %w", err)
	}
	more := func(d spec.DefinitionDetail) (x extra, err error) {
		if d.When != "" {
			if x.when, _, err = lang.expression(d.When, names); err != nil {
				return x, fmt.Errorf("when: %w", err)
			}
		}
		if x.request, err = lang.compileRequest(site, d.Request, names, as); err == nil {
			err = fresh(d.As)
		}
		x.as, x.optional, x.except = d.As, d.Optional, d.Except
		return x, err
	}
	if len(r.Also) > 3 || len(r.Let) > 12 {
		return out, errors.New("also or let: too many")
	}
	pages := map[string]string{} // the hosts of the plain pages of this read, by their names
	page := func(as string, q spec.DefinitionRequest, x request) {
		if x.page && x.body == nil && !x.own {
			pages[as] = hostOf(q.URL)
		}
	}
	page("root", r.Request, out.request)
	for _, d := range r.Also {
		h := d.Request.Header
		d.Request.Header = nil
		x, err := more(d)
		if err == nil && h != nil {
			if x.header, err = headerOf(*h, d.Request, pages); err != nil {
				err = fmt.Errorf("header: %w", err)
			}
		}
		if err != nil {
			return out, fmt.Errorf("also: %w", err)
		}
		page(d.As, d.Request, x.request)
		out.also = append(out.also, x)
	}
	for _, l := range r.Let {
		v, _, err := lang.expression(l.Value, names)
		if err == nil {
			err = fresh(l.As)
		}
		if err != nil {
			return out, fmt.Errorf("let: %w", err)
		}
		out.let = append(out.let, named{l.As, v})
	}
	if len(r.Each) == 0 || len(r.Each) > maxEach {
		return out, fmt.Errorf("each: from 1 to %d lists", maxEach)
	}
	for _, s := range r.Each {
		i := strings.LastIndex(s, " as ")
		if i < 0 {
			return out, fmt.Errorf("each: %q needs a name, as in \"root.data as m\"", s)
		}
		v, _, err := lang.expression(s[:i], names)
		as := strings.TrimSpace(s[i+4:])
		if err == nil {
			err = errors.Join(fresh(as), fresh(as+"_at"))
		}
		if err != nil {
			return out, fmt.Errorf("each: %w", err)
		}
		out.each = append(out.each, level{named: named{as, v}})
	}
	for _, s := range r.Where {
		v, uses, err := lang.expression(s, names)
		if err != nil {
			return out, fmt.Errorf("where: %w", err)
		}
		deepest := 0
		for i, l := range out.each {
			if uses[l.as] || uses[l.as+"_at"] {
				deepest = i
			}
		}
		out.each[deepest].keep = append(out.each[deepest].keep, v)
	}
	if r.Detail != nil {
		x, err := more(*r.Detail)
		if err != nil {
			return out, fmt.Errorf("detail: %w", err)
		}
		out.detail = &x
	}
	out.fields = map[string]value{}
	for k, s := range r.Fields {
		if !slices.Contains(shape.Fields, k) {
			return out, fmt.Errorf("fields: there is no %q in this read", k)
		}
		if inner, ok := strings.CutPrefix(s, "own("); ok && strings.HasSuffix(inner, ")") { // an address that the site gives
			v, _, err := lang.expression(strings.TrimSuffix(inner, ")"), names)
			if err != nil {
				return out, fmt.Errorf("fields: %s: %w", k, err)
			}
			out.fields[k] = func(sc Scope) (any, error) {
				at, err := v(sc)
				if err != nil || OwnAddress(site, Text(at)) != nil {
					return nil, err
				}
				return at, nil
			}
			continue
		}
		t, whole := strings.CutPrefix(s, "=")
		elsewhere := strings.HasSuffix(k, "_url") && !strings.Contains(t, "{") && spec.OfficialPage(t) == nil // the same for everybody: whoever publishes it reads it
		if (k == "url" || strings.HasSuffix(k, "_url")) && (!whole || OwnAddress(site, t) != nil && !elsewhere) {
			return out, fmt.Errorf("fields: %s must be an address of the site", k)
		}
		if out.fields[k], err = lang.field(s, names); err != nil {
			return out, fmt.Errorf("fields: %s: %w", k, err)
		}
	}
	for _, k := range shape.Need {
		if out.fields[k] == nil {
			return out, fmt.Errorf("fields: %s is missing", k)
		}
	}
	return out, nil
}

// read asks the site and gives the rows. given are the values the shape names.
func (r reader) read(ctx context.Context, w World, given Scope) ([]any, error) {
	sc := maps.Clone(given)
	if r.when != nil {
		if v, err := r.when(sc); err != nil || !yes(v) {
			return nil, nil
		}
	}
	root, raw, err := r.request.carry(ctx, w, sc, Header{})
	if r.absent && spec.ErrNotFound.Is(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sc["root"] = root
	came, carried := map[string][]byte{"root": raw}, []string(nil)
	for _, x := range r.also {
		if x.when != nil {
			sc[x.as] = nil
			if v, err := x.when(sc); err != nil {
				return nil, spec.ErrActionFailed
			} else if !yes(v) {
				continue
			}
		}
		var h Header
		if x.header != nil {
			var ok bool
			if h, ok = x.header.in(came[x.header.from], given); !ok {
				if !x.optional {
					return nil, spec.ErrActionFailed
				}
				sc[x.as] = nil
				continue
			}
			carried = append(carried, h.value)
		}
		if sc[x.as], came[x.as], err = x.carry(ctx, w, sc, h); err != nil {
			var no Refused
			none := errors.As(err, &no) && slices.Contains(x.except, no.Code)
			if !none && !x.optional || ctx.Err() != nil {
				return nil, err
			}
			sc[x.as] = nil
		}
	}
	for _, l := range r.let {
		if sc[l.as], err = l.value(sc); err != nil {
			return nil, spec.ErrActionFailed // the page changed
		}
	}
	var out []any
	var walk func(int) error
	walk = func(i int) error {
		if i == len(r.each) {
			if len(out) >= maxRows || r.detail != nil && len(out) >= maxDetails {
				return spec.ErrActionFailed
			}
			if d := r.detail; d != nil {
				if sc[d.as], err = d.ask(ctx, w, sc); err != nil && (!d.optional || ctx.Err() != nil) {
					return err
				}
			}
			row := make(map[string]any, len(r.fields))
			for k, f := range r.fields {
				// A value that cannot be worked out is one that is missing: need tells which ones matter.
				v, err := f(sc)
				if s, ok := v.(string); ok {
					v = spec.CleanLine(s)
				}
				if err == nil && v != nil && v != "" && !shows(v, carried...) {
					row[k] = v
				}
			}
			out = append(out, row)
			return nil
		}
		l := r.each[i]
		v, err := l.value(sc)
		if err != nil {
			return nil // this one has no such list
		}
	next:
		for n, x := range list(v) {
			sc[l.as], sc[l.as+"_at"] = x, n
			for _, k := range l.keep {
				if ok, err := k(sc); err != nil || !yes(ok) {
					continue next
				}
			}
			if err := walk(i + 1); err != nil {
				return err
			}
		}
		return nil
	}
	return out, walk(0)
}

// rows joins what every read of a kind gives. Rows that all lack what they need mean that the site changed.
func rows(ctx context.Context, w World, from []reader, given Scope) ([]any, error) {
	out := []any{}
	seen := 0
	have := map[string]bool{}
	for i := 0; i < len(from); {
		// A read and its fallbacks are one: the first that can be read speaks for all.
		r := from[i]
		some, full, err := r.complete(ctx, w, given)
		for i++; i < len(from) && from[i].instead; i++ {
			if !unread(ctx, err) && (len(some) == 0 || len(full) > 0) {
				continue
			}
			r = from[i]
			some, full, err = r.complete(ctx, w, given)
		}
		if err != nil {
			return nil, err
		}
		seen += len(some)
		for _, x := range full {
			if r.shape.Unique != "" {
				id := Text(x.(map[string]any)[r.shape.Unique])
				if id != "" && have[id] {
					continue
				}
				have[id] = true
			}
			out = append(out, x)
		}
	}
	if seen > 0 && len(out) == 0 {
		return nil, spec.ErrActionFailed
	}
	return out, nil
}

// complete gives the rows of a read, and the ones of them that have what they need.
func (r reader) complete(ctx context.Context, w World, given Scope) (some, full []any, err error) {
	some, err = r.read(ctx, w, given)
	for _, x := range some {
		if !slices.ContainsFunc(r.shape.Need, func(k string) bool { return x.(map[string]any)[k] == nil }) {
			full = append(full, x)
		}
	}
	return some, full, err
}

// unread tells if a read failed in a way that leaves its fallback to try: not when the site asked to wait or nobody waits for the answer.
func unread(ctx context.Context, err error) bool {
	var e *spec.Error
	return err != nil && ctx.Err() == nil && (!errors.As(err, &e) || !e.Wait)
}

// Refused is a no of the site that a World can tell apart. Code is the site's own name for the reason.
type Refused struct {
	Status int
	Code   string
}

func (e Refused) Error() string { return fmt.Sprintf("the site answered %d %s", e.Status, e.Code) }
