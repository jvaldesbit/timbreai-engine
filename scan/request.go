package scan

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jvaldesbit/timbreai-engine/browser"
	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// pieces is a request taken apart, so that each value of it can be looked at, left out or given by a tool. The places of
// tree are the ones of browser.Place: path and its parts, query and its names, body and its fields. A value of an address
// that is JSON is also open.
type pieces struct {
	host  string
	end   bool // the path ends with a slash
	tree  map[string]any
	order []string // of the names of the query
}

type (
	many []any    // the values of a name that an address has several times
	gone struct{} // was in a list and is left out: the ones after it keep their place
)

// longestText is the most that an expression can have, without its quotes and braces.
const longestText = 1900

// piecesOf tells why not when a definition cannot write the request.
func piecesOf(method, address, body string) (*pieces, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, errors.New("its address cannot be read")
	}
	out := &pieces{host: strings.ToLower(u.Host), end: strings.HasSuffix(u.Path, "/"), tree: map[string]any{}}
	path := []any{}
	if s := strings.Trim(u.EscapedPath(), "/"); s != "" {
		for _, x := range strings.Split(s, "/") {
			if t, err := url.PathUnescape(x); err == nil {
				x = t
			}
			path = append(path, x)
		}
	}
	query := map[string]any{}
	for pair := range strings.SplitSeq(u.RawQuery, "&") {
		k, v, _ := strings.Cut(pair, "=")
		k, bad := url.QueryUnescape(k)
		v, worse := url.QueryUnescape(v)
		if pair == "" {
			continue
		}
		if bad != nil || worse != nil {
			return nil, errors.New("its address cannot be read")
		}
		switch old := query[k].(type) {
		case nil:
			query[k], out.order = opened(v), append(out.order, k)
		case many:
			query[k] = append(old, opened(v))
		default:
			query[k] = many{old, opened(v)}
		}
	}
	out.tree["path"], out.tree["query"] = path, query
	body = strings.TrimSpace(body)
	switch {
	case method == "GET" && body == "":
	case method != "POST":
		return nil, fmt.Errorf("a definition reads with GET, or with a POST that has a body, and this is a %s", method)
	case body == "":
		return nil, errors.New("it is a POST without a body that is known")
	default:
		var doc any
		if json.Unmarshal([]byte(body), &doc) != nil {
			return nil, errors.New("it sends a form, and a definition only sends JSON")
		}
		fields, ok := doc.(map[string]any)
		if !ok {
			return nil, errors.New("it sends a list, and a definition only sends an object of JSON")
		}
		out.tree["body"] = shorter(fields)
	}
	return out, nil
}

// opened is a value of an address, or what is inside when it is JSON.
func opened(s string) any {
	if t := strings.TrimSpace(s); strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
		var doc any
		if json.Unmarshal([]byte(t), &doc) == nil {
			return doc
		}
	}
	return s
}

// shorter takes the spaces that say nothing out of a long query, so it fits in an expression.
func shorter(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k := range x {
			x[k] = shorter(x[k])
		}
	case string:
		if len(x) > longestText && strings.Contains(x, "{") && !strings.ContainsAny(x, `"#`) {
			return strings.Join(strings.Fields(x), " ")
		}
	}
	return v
}

func keysOfPlace(p browser.Place) []string {
	out := []string{p.In}
	if p.In == "path" {
		n, _ := strconv.Atoi(p.Name)
		return append(out, strconv.Itoa(n-1))
	}
	if p.Name != "" {
		out = append(out, p.Name)
	}
	return append(out, p.Path...)
}

// shownPlace is how a place is named to a person.
func shownPlace(keys []string) string {
	if keys[0] == "path" {
		n, _ := strconv.Atoi(keys[1])
		return "path." + strconv.Itoa(n+1)
	}
	return spec.CleanLine(strings.Join(keys, "."))
}

func items(v any) ([]any, bool) {
	switch x := v.(type) {
	case many:
		return x, true
	case []any:
		return x, true
	}
	return nil, false
}

func (r *pieces) get(keys []string) (any, bool) {
	var v any = r.tree
	for _, k := range keys {
		if l, ok := items(v); ok {
			n, err := strconv.Atoi(k)
			if err != nil || n < 0 || n >= len(l) || l[n] == (gone{}) {
				return nil, false
			}
			v = l[n]
			continue
		}
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		if v, ok = m[k]; !ok {
			return nil, false
		}
	}
	return v, true
}

// set puts a value in its place, and makes the place when only names are missing.
func (r *pieces) set(keys []string, to any) bool {
	var v any = r.tree
	if keys[0] == "query" && !slices.Contains(r.order, keys[1]) {
		r.order = append(r.order, keys[1])
	}
	for i, k := range keys {
		last := i == len(keys)-1
		if l, ok := items(v); ok {
			n, err := strconv.Atoi(k)
			if err != nil || n < 0 || n >= len(l) {
				return false
			}
			if last {
				l[n] = to
			}
			v = l[n]
			continue
		}
		m, ok := v.(map[string]any)
		if !ok {
			return false
		}
		if last {
			m[k] = to
		} else if m[k] == nil {
			m[k] = map[string]any{}
		}
		v = m[k]
	}
	return true
}

