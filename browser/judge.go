package browser

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chromedp/chromedp"
	"golang.org/x/net/html"

	"github.com/jvaldesbit/timbreai-engine/internal/words"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	mostRows   = 1000  // of one list of an answer
	mostFields = 200   // values of one row
	mostValues = 20000 // of one answer
	mostTexts  = 60    // of an answer that are kept because the page shows them
)

// Sight is the text that a page shows at one moment, line by line.
type Sight struct {
	Lines []string `json:"lines"`
	// Around is the text of its menus, its header, its footer and its lists to choose from: what is there whatever the
	// visitor came for.
	Around []string `json:"around,omitempty"`
}

const readSight = `(()=>{const read=s=>(s||'').slice(0,200000).split(/[\n\t]/).map(s=>s.trim()).filter(Boolean).slice(0,5000);
const out='nav,header,footer,select,[role=navigation],[role=banner],[role=contentinfo]';
const outer=e=>!(/^(HEADER|FOOTER)$/.test(e.tagName)&&e.closest('main,[role=main],article,li'));
const around=[...document.querySelectorAll(out)].filter(outer).filter(e=>{for(let p=e.parentElement;p;p=p.parentElement)if(p.matches(out)&&outer(p))return false;return true}).flatMap(e=>read(e.innerText));
const left=new Map();for(const l of around)left.set(l,(left.get(l)||0)+1);
const lines=read(document.body?document.body.innerText:'').filter(l=>{const n=left.get(l)||0;if(n)left.set(l,n-1);return !n});
return {lines,around}})()`

// Sight reads what the page shows now.
func (v *Page) Sight() (Sight, error) {
	return chromedp.Run(v.tab, chromedp.Evaluate[Sight](readSight))
}

// Reason is why a call does not bring the data that a visitor sees.
type Reason string

const (
	ReasonFailed   Reason = "failed"   // nobody answered, or with an error
	ReasonRefused  Reason = "refused"  // the site said no: 401, 403 or 429
	ReasonHeld     Reason = "held"     // Explore did not let it out, because it could be something else than a read
	ReasonMoved    Reason = "moved"    // it only sent to another address
	ReasonFormat   Reason = "format"   // not text: an image, a font
	ReasonUnread   Reason = "unread"   // too big to be looked at. Nobody knows what it has
	ReasonEmpty    Reason = "empty"    // there is nothing in the answer
	ReasonFrame    Reason = "frame"    // asked by a page inside the page, as ads are
	ReasonTracking Reason = "tracking" // it tells about the visit, or its address says so, and brings nothing that is seen
	ReasonSession  Reason = "session"  // it opens or describes the session of the visitor
	ReasonSettings Reason = "settings" // settings or texts of the page, and no records
	ReasonAround   Reason = "around"   // what it brings is only in the menus, the header or the footer
	ReasonShell    Reason = "shell"    // the page without its data, which other calls bring
	ReasonUnseen   Reason = "unseen"   // it has records, and the page does not show them
)

// Verdict says whether a call brings the data that a visitor sees, and why.
type Verdict struct {
	Order  int    `json:"order"` // of the call
	Data   bool   `json:"data"`
	Reason Reason `json:"reason,omitempty"` // of a call that was dropped
	Why    string `json:"why"`              // the evidence, for a person
	// Doubts are what speaks against a call that was kept, such as an address like the one of a tracker.
	Doubts []string `json:"doubts,omitempty"`
	// Path is where its records are in an answer of JSON: the names to open from the outside in, with * for each one of a
	// list. It is empty when the answer itself is the list, is one record or is not JSON.
	Path []string `json:"path,omitempty"`
	Rows int      `json:"rows,omitempty"` // how many records there are, in what was read of the answer
	Seen int      `json:"seen,omitempty"` // how many of them the page shows

	texts []string // values of the answer that the page shows
}

