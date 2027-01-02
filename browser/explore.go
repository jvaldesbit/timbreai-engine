package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/jvaldesbit/timbreai-engine/internal/words"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	ExploreTime = 100 * time.Second // the most that an exploration lasts

	mostTries   = 10               // things done in a page, all in all
	mostChoices = 2                // lists to choose from that are tried
	mostOptions = 50               // of one of them that are told
	tryTime     = 8 * time.Second  // for what was asked by one of them
	triesTime   = 50 * time.Second // after it, nothing else is tried
	mostSpots   = 300              // places of a call that are compared
)

// Exploration is what a page asks for, which of it brings the data that a visitor sees, and what changes it.
type Exploration struct {
	Recording Recording  `json:"recording"`
	Verdicts  []Verdict  `json:"verdicts"` // one for each call, in the same order
	Data      []DataCall `json:"data"`     // the calls worth reading, without repeating the ones that only differ in a parameter
	Trials    []Trial    `json:"trials"`   // what was done in the page
	// Held are the requests that the page wanted to make during the trials and were not let out, because they could be
	// something else than a read.
	Held int `json:"held,omitempty"`
	// Cut is that there was no time for everything.
	Cut bool `json:"cut,omitempty"`
}

// Trial is one thing that was done in the page, as a visitor could, and the calls for data that came of it.
type Trial struct {
	Did   string `json:"did"`
	Calls []int  `json:"calls,omitempty"` // their order
}

// DataCall is one call that brings data, asked for once or more with other values.
type DataCall struct {
	Order      int         `json:"order"`          // the call to take as the example: the first whose records were seen
	Orders     []int       `json:"orders"`         // all of them
	Path       []string    `json:"path,omitempty"` // as in Verdict
	Parameters []Parameter `json:"parameters"`     // what changes it
	Doubts     []string    `json:"doubts,omitempty"`
}

// ParameterKind is what a parameter is for.
type ParameterKind string

const (
	KindWords  ParameterKind = "words"  // of a search
	KindPage   ParameterKind = "page"   // the number of a page
	KindOffset ParameterKind = "offset" // how many records go before the ones of a page
	KindCursor ParameterKind = "cursor" // where the next page starts, as the answer before said it
	KindChoice ParameterKind = "choice" // one of a list: a city, a category, an order
	KindDate   ParameterKind = "date"
	KindVaries ParameterKind = "varies" // it changed, and not for what was done: a clock, a token, or a choice of the page
)

// Parameter is a part of a call that changes what it brings.
type Parameter struct {
	Kind  ParameterKind `json:"kind"`
	Place Place         `json:"place"`
	// Written is how the value goes in its place, with {} where it is. It is empty when the value is all there is.
	Written string   `json:"written,omitempty"`
	Values  []string `json:"values"` // the ones seen, in order
	Orders  []int    `json:"orders"` // a call with each of them
	// Confirmed is that two values were seen and each one brought other records. Without it, Note says what is missing.
	Confirmed bool   `json:"confirmed"`
	Note      string `json:"note,omitempty"`

	Step    int      `json:"step,omitempty"`    // what a page or an offset grows by
	Label   string   `json:"label,omitempty"`   // what the page calls a choice or a date
	Options []Option `json:"options,omitempty"` // of a choice, as the page has them
}

// Place is where a parameter goes in a call.
type Place struct {
	In   string `json:"in"`   // path, query or body
	Name string `json:"name"` // in a path, which of its parts, from 1; in a query or a form, the name. Empty in a body of JSON
	// Path is where it is inside a value of JSON: names, and the positions of a list.
	Path []string `json:"path,omitempty"`
}

func (p Place) key() string { return p.In + "\x00" + p.Name + "\x00" + strings.Join(p.Path, "\x00") }

// Option is one value of a list to choose from.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Explore opens a public page as any visitor, tells which of its calls bring the data that is seen, and finds what changes
// them by using the page: it goes to the next page, chooses in its lists, changes its dates and writes in its search box, a few
// times and with a pause after each one.
//
// It makes no call of its own. During the trials it lets out only what reads: GET, and a POST that the page already used to
// bring data or that carries the words of the search to the same site. It signs in nowhere. When a call for data is answered
// with 401, 403 or 429 it stops there: the error is ErrRefused, and comes with what was found until then.
func (l Learner) Explore(ctx context.Context, path, at string, more ...chromedp.ExecAllocatorOption) (Exploration, error) {
	l.life = ExploreTime
	x := &explorer{words: l.words(), language: l.Settings.Filled().Language, site: at, denied: map[string]bool{}}
	rec, err := l.Record(ctx, path, at, func(p *Page, r *Recorder) error {
		x.page, x.rec = p, r
		err := x.run(ctx)
		if err != nil && p.tab.Err() != nil && ctx.Err() == nil { // the time of the page is over, and what was found is good
			x.cut, err = true, nil
		}
		return err
	}, more...)
	return x.result(rec), err
}

type explorer struct {
	page     *Page
	rec      *Recorder
	words    *spec.Vocabulary
	language string
	site     string

	verdicts []Verdict
	groups   []*group
	trials   []Trial
	tries    int
	paged    int             // how many groups there were when it looked for a next page
	last     int             // the order of the last call that was looked at
	denied   map[string]bool // what asked who the visitor is and got a 401 when the page opened
	cut      bool

	mu    sync.Mutex // for what the guard reads
	doing *act
	reads map[string]bool // the requests that brought data
	hosts map[string]bool // where they went
	held  int
}

