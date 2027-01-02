package scan

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jvaldesbit/timbreai-engine/browser"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/internal/charset"
	"github.com/jvaldesbit/timbreai-engine/internal/money"
	script "github.com/jvaldesbit/timbreai-engine/internal/words"
	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

//go:embed hints.json
var hintsFile []byte

// Hints are what a scan knows of the reads of the toolsets, as data: which rows can be the ones of a read. The names that a
// field has in each language are not here but in the vocabulary of the engine: see spec.WordFile. They never change once a
// page was read with them.
type Hints struct {
	Wrappers []string `json:"wrappers"` // names that say nothing of what they hold
	Ignore   []string `json:"ignore"`   // types that are about the page itself
	Names    []string `json:"names"`    // types whose name is the one of the site
	Tracking []string `json:"tracking"` // inputs of an address that only follow the visitor
	Search   []string `json:"search"`   // inputs of an address that carry what somebody looks for, besides the ones of the vocabulary
	Category string   `json:"category"` // when no word gives a better one
	Hints    []Hint   `json:"hints"`    // in the order they are tried
	// Detector tells what the page is built with. The zero one knows the platforms that come with the engine: see detect.For.
	Detector detect.Detector `json:"-"`
}

// Hint tells when some rows can be the ones of a read.
type Hint struct {
	Read    string `json:"read"`
	Kind    string `json:"kind"` // of the hints with the same one, only the first that fits is used. The one without it is for when nothing else fits
	Like    string `json:"like,omitempty"`
	Tool    string `json:"tool"`
	Address string `json:"address,omitempty"` // what of the address changes: search, part (its last part), page (all of it), asked (only for an explored page: its calls) or nothing
	Given   string `json:"given,omitempty"`   // what the read calls it
	// Gives is what the read calls each thing that changes a call of an explored page, by its browser.ParameterKind: words, page (also
	// for an offset), choice and date.
	Gives  map[string]string    `json:"gives,omitempty"`
	One    bool                 `json:"one,omitempty"` // the page is about one thing
	Types  []string             `json:"types,omitempty"`
	Fields []HintField          `json:"fields,omitempty"`
	Beside map[string]spec.Read `json:"beside,omitempty"` // other reads the tool goes with; $value and $title are those of the page
}

// HintField is where one field of a read can come from.
type HintField struct {
	Name   string   `json:"name"`
	As     string   `json:"as,omitempty"` // text | long | link | image | price | number | yes
	From   []string `json:"from,omitempty"`
	Called string   `json:"called,omitempty"` // the kind of data.fields of the vocabulary with more names, tried after the ones of From
	Join   []string `json:"join,omitempty"`   // pieces that make it together, when there are several
	Any    bool     `json:"any,omitempty"`    // when no name is known, the field that looks most like it
	Rest   bool     `json:"rest,omitempty"`   // everything that the others did not take
	Part   bool     `json:"part,omitempty"`   // only for the ones that write
	Write  string   `json:"write,omitempty"`  // an expression with the parts as $name
	Need   bool     `json:"need,omitempty"`
}

// ParseHints reads a file such as hints.json.
func ParseHints(raw []byte) (*Hints, error) {
	out := &Hints{}
	if err := spec.Decode(raw, spec.MaxRule, out); err != nil {
		return nil, err
	}
	for i, h := range out.Hints {
		for _, o := range out.Hints {
			if h.Like != "" && o.Read == h.Like {
				out.Hints[i].Types, out.Hints[i].Fields = o.Types, o.Fields
			}
		}
	}
	return out, nil
}

// DefaultHints are the ones that come with the engine. They are yours to change before reading a page with them.
func DefaultHints() *Hints {
	h, err := ParseHints(hintsFile)
	if err != nil {
		panic(err) // embedded: a test reads it
	}
	return h
}

// Engine is who the draft is for: an engine.Engine. Its settings and its toolsets decide how amounts are read, which
// categories there are and which tools the draft can give.
type Engine interface {
	Check(spec.Definition) error
	Settings() spec.Settings
	Toolsets() []spec.Toolset
}

// Draft is a definition for a person to review. It passed the checks of the engine and it reads the page it came from.
// Whether each field means what its name says is not known.
type Draft struct {
	Definition spec.Definition  `json:"definition"`
	Guesses    []string         `json:"guesses"` // what a person has to look at
	Answers    []spec.ToolTrial `json:"answers"` // the tools it gives, with how many rows each one read from this same page
}

