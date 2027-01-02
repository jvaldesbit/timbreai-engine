package scan

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/jvaldesbit/timbreai-engine/browser"
	script "github.com/jvaldesbit/timbreai-engine/internal/words"
	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Explored is Read for a page that a browser opened and used: see browser.Learner.Explore. Its rows are the ones of the calls
// that bring what a visitor sees, and Propose writes a draft that makes those calls, with what changes them as inputs of its
// tools. It asks the site nothing: the draft is tried on the answers that the page got.
//
// What may be a key or a token of that visit is left out of the draft, and its guesses say from where. No value of it, and
// none of a header, is told.
func Explored(x browser.Exploration) (*Page, error) { return DefaultHints().Explored(x) }

// Explored is the function Explored with these hints.
func (h *Hints) Explored(x browser.Exploration) (*Page, error) {
	calls := map[int]browser.Call{}
	var home *browser.Call
	for _, c := range x.Recording.Calls {
		calls[c.Order] = c
		if home == nil && c.Kind == "document" && !c.Frame && !c.Redirected {
			home = &c
		}
	}
	if home == nil {
		return nil, errors.New("the page did not open")
	}
	at, err := url.Parse(home.URL)
	if err != nil || at.Hostname() == "" {
		return nil, errors.New("the page needs its whole address")
	}
	q := at.Query()
	for k, v := range q {
		if secretive(k, strings.Join(v, "")) {
			q.Del(k)
			at.RawQuery = q.Encode()
		}
	}
	body := []byte(home.Sample)
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	p := &Page{Address: at.String(), Built: h.Detector.Page(nil, body), Found: []Records{}, Notes: []string{}, hints: h, at: at, body: body, calls: []*asked{}}
	p.about(doc)
	for _, d := range x.Data {
		c := calls[d.Order]
		if err := p.take(d, calls); err != nil {
			p.Notes = append(p.Notes, calledAt(c)+": "+err.Error())
		}
	}
	p.sort()
	if x.Cut {
		p.Notes = append(p.Notes, "there was no time to try everything in the page")
	}
	return p, nil
}

// calledAt names a call without what its address carries.
func calledAt(c browser.Call) string {
	u, err := url.Parse(c.URL)
	if err != nil {
		return c.Method
	}
	path := strings.Split(u.Path, "/")
	for i, s := range path {
		if secretive("", s) {
			path[i] = "…"
		}
	}
	return spec.CleanLine(c.Method + " " + u.Host + strings.Join(path, "/"))
}

// asked is a call that brings data, as the page made it once or more.
type asked struct {
	name   string // as in Records.Call
	data   browser.DataCall
	calls  []made // in order: the first one is as the page opened
	params []*param
	// What a person has to know of it, by the key of the guess and the place it is about.
	varies, kept, cursors, secrets []string
	doubts                         []doubt
	headers                        []string
	begin                          bool // only the beginning of the answer is known
}

type made struct {
	*pieces
	id     string
	answer []byte
}

type doubt struct {
	place string
	kind  browser.ParameterKind
	value string
}

// param is something that changes a call and that a tool can give.
type param struct {
	browser.Parameter
	keys       []string
	kind       browser.ParameterKind // words, page, choice or date
	number     bool                  // it is not a text, in a body
	base, step int                   // of a page
	layout     string                // of a date
	today      bool                  // what it takes when nobody gives a date
	options    []spec.Option
	codes      bool   // the values of the options are not the ones of the page
	given      string // what the read calls it
}

var standardHeader = regexp.MustCompile(`^(accept-encoding|cache-control|connection|content-length|cookie|dnt|host|if-.*|origin|pragma|priority|purpose|range|referer|sec-.*|te|upgrade-insecure-requests|user-agent|:.*)$`)