// group are the calls that only differ in the values of their parameters.
type group struct {
	calls []Call
	first Verdict // of the first one whose records were seen
	found []*finding
}

// finding is a parameter with what is needed to confirm it.
type finding struct {
	Parameter
	control string
	brought []string // the records that each value brought
}

// act is one thing done in the page.
type act struct {
	kind    ParameterKind // page stands for page, offset and cursor
	did     string
	control string
	label   string
	options []Option
	values  []string // the ways to write what was given to the page
}

func (x *explorer) run(ctx context.Context) error {
	begin := time.Now()
	if err := x.wait(ctx, true); err != nil {
		return err
	}
	if _, err := x.look(nil); err != nil {
		return err
	}
	if len(x.groups) == 0 && len(x.denied) > 0 {
		return refused(401) // its data is for who signs in
	}
	if err := x.guard(); err != nil {
		return err
	}
	more := func() bool {
		late := time.Since(begin) > triesTime
		x.cut = x.cut || late
		return !late && x.tries < mostTries
	}
	for _, step := range []func(context.Context, func() bool) error{x.pages, x.choices, x.dates, x.search, x.pages} {
		if err := step(ctx, more); err != nil {
			return err
		}
	}
	return nil
}

// --- what was asked ---

// refusal is ErrRefused when a call for data got a no. Many pages ask who the visitor is when they open and get a 401: that is
// not about the data, unless there is nothing else.
func (x *explorer) refusal(opening bool) error {
	page, _ := url.Parse(x.site)
	for _, c := range x.rec.Recording().Calls {
		err := refused(int64(c.Status))
		if c.Order <= x.last || err == nil || c.Frame {
			continue
		}
		u, bad := url.Parse(c.URL)
		if bad != nil {
			continue
		}
		x.mu.Lock()
		ours := x.hosts[u.Host] || spec.OwnHost(page.Hostname(), u.Hostname())
		x.mu.Unlock()
		if !ours {
			continue
		}
		if at := c.Method + " " + u.Host + u.Path; c.Status == 401 && (opening || x.denied[at]) {
			x.denied[at] = true
			continue
		}
		return err
	}
	return nil
}

// wait gives some more time to the calls that are on their way, in a page that is never quiet or in a slow site: what they
// bring cannot be judged before.
func (x *explorer) wait(ctx context.Context, opening bool) error {
	for end := time.Now().Add(tryTime); ; {
		if err := x.refusal(opening); err != nil {
			return err
		}
		if !x.rec.pending(x.last) || time.Now().After(end) {
			return ctx.Err()
		}
		if err := chromedp.Do(x.page.tab, chromedp.Sleep(100*time.Millisecond)); err != nil {
			return err
		}
	}
}

// look judges what the page asked for since the last time, and compares it with what it had asked before. It tells how many
// calls for data there were.
func (x *explorer) look(a *act) (int, error) {
	rec := x.rec.Recording()
	rec.Calls = slices.DeleteFunc(rec.Calls, func(c Call) bool { return c.Order <= x.last })
	sight, err := x.page.Sight()
	if err != nil { // the page was moving
		if err = chromedp.Do(x.page.tab, chromedp.Sleep(500*time.Millisecond)); err == nil {
			sight, err = x.page.Sight()
		}
	}
	if err != nil {
		return 0, err
	}
	list, orders := rec.Judge(sight), []int{}
	for i, c := range rec.Calls {
		x.last = max(x.last, c.Order)
		v := &list[i]
		g := x.groupOf(c, a)
		if g != nil && !v.Data && c.Status >= 200 && c.Status <= 299 && !c.Redirected {
			v.Data, v.Reason = true, ""
			v.Why = fmt.Sprintf("it asks the same as call %d, with other values", g.calls[0].Order)
		}
		if !v.Data {
			continue
		}
		if g == nil {
			g = &group{first: *v}
			x.groups = append(x.groups, g)
		} else if g.first.Seen == 0 && v.Seen > 0 {
			g.first = *v
		}
		x.compare(g, c, a)
		orders = append(orders, c.Order)
		if u, err := url.Parse(c.URL); err == nil {
			x.mu.Lock()
			if x.reads == nil {
				x.reads, x.hosts = map[string]bool{}, map[string]bool{}
			}
			x.reads[endpoint(c)+u.Path], x.hosts[u.Host] = true, true
			x.mu.Unlock()
		}
	}
	x.verdicts = append(x.verdicts, list...)
	if a != nil {
		x.trials = append(x.trials, Trial{Did: a.did, Calls: orders})
	}
	return len(orders), nil
}

var (
	operation = regexp.MustCompile(`"operationName"\s*:\s*"([^"]+)"`)
	firstRead = regexp.MustCompile(`"query"\s*:\s*"[^{]*\{(?:\\[nrt]|\s)*(\w+)`)
	writes    = regexp.MustCompile(`(?:^|[^A-Za-z]|\\[nrt])mutation\b(?:\\[nrt]|\s)*\w*(?:\\[nrt]|\s)*[({]`)
)