// guess says something for a person to look at, in the language of the engine.
func (w writer) guess(key string, args spec.Args) string {
	return w.voice.Say(spec.Phrase{Key: "scan.guess." + key, Args: args})
}

// ErrNothing means that the page has no rows that a draft can read.
var ErrNothing = errors.New("the page publishes no rows that a definition can read")

// Propose writes a definition that reads what the page publishes, or only the rows given, which come from Found. It asks
// the site nothing: it is tried on the page as it was read.
func (p *Page) Propose(e Engine, only ...Records) (*Draft, error) {
	from := p.Found
	if len(only) > 0 {
		from = only
	}
	settings, sets := e.Settings().Filled(), e.Toolsets()
	tools, err := mapping.CompileToolsFor(settings, sets)
	if err != nil {
		return nil, err
	}
	words := settings.Vocabulary
	w := writer{p, money.Of(settings.Country, ""), words, settings.Voice(context.Background())}
	spent := map[*asked]map[browser.ParameterKind]bool{} // what the reads of the draft already take from each call
	draft := &Draft{Definition: p.listing(settings)}
	failed := ErrNothing
	kinds := map[string]bool{}
	var guesses []string
	for _, h := range p.hints.Hints {
		if kinds[h.Kind] || h.Kind == "" && len(kinds) > 0 || !slices.ContainsFunc(sets, func(t spec.Toolset) bool { _, ok := t.Reads[h.Read]; return ok }) {
			continue
		}
		rows := from
		if h.Address == "asked" { // only for what the reads before it have no place for
			rows = slices.DeleteFunc(slices.Clone(from), func(r Records) bool { return r.call == nil || !r.call.more(spent[r.call]) })
		}
		for _, x := range w.fitting(h, rows, needed(sets, h.Tool)) {
			d := p.listing(settings)
			d.Reads, d.Tries, d.Inputs = x.reads, x.tries, x.inputs
			if x.call != nil {
				err = w.prove(e, tools, h, d, &x, needed(sets, h.Tool))
			} else {
				_, err = p.try(e, tools, d, again{p})
			}
			if err != nil {
				failed = fmt.Errorf("no draft passed: %w", err)
				continue
			}
			kinds[h.Kind] = true
			if x.call != nil {
				if spent[x.call] == nil {
					spent[x.call] = map[browser.ParameterKind]bool{}
				}
				for _, a := range x.used {
					spent[x.call][a.kind] = true
				}
			}
			maps.Copy(draft.Definition.Reads, x.reads)
			maps.Copy(draft.Definition.Tries, x.tries)
			if len(x.inputs) > 0 {
				if draft.Definition.Inputs == nil {
					draft.Definition.Inputs = map[string]map[string]spec.DefinitionInput{}
				}
				maps.Copy(draft.Definition.Inputs, x.inputs)
			}
			guesses = append(guesses, x.guesses...)
			break
		}
	}
	if len(draft.Definition.Reads) == 0 {
		return nil, failed
	}
	if len(draft.Definition.Tries) == 0 {
		draft.Definition.Tries = nil
	}
	var site mapping.World = again{p}
	if p.calls != nil {
		site = &replay{calls: p.calls, loose: true}
	}
	if draft.Answers, err = p.try(e, tools, draft.Definition, site); err != nil {
		return nil, err
	}
	d := draft.Definition
	draft.Guesses = append([]string{
		w.guess("name", spec.Args{"name": d.Name}),
		w.guess("category", spec.Args{"category": d.Category}),
		w.guess("note", nil),
	}, guesses...)
	for _, m := range p.Built {
		if m.Readable {
			draft.Guesses = append(draft.Guesses, w.guess("platform", spec.Args{"platform": m.Name}))
		}
	}
	about := "one_page"
	if p.calls != nil {
		about = "one_visit"
	}
	draft.Guesses = append(draft.Guesses, w.guess(about, nil), w.guess("terms", nil))
	return draft, nil
}