// take keeps a call with its rows, or tells why a definition cannot make it.
func (p *Page) take(d browser.DataCall, calls map[int]browser.Call) error {
	g := &asked{name: calledAt(calls[d.Order]), data: d}
	keep := map[string]bool{}
	for _, x := range d.Parameters {
		if x.Confirmed && x.Kind != browser.KindVaries && x.Kind != browser.KindCursor {
			keep[strings.Join(keysOfPlace(x.Place), "\x00")] = true
		}
	}
	once := func(list *[]string, s string) {
		if !slices.Contains(*list, s) {
			*list = append(*list, s)
		}
	}
	example := calls[d.Order]
	for _, n := range d.Orders {
		c, ok := calls[n]
		if !ok {
			continue
		}
		u, err := url.Parse(c.URL)
		if err != nil || mapping.OwnAddress(spec.BareDomain(p.at.Hostname()), "https://"+u.Host+"/") != nil {
			return errors.New("it goes to another site, and a definition only asks its own. What the page gets from there can be listened to with request.watch")
		}
		r, err := piecesOf(c.Method, c.URL, c.Body)
		if err != nil {
			return err
		}
		leave := func(kind browser.ParameterKind, list *[]string) {
			for _, x := range d.Parameters {
				keys := keysOfPlace(x.Place)
				if _, there := r.get(keys); !there || x.Kind != kind {
					continue
				}
				if r.drop(keys) {
					once(list, shownPlace(keys))
				} else {
					once(&g.kept, shownPlace(keys))
				}
			}
		}
		leave(browser.KindCursor, &g.cursors) // what it is called can be next_token
		for _, keys := range r.secrets(keep) {
			v, _ := r.get(keys)
			if s, _ := v.(string); keys[0] == "path" && signed.MatchString(s) {
				return errors.New("its address has a token of that visit")
			}
			if r.drop(keys) {
				once(&g.secrets, shownPlace(keys))
			} else {
				once(&g.kept, shownPlace(keys))
			}
		}
		leave(browser.KindVaries, &g.varies)
		for _, name := range c.Withheld {
			if !standardHeader.MatchString(name) {
				once(&g.headers, spec.CleanLine(name))
			}
		}
		if c.Headers["x-requested-with"] != "" {
			once(&g.headers, "x-requested-with")
		}
		one := made{pieces: r, id: r.key()}
		if one.answer = []byte(strings.TrimSpace(strings.TrimPrefix(c.Sample, "\ufeff"))); !c.Whole && len(one.answer) > 0 && (one.answer[0] == '{' || one.answer[0] == '[') {
			one.answer = closed(one.answer, len(d.Path)+1)
		}
		if n == d.Order {
			g.begin = !c.Whole
			example.Sample = string(one.answer)
		}
		g.calls = append(g.calls, one)
	}
	if len(g.calls) == 0 || example.Sample == "" {
		return errors.New("its answer was not kept")
	}
	if c := example.Sample[0]; c != '{' && c != '[' && c != '<' {
		return errors.New("its answer is not plain JSON, so it cannot be read")
	}
	g.understand()

	before := len(p.Found)
	p.read([]byte(example.Sample))
	found := slices.Clone(p.Found[before:])
	if example.Sample[0] != '<' { // it is known which of its rows the page shows
		if at := slices.DeleteFunc(slices.Clone(found), func(r Records) bool { return !slices.Equal(r.path, d.Path) }); len(at) > 0 {
			found = at
		}
	}
	for i := range found {
		found[i].call, found[i].Call = g, g.name
	}
	if p.Found = append(p.Found[:before], found...); len(found) == 0 {
		return errors.New("it brings no list of rows that a definition can read")
	}
	p.calls = append(p.calls, g)
	return nil
}

// closed ends a JSON that was cut, without the row that is not whole. deep is how many lists and objects are open where the
// rows are.
func closed(raw []byte, deep int) []byte {
	var open, then []byte
	text, skip, at, level := false, false, -1, 0
	for i, c := range raw {
		switch {
		case skip:
			skip = false
		case text:
			skip, text = c == '\\', c != '"'
		case c == '"':
			text = true
		case c == '{':
			open = append(open, '}')
		case c == '[':
			open = append(open, ']')
		case (c == '}' || c == ']') && len(open) > 0:
			open = open[:len(open)-1]
		case c == ',' && (len(open) == deep || level != deep):
			at, level, then = i, len(open), slices.Clone(open)
		}
	}
	if at < 0 {
		return raw
	}
	slices.Reverse(then)
	return append(slices.Clone(raw[:at]), then...)
}