// endpoint is what a call asks, without its path and its values. Many reads can share an address, and then a name in what
// they send tells them apart.
func endpoint(c Call) string {
	u, err := url.Parse(c.URL)
	if err != nil {
		return c.URL
	}
	op := u.Query().Get("operationName")
	for _, re := range []*regexp.Regexp{operation, firstRead} {
		if m := re.FindStringSubmatch(c.Body); op == "" && m != nil {
			op = m[1]
		}
	}
	return c.Method + " " + u.Host + " " + op + " "
}

func pathOf(c Call) []string {
	u, err := url.Parse(c.URL)
	if err != nil {
		return nil
	}
	out := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
	for i, s := range out {
		if t, err := url.PathUnescape(s); err == nil {
			out[i] = t
		}
	}
	return out
}

// groupOf finds the calls that ask the same. A path can change too, if it is in what the page was just given.
func (x *explorer) groupOf(c Call, a *act) *group {
	at, path := endpoint(c), pathOf(c)
	var near *group
	for _, g := range x.groups {
		if endpoint(g.calls[0]) != at {
			continue
		}
		for _, old := range slices.Backward(g.calls) {
			was := pathOf(old)
			if slices.Equal(was, path) {
				return g
			}
			if a == nil || near != nil || len(was) != len(path) {
				continue
			}
			all := true
			for i := range path {
				if path[i] != was[i] {
					_, _, _, ok := a.explains(was[i], path[i], true, "", 0)
					all = all && ok
				}
			}
			if all {
				near = g
			}
		}
	}
	return near
}

type spot struct {
	Place
	value string
}