// Judge tells which calls bring the data that a visitor sees, in the same order. What decides is whether the page shows what
// the answer says, and never the address alone. The sight is of the moment when the recording was made: of a page that changed
// since, judge the calls of each moment with its own.
func (r Recording) Judge(s Sight) []Verdict {
	out := make([]Verdict, len(r.Calls))
	main, around := sightOf(s.Lines), sightOf(s.Around)
	host := ""
	if u, err := url.Parse(r.Page); err == nil {
		host = u.Hostname()
	}
	data := false
	for i, c := range r.Calls {
		if c.Kind != "document" || c.Frame {
			out[i] = judge(c, host, main, around)
			data = data || out[i].Data
		}
	}
	for i, c := range r.Calls {
		if c.Kind == "document" && !c.Frame {
			out[i] = judgePage(c, main, data)
		}
	}
	return out
}

func dropped(c Call, why Reason, format string, args ...any) Verdict {
	return Verdict{Order: c.Order, Reason: why, Why: fmt.Sprintf(format, args...)}
}

// unusable is the verdict of a call without an answer to look at.
func unusable(c Call) (Verdict, bool) {
	switch {
	case c.Redirected:
		return dropped(c, ReasonMoved, "it sent to another address"), true
	case refused(int64(c.Status)) != nil:
		return dropped(c, ReasonRefused, "the site answered %d", c.Status), true
	case strings.Contains(c.Error, "ERR_BLOCKED_BY_CLIENT"):
		return dropped(c, ReasonHeld, "it was not let out: nobody knows that it only reads"), true
	case c.Error != "":
		return dropped(c, ReasonFailed, "there was no answer: %s", c.Error), true
	case c.Status == 0:
		return dropped(c, ReasonFailed, "there was no answer"), true
	case c.Status < 200 || c.Status > 299:
		return dropped(c, ReasonFailed, "the site answered %d", c.Status), true
	case c.Sample != "":
		return Verdict{}, false
	case c.ContentType != "" && !textual.MatchString(c.ContentType):
		return dropped(c, ReasonFormat, "its answer is not text: %s", c.ContentType), true
	case c.Size > 0:
		return dropped(c, ReasonUnread, "its answer of %d bytes was not read: there was no room for it", c.Size), true
	}
	return Verdict{}, false
}

// sessionField is how an answer calls what it says of the visitor.
var sessionField = regexp.MustCompile(`(?i)token|session|csrf|xsrf|jwt|logged|^(user|visitor|guest|customer|account|auth|me|cart)$`)

func judge(c Call, host string, main, around *shownText) Verdict {
	if v, ok := unusable(c); ok {
		return v
	}
	a := answerOf(c)
	got := a.in(main)
	if got.ok {
		v := Verdict{Order: c.Order, Data: true, Why: got.why(), Path: got.path, Rows: got.rows, Seen: got.seen, texts: got.texts}
		if tracker.MatchString(c.URL) {
			v.Doubts = append(v.Doubts, "its address looks like the one of a tracker or an ad")
		}
		if hint.MatchString(c.URL) {
			v.Doubts = append(v.Doubts, "its address looks like what a box offers while somebody types")
		}
		if got.one {
			v.Doubts = append(v.Doubts, "it is one record and not a list")
		}
		if !c.Whole {
			v.Doubts = append(v.Doubts, "only the beginning of its answer was read")
		}
		return v
	}
	if c.Frame {
		return dropped(c, ReasonFrame, "a page inside the page asked for it, and the page does not show what it says")
	}
	u, err := url.Parse(c.URL)
	other := err == nil && !spec.OwnHost(host, u.Hostname())
	named := tracker.MatchString(c.URL)
	sent := c.Method != "GET" && !a.lists && c.Size <= 1024 && (c.BodyMissing || int64(len(c.Body)) > c.Size)
	switch {
	case sent && (other || named):
		return dropped(c, ReasonTracking, "it sends more than it gets, %s, and the page shows nothing of its answer", where(other, named))
	case c.SetsCookies && !a.lists:
		return dropped(c, ReasonSession, "its answer sets cookies and has no records")
	case slices.ContainsFunc(a.names, sessionField.MatchString) && !a.records():
		return dropped(c, ReasonSession, "its answer describes the visitor: %s", a.names[slices.IndexFunc(a.names, sessionField.MatchString)])
	case named && !a.records():
		return dropped(c, ReasonTracking, "%s, it brings no records and the page shows nothing of its answer", where(other, named))
	case strings.TrimSpace(c.Sample) == "" || a.values == 0:
		return dropped(c, ReasonEmpty, "there is nothing in its answer")
	}
	if beside := a.in(around); beside.ok {
		return dropped(c, ReasonAround, "only the menus, the header, the footer or a list to choose from show it: %s", beside.why())
	}
	if !a.records() {
		return dropped(c, ReasonSettings, "its answer has no list of records, and the page shows %d of its %d texts", got.seen, len(a.texts))
	}
	if named {
		return dropped(c, ReasonTracking, "%s, and the page shows %d of its %d records", where(other, named), got.seen, got.rows)
	}
	return dropped(c, ReasonUnseen, "the page shows %d of its %d records", got.seen, got.rows)
}