// understand leaves the parameters of a call ready to be given by a tool.
func (g *asked) understand() {
	first := g.calls[0]
	var chosen *param
	for _, x := range g.data.Parameters {
		p := &param{Parameter: x, keys: keysOfPlace(x.Place), kind: x.Kind}
		if p.kind == browser.KindOffset {
			p.kind = browser.KindPage
		}
		if x.Kind == browser.KindVaries || x.Kind == browser.KindCursor || slices.Contains(g.secrets, shownPlace(p.keys)) {
			continue
		}
		for _, c := range g.calls {
			if v, ok := c.get(p.keys); ok && v != nil {
				_, p.number = v.(float64)
			}
		}
		v, _ := first.get(p.keys)
		was, _ := p.inside(v)
		ready := x.Confirmed
		switch p.kind {
		case browser.KindPage:
			if n, err := strconv.Atoi(was); err == nil {
				p.base = n
			} else if n, err := strconv.Atoi(p.Values[0]); err == nil {
				p.base = n - x.Step
			}
			p.step = x.Step
			ready = ready && x.Step > 0 && p.Written == ""
		case browser.KindDate:
			p.layout = layoutOf(p.Values)
			p.today = was != ""
			ready = ready && p.layout != ""
		case browser.KindChoice:
			p.choose(was)
			switch {
			case !ready:
			case chosen == nil:
				chosen = p
			case chosen.Label != p.Label || !reflect.DeepEqual(chosen.Options, p.Options) || !slices.Equal(chosen.Values, p.Values):
				ready = false // the tools have one choice
			}
		}
		if ready {
			g.params = append(g.params, p)
			continue
		}
		g.doubts = append(g.doubts, doubt{shownPlace(p.keys), p.kind, shownValue(v)})
	}
}

func shownValue(v any) string {
	if s := spec.Truncate(spec.CleanLine(mapping.Text(v)), 60); s != "" {
		return s
	}
	return "-"
}

// inside is the part of a value that changes. It is false when the value is written in another way.
func (p *param) inside(v any) (string, bool) {
	s := mapping.Text(v)
	start, end, some := strings.Cut(p.Written, "{}")
	if !some || s == "" {
		return s, true
	}
	if len(s) < len(start)+len(end) || !strings.HasPrefix(s, start) || !strings.HasSuffix(s, end) {
		return "", false
	}
	return s[len(start) : len(s)-len(end)], true
}

// choose finds how the call writes what the list of the page has: by its value, by its name or by its name in an address.
func (p *param) choose(was string) {
	ways := []func(browser.Option) string{func(o browser.Option) string { return o.Value }, func(o browser.Option) string { return o.Label },
		func(o browser.Option) string { return script.Slug(o.Label) }}
	seen := slices.DeleteFunc(slices.Clone(p.Values), func(s string) bool { return s == "" })
	same := func(a, b string) bool { return spec.Fold(a) == spec.Fold(b) }
	add := func(value, label string) {
		if label = spec.CleanLine(label); label == "" {
			label = value
		}
		if value != "" && !slices.ContainsFunc(p.options, func(o spec.Option) bool { return o.Value == value }) {
			p.options = append(p.options, spec.Option{Value: value, Label: label})
		}
	}
	for _, way := range ways {
		if len(seen) == 0 || slices.ContainsFunc(seen, func(s string) bool {
			return !slices.ContainsFunc(p.Options, func(o browser.Option) bool { return same(way(o), s) })
		}) {
			continue
		}
		for _, o := range p.Options {
			value := way(o)
			if i := slices.IndexFunc(seen, func(s string) bool { return same(s, value) }); i >= 0 {
				value = seen[i]
			}
			add(value, o.Label)
		}
		break
	}
	if p.codes = len(p.options) == 0; p.codes {
		for _, s := range seen {
			add(s, s)
		}
	}
	add(was, was) // what it has when nothing was chosen
}

var layouts = []string{"2006-01-02", "20060102", "02/01/2006", "01/02/2006", "2/1/2006", "1/2/2006", "02-01-2006", "2006/01/02", "02.01.2006"}

// layoutOf tells how some dates are written. The ones that were tried are some days apart, which tells the day from the month.
func layoutOf(values []string) string {
	for _, l := range layouts {
		var last time.Time
		ok := len(values) > 1
		for _, v := range values {
			d, err := time.Parse(l, v)
			ok = ok && err == nil && (last.IsZero() || d.Sub(last).Abs() <= 4*24*time.Hour)
			last = d
		}
		if ok {
			return l
		}
	}
	return ""
}