// listing is what a definition says of the site besides its reads.
func (p *Page) listing(s spec.Settings) spec.Definition {
	words, categories := s.Vocabulary, s.Categories
	note := s.Voice(context.Background()).Say(spec.Phrase{Key: "scan.note"}) // until a person reviews it and writes another one
	host := strings.ToLower(p.at.Hostname())
	d := spec.Definition{Site: spec.BareDomain(host), Home: "https://" + host + "/", Note: note, Reads: map[string][]spec.Read{}, Tries: map[string][]map[string]string{}}
	if host != d.Site {
		d.Address = host
	}
	if d.Name = spec.Truncate(spec.CleanLine(p.Name), 80); d.Name == "" {
		d.Name = d.Site
	}
	if d.Category = p.hints.Category; !slices.Contains(categories, d.Category) && len(categories) > 0 {
		d.Category = categories[0]
	}
	said := p.Name + " " + p.Title + " " + p.description
	best := 0
	for _, c := range categories {
		n := words.About(c, said)
		if n == 0 && script.Read(said).Has(spec.Fold(c), true) { // one that no file has words for
			n = 1
		}
		if n > best {
			best, d.Category = n, c
		}
	}
	return d
}

type proposal struct {
	reads   map[string][]spec.Read
	tries   map[string][]map[string]string
	guesses []string
	score   int

	inputs map[string]map[string]spec.DefinitionInput
	call   *asked // of an explored page
	used   []*param
}

// fitting gives the best ways to answer a read with some of the rows.
func (w writer) fitting(h Hint, from []Records, needs map[string]bool) (out []proposal) {
	for _, r := range from {
		typed := slices.Contains(h.Types, r.Type)
		if h.One && (r.Count != 1 || !typed) || r.Count == 1 && !typed || slices.Contains(w.page.hints.Ignore, r.Type) {
			continue
		}
		fields, guesses, ok := w.assign(h, r)
		if !ok {
			continue
		}
		x := proposal{reads: map[string][]spec.Read{}, tries: map[string][]map[string]string{}, score: r.worth(w.page.hints.Ignore)}
		if typed {
			x.score *= 3
		}
		read := spec.Read{Request: r.Source, Each: r.Each, Where: r.Where, Fields: fields}
		if r.call != nil {
			if x.reads[h.Read], ok = w.ask(h, r.call, &x, read, needs); !ok {
				continue
			}
		} else {
			if !w.place(h, &x, &read) {
				continue
			}
			x.reads[h.Read] = []spec.Read{read}
		}
		about := w.guess("rows", spec.Args{"read": h.Read, "n": r.Count, "place": strings.Join(strings.Fields(called(r.Source)+" "+r.Type+" "+r.Call), " ")})
		x.guesses = append(append([]string{about}, guesses...), x.guesses...)
		out = append(out, x)
	}
	slices.SortStableFunc(out, func(a, b proposal) int { return b.score - a.score })
	return out[:min(len(out), 5)]
}

// A piece of an address that people can say: plain letters, or the ones of another script, which come escaped.
var plainPart = regexp.MustCompile(`^(?:[A-Za-z0-9._~-]|%[89A-Fa-f][0-9A-Fa-f])+$`)