func where(other, named bool) string {
	switch {
	case other && named:
		return "it goes to another site, by an address like the one of a tracker"
	case other:
		return "it goes to another site"
	}
	return "its address looks like the one of a tracker"
}

// judgePage looks at a document. A page has the text of its menus and titles even when other calls bring its data.
func judgePage(c Call, main *shownText, others bool) Verdict {
	if v, ok := unusable(c); ok {
		return v
	}
	a := answerOf(c)
	got := a.in(main)
	if got.ok && !got.one && (!others || got.wide) {
		return Verdict{Order: c.Order, Data: true, Why: got.why() + ", in the page as it arrives", Path: got.path, Rows: got.rows, Seen: got.seen, texts: got.texts}
	}
	if others {
		return dropped(c, ReasonShell, "other calls bring the records that the page shows")
	}
	// What a script of the page writes from data that came inside it is somewhere in its source.
	source, n := words.Read(c.Sample), 0
	for l := range main.lines {
		if utf8.RuneCountInString(l) >= 4 && source.Has(l, true) {
			n++
		}
	}
	if n >= 2 && n*2 >= len(main.lines) {
		return Verdict{Order: c.Order, Data: true, Why: fmt.Sprintf("%d of the %d lines that the page shows came with it", n, len(main.lines)),
			Doubts: []string{"no list of records was found in it"}, texts: got.texts}
	}
	return dropped(c, ReasonShell, "only %d of the %d lines that the page shows came with it", n, len(main.lines))
}

// shownText is ready to look for values in what a page shows.
type shownText struct {
	lines   map[string]bool
	all     words.Text
	figures map[string]bool // the digits of its numbers, without their marks
	memo    map[string]match
}

type match int

const (
	unseen match = iota
	figure
	text
)

var number = regexp.MustCompile(`\d(?:[\d.,'’\s]*\d)?`)