// text is the expression with its value, which is a number for a page.
func (p *param) text() string {
	switch p.kind {
	case browser.KindPage:
		switch {
		case p.step == 1 && p.base == 1:
			return p.given
		case p.step == 1 && p.base == 0:
			return p.given + " - 1"
		case p.base == 0:
			return fmt.Sprintf("(%s - 1) * %d", p.given, p.step)
		}
		return fmt.Sprintf("%d + (%s - 1) * %d", p.base, p.given, p.step)
	case browser.KindDate:
		day := p.given
		if p.today {
			day = "(" + p.given + " == '' ? today : " + p.given + ")"
		}
		if p.layout == time.DateOnly {
			return day
		}
		var out []string
		for rest := p.layout; rest != ""; {
			for _, x := range [][2]string{{"2006", "split(%s, '-')[0]"}, {"01", "split(%s, '-')[1]"}, {"02", "split(%s, '-')[2]"}, {"1", "trimzero(split(%s, '-')[1])"}, {"2", "trimzero(split(%s, '-')[2])"}, {rest[:1], ""}} {
				if s, ok := strings.CutPrefix(rest, x[0]); ok {
					if rest = s; x[1] == "" {
						out = append(out, quote(x[0]))
					} else {
						out = append(out, fmt.Sprintf(x[1], day))
					}
					break
				}
			}
		}
		return strings.Join(out, " + ")
	}
	return p.given
}

// plain tells whether its expression gives nothing when nobody gives a value.
func (p *param) plain() bool {
	return p.kind == browser.KindWords || p.kind == browser.KindChoice || p.kind == browser.KindDate && p.layout == time.DateOnly
}

// empty is the condition of nobody giving it, and some the contrary.
func (p *param) empty() string { return nobody(p.kind, p.given) }

func (p *param) some() string {
	if p.kind == browser.KindPage {
		return p.given + " > 1"
	}
	return p.given + " != ''"
}

func nobody(kind browser.ParameterKind, given string) string {
	if kind == browser.KindPage {
		return given + " == 1"
	}
	return given + " == ''"
}

// more tells whether something that changes the call is not among what was already given.
func (g *asked) more(spent map[browser.ParameterKind]bool) bool {
	return slices.ContainsFunc(g.params, func(p *param) bool { return !spent[p.kind] })
}

// needed are the inputs that a tool cannot do without.
func needed(sets []spec.Toolset, tool string) map[string]bool {
	out := map[string]bool{}
	for _, s := range sets {
		for _, t := range s.Tools {
			for _, f := range t.Input {
				if t.Name == tool && f.Required {
					out[f.Name] = true
				}
			}
		}
	}
	return out
}

const mostAbsent = 2 // a read has up to 4 requests: with and without each one

