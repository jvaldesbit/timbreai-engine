// Package mapping is the engine that interprets definitions: how a site is read and what a tool does with it. It knows
// how to read, choose, group, add up and ask, and nothing about any trade or site: see principle VII of the constitution.
package mapping

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/types"
	"github.com/expr-lang/expr/vm"

	"github.com/jvaldesbit/timbreai-engine/internal/charset"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Scope has the values an expression can name.
type Scope = map[string]any

type value func(Scope) (any, error)

// lenient makes a missing value give nothing instead of an error, however deep it is.
type lenient struct{}

func (lenient) Visit(n *ast.Node) {
	if m, ok := (*n).(*ast.MemberNode); ok && !m.Method && !m.Optional {
		m.Optional = true
		ast.Patch(n, &ast.ChainNode{Node: m})
	}
}

// used collects the names an expression takes from its scope.
type used struct {
	known types.Map
	names map[string]bool
}

func (u used) Visit(n *ast.Node) {
	if x, ok := (*n).(*ast.IdentifierNode); ok {
		if _, ours := u.known[x.Value]; ours {
			u.names[x.Value] = true
		}
	}
}

// encodings tells when an expression is written that it escapes for an encoding nobody knows, and not on its first use.
type encodings struct{ wrong *error }

func (e encodings) Visit(n *ast.Node) {
	c, ok := (*n).(*ast.CallNode)
	if !ok || len(c.Arguments) != 2 {
		return
	}
	f, ok := c.Callee.(*ast.IdentifierNode)
	label, fixed := c.Arguments[1].(*ast.StringNode)
	if ok && fixed && f.Value == "escape" && charset.Name(label.Value) == "" {
		*e.wrong = noCharset(label.Value)
	}
}

const longest = 2000 // letters of one expression

// expression compiles s once. It can only name what is in names and call the closed list of functions.
func (lang *dialect) expression(s string, names []string) (value, map[string]bool, error) {
	if s = strings.TrimSpace(s); s == "" || len(s) > longest {
		return nil, nil, fmt.Errorf("an expression has from 1 to %d letters", longest)
	}
	env := types.Map{}
	for _, n := range names {
		env[n] = types.Any
	}
	u := used{env, map[string]bool{}}
	var wrong error
	options := append([]expr.Option{expr.Env(env), expr.Patch(u), expr.Patch(encodings{&wrong}), expr.Patch(lenient{}), expr.DisableBuiltin("now"), expr.DisableBuiltin("upper"), expr.DisableBuiltin("lower"), expr.DisableBuiltin("join")}, lang.functions...)
	p, err := expr.Compile(s, options...)
	if err != nil {
		first, _, _ := strings.Cut(err.Error(), "\n")
		return nil, nil, fmt.Errorf("%q: %s", s, first)
	}
	if wrong != nil {
		return nil, nil, fmt.Errorf("%q: %w", s, wrong)
	}
	return func(sc Scope) (any, error) { return run(p, sc) }, u.names, nil
}

func run(p *vm.Program, sc Scope) (any, error) {
	v, err := expr.Run(p, sc)
	if err != nil {
		first, _, _ := strings.Cut(err.Error(), "\n")
		return nil, errors.New(first)
	}
	return v, nil
}

// Text writes a value as people read it. What is not a text, a number or yes and no is empty.
func Text(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

var hole = regexp.MustCompile(`\{([^{}]*)\}`)

// fits says if a value can be one piece of an address without changing where the address goes.
func fits(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r == 127 || strings.ContainsRune(`/\?#&`, r) })
}

// whole matches an address whose first hole comes right after the host, and gives the host: that hole is a whole path.
var whole = regexp.MustCompile(`^https://([A-Za-z0-9.-]+)\{`)

// pathAt is the path of an address of the host, or of one that starts by "/", as it was written and without its query. It
// is empty for one of another host, its subdomains too, for the one of the home page, and for a path that a server could
// take to another place.
func pathAt(host, s string) string {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.User != nil || u.Port() != "" || u.Opaque != "" {
		return ""
	}
	if u.Host == "" && u.Scheme != "" || u.Host != "" && (u.Scheme != "https" && u.Scheme != "http" || spec.BareDomain(u.Hostname()) != spec.BareDomain(host)) {
		return ""
	}
	path := u.EscapedPath()
	rest, ok := strings.CutPrefix(path, "/")
	if !ok || rest == "" {
		return ""
	}
	pieces := strings.Split(rest, "/")
	for i, x := range pieces {
		if x == "" && i < len(pieces)-1 {
			return ""
		}
		plain, err := url.PathUnescape(x)
		if err != nil || strings.ContainsFunc(plain, func(r rune) bool { return r < ' ' || r == 127 }) {
			return ""
		}
		for _, y := range strings.FieldsFunc(plain, func(r rune) bool { return r == '/' || r == '\\' }) {
			if y == "." || y == ".." {
				return ""
			}
		}
	}
	return path
}

// template fills the holes of a text. An address needs all of them; elsewhere the empty ones leave no gap. In an address,
// a hole is one piece of it, and the one right after the host is the whole path of an address of that host.
func (lang *dialect) template(s string, names []string) (value, error) {
	var fixed []string
	var holes []value
	last := 0
	for _, m := range hole.FindAllStringSubmatchIndex(s, -1) {
		v, _, err := lang.expression(s[m[2]:m[3]], names)
		if err != nil {
			return nil, err
		}
		fixed, holes, last = append(fixed, s[last:m[0]]), append(holes, v), m[1]
	}
	fixed = append(fixed, s[last:])
	if strings.ContainsAny(strings.Join(fixed, ""), "{}") {
		return nil, errors.New("a brace is not closed")
	}
	address, host := strings.HasPrefix(s, "https://"), ""
	if m := whole.FindStringSubmatch(s); m != nil {
		host = m[1]
	}
	return func(sc Scope) (any, error) {
		var b strings.Builder
		for i, h := range holes {
			v, err := h(sc)
			if err != nil {
				return nil, err
			}
			x := Text(v)
			if i == 0 && host != "" {
				if x = pathAt(host, x); x == "" {
					return "", nil
				}
			} else if address && !fits(x) {
				return "", nil
			}
			b.WriteString(fixed[i] + x)
		}
		b.WriteString(fixed[len(holes)])
		if address {
			return b.String(), nil
		}
		return strings.Join(strings.Fields(b.String()), " "), nil
	}, nil
}

// field is an expression or, after "=", a text with expressions inside braces.
func (lang *dialect) field(s string, names []string) (value, error) {
	if t, ok := strings.CutPrefix(s, "="); ok {
		return lang.template(t, names)
	}
	v, _, err := lang.expression(s, names)
	return v, err
}

func yes(v any) bool { b, _ := v.(bool); return b }

func list(v any) []any {
	switch x := v.(type) {
	case []any:
		return x
	case []string:
		out := make([]any, len(x))
		for i, s := range x {
			out[i] = s
		}
		return out
	}
	return nil
}