func sightOf(lines []string) *shownText {
	s := &shownText{lines: map[string]bool{}, figures: map[string]bool{}, memo: map[string]match{}}
	all := []string{}
	for _, l := range lines {
		t := string(words.Read(l))
		if t == "" {
			continue
		}
		s.lines[t] = true
		all = append(all, t)
		for _, n := range number.FindAllString(spec.Fold(l), -1) {
			s.figures[digits(n)] = true
			for _, part := range strings.Fields(n) {
				s.figures[digits(part)] = true
			}
		}
	}
	s.all = words.Text(strings.Join(all, "  ")) // two spaces, so nothing is found across lines
	return s
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

var noCents = regexp.MustCompile(`^\d+\.0+$`)

// has tells whether the page shows a value. A short word is everywhere, so it counts only as a whole line; a long text may be
// cut, so its beginning is enough.
func (s *shownText) has(v string) (m match) {
	if len(v) > 4000 {
		v = strings.ToValidUTF8(v[:4000], "")
	}
	if m, ok := s.memo[v]; ok {
		return m
	}
	defer func() { s.memo[v] = m }()
	if strings.Contains(v, "<") {
		v = html.UnescapeString(tag.ReplaceAllString(v, " "))
	}
	if !strings.ContainsFunc(v, unicode.IsLetter) {
		if noCents.MatchString(v) {
			v, _, _ = strings.Cut(v, ".")
		}
		if d := digits(v); len(d) >= 3 && s.figures[d] {
			return figure
		}
		if t := string(words.Read(v)); len(t) >= 4 && s.all.Has(t, true) {
			return figure
		}
		return unseen
	}
	t := string(words.Read(v))
	n := utf8.RuneCountInString(t)
	switch {
	case n < 2:
		return unseen
	case s.lines[t], words.Long(t, 4) && s.all.Has(t, true):
		return text
	case n >= 40:
		start := string([]rune(t)[:30])
		if i := strings.LastIndex(start, " "); i > 15 {
			start = start[:i]
		}
		if s.all.Has(start, false) {
			return text
		}
	}
	return unseen
}

// answer is what was found in the answer of a call.
type answer struct {
	all    []*records
	names  []string // of the fields of its first two levels
	texts  []string // every value that says something, without addresses
	values int
	lists  bool // it has a list, even if empty
	other  bool // not all of it are texts
	page   bool // it is HTML or XML
}

// records are the rows of the lists in one place of an answer.
type records struct {
	path []string
	rows []row
}

type row struct {
	names  []string
	values []string
}

func (a *answer) records() bool { return slices.ContainsFunc(a.all, (*records).alike) }

// alike tells whether the rows are of the same kind: most have some field in common.
func (r *records) alike() bool {
	if len(r.rows) == 0 {
		return false
	}
	count, named := map[string]int{}, 0
	for _, x := range r.rows {
		if x.names != nil {
			named++
		}
		for _, n := range x.names {
			count[n]++
		}
	}
	if named == 0 {
		return true // rows without names, or only texts
	}
	for _, n := range count {
		if n*5 >= len(r.rows)*4 {
			return true
		}
	}
	return false
}

var jsonStart = regexp.MustCompile(`^(?:(?:for|while)\s*\([^)]{0,8}\)\s*;?|[^\pL{\[<]{0,8})[{\[]`)

func answerOf(c Call) *answer {
	a := &answer{}
	s := strings.TrimSpace(strings.TrimPrefix(c.Sample, "\ufeff"))
	// Some sites write a few marks before their JSON, so that no other page can run it.
	if at := jsonStart.FindString(s); at != "" {
		for _, v := range looseJSON(s[len(at)-1:]) {
			a.walk(v, nil)
		}
		return a
	}
	if strings.HasPrefix(s, "<") {
		a.page = true
		if doc, err := html.Parse(strings.NewReader(s)); err == nil {
			a.markup(doc, false)
		}
		return a
	}
	for l := range strings.Lines(s) {
		a.value(strings.TrimSpace(l))
	}
	return a
}

// looseJSON reads the values of a text, one after another, and as much as there is of one that was cut.
func looseJSON(s string) (out []any) {
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	for {
		v, whole := looseValue(d)
		if v != nil {
			out = append(out, v)
		}
		if !whole {
			return out
		}
	}
}

func looseValue(d *json.Decoder) (v any, whole bool) {
	t, err := d.Token()
	if err != nil {
		return nil, false
	}
	switch t {
	case json.Delim('{'):
		m := map[string]any{}
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return m, false
			}
			x, ok := looseValue(d)
			if name, is := k.(string); is && (ok || x != nil) {
				m[name] = x
			}
			if !ok {
				return m, false
			}
		}
		_, err := d.Token()
		return m, err == nil
	case json.Delim('['):
		l := []any{}
		for d.More() {
			x, ok := looseValue(d)
			if ok || x != nil {
				l = append(l, x)
			}
			if !ok {
				return l, false
			}
		}
		_, err := d.Token()
		return l, err == nil
	}
	return t, true
}