// drop leaves a value out. A part of a path cannot be.
func (r *pieces) drop(keys []string) bool {
	if _, there := r.get(keys); !there || keys[0] == "path" {
		return !there
	}
	of, _ := r.get(keys[:len(keys)-1])
	last := keys[len(keys)-1]
	if m, ok := of.(map[string]any); ok {
		delete(m, last)
		return true
	}
	return r.set(keys, gone{})
}

func (r *pieces) clone() *pieces {
	return &pieces{r.host, r.end, copied(r.tree).(map[string]any), slices.Clone(r.order)}
}

func copied(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = copied(e)
		}
		return out
	case many:
		out := make(many, len(x))
		for i, e := range x {
			out[i] = copied(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = copied(e)
		}
		return out
	}
	return v
}

// left is a value without what was left out of its lists.
func left(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = left(e)
		}
		return out
	case many, []any:
		out := []any{}
		l, _ := items(x)
		for _, e := range l {
			if e != (gone{}) {
				out = append(out, left(e))
			}
		}
		if _, several := x.(many); several && len(out) == 1 {
			return out[0]
		}
		return out
	}
	return v
}

// key is the same for two requests that ask the same.
func (r *pieces) key() string {
	raw, _ := json.Marshal([]any{r.host, r.end, left(r.tree)})
	return string(raw)
}

// --- what belongs to one visit ---

var (
	ofVisit = regexp.MustCompile(`(?i)token|session|csrf|xsrf|visitor|jwt|signature|nonce|cookie|^(auth|sid|sig|uid|user[-_]?id|cart[-_]?id|device[-_]?id|client[-_]?id)$`)
	signed  = regexp.MustCompile(`^ey[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]+`)
	opaque  = regexp.MustCompile(`^[A-Za-z0-9_+/=.~-]+$`)
	longRun = regexp.MustCompile(`[A-Za-z0-9_]{24,}`)
	lettery = regexp.MustCompile(`[A-Za-z]`)
	figures = regexp.MustCompile(`[0-9]`)
)

// secretive tells whether a value may be a key or a token, by what it is called or by how it looks. The hash of a query that
// the site knows by it is not one.
func secretive(name string, v any) bool {
	if mapping.NamesSecret(name) || ofVisit.MatchString(name) {
		return true
	}
	s, _ := v.(string)
	if signed.MatchString(s) {
		return true
	}
	run := longRun.FindString(s)
	return run != "" && opaque.MatchString(s) && lettery.MatchString(run) && figures.MatchString(run) && !strings.Contains(strings.ToLower(name), "hash")
}

// secrets are the places of the values that may belong to one visit, without the ones of keep.
func (r *pieces) secrets(keep map[string]bool) (out [][]string) {
	var look func(v any, keys []string)
	look = func(v any, keys []string) {
		if len(keys) > 1 && !keep[strings.Join(keys, "\x00")] && secretive(keys[len(keys)-1], v) {
			out = append(out, keys)
			return
		}
		into := func(k string, e any) { look(e, append(slices.Clone(keys), k)) }
		if l, ok := items(v); ok {
			for i, e := range l {
				into(strconv.Itoa(i), e)
			}
		}
		if m, ok := v.(map[string]any); ok {
			for _, k := range slices.Sorted(maps.Keys(m)) {
				into(k, m[k])
			}
		}
	}
	look(r.tree, nil)
	return out
}

// --- how it is written in a definition ---

// hole is a value that the tool gives.
type hole struct {
	*param
	was    any  // what it had in the call that is the example, for when nobody gives it
	always bool // it is never empty
}

func escaped(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }

// inAddress writes it after some fixed text, such as its name. An address takes no empty value, so the text goes inside
// the braces when it can be one.
func (h hole) inAddress(before string) string {
	start, end, _ := strings.Cut(h.Written, "{}")
	start, end = escaped(start), escaped(end)
	v := h.text()
	if h.kind != browser.KindPage {
		v = "escape(" + v + ")"
	}
	switch {
	case h.always:
		return before + start + "{" + v + "}" + end
	case h.kind == browser.KindPage:
		v = "decimal(" + v + ")"
	case h.Written == "" && h.plain():
		return "{" + quote(before) + " + " + v + "}"
	}
	out := "{" + h.empty() + " ? " + quote(before) + " : " + quote(before+start) + " + " + v
	if end != "" {
		out += " + " + quote(end)
	}
	return out + "}"
}