// spots are all the values that a call carries, each one in its place.
func spots(c Call) (out []spot) {
	add := func(p Place, v string) {
		if len(out) < mostSpots {
			out = append(out, spot{p, v})
		}
	}
	var open func(p Place, v any)
	open = func(p Place, v any) {
		into := func(name string) Place { return Place{p.In, p.Name, append(slices.Clone(p.Path), name)} }
		switch t := v.(type) {
		case map[string]any:
			for _, k := range sortedKeys(t) {
				open(into(k), t[k])
			}
		case []any:
			for i, e := range t {
				open(into(strconv.Itoa(i)), e)
			}
		case nil:
			add(p, "")
		default:
			add(p, fmt.Sprint(t))
		}
	}
	text := func(p Place, v string) {
		if s := strings.TrimSpace(v); strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
			d := json.NewDecoder(strings.NewReader(s))
			d.UseNumber()
			var doc any
			if d.Decode(&doc) == nil {
				open(p, doc)
				return
			}
		}
		add(p, v)
	}
	form := func(in, raw string) {
		q, _ := url.ParseQuery(raw) // what can be read of it
		for _, k := range sortedKeys(q) {
			for i, v := range q[k] {
				p := Place{In: in, Name: k}
				if len(q[k]) > 1 {
					p.Path = []string{strconv.Itoa(i)}
				}
				text(p, v)
			}
		}
	}
	for i, s := range pathOf(c) {
		add(Place{In: "path", Name: strconv.Itoa(i + 1)}, s)
	}
	if u, err := url.Parse(c.URL); err == nil {
		form("query", u.RawQuery)
	}
	switch body := strings.TrimSpace(c.Body); {
	case body == "" || strings.Contains(c.Headers["content-type"], "multipart"):
	case body[0] == '{' || body[0] == '[':
		text(Place{In: "body"}, body)
	case strings.Contains(body, "="):
		form("body", body)
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// compare finds what a call has that the one before it did not.
func (x *explorer) compare(g *group, c Call, a *act) {
	var before *Call
	old := map[string]string{}
	if len(g.calls) > 0 {
		before = &g.calls[len(g.calls)-1]
		for _, s := range spots(*before) {
			old[s.key()] = s.value
		}
	}
	g.calls = append(g.calls, c)
	type change struct {
		spot
		was string
	}
	rest := []change{}
	explained := false
	for _, s := range spots(c) {
		was, had := old[s.key()]
		if s.value == was && before != nil {
			continue
		}
		if a == nil {
			if before != nil {
				rest = append(rest, change{s, was})
			}
			continue
		}
		sample, rows := "", 0
		if before != nil {
			sample, rows = before.Sample, g.first.Rows
		}
		kind, value, written, ok := a.explains(was, s.value, before != nil, sample, rows)
		if !ok {
			if before != nil {
				rest = append(rest, change{s, was})
			}
			continue
		}
		explained = true
		g.note(a, kind, s.Place, written, value, c)
		if first := inside(was, written); had && first != "" && a.kind != KindWords {
			g.noteFirst(kind, s.Place, first, *before)
		}
	}
	// A list can send a code that the page does not show. When only one thing changed, it was for that.
	if a != nil && a.kind == KindChoice && !explained && len(rest) == 1 && g.at(rest[0].Place) == nil && !clock(rest[0].value) {
		r := rest[0]
		g.note(a, KindChoice, r.Place, "", r.value, c)
		if r.was != "" {
			g.noteFirst(KindChoice, r.Place, r.was, *before)
		}
		return
	}
	for _, r := range rest {
		if f := g.at(r.Place); f == nil || f.Kind == KindVaries { // a page goes back to 1 when something else is chosen
			g.note(&act{kind: KindVaries}, KindVaries, r.Place, "", r.value, c)
			if r.was != "" {
				g.noteFirst(KindVaries, r.Place, r.was, *before)
			}
		}
	}
}

func (g *group) at(p Place) *finding {
	for _, f := range g.found {
		if f.Place.key() == p.key() {
			return f
		}
	}
	return nil
}

func (g *group) note(a *act, kind ParameterKind, p Place, written, value string, c Call) {
	f := g.at(p)
	if f != nil && f.Kind == KindVaries && kind != KindVaries {
		f.Kind, f.Values, f.Orders, f.brought = kind, nil, nil, nil // now it is known what for
	}
	if f == nil {
		f = &finding{Parameter: Parameter{Kind: kind, Place: p}}
		g.found = append(g.found, f)
	}
	if len(f.Values) == 0 {
		f.control, f.Written, f.Label, f.Options = a.control, written, a.label, a.options
	}
	if f.Kind != kind || slices.Contains(f.Values, value) || len(f.Values) >= mostTries {
		return
	}
	f.Values, f.Orders, f.brought = append(f.Values, value), append(f.Orders, c.Order), append(f.brought, g.brought(c))
}

// noteFirst adds the value that was there before anything was done.
func (g *group) noteFirst(kind ParameterKind, p Place, value string, c Call) {
	if f := g.at(p); f.Kind == kind && len(f.Values) == 1 && f.Values[0] != value {
		f.Values, f.Orders = append([]string{value}, f.Values...), append([]int{c.Order}, f.Orders...)
		f.brought = append([]string{g.brought(c)}, f.brought...)
	}
}

// nothing is what an answer without records brought. One that was not read is empty.
const nothing = "read"

// brought are the records of an answer, to compare them with the ones of another. What an answer says of what it was asked is
// not one of them.
func (g *group) brought(c Call) string {
	if c.Sample == "" {
		return ""
	}
	a, out := answerOf(c), []string{nothing}
	for _, r := range a.all {
		if slices.Equal(r.path, g.first.Path) {
			for _, x := range r.rows {
				out = append(out, x.values...)
			}
		}
	}
	if len(a.all) == 0 {
		out = append(out, a.texts...)
	}
	return strings.Join(out, "\n")
}

func (f *finding) confirmed() (bool, string) {
	if f.Kind == KindVaries {
		return false, "it changed without anything that explains it"
	}
	if len(f.Values) < 2 {
		return false, "only one value of it was seen"
	}
	read := slices.DeleteFunc(slices.Clone(f.brought), func(s string) bool { return s == "" })
	if len(read) < 2 {
		return false, "the answers could not be read to compare them"
	}
	if len(distinct(read)) < 2 {
		return false, "every value brought the same"
	}
	return true, ""
}

// settled tells whether what a control of the page changes is confirmed.
func (x *explorer) settled(control string, from int) bool {
	for _, g := range x.groups[from:] {
		for _, f := range g.found {
			if ok, _ := f.confirmed(); ok && f.control == control {
				return true
			}
		}
	}
	return false
}

// inside is the value in a text that is written in a way, or nothing when it is written in another.
func inside(s, written string) string {
	if written == "" {
		return s
	}
	start, end, _ := strings.Cut(written, "{}")
	if len(s) < len(start)+len(end) || !strings.HasPrefix(s, start) || !strings.HasSuffix(s, end) {
		return ""
	}
	return s[len(start) : len(s)-len(end)]
}

// clock tells whether a value looks like the time of the call, and not like something chosen.
func clock(v string) bool {
	n, err := strconv.ParseInt(v, 10, 64)
	return err == nil && n > 1e9
}

// explains tells whether a value is there for what was done, which part of it is, and how it is written when it is not all of
// it. Of the call before it takes the value it had, its answer and how many records it brought.
func (a *act) explains(was, now string, before bool, sample string, rows int) (kind ParameterKind, value, written string, ok bool) {
	if now == "" {
		return
	}
	if a.kind == KindPage {
		if before { // without one there is nothing to compare with
			kind = paging(was, now, sample, rows)
		}
		return kind, now, "", kind != ""
	}
	if slices.ContainsFunc(a.values, func(v string) bool { return v != "" && spec.Fold(now) == spec.Fold(v) }) {
		return a.kind, now, "", true
	}
	for _, v := range a.values { // a part of a longer value: city:bogota, or a date with its time
		if a.kind == KindChoice && utf8.RuneCountInString(v) < 4 {
			continue
		}
		if at := regexp.MustCompile("(?i)" + regexp.QuoteMeta(v)).FindStringIndex(now); at != nil {
			return a.kind, now[at[0]:at[1]], now[:at[0]] + "{}" + now[at[1]:], true
		}
	}
	return
}

// paging tells what goes to the next page in a value that changed, if it does.
func paging(was, now, sample string, rows int) ParameterKind {
	n, err := strconv.Atoi(now)
	old, bad := strconv.Atoi(was)
	said := len(now) >= 4 && (strings.Contains(sample, now) || strings.Contains(sample, strings.ReplaceAll(now, "/", `\/`)))
	if err == nil && !clock(now) {
		switch {
		case bad == nil && n == old+1, was == "" && (n == 2 || n == 1):
			return KindPage
		case bad == nil && n > old && (n-old == rows || !said && n-old <= 1000), was == "" && n == rows:
			return KindOffset
		}
	}
	if said {
		return KindCursor
	}
	return ""
}

// --- what is done in the page ---

// try does one thing in the page and looks at what came of it.
func (x *explorer) try(ctx context.Context, a act, do func() (bool, error)) (did bool, calls int, err error) {
	x.mu.Lock()
	x.doing = &a
	x.mu.Unlock()
	if did, err = do(); err != nil || !did {
		return did, 0, err
	}
	x.tries++
	err = x.rec.settle(ctx, tryTime, func() error { return x.refusal(false) })
	if err == nil {
		err = x.wait(ctx, false)
	}
	if err != nil {
		_, _ = x.look(&a) // what was asked until then is also told
		return true, 0, err
	}
	if calls, err = x.look(&a); err != nil {
		return true, 0, err
	}
	return true, calls, nil
}

func script[T any](x *explorer, code string, args any) (T, error) {
	raw, err := json.Marshal(args)
	if err != nil {
		var none T
		return none, err
	}
	return chromedp.Run(x.page.tab, chromedp.Evaluate[T]("("+code+")("+string(raw)+")"))
}

const nextControl = "next page"

// pages goes to the next page, and once more when one time is not enough to compare. The second time it is called, it does so
// only when a search brought calls that were not there.
func (x *explorer) pages(ctx context.Context, more func() bool) error {
	from := x.paged
	x.paged = len(x.groups)
	for n := 2; n <= 3 && from < len(x.groups) && more() && !x.settled(nextControl, from); n++ {
		how := ""
		a := act{kind: KindPage, control: nextControl, did: "went to the next page"}
		did, calls, err := x.try(ctx, a, func() (ok bool, err error) {
			how, err = script[string](x, nextPage(x.words), n)
			return how != "", err
		})
		if err != nil {
			return err
		}
		if did && calls > 0 {
			continue
		}
		if did {
			return nil
		}
		a.did = "went down to the end of the page"
		if did, calls, err = x.try(ctx, a, func() (bool, error) { return script[bool](x, goDown, nil) }); err != nil || !did || calls == 0 {
			return err
		}
	}
	return nil
}

// chooser is a list to choose from, or a date, as the page has it.
type chooser struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Label   string   `json:"label"`
	Current string   `json:"current"`
	Least   string   `json:"least"`
	Most    string   `json:"most"`
	Options []Option `json:"options"`
}