func (a *answer) value(s string) {
	a.values++
	if len(a.texts) < mostValues && strings.ContainsFunc(s, unicode.IsLetter) && !strings.Contains(s, "://") && !strings.HasPrefix(s, "/") {
		a.texts = append(a.texts, s)
	}
}

func (a *answer) walk(v any, path []string) {
	switch x := v.(type) {
	case map[string]any:
		keys := slices.Sorted(maps.Keys(x))
		if len(path) < 2 {
			a.names = append(a.names, keys...)
		}
		if byKey(x) { // records by their id
			a.lists = true
			for _, k := range keys {
				a.add(path, x[k])
			}
			for _, k := range keys {
				a.walk(x[k], append(slices.Clone(path), "*"))
			}
			return
		}
		for _, k := range keys {
			a.walk(x[k], append(slices.Clone(path), k))
		}
	case []any:
		a.lists, a.other = true, true
		for _, e := range x {
			a.add(path, e)
		}
		for _, e := range x {
			a.walk(e, append(slices.Clone(path), "*"))
		}
	case string:
		a.value(x)
	case json.Number:
		a.other = true
		a.value(x.String())
	case bool:
		a.other = true
		a.values++
	}
}

// byKey tells whether an object is a list of records, each by its key, and not one record.
func byKey(m map[string]any) bool {
	if len(m) < 3 {
		return false
	}
	count := map[string]int{}
	for _, v := range m {
		o, ok := v.(map[string]any)
		if !ok {
			return false
		}
		for k := range o {
			count[k]++
		}
	}
	shared := 0
	for _, n := range count {
		if n*5 >= len(m)*4 {
			shared++
		}
	}
	return shared >= 2
}

func (a *answer) add(path []string, e any) {
	i := slices.IndexFunc(a.all, func(r *records) bool { return slices.Equal(r.path, path) })
	if i < 0 {
		a.all = append(a.all, &records{path: slices.Clone(path)})
		i = len(a.all) - 1
	}
	if to := a.all[i]; len(to.rows) < mostRows {
		r := row{values: flat(e, nil)}
		if o, ok := e.(map[string]any); ok {
			r.names = slices.AppendSeq([]string{}, maps.Keys(o))
		}
		to.rows = append(to.rows, r)
	}
}

// flat are the texts and numbers inside a value.
func flat(v any, to []string) []string {
	if len(to) >= mostFields {
		return to
	}
	switch x := v.(type) {
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(x)) {
			to = flat(x[k], to)
		}
	case []any:
		for _, e := range x {
			to = flat(e, to)
		}
	case string:
		to = append(to, x)
	case json.Number:
		to = append(to, x.String())
	}
	return to
}

var (
	noText   = regexp.MustCompile(`^(script|style|template|noscript|head)$`)
	sideTags = regexp.MustCompile(`^(nav|header|footer|select)$`)
	mainTags = regexp.MustCompile(`^(main|article|li)$`)
)

// markup finds the lists of a page: what has the same tag inside the same thing, out of its menus.
func (a *answer) markup(n *html.Node, main bool) {
	groups := map[string][]*html.Node{}
	tags := []string{}
	for c := range n.ChildNodes() {
		switch {
		case c.Type == html.TextNode:
			if t := strings.TrimSpace(c.Data); t != "" {
				a.value(t)
			}
		case c.Type == html.ElementNode && !noText.MatchString(c.Data) && (main && c.Data != "nav" && c.Data != "select" || !sideTags.MatchString(c.Data)):
			if groups[c.Data] == nil {
				tags = append(tags, c.Data)
			}
			groups[c.Data] = append(groups[c.Data], c)
		}
	}
	for _, t := range tags {
		if len(groups[t]) < 2 || t == "br" {
			continue
		}
		r := &records{}
		for _, c := range groups[t] {
			if v := pieces(c, nil); len(v) > 0 && len(r.rows) < mostRows {
				r.rows = append(r.rows, row{names: []string{build(c)}, values: v})
			}
		}
		if len(r.rows) > 1 {
			a.lists = true
			a.all = append(a.all, r)
		}
	}
	for _, t := range tags {
		for _, c := range groups[t] {
			a.markup(c, main || mainTags.MatchString(t))
		}
	}
}