// ask writes the requests of a read: the one of the page, with what changes it as something that the tool gives. What the
// page did not send until it was used makes another request, which goes only when it is given.
func (w writer) ask(h Hint, g *asked, x *proposal, read spec.Read, needs map[string]bool) (reads []spec.Read, ok bool) {
	first := g.calls[0].pieces
	inputs := map[string]spec.DefinitionInput{}
	place := map[string]string{"read": h.Read}
	say := func(key string, more ...string) {
		args := spec.Args{}
		for k, v := range place {
			args[k] = v
		}
		for i := 0; i < len(more); i += 2 {
			args[more[i]] = more[i+1]
		}
		x.guesses = append(x.guesses, w.guess(key, args))
	}
	var when []string
	var always, absent []hole
	var names []string // the inputs that are absent until they are given
	for _, one := range g.params {
		p := *one
		was, there := first.get(p.keys)
		if p.given = h.Gives[string(p.kind)]; p.given == "" {
			say("asked_unused", "place", shownPlace(p.keys), "value", shownValue(was))
			continue
		}
		o := hole{param: &p, was: was}
		had, _ := p.inside(was)
		switch {
		case needs[p.given]:
			o.always = true
		case had == "" && !there:
		case had == "":
		case p.kind == browser.KindWords:
			o.always = true
			when = append(when, p.some())
		default:
			o.always = true
		}
		in := inputs[p.given]
		switch p.kind {
		case browser.KindWords:
			in.Example = spec.Truncate(p.Values[0], 100)
		case browser.KindPage:
			in.Example = "2"
		case browser.KindDate:
			for _, v := range p.Values {
				if d, err := time.Parse(p.layout, v); err == nil {
					in.Example = d.Format(time.DateOnly)
				}
			}
			if p.today {
				say("asked_today", "input", p.given)
			}
		case browser.KindChoice:
			in.Options = p.options
			if i := slices.IndexFunc(p.options, func(o spec.Option) bool { return had != "" && spec.Fold(o.Value) == spec.Fold(had) }); i >= 0 {
				in.Default = p.options[i].Value
			}
			if p.codes {
				say("asked_codes", "input", p.given)
			} else if len(p.Options) >= 50 {
				say("asked_many", "input", p.given)
			}
		}
		inputs[p.given] = in
		say("asked_input", "input", p.given, "place", shownPlace(p.keys))
		x.used = append(x.used, &p)
		if there || o.always {
			always = append(always, o)
			continue
		}
		if !slices.Contains(names, p.given) {
			names = append(names, p.given)
		}
		absent = append(absent, o)
	}
	for _, kind := range []browser.ParameterKind{browser.KindWords, browser.KindPage, browser.KindChoice, browser.KindDate} {
		given := h.Gives[string(kind)]
		if given == "" || slices.ContainsFunc(x.used, func(p *param) bool { return p.given == given }) {
			continue
		}
		if needs[given] {
			return nil, false
		}
		when = append(when, nobody(kind, given)) // better no answer than one that takes no notice
	}
	if len(h.Gives) > 0 && len(x.used) == 0 {
		return nil, false
	}
	names = names[:min(len(names), mostAbsent)]
	for mask := range 1 << len(names) {
		r, conditions := first.clone(), slices.Clone(when)
		holes := slices.Clone(always)
		for _, o := range absent {
			i := slices.Index(names, o.given)
			if i < 0 {
				o.was = ""
				holes = append(holes, o)
				continue
			}
			some := mask&(1<<i) != 0
			if some {
				o.always = true
				holes = append(holes, o)
			}
			if c := map[bool]string{true: o.some(), false: o.empty()}[some]; !slices.Contains(conditions, c) {
				conditions = append(conditions, c)
			}
		}
		for _, o := range holes {
			if !r.set(o.keys, o) {
				return nil, false
			}
		}
		request, err := r.write()
		if err != nil {
			w.page.note(g.name + ": " + err.Error())
			return nil, false
		}
		one := read
		request.Format, request.Key = read.Request.Format, read.Request.Key
		one.Request, one.When = request, strings.Join(conditions, " && ")
		reads = append(reads, one)
	}
	for _, d := range g.doubts {
		say("asked_doubt", "place", d.place, "kind", string(d.kind), "value", d.value)
	}
	for key, list := range map[string][]string{"asked_varies": g.varies, "asked_cursor": g.cursors, "asked_secret": g.secrets, "asked_kept": g.kept, "asked_about": g.data.Doubts} {
		for _, s := range list {
			say(key, "place", s)
		}
	}
	if len(g.headers) > 0 {
		say("asked_headers", "names", strings.Join(g.headers, ", "))
	}
	if g.begin {
		say("asked_begin")
	}
	slices.Sort(x.guesses) // the same draft every time
	if len(inputs) > 0 {
		x.inputs = map[string]map[string]spec.DefinitionInput{h.Tool: inputs}
	}
	x.call = g
	return reads, true
}

func (p *Page) note(s string) {
	if !slices.Contains(p.Notes, s) {
		p.Notes = append(p.Notes, s)
	}
}

// inputs are what a tool has to be given to make one of the calls of the page.
func (g *asked) inputs(c made, used []*param, needs map[string]bool) (map[string]string, bool) {
	out := map[string]string{}
	for _, p := range used {
		v, _ := c.get(p.keys)
		s, ok := p.inside(v)
		if !ok {
			return nil, false
		}
		switch {
		case s == "":
		case p.kind == browser.KindPage:
			n, err := strconv.Atoi(s)
			if n -= p.base; err != nil || n < 0 || n%p.step != 0 {
				return nil, false
			}
			if s = strconv.Itoa(n/p.step + 1); s == "1" {
				s = ""
			}
		case p.kind == browser.KindDate:
			d, err := time.Parse(p.layout, s)
			if err != nil {
				return nil, false
			}
			s = d.Format(time.DateOnly)
		case p.kind == browser.KindChoice:
			i := slices.IndexFunc(p.options, func(o spec.Option) bool { return spec.Fold(o.Value) == spec.Fold(s) })
			if i < 0 {
				return nil, false
			}
			s = p.options[i].Value
		}
		if old, had := out[p.given]; had && old != s || strings.ContainsAny(s, "{}") {
			return nil, false
		}
		out[p.given] = s
	}
	for k, v := range out {
		if v == "" {
			if needs[k] {
				return nil, false
			}
			delete(out, k)
		}
	}
	return out, true
}