func (x *explorer) choosers(date bool) ([]chooser, error) {
	list, err := script[[]chooser](x, readChoosers, date)
	return slices.DeleteFunc(list, func(c chooser) bool {
		said := c.Label + " " + c.Name
		return x.words.Sensitive(said) || x.words.Consent(said) || x.words.Trap(said)
	}), err
}

func (x *explorer) set(ctx context.Context, a act, c chooser, value string) error {
	with := map[string]any{"key": c.Key, "value": value}
	did, calls, err := x.try(ctx, a, func() (bool, error) { return script[bool](x, choose, with) })
	if err != nil || !did || calls > 0 {
		return err
	}
	// Some pages wait for the button of their form.
	a.did += ", and pressed the button of its form"
	_, _, err = x.try(ctx, a, func() (bool, error) { return script[bool](x, submitChoice, with) })
	return err
}

func (x *explorer) choices(ctx context.Context, more func() bool) error {
	list, err := x.choosers(false)
	if err != nil {
		return err
	}
	for _, c := range list[:min(len(list), mostChoices)] {
		tried := 0
		for _, o := range c.Options {
			if o.Value == c.Current {
				continue
			}
			if tried == 2 || !more() || x.settled(c.Key, 0) {
				break
			}
			tried++
			a := act{kind: KindChoice, control: c.Key, label: c.Label, options: c.Options[:min(len(c.Options), mostOptions)], values: []string{o.Value, o.Label, words.Slug(o.Label)},
				did: fmt.Sprintf("chose %q in %q", o.Label, c.Label)}
			if err := x.set(ctx, a, c, o.Value); err != nil {
				return err
			}
		}
	}
	return nil
}

const day = "2006-01-02"

func (x *explorer) dates(ctx context.Context, more func() bool) error {
	list, err := x.choosers(true)
	if err != nil || len(list) == 0 {
		return err
	}
	c := list[0]
	from, err := time.Parse(day, c.Current)
	if err != nil {
		from = time.Now()
	}
	if least, err := time.Parse(day, c.Least); err == nil && from.Before(least) {
		from = least
	}
	for n := 1; n <= 2 && more() && !x.settled(c.Key, 0); n++ {
		d := from.AddDate(0, 0, n)
		if most, err := time.Parse(day, c.Most); err == nil && d.After(most) {
			if d = from.AddDate(0, 0, -n); d.Format(day) < c.Least {
				return nil
			}
		}
		values := []string{}
		for _, as := range []string{day, "20060102", "02/01/2006", "01/02/2006", "2/1/2006", "1/2/2006", "02-01-2006", "2006/01/02", "02.01.2006"} {
			values = append(values, d.Format(as))
		}
		a := act{kind: KindDate, control: c.Key, label: c.Label, values: values, did: fmt.Sprintf("put %s in %q", d.Format(day), c.Label)}
		if err := x.set(ctx, a, c, d.Format(day)); err != nil {
			return err
		}
	}
	return nil
}