// build is how a row is made: the parts of a page are not records, though they have the same tag.
func build(n *html.Node) string {
	tags := map[string]bool{}
	for c := range n.Descendants() {
		if c.Type == html.ElementNode {
			tags[c.Data] = true
		}
	}
	return attr(n, "class") + " " + strings.Join(slices.Sorted(maps.Keys(tags)), " ")
}

func pieces(n *html.Node, to []string) []string {
	for c := range n.ChildNodes() {
		if len(to) >= mostFields {
			break
		}
		if c.Type == html.TextNode {
			if t := strings.TrimSpace(c.Data); t != "" {
				to = append(to, t)
			}
		} else if c.Type == html.ElementNode && !noText.MatchString(c.Data) {
			to = pieces(c, to)
		}
	}
	return to
}

// found is how much of an answer a page shows.
type found struct {
	ok   bool
	one  bool // it is one record
	wide bool // its rows have more than one value each, as the ones of a menu do not
	path []string
	rows int
	seen int
	// texts are the values that the page shows, for a person and to search with them.
	texts []string
}

func (f found) why() string {
	of := fmt.Sprintf("the page shows %d of its %d records", f.seen, f.rows)
	if f.one {
		of = fmt.Sprintf("the page shows %d of its texts", f.seen)
	}
	list := []string{}
	for _, t := range f.texts[:min(len(f.texts), 3)] {
		list = append(list, fmt.Sprintf("%q", spec.Truncate(spec.CleanLine(t), 40)))
	}
	if len(list) == 0 {
		return of
	}
	return of + ", such as " + strings.Join(list, ", ")
}

// in looks for the answer in what a page shows. Many records are shown when the page has, of some of them, a value that the
// others do not have: a city that they all share proves nothing.
func (a *answer) in(s *shownText) (best found) {
	for _, r := range a.all {
		if !r.alike() {
			continue
		}
		count := map[string]int{}
		for _, x := range r.rows {
			for _, v := range distinct(x.values) {
				count[v]++
			}
		}
		f := found{path: r.path, rows: len(r.rows)}
		said, values := 0, 0
		for _, x := range r.rows {
			values += len(x.values)
			is, telling := unseen, 0
			for _, v := range distinct(x.values) {
				if len(r.rows) > 1 && count[v] > max(1, len(r.rows)/2) {
					continue
				}
				m := s.has(v)
				if m != unseen {
					telling++
				}
				if m == text && len(f.texts) < mostTexts {
					f.texts = append(f.texts, v)
				}
				is = max(is, m)
			}
			if is != unseen && (len(r.rows) > 1 || telling > 1) {
				f.seen++
			}
			if is == text {
				said++
			}
		}
		f.wide = values >= 2*len(r.rows)
		switch {
		case len(r.rows) == 1:
			f.ok = f.seen == 1 && said == 1
		default:
			f.ok = f.seen >= 2 && (f.seen >= 5 || f.seen*5 >= f.rows) && (said > 0 || f.seen >= 3)
		}
		if f.ok && !best.ok || f.ok == best.ok && (f.seen > best.seen || best.rows == 0) {
			best = f
		}
	}
	if best.ok {
		return best
	}
	// One thing, such as a page about it. A file with all the texts of a page is also an object, but has nothing else.
	one := found{one: true, rows: 1}
	all := distinct(a.texts)
	for _, t := range all {
		if s.has(t) == text {
			one.seen++
			if len(one.texts) < mostTexts {
				one.texts = append(one.texts, t)
			}
		}
	}
	if one.seen >= 3 && one.seen*3 >= len(all) && (a.page || a.other || len(all) < 15) {
		one.ok = true
		return one
	}
	if best.rows == 0 {
		return one
	}
	return best
}

func distinct(list []string) (out []string) {
	had := make(map[string]bool, len(list))
	for _, v := range list {
		if !had[v] {
			had[v] = true
			out = append(out, v)
		}
	}
	return out
}