// inJSON writes it as a value of JSON that goes in an address.
func (h hole) inJSON() string {
	inner := func(s string) string { raw := jsonOf(s); return escaped(raw[1 : len(raw)-1]) }
	start, end, _ := strings.Cut(h.Written, "{}")
	start, end = "%22"+inner(start), inner(end)+"%22"
	v := h.text()
	switch h.kind {
	case browser.KindPage:
		v = "decimal(" + v + ")"
	case browser.KindDate:
		v = "escape(" + v + ")"
	default:
		v = "escape(without(" + v + `, '["\\\\]'))`
	}
	if h.number {
		start, end = "", ""
	}
	if h.always {
		return start + "{" + v + "}" + end
	}
	if !h.number {
		v = quote(start) + " + " + v + " + " + quote(end)
	}
	return "{" + h.empty() + " ? " + quote(escaped(jsonOf(h.was))) + " : " + v + "}"
}

// inBody is the expression that gives it in a body, where a number is not a text.
func (h hole) inBody() string {
	v := h.text()
	switch {
	case h.number && h.kind != browser.KindPage:
		v = "num(" + v + ")"
	case !h.number && h.kind == browser.KindPage:
		v = "decimal(" + v + ")"
	}
	if start, end, some := strings.Cut(h.Written, "{}"); some {
		v = quote(start) + " + " + v + " + " + quote(end)
	}
	if h.always || h.was == "" && h.Written == "" && h.plain() && !h.number {
		return v
	}
	return h.empty() + " ? " + literal(h.was) + " : " + v
}

func jsonOf(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

// literal writes a value as an expression.
func literal(v any) string {
	switch x := v.(type) {
	case nil:
		return "nil"
	case hole:
		return "(" + x.inBody() + ")"
	case string:
		return quote(x)
	case map[string]any:
		parts := []string{}
		for _, k := range slices.Sorted(maps.Keys(x)) {
			parts = append(parts, quote(k)+": "+literal(x[k]))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case []any:
		parts := []string{}
		for _, e := range x {
			parts = append(parts, literal(e))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return jsonOf(v)
}

func holed(v any) bool {
	switch x := v.(type) {
	case hole:
		return true
	case map[string]any:
		for _, e := range x {
			if holed(e) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(x, holed)
	}
	return false
}

// addressed writes a value of JSON in an address.
func addressed(v any) string {
	parts := []string{}
	switch x := v.(type) {
	case hole:
		return x.inJSON()
	case map[string]any:
		if holed(x) {
			for _, k := range slices.Sorted(maps.Keys(x)) {
				parts = append(parts, escaped(jsonOf(k)+":")+addressed(x[k]))
			}
			return "%7B" + strings.Join(parts, ",") + "%7D"
		}
	case []any:
		if holed(x) {
			for _, e := range x {
				parts = append(parts, addressed(e))
			}
			return "%5B" + strings.Join(parts, ",") + "%5D"
		}
	}
	return escaped(jsonOf(v))
}

// write gives the address and the body of a definition.
func (r *pieces) write() (out spec.DefinitionRequest, err error) {
	tree := left(r.tree).(map[string]any)
	var b strings.Builder
	b.WriteString("https://" + r.host)
	path, _ := items(tree["path"])
	for _, x := range path {
		b.WriteString("/")
		if h, ok := x.(hole); ok {
			b.WriteString(h.inAddress(""))
		} else {
			b.WriteString(url.PathEscape(x.(string)))
		}
	}
	if r.end || len(path) == 0 {
		b.WriteString("/")
	}
	query := tree["query"].(map[string]any)
	mark := "?"
	for _, name := range r.order {
		v, there := query[name]
		if !there {
			continue
		}
		all := []any{v}
		if _, several := r.tree["query"].(map[string]any)[name].(many); several {
			if l, ok := items(v); ok {
				all = l
			}
		}
		for _, v := range all {
			b.WriteString(mark)
			mark = "&"
			switch x := v.(type) {
			case hole:
				b.WriteString(x.inAddress(escaped(name) + "="))
			case string:
				b.WriteString(escaped(name) + "=" + escaped(x))
			default:
				b.WriteString(escaped(name) + "=" + addressed(x))
			}
		}
	}
	out.URL = b.String()
	if body, ok := tree["body"].(map[string]any); ok {
		out.Body, err = bodyOf(body)
	}
	return out, err
}

func bodyOf(m map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(m))
	for k, v := range m {
		switch x := v.(type) {
		case map[string]any:
			inside, err := bodyOf(x)
			if err != nil {
				return nil, err
			}
			out[k] = inside
			continue
		case hole:
			out[k] = "{" + x.inBody() + "}"
		case string:
			if out[k] = x; strings.ContainsAny(x, "{}") {
				out[k] = "{" + quote(x) + "}"
			}
		default:
			if out[k] = v; holed(v) {
				out[k] = "{" + literal(v) + "}"
			}
		}
		if s, ok := out[k].(string); ok && strings.HasPrefix(s, "{") && len(s) > longestText+100 {
			return nil, fmt.Errorf("it sends a text of %d letters in %s, and an expression does not take that many", len(s), spec.CleanLine(k))
		}
	}
	return out, nil
}