// prove looks for a call of the page that the draft makes again just as it was, and reads its answer. When what the tool has no
// place for had changed in all of them, one that only differs in that is enough, and a guess says so.
func (w writer) prove(e Engine, tools *mapping.Tools, h Hint, d spec.Definition, x *proposal, needs map[string]bool) error {
	failed := errors.New("no call of the page can be made with the inputs of " + h.Tool)
	only := []*asked{x.call}
	given := func(in map[string]string) spec.Definition {
		out := d
		if out.Tries = nil; len(in) > 0 {
			out.Tries = map[string][]map[string]string{h.Tool: {in}}
		}
		return out
	}
	for _, loose := range []bool{false, true} {
		for _, c := range x.call.calls {
			in, ok := x.call.inputs(c, x.used, needs)
			if !ok {
				continue
			}
			one := given(in)
			if _, err := w.page.try(e, tools, one, &replay{calls: only, loose: loose}); err != nil {
				failed = err
				continue
			}
			if x.tries = one.Tries; loose {
				x.guesses = append(x.guesses, w.guess("asked_apart", spec.Args{"read": h.Read}))
			}
			for _, p := range x.used {
				if p.kind == browser.KindDate && in[p.given] != "" {
					x.guesses = append(x.guesses, w.guess("asked_trial", spec.Args{"tool": h.Tool, "input": p.given, "example": "{today}"}))
				}
			}
			all, other := 0, 0
			for _, c := range x.call.calls {
				if c.answer == nil || !x.call.asOpened(c, x.used) {
					continue
				}
				in, ok := x.call.inputs(c, x.used, nil)
				if ok && slices.ContainsFunc(x.used, func(p *param) bool { return needs[p.given] && in[p.given] == "" }) {
					continue // the tool is not for that one
				}
				all++
				again := &replay{calls: only}
				if ok {
					_, _ = w.page.try(e, tools, given(in), again)
				}
				if !again.met[c.id] {
					other++
				}
			}
			if other > 0 {
				x.guesses = append(x.guesses, w.guess("asked_differs", spec.Args{"read": h.Read, "n": other, "all": all}))
			}
			return nil
		}
	}
	return failed
}

// asOpened tells whether what the tool has no place for is in a call as it was when the page opened.
func (g *asked) asOpened(c made, used []*param) bool {
	for _, p := range g.params {
		if slices.ContainsFunc(used, func(u *param) bool { return slices.Equal(u.keys, p.keys) }) {
			continue
		}
		now, _ := c.get(p.keys)
		was, _ := g.calls[0].get(p.keys)
		if mapping.Text(now) != mapping.Text(was) {
			return false
		}
	}
	return true
}

// replay is a World with only the calls that the page made.
type replay struct {
	calls []*asked
	loose bool
	met   map[string]bool // the ones that were asked again just as they were
}

func (w *replay) Ask(_ context.Context, r mapping.Request) ([]byte, error) {
	method := "GET"
	if r.Body != nil {
		method = "POST"
	}
	q, err := piecesOf(method, r.URL, string(r.Body))
	if err != nil || r.Own || r.Method != "" {
		return nil, spec.ErrNotFound
	}
	id := q.key()
	for _, g := range w.calls {
		for _, c := range g.calls {
			if c.id == id {
				if w.met == nil {
					w.met = map[string]bool{}
				}
				if w.met[id] = true; len(c.answer) > 0 {
					return c.answer, nil
				}
			}
		}
	}
	if !w.loose {
		return nil, spec.ErrNotFound
	}
	for _, g := range w.calls {
		for _, c := range g.calls {
			as := c.clone()
			for _, p := range g.params {
				was, had := g.calls[0].get(p.keys)
				if now, has := q.get(p.keys); had != has || !reflect.DeepEqual(now, was) {
					continue
				}
				if had {
					as.set(p.keys, was)
				} else {
					as.drop(p.keys)
				}
			}
			if as.key() == id && len(c.answer) > 0 {
				return c.answer, nil
			}
		}
	}
	return nil, spec.ErrNotFound
}

func (*replay) Watch(context.Context, spec.PageWatch, time.Duration) ([]spec.PageAnswer, error) {
	return nil, spec.ErrPageUnreadable
}