// place writes the address of the read, with what changes of it as something that the tool gives.
func (w writer) place(h Hint, x *proposal, read *spec.Read) bool {
	p := w.page
	base := "https://" + strings.ToLower(p.at.Host)
	path := strings.NewReplacer("{", "%7B", "}", "%7D").Replace(p.at.EscapedPath())
	if path == "" {
		path = "/"
	}
	var query []string
	for _, pair := range strings.Split(p.at.RawQuery, "&") {
		if pair != "" && !slices.ContainsFunc(p.hints.Tracking, func(t string) bool { return strings.HasPrefix(pair, t) }) {
			query = append(query, strings.NewReplacer("{", "%7B", "}", "%7D").Replace(pair))
		}
	}
	whole := func(path string, query []string) string {
		if len(query) == 0 {
			return base + path
		}
		return base + path + "?" + strings.Join(query, "&")
	}
	parts := strings.Split(path, "/")
	last := len(parts) - 1
	for last > 0 && parts[last] == "" {
		last--
	}
	read.Request.URL = whole(path, query)
	switch h.Address {
	case "asked":
		return false
	case "search":
		for i, pair := range query {
			k, v, _ := strings.Cut(pair, "=")
			value, err := url.QueryUnescape(v)
			if err != nil || value == "" || strings.ContainsAny(value, "{}") || !slices.Contains(p.hints.Search, strings.ToLower(k)) && !w.words.SearchInput(k) {
				continue
			}
			query[i] = k + "={escape(" + h.Given + ")}"
			if p.charset != "" { // the address of a page in another encoding has its words in it
				value = charset.Decode(p.charset, value)
				query[i] = k + "={escape(" + h.Given + ", " + quote(p.charset) + ")}"
			}
			read.Request.URL = whole(path, query)
			x.tries[h.Tool] = []map[string]string{{h.Given: value}}
			x.guesses = append(x.guesses, w.guess("search", spec.Args{"read": h.Read, "input": k}))
			return true
		}
		return false
	case "part":
		value := parts[last]
		if said, err := url.PathUnescape(value); err == nil && utf8.ValidString(said) && plainPart.MatchString(value) {
			value = said
			parts[last] = "{" + h.Given + "}"
			read.Request.URL = whole(strings.Join(parts, "/"), query)
			x.guesses = append(x.guesses, w.guess("others_at", spec.Args{"read": h.Read, "url": read.Request.URL}))
		} else {
			value = "home"
			if last > 0 {
				value = "page"
			}
			read.When = h.Given + " == " + quote(value)
		}
		title := p.Title
		if title == "" {
			title = value
		}
		fill := strings.NewReplacer("$value", quote(value), "$title", quote(spec.Truncate(title, 100)))
		for kind, r := range h.Beside {
			r.Each = slices.Clone(r.Each)
			for i := range r.Each {
				r.Each[i] = fill.Replace(r.Each[i])
			}
			x.reads[kind] = []spec.Read{r}
			x.guesses = append(x.guesses, w.guess("only_this", spec.Args{"read": kind}))
		}
	case "page":
		if last == 0 || len(query) > 0 || strings.Contains(path, "%7B") {
			return false
		}
		for i := 1; i <= last; i++ {
			parts[i] = fmt.Sprintf("{split(pathof(%s), '/')[%d]}", h.Given, i)
		}
		read.Request.URL = whole(strings.Join(parts, "/"), nil)
		x.tries[h.Tool] = []map[string]string{{h.Given: whole(path, nil)}}
		x.guesses = append(x.guesses, w.guess("same_length", spec.Args{"read": h.Read}))
	}
	return true
}

// try checks a definition and uses its tools on what was scanned.
func (p *Page) try(e Engine, tools *mapping.Tools, d spec.Definition, scanned mapping.World) ([]spec.ToolTrial, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	if _, err = spec.ParseDefinition(raw); err != nil {
		return nil, err
	}
	if err = e.Check(d); err != nil {
		var said *spec.Error
		if errors.As(err, &said) {
			return nil, fmt.Errorf("%w %v", err, said.Fields)
		}
		return nil, err
	}
	site, err := tools.Site(d.Site, mapping.Scope{"site": d.Site, "name": d.Name, "home": d.Home, "note": d.Note, "near": false, "prices": nil}, d.Reads)
	if err == nil {
		site, err = tools.WithInputs(site, d.Inputs)
	}
	if err != nil {
		return nil, err
	}
	now := time.Now()
	names := tools.Offers(site)
	good := spec.TryTools(names, func(tool string, answers map[string]map[string]any) []map[string]string {
		return tools.Tries(tool, d.Tries[tool], answers, now)
	}, func(tool string, in map[string]string) (map[string]any, error) {
		res, err := tools.Run(context.Background(), scanned, site, tool, in, now)
		if err == nil && spec.EmptyAnswer(res.Data) {
			err = spec.ErrNotFound
		}
		return res.Data, err
	})
	out := []spec.ToolTrial{}
	for _, name := range names {
		if good[name] == nil {
			return nil, fmt.Errorf("%s reads nothing from the page", name)
		}
		out = append(out, spec.ToolTrial{Tool: name, Rows: spec.AnswerRows(good[name])})
	}
	return out, nil
}

// again is a World with only the page that was scanned.
type again struct{ p *Page }

func (w again) Ask(_ context.Context, r mapping.Request) ([]byte, error) {
	at, err := url.Parse(r.URL)
	if err != nil || r.Body != nil || r.Own || r.Method != "" || at.Path != w.p.at.Path && at.Path+w.p.at.Path != "/" {
		return nil, spec.ErrNotFound
	}
	for k, v := range at.Query() {
		if !slices.Equal(v, w.p.at.Query()[k]) {
			return nil, spec.ErrNotFound
		}
	}
	return w.p.body, nil
}

func (again) Watch(context.Context, spec.PageWatch, time.Duration) ([]spec.PageAnswer, error) {
	return nil, spec.ErrPageUnreadable
}