const searchControl = "search box"

func (x *explorer) search(ctx context.Context, more func() bool) error {
	list, err := x.trialWords()
	if err != nil {
		return err
	}
	ask := func(w string) (bool, error) {
		a := act{kind: KindWords, control: searchControl, values: []string{w}, did: fmt.Sprintf("searched for %q", w)}
		did, _, err := x.try(ctx, a, func() (bool, error) { return x.write(w) })
		return did, err
	}
	for _, w := range list[:min(len(list), 3)] {
		if !more() || x.settled(searchControl, 0) {
			break
		}
		if did, err := ask(w); err != nil || !did {
			return err
		}
	}
	if w := x.worked(); w != "" && more() {
		_, err = ask(w)
	}
	return err
}

// worked is a word that brought records, when the last one brought none: without records there is no next page to go to.
func (x *explorer) worked() string {
	for _, g := range x.groups[x.paged:] {
		for _, f := range g.found {
			if n := len(f.brought) - 1; f.control == searchControl && f.brought[n] == nothing {
				if i := slices.IndexFunc(f.brought, func(s string) bool { return s != "" && s != nothing }); i >= 0 {
					return f.Values[i]
				}
			}
		}
	}
	return ""
}

// trialWords are things to search for: words of the records that the page showed, the least repeated first, so each one
// brings other records.
func (x *explorer) trialWords() ([]string, error) {
	u, err := url.Parse(x.site)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, g := range x.groups {
		list := pickWords(x.words, g.first.texts, 40, u.Hostname())
		slices.Reverse(list)
		out = append(out, list...)
	}
	if len(out) < 3 {
		links, err := chromedp.Run(x.page.tab, chromedp.Evaluate[[]string](siteWords))
		if err != nil {
			return nil, err
		}
		out = append(out, pickWords(x.words, links, 5, u.Hostname())...)
	}
	if len(out) < 3 {
		out = append(out, x.words.Trials(x.language)...)
	}
	// A word of plain letters is written the same in every encoding.
	plain := func(w string) bool { return !strings.ContainsFunc(w, func(r rune) bool { return r >= utf8.RuneSelf }) }
	slices.SortStableFunc(out, func(a, b string) int {
		switch {
		case plain(a) == plain(b):
			return 0
		case plain(a):
			return -1
		}
		return 1
	})
	return distinct(out), nil
}

// write puts a word in the search box, all at once, so a page that asks at each letter asks only once.
func (x *explorer) write(word string) (bool, error) {
	tab, find := x.page.tab, boxes(x.words)
	for try := 0; ; try++ {
		ok, err := chromedp.Run(tab, chromedp.Evaluate[bool](find))
		if ok && err == nil {
			break
		}
		if try == 5 {
			return false, tab.Err()
		}
		if err := chromedp.Do(tab, chromedp.Sleep(400*time.Millisecond)); err != nil {
			return false, err
		}
	}
	if _, err := chromedp.Call(tab, input.InsertText, input.InsertTextParams{Text: word}); err != nil {
		return false, err
	}
	if err := chromedp.Do(tab, chromedp.Sleep(400*time.Millisecond)); err != nil {
		return false, err
	}
	if typed, err := chromedp.Run(tab, chromedp.Evaluate[string](whatIsTyped)); err != nil || !strings.EqualFold(typed, word) {
		return err == nil && x.rec.since(x.last), nil // it may have gone to its results already
	}
	return true, chromedp.Do(tab, chromedp.KeyEvent(kb.Enter))
}

// --- what is let out ---

// guard stops, from here on, what could be something else than a read: a page decides what its buttons do.
func (x *explorer) guard() error {
	tab := x.page.tab
	err := chromedp.Listen(tab, func(ev any) {
		e, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		let := x.lets(e)
		go func() {
			if let {
				_, _ = chromedp.Call(tab, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: e.RequestID})
			} else {
				_, _ = chromedp.Call(tab, fetch.FailRequest, fetch.FailRequestParams{RequestID: e.RequestID, ErrorReason: network.ErrorReasonBlockedByClient})
			}
		}()
	})
	if err != nil {
		return err
	}
	// What a service worker asks for is not seen here.
	if _, err = chromedp.Call(tab, network.SetBypassServiceWorker, network.SetBypassServiceWorkerParams{Bypass: true}); err != nil {
		return err
	}
	_, err = chromedp.Call(tab, fetch.Enable, fetch.EnableParams{})
	return err
}

func (x *explorer) lets(e *fetch.EventRequestPaused) bool {
	c := Call{Method: e.Request.Method, URL: e.Request.URL}
	for _, p := range e.Request.PostDataEntries {
		c.Body += string(p.Bytes)
	}
	x.rec.mu.Lock()
	main := e.FrameID == x.rec.frame
	x.rec.mu.Unlock()
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.reading(c, e.ResourceType, main, e.Request.HasPostData) {
		return true
	}
	x.held++
	return false
}

// reading tells whether a request only reads, as far as can be known before it goes. It is called with mu held.
func (x *explorer) reading(c Call, kind network.ResourceType, main, sends bool) bool {
	u, err := url.Parse(c.URL)
	page, bad := url.Parse(x.site)
	if err != nil || bad != nil {
		return false
	}
	ours := x.hosts[u.Host] || spec.OwnHost(page.Hostname(), u.Hostname())
	switch c.Method {
	case "GET", "HEAD", "OPTIONS":
		return kind != network.ResourceTypeDocument || !main || ours // the page does not leave its site
	case "POST":
		if sends && c.Body == "" || writes.MatchString(c.Body) {
			return false // nobody knows what it says, or it says that it writes
		}
		if x.reads[endpoint(c)+u.Path] {
			return true
		}
		searching := x.doing != nil && x.doing.kind == KindWords && carries(Step{URL: c.URL, Body: c.Body}, x.doing.values[0], "")
		return searching && ours && (kind == network.ResourceTypeXHR || kind == network.ResourceTypeFetch)
	}
	return false
}

// --- what comes out ---

var (
	dated    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:T.*)?$|^\d{1,2}/\d{1,2}/\d{4}$`)
	paged    = regexp.MustCompile(`(?i)^(?:p|pg|page|page_?(?:no|num|number|index)|current_?page)$`)
	offseted = regexp.MustCompile(`(?i)^(?:offset|skip|start|from)$`)
)

// guess is a parameter that nothing in the page changed, by what its value and its name look like.
func (x *explorer) guess(s spot) (ParameterKind, bool) {
	name := s.Name
	if len(s.Path) > 0 {
		name = s.Path[len(s.Path)-1]
	}
	_, err := strconv.Atoi(s.value)
	switch {
	case dated.MatchString(s.value):
		return KindDate, true
	case s.In == "path" || s.value == "":
		return "", false
	case err == nil && paged.MatchString(name):
		return KindPage, true
	case err == nil && offseted.MatchString(name):
		return KindOffset, true
	case err != nil && x.words.SearchInput(name) && len(s.value) < 100 && !strings.Contains(s.value, "{"):
		return KindWords, true
	}
	return "", false
}

func (x *explorer) result(rec Recording) Exploration {
	x.mu.Lock()
	defer x.mu.Unlock()
	out := Exploration{Recording: rec, Verdicts: append([]Verdict{}, x.verdicts...), Data: []DataCall{}, Trials: append([]Trial{}, x.trials...), Held: x.held, Cut: x.cut}
	// The page may have asked for something more while it was closing.
	out.Recording.Calls = append([]Call{}, rec.Calls[:min(len(rec.Calls), len(out.Verdicts))]...)
	for _, g := range x.groups {
		d := DataCall{Order: g.first.Order, Path: g.first.Path, Doubts: g.first.Doubts, Parameters: []Parameter{}}
		for _, c := range g.calls {
			d.Orders = append(d.Orders, c.Order)
		}
		for _, f := range g.found {
			p := f.Parameter
			p.Confirmed, p.Note = f.confirmed()
			if p.Kind == KindPage || p.Kind == KindOffset {
				p.Step = step(p.Values)
			}
			d.Parameters = append(d.Parameters, p)
		}
		for _, s := range spots(g.calls[0]) {
			if kind, ok := x.guess(s); ok && g.at(s.Place) == nil {
				d.Parameters = append(d.Parameters, Parameter{Kind: kind, Place: s.Place, Values: []string{s.value}, Orders: []int{g.calls[0].Order},
					Note: "a guess by its name or its value: nothing that was done in the page changed it"})
			}
		}
		out.Data = append(out.Data, d)
	}
	return out
}

func step(values []string) int {
	if len(values) < 2 {
		return 0
	}
	a, err1 := strconv.Atoi(values[len(values)-2])
	b, err2 := strconv.Atoi(values[len(values)-1])
	if errors.Join(err1, err2) != nil || b < a {
		return 0
	}
	return b - a
}

// canPress leaves out what is hidden or off, what leaves the site or opens another window, and the forms that send.
const canPress = `const shown=e=>{const b=e.getBoundingClientRect(),s=getComputedStyle(e);return b.width>0&&b.height>0&&s.visibility!=='hidden'};
const sends=f=>!!f&&(f.getAttribute('method')||'').toLowerCase()==='post';
const on=e=>shown(e)&&!e.disabled&&e.getAttribute('aria-disabled')!=='true'&&!/(^|[^a-z])disabled/i.test(e.getAttribute('class')||'')&&!sends(e.closest('form'));
const stays=e=>{const a=e.closest('a');if(!a||!a.getAttribute('href'))return true;return (a.protocol==='javascript:'||/^https?:$/.test(a.protocol)&&a.host===location.host)&&!a.hasAttribute('download')&&/^(|_self)$/.test(a.target)};
`

// nextPage is the script that goes to the page n of a list. It finds what does so by the number of it, which is the same in
// every language, or by the words of the vocabulary: in what it says, or in what code calls it.
func nextPage(v *spec.Vocabulary) string {
	next, previous, more := v.PagingWords()
	raw, _ := json.Marshal(map[string][]string{"next": next, "previous": previous, "more": more}) // a map of texts can always be written
	return `(n=>{const lists=` + string(raw) + `;` + canPress + says + pressNext
}

// What code calls a control can name both ways, as prev-next does: what it says to the visitor decides. A control that is
// repeated, such as the one of each card to see more of it, is not for the whole list.
const pressNext = `for(const k in lists)lists[k]=lists[k].map(word);
const text=e=>(e.textContent||'').replace(/\s+/g,' ').trim();
const all=[...document.querySelectorAll('a,button,[role=button]')].filter(e=>on(e)&&stays(e)&&!e.closest('[class*=carousel i],[class*=slide i],[class*=swiper i],[class*=slick i],[class*=calendar i]'));
const beside=e=>{for(let p=e.parentElement,i=0;p&&i<3;p=p.parentElement,i++)if([...p.querySelectorAll('a,button,span,li,[role=button]')].some(o=>o!==e&&!o.contains(e)&&(text(o)===String(n-1)||text(o)===String(n+1))))return true;return false};
const told=e=>[e.getAttribute('aria-label'),e.title,text(e).length<40?text(e):''],code=e=>[e.id,e.getAttribute('class'),e.getAttribute('data-testid')];
const has=(list,l)=>l.some(s=>says(list,s)),named=(e,list)=>has(list,told(e))||has(list,code(e))&&!has(lists.previous,told(e));
const once=e=>!text(e)||all.filter(o=>text(o)===text(e)).length<3;
const e=all.find(e=>e.matches('a[rel~=next]'))||all.find(e=>text(e)===String(n)&&beside(e))||all.find(e=>named(e,lists.next))||all.find(e=>named(e,lists.more)&&once(e))||all.find(e=>/^(›|»|→|>|>>)$/.test(text(e)));
if(!e)return '';setTimeout(()=>e.click(),0);return text(e)||'next'})`

const goDown = `(()=>{const d=document.scrollingElement||document.documentElement;if(d.scrollHeight<=innerHeight+50)return false;scrollTo(0,d.scrollHeight);return true})`

const findChoosers = canPress + `
const words=e=>(e&&(e.innerText||e.textContent)||'').replace(/\s+/g,' ').trim();
const label=e=>{let l=e.labels&&e.labels[0];if(l){l=l.cloneNode(true);l.querySelectorAll('select,option,input').forEach(x=>x.remove());l=l.textContent.replace(/\s+/g,' ').trim()}
return (l||e.getAttribute('aria-label')||e.title||e.name||e.id||'').slice(0,120)};
const use=e=>on(e)&&!e.readOnly&&!e.closest('header,footer,nav');
const key=(e,i)=>e.tagName+':'+(e.name||e.id||i);
const selects=()=>[...document.querySelectorAll('select')].filter(e=>use(e)&&!e.multiple);
const radios=()=>{const by=new Map();for(const e of document.querySelectorAll('input[type=radio][name]'))if(!e.disabled&&!sends(e.closest('form'))&&!e.closest('header,footer,nav')&&(shown(e)||e.labels[0]&&shown(e.labels[0])))by.set(e.name,[...(by.get(e.name)||[]),e]);return by};
const days=()=>[...document.querySelectorAll('input[type=date]')].filter(use);
const find=k=>[selects(),days()].flatMap(l=>l.filter((e,i)=>key(e,i)===k))[0];
`

const readChoosers = `(date=>{` + findChoosers + `
if(date)return days().map((e,i)=>({key:key(e,i),name:e.name||'',label:label(e),current:e.value,least:e.min||'',most:e.max||'',options:[]}));
const one=(value,label)=>({value:String(value).slice(0,300),label:(label||String(value)).slice(0,120)});
const a=selects().map((e,i)=>({key:key(e,i),name:e.name||'',label:label(e),current:e.value,least:'',most:'',options:[...e.options].filter(o=>o.value&&!o.disabled).slice(0,500).map(o=>one(o.value,words(o)))}));
const b=[...radios()].map(([name,l])=>({key:'RADIO:'+name,name,label:words(l[0].closest('fieldset')&&l[0].closest('fieldset').querySelector('legend'))||name,current:(l.find(e=>e.checked)||{value:''}).value,least:'',most:'',options:l.map(e=>one(e.value,words(e.labels[0])))}));
return [...a,...b].filter(c=>c.options.some(o=>o.value!==c.current))})`

const choose = `(a=>{` + findChoosers + `
if(a.key.startsWith('RADIO:')){const e=(radios().get(a.key.slice(6))||[]).find(e=>e.value===a.value);if(!e||e.checked)return false;setTimeout(()=>e.click(),0);return true}
const e=find(a.key);if(!e)return false;
Object.getOwnPropertyDescriptor((e.tagName==='SELECT'?HTMLSelectElement:HTMLInputElement).prototype,'value').set.call(e,a.value);if(e.value!==a.value)return false;
setTimeout(()=>{for(const t of ['input','change'])e.dispatchEvent(new Event(t,{bubbles:true}))},0);return true})`

// submitChoice presses the button of a form that has only things to choose from, or a search box.
const submitChoice = `(a=>{` + findChoosers + `
const e=a.key.startsWith('RADIO:')?(radios().get(a.key.slice(6))||[])[0]:find(a.key),f=e&&e.closest('form');
if(!f||sends(f))return false;const parts=[...Object.getOwnPropertyDescriptor(HTMLFormElement.prototype,'elements').get.call(f)];
if(!parts.every(p=>/^(select-one|radio|checkbox|date|search|hidden|submit|button|fieldset|reset|output)$/.test(p.type)))return false;
setTimeout(()=>f.requestSubmit(),0);return true})`
