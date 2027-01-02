package mapping

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Tools are the tools of every kind of site, ready to run.
type Tools struct {
	lang   *dialect
	shapes map[string]spec.ReadShape
	acts   map[string]spec.ActShape
	list   []Tool
}

type Tool struct {
	spec.ToolProgram
	rules map[string]rule
	ways  []way
	tries value
	show  []lines
	hour  string // one written as in the country of the engine
	langs []string
}

type (
	rule struct {
		spec.InputRule
		pattern *regexp.Regexp
		say     spoken
	}
	way struct {
		needs   []string // the reads a site must have
		steps   []doing
		message []sentence
		out     map[string]value
	}
	doing struct {
		as, read, ask  string
		do, covers     string
		undo, optional bool
		confirm, say   spoken
		with           map[string]value
		let, when      value
	}
	sentence struct {
		when value
		say  spoken
	}
)

// Site is how one site is read, ready to use.
type Site struct {
	facts Scope // what the tools can say of it
	reads map[string][]reader
	rows  map[string]Rows
	does  map[string][]reader // what changes something: only Inside
	name  string
	own   *own
	lang  *dialect // with the numbers and the currency of the site
	// what it says of the inputs of its tools: by tool, and then by input
	inputs map[string]map[string]spec.DefinitionInput
}

// own is what a program reads and changes on a site for one person, besides what everybody reads.
type own struct{ reads, does map[string][]reader }

// Rows gives the rows of a kind some other way, from the program that uses the engine.
type Rows func(ctx context.Context, w World, given Scope) ([]any, error)

// CompileTools checks the toolsets and leaves their tools ready, with the default settings.
//
// Deprecated: use CompileToolsFor, which takes the ones of an engine.
func CompileTools(sets []spec.Toolset) (*Tools, error) {
	return CompileToolsFor(spec.Settings{}, sets)
}

// CompileToolsFor is CompileTools for an engine with those settings: its days are the ones of their zone, and its amounts
// are read and written as in their country, and they speak its language. The toolsets are the ones of spec.Rules.Ready.
func CompileToolsFor(s spec.Settings, sets []spec.Toolset) (*Tools, error) {
	t := &Tools{lang: dialectOf(s), shapes: map[string]spec.ReadShape{}, acts: map[string]spec.ActShape{}}
	for _, f := range t.lang.who.Functions {
		if t.lang.taken(f) {
			return nil, fmt.Errorf("functions: %s is one of the engine, or of mapping.Register", f.Name)
		}
	}
	sets = t.lang.who.Messages.Fill(sets)
	for _, s := range sets {
		for kind, shape := range s.Reads {
			if _, taken := t.shapes[kind]; taken || !name.MatchString(kind) {
				return nil, fmt.Errorf("%s: reads: %q is taken or is not a name", s.Kind, kind)
			}
			t.shapes[kind] = shape
		}
	}
	for _, s := range sets {
		undoes := map[string]bool{}
		for _, shape := range s.Does {
			undoes[shape.Undo] = true
		}
		for kind, shape := range s.Does {
			_, taken := t.acts[kind]
			if _, read := t.shapes[kind]; taken || read || !name.MatchString(kind) {
				return nil, fmt.Errorf("%s: does: %q is taken or is not a name", s.Kind, kind)
			}
			if !undoes[kind] && !shape.Harmless {
				if u, ok := s.Does[shape.Undo]; !ok || !slices.Equal(u.Given, []string{"done"}) {
					return nil, fmt.Errorf("%s: does: %s needs another one that undoes it, given done", s.Kind, kind)
				}
			}
			t.acts[kind] = shape
		}
	}
	for _, s := range sets {
		for _, p := range s.Tools {
			x, err := t.compile(s, p)
			if err != nil {
				return nil, fmt.Errorf("%s: %s: %w", s.Kind, p.Name, err)
			}
			if _, taken := t.Tool(p.Name); taken {
				return nil, fmt.Errorf("%s: %s: another kind has it", s.Kind, p.Name)
			}
			t.list = append(t.list, x)
		}
	}
	return t, nil
}

func (t *Tools) Tool(name string) (Tool, bool) {
	i := slices.IndexFunc(t.list, func(x Tool) bool { return x.Name == name })
	if i < 0 {
		return Tool{}, false
	}
	return t.list[i], true
}

func (t *Tools) compile(s spec.Toolset, p spec.ToolProgram) (out Tool, err error) {
	out = Tool{ToolProgram: p, rules: map[string]rule{}, hour: t.lang.anHour(), langs: languagesOf(s, p)}
	inputs := map[string]bool{"-": true}
	for _, f := range p.Input {
		inputs[f.Name] = true
	}
	for k, r := range p.Rules {
		x := rule{InputRule: r}
		if !inputs[k] || !slices.Contains([]string{"date", "clock", "number", "names", "option", "city"}, r.As) {
			return out, fmt.Errorf("rules: %s is not an input, or %q is not a way to write it", k, r.As)
		}
		if _, known := spec.Convert(1, r.Unit, r.Unit); r.Unit != "" && (!known || r.As != "number") {
			return out, fmt.Errorf("rules: %s: unit: %q is not one of a number", k, r.Unit)
		}
		if x.pattern, err = regexp.Compile("^(?:" + r.Pattern + ")$"); err != nil {
			return out, fmt.Errorf("rules: %w", err)
		}
		if x.say, err = t.lang.told(s, out.langs, r.Say); err != nil {
			return out, fmt.Errorf("rules: %s: %w", k, err)
		}
		out.rules[k] = x
	}
	if out.show, err = t.lang.compileShow(p); err != nil {
		return out, err
	}
	if len(p.Ways) == 0 {
		return out, errors.New("ways: at least one")
	}
	for i, w := range p.Ways {
		x, err := t.way(s, w, inputs, p.Login && p.Effect == spec.KindWrite, out.langs)
		if err != nil {
			return out, fmt.Errorf("ways[%d]: %w", i, err)
		}
		for k := range x.out {
			if !slices.ContainsFunc(p.Output, func(o spec.ToolOutput) bool { return o.Name == k }) {
				return out, fmt.Errorf("ways[%d]: return: output does not describe %q", i, k)
			}
		}
		out.ways = append(out.ways, x)
	}
	if p.Tries != "" {
		out.tries, _, err = t.lang.expression(p.Tries, []string{"answers", "today", "cities"})
	}
	return out, err
}

func (t *Tools) way(s spec.Toolset, w spec.ToolWay, inputs map[string]bool, writes bool, langs []string) (out way, err error) {
	names := []string{"asked", "site", "has", "today", "units", "words"}
	optional := func(e string, f func(string, []string) (value, error)) (value, error) {
		if e == "" {
			return nil, nil
		}
		return f(e, names)
	}
	plain := func(e string, names []string) (value, error) { v, _, err := t.lang.expression(e, names); return v, err }
	asks := false // the person has said yes by then
	undoes := map[string]bool{}
	for _, x := range s.Does {
		undoes[x.Undo] = true
	}
	need := func(kind string) {
		if !slices.Contains(out.needs, kind) {
			out.needs = append(out.needs, kind)
		}
	}
	with := func(d doing, x spec.ToolStep, given []string) error {
		for _, k := range given {
			if d.with[k], err = plain(x.With[k], names); err != nil {
				return fmt.Errorf("%s%s: with %s: %w", x.Read, x.Do, k, err)
			}
		}
		if len(x.With) != len(given) {
			return fmt.Errorf("%s%s: with has something else than %v", x.Read, x.Do, given)
		}
		return nil
	}
	var follow func([]spec.ToolStep, int) error
	follow = func(steps []spec.ToolStep, deep int) error {
		for _, x := range steps {
			d := doing{as: x.As, read: x.Read, ask: x.Ask, do: x.Do, covers: x.Covers, undo: x.Undo, optional: x.Optional, with: map[string]value{}}
			if d.when, err = optional(x.When, plain); err != nil {
				return fmt.Errorf("when: %w", err)
			}
			switch {
			case x.Use != "":
				block, ok := s.Blocks[x.Use]
				if !ok || deep > 3 {
					return fmt.Errorf("use: there is no block %q, or it goes too deep", x.Use)
				}
				if err := follow(block, deep+1); err != nil {
					return fmt.Errorf("%s: %w", x.Use, err)
				}
				continue
			case x.Undo:
				out.steps = append(out.steps, d)
				continue
			case x.Confirm != "":
				if !inputs["confirm"] || x.When != "" {
					return errors.New("confirm: it needs an input called confirm, and no when")
				}
				if d.confirm, err = t.lang.spokenIn(s, langs, x.Confirm, "", names); err != nil {
					return fmt.Errorf("confirm: %w", err)
				}
				asks = true
				out.steps = append(out.steps, d)
				continue
			case x.Do != "":
				shape, ok := s.Does[x.Do]
				if !ok || !writes {
					return fmt.Errorf("do: there is no %q, or the tool does not say that it writes in an account", x.Do)
				}
				if !undoes[x.Do] && !asks {
					return fmt.Errorf("do: %s goes after a confirm", x.Do)
				}
				if x.Covers != "" && !slices.Contains(names, x.Covers) {
					return fmt.Errorf("do: covers: there is no %q", x.Covers)
				}
				if x.Ask != "" {
					if d.say, err = t.lang.spokenIn(s, langs, x.Say, "", names); err != nil || !inputs[x.Ask] {
						return fmt.Errorf("do: ask: %q is not an input, or say is wrong: %w", x.Ask, err)
					}
				}
				if err := with(d, x, shape.Given); err != nil {
					return err
				}
				if need(x.Do); shape.Undo != "" {
					need(shape.Undo)
				}
			case x.Ask != "":
				if !inputs[x.Ask] || x.When == "" {
					return fmt.Errorf("ask: %q is not an input, or it does not say when", x.Ask)
				}
				if x.Say != "" {
					if d.say, err = t.lang.spokenIn(s, langs, x.Say, "", names); err != nil {
						return fmt.Errorf("say: %w", err)
					}
				}
				out.steps = append(out.steps, d)
				continue
			case x.Read != "":
				shape, ok := t.shapes[x.Read]
				if !ok {
					return fmt.Errorf("read: there is no %q", x.Read)
				}
				if err := with(d, x, shape.Given); err != nil {
					return err
				}
				if !x.Optional {
					need(x.Read)
				}
			case x.Let != "":
				if d.let, err = plain(x.Let, names); err != nil {
					return fmt.Errorf("let: %w", err)
				}
			default:
				return errors.New("a step reads, lets, asks, uses a block, confirms, does or undoes")
			}
			if !name.MatchString(x.As) {
				return fmt.Errorf("as: %q is not a name", x.As)
			}
			if !slices.Contains(names, x.As) {
				names = append(names, x.As)
			}
			out.steps = append(out.steps, d)
		}
		return nil
	}
	if err := follow(w.Steps, 0); err != nil {
		return out, err
	}
	for _, m := range w.Message {
		var x sentence
		if x.when, err = optional(m.When, plain); err != nil {
			return out, fmt.Errorf("message: %w", err)
		}
		if x.say, err = t.lang.spokenIn(s, langs, m.Say, m.Count, names); err != nil {
			return out, fmt.Errorf("message: %w", err)
		}
		out.message = append(out.message, x)
	}
	out.out = map[string]value{}
	for k, e := range w.Return {
		if out.out[k], err = plain(e, names); err != nil {
			return out, fmt.Errorf("return: %s: %w", k, err)
		}
	}
	return out, nil
}

// sentenceOf is always a text, with expressions inside braces.
func (lang *dialect) sentenceOf(s string, names []string) (value, error) {
	return lang.template(strings.TrimPrefix(s, "="), names)
}

// Site checks how a site is read and leaves it ready. facts are what the tools can say of it, such as its note. Two of them
// also say how its prices are written: country, in two letters, and currency, in three. Without them they are written as in
// the country of the engine. The tools always find a currency in site.currency. city is the name of the only one it serves;
// site.default_city is that one or, when the facts do not say, the DefaultCity of the engine.
func (t *Tools) Site(domainName string, facts Scope, reads map[string][]spec.Read) (*Site, error) {
	lang, err := t.lang.at(Text(facts["country"]), Text(facts["currency"]))
	if err != nil {
		return nil, err
	}
	ready, err := t.readers(lang, domainName, reads, anybody)
	if err != nil {
		return nil, err
	}
	said := Scope{}
	maps.Copy(said, facts)
	said["currency"] = lang.site.Code()
	if _, told := facts["default_city"]; !told {
		said["default_city"] = cmp.Or(Text(facts["city"]), t.lang.who.CityName(t.lang.who.DefaultCity))
	}
	return &Site{name: domainName, facts: said, reads: ready, rows: map[string]Rows{}, lang: lang}, nil
}

// WithInputs is the same site with what it says of the inputs of its tools, by tool and by input, once it is checked.
func (t *Tools) WithInputs(s *Site, inputs map[string]map[string]spec.DefinitionInput) (*Site, error) {
	for _, tool := range slices.Sorted(maps.Keys(inputs)) {
		x, ok := t.Tool(tool)
		if !ok {
			return nil, fmt.Errorf("inputs: there is no tool %q", tool)
		}
		for _, name := range slices.Sorted(maps.Keys(inputs[tool])) {
			if !slices.ContainsFunc(x.Input, func(f spec.ActionField) bool { return f.Name == name }) {
				return nil, fmt.Errorf("inputs: %s does not take %q", tool, name)
			}
			o := inputs[tool][name]
			if err := o.Check(x.Rules[name]); err != nil {
				return nil, fmt.Errorf("inputs: %s: %s: %w", tool, name, err)
			}
			if o.Default == "" {
				continue
			}
			if _, err := x.takeOne(t.lang.who, inputs[tool], name, "", x.langs[0]); err != nil {
				return nil, fmt.Errorf("inputs: %s: %s: default: %q cannot be written there", tool, name, o.Default)
			}
		}
	}
	out := *s
	out.inputs = inputs
	return &out, nil
}

// Asks are the inputs of a tool on this site: with the options, the limits and the units it says.
func (t *Tools) Asks(s *Site, tool string) []spec.ActionField {
	x, ok := t.Tool(tool)
	if !ok || s == nil {
		return nil
	}
	return x.Asks(t.lang.who, s.inputs[tool])
}

func (t *Tools) readers(lang *dialect, site string, reads map[string][]spec.Read, as who) (map[string][]reader, error) {
	out := map[string][]reader{}
	for _, kind := range slices.Sorted(maps.Keys(reads)) {
		shape, ok := t.shapes[kind]
		if !ok || len(reads[kind]) == 0 || len(reads[kind]) > 4 {
			return nil, fmt.Errorf("reads: there is no %q, or it does not have from 1 to 4 requests", kind)
		}
		for i, r := range reads[kind] {
			if r.Fallback && i == 0 {
				return nil, fmt.Errorf("reads.%s[0].fallback: there is no read before it", kind)
			}
			x, err := lang.compileRead(site, r, shape, as)
			if err != nil {
				return nil, fmt.Errorf("reads.%s[%d].%w", kind, i, err)
			}
			out[kind] = append(out[kind], x)
		}
	}
	return out, nil
}

// Own gives the same site with what it reads and changes for one person, checked like the rest. This module signs in
// nowhere and never calls it: it is for a program that has the permission of the person and a World that can use it.
//
// Nothing changes until Inside. There, the requests of these reads and changes reach the World marked as Own. Each kind
// of does is something the toolsets declare; one that has an undo needs it here too.
func (t *Tools) Own(s *Site, reads map[string][]spec.Read, does map[string]spec.Read) (*Site, error) {
	ready, err := t.readers(s.lang, s.name, reads, person)
	if err != nil {
		return nil, err
	}
	o := &own{reads: ready, does: map[string][]reader{}}
	for _, kind := range slices.Sorted(maps.Keys(does)) {
		shape, ok := t.acts[kind]
		if !ok {
			return nil, fmt.Errorf("does: there is no %q", kind)
		}
		if shape.Undo != "" && does[shape.Undo].Request.URL == "" {
			return nil, fmt.Errorf("does: %s needs %s, which undoes it", kind, shape.Undo)
		}
		r := does[kind]
		if r.Fallback {
			return nil, fmt.Errorf("does.%s.fallback: only for reads", kind)
		}
		if len(r.Each) == 0 {
			r.Each = []string{"[true] as done_once"} // what was done is one row
		}
		x, err := s.lang.compileRead(s.name, r, shape.ReadShape, change)
		if err != nil {
			return nil, fmt.Errorf("does.%s.%w", kind, err)
		}
		o.does[kind] = []reader{x}
	}
	out := *s
	out.own = o
	return &out, nil
}

// Inside is the same site for the person that Own was for: what it reads for them goes before what everybody reads, and
// its tools can change what does says. Without Own it is the site as it was.
func (s *Site) Inside() *Site {
	if s.own == nil {
		return s
	}
	out := *s
	out.reads, out.does = maps.Clone(s.reads), s.own.does
	maps.Copy(out.reads, s.own.reads)
	return &out
}

// With is the same site with one kind of rows read some other way.
func (s *Site) With(kind string, f Rows) *Site {
	out := *s
	out.rows = maps.Clone(s.rows)
	out.rows[kind] = f
	return &out
}

// Over is the same site with what another way of reading it adds: the reads that this one does not have itself. The prices are
// written as base says, which knows at least as much of where the site is. Without a base it is the site as it was.
func (s *Site) Over(base *Site) *Site {
	if base == nil {
		return s
	}
	out := *s
	out.lang, out.facts, out.reads, out.rows = base.lang, maps.Clone(s.facts), maps.Clone(s.reads), maps.Clone(s.rows)
	out.facts["country"], out.facts["currency"] = base.facts["country"], base.facts["currency"]
	for kind, r := range base.reads {
		if !s.has(kind) {
			out.reads[kind] = r
		}
	}
	for kind, f := range base.rows {
		if !s.has(kind) {
			out.rows[kind] = f
		}
	}
	return &out
}

func (s *Site) has(kind string) bool {
	return s.reads[kind] != nil || s.rows[kind] != nil || s.does[kind] != nil
}

func (x Tool) way(s *Site) *way {
	for i, w := range x.ways {
		if !slices.ContainsFunc(w.needs, func(k string) bool { return !s.has(k) }) {
			return &x.ways[i]
		}
	}
	return nil
}

// Offers are the tools a site can have with what it gives, in the order people see them.
func (t *Tools) Offers(s *Site) (out []string) {
	for _, x := range t.list {
		if !x.Login && x.way(s) != nil {
			out = append(out, x.Name)
		}
	}
	return out
}

// OwnOffers are the tools a site has only Inside.
func (t *Tools) OwnOffers(s *Site) (out []string) {
	if s == nil || s.own == nil {
		return nil
	}
	in := s.Inside()
	for _, x := range t.list {
		if !x.Login {
			continue
		}
		if w := x.way(in); w != nil && slices.ContainsFunc(w.needs, func(k string) bool { return s.own.reads[k] != nil || s.own.does[k] != nil }) {
			out = append(out, x.Name)
		}
	}
	return out
}

func ask(input, message string) error {
	return spec.Invalid(map[string]string{"input." + input: message})
}

func wrong(input, key string, args spec.Args) error {
	return spec.Mistaken(map[string]spec.Phrase{"input." + input: {Key: key, Args: args}})
}

// take reads what the person or their agent wrote, on a site that says own of the inputs.
func (x Tool) take(who spec.Settings, own map[string]spec.DefinitionInput, in map[string]string, lang string) (Scope, error) {
	out := Scope{}
	for _, f := range x.Input {
		v, err := x.takeOne(who, own, f.Name, in[f.Name], lang)
		if err != nil {
			return nil, err
		}
		if v != nil {
			out[f.Name] = v
		}
	}
	return out, nil
}

// takeOne reads one input. It is nil when nobody wrote it and there is nothing to put in its place.
func (x Tool) takeOne(who spec.Settings, own map[string]spec.DefinitionInput, name, s, lang string) (any, error) {
	f := x.Input[slices.IndexFunc(x.Input, func(f spec.ActionField) bool { return f.Name == name })]
	r, o := x.rules[name], own[name]
	s = strings.TrimSpace(s)
	theirs := who.Units.Of(r.Unit) // what people write it in; a default is written in the one of the site
	if s == "" {
		s, theirs = o.Default, o.UnitAt(r.InputRule)
	}
	if len(o.Options) > 0 {
		f.Options = o.Options
	}
	choose := func() int {
		return slices.IndexFunc(f.Options, func(o spec.Option) bool { return o.Value == s || spec.Fold(o.Label) == spec.Fold(s) })
	}
	switch r.As {
	case "date":
		if _, err := time.Parse(time.DateOnly, s); s != "" && err != nil {
			return nil, wrong(name, "input.like", spec.Args{"example": "2026-12-31"})
		}
	case "clock":
		if s == "" {
			return nil, nil
		}
		n, ok := Minutes(s)
		if !ok {
			return nil, wrong(name, "input.like", spec.Args{"example": x.hour})
		}
		return n, nil
	case "number":
		return r.number(s, theirs, f, o)
	case "option": // the value and the label of the one chosen
		i := choose()
		if i < 0 {
			if s == "" && !f.Required {
				return nil, nil
			}
			return nil, r.no(name, lang)
		}
		return map[string]any{"value": f.Options[i].Value, "label": f.Options[i].Label}, nil
	case "city": // the same, with what the engine knows of it
		if len(o.Options) == 0 {
			f.Options = nil
			for _, c := range who.Cities {
				f.Options = append(f.Options, spec.Option{Value: c.Key, Label: c.Name})
			}
		}
		if s == "" && !f.Required {
			return nil, nil
		}
		value, label := s, s
		if i := choose(); i >= 0 {
			value, label = f.Options[i].Value, f.Options[i].Label
		} else if s == "" || len(f.Options) > 0 || len(s) > 200 {
			return nil, r.no(name, lang)
		}
		city := map[string]any{"value": value, "label": label}
		if c, ok := who.City(value); ok {
			city["code"], city["region"], city["lat"], city["lng"] = c.Code, c.Region, c.Lat, c.Lng
		}
		return city, nil
	case "names":
		names := []any{}
		for _, one := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
			one = strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(spec.Fold(one)))
			if one == "" || slices.Contains(names, any(one)) {
				continue
			}
			if !r.pattern.MatchString(one) {
				return nil, r.no(name, lang)
			}
			names = append(names, one)
		}
		if r.Most > 0 && len(names) > int(r.Most) {
			return nil, wrong(name, "input.at_most", spec.Args{"most": r.Most})
		}
		return names, nil
	}
	if len(o.Options) > 0 && s != "" { // a text of which the site only takes some
		i := choose()
		switch {
		case i < 0 && r.Say == "":
			return nil, wrong(name, "input.choice", nil)
		case i < 0:
			return nil, r.no(name, lang)
		}
		s = f.Options[i].Value
	}
	return s, nil
}

// number reads an amount written in the unit of those people and gives it in the one of the site.
func (r rule) number(s, theirs string, f spec.ActionField, o spec.DefinitionInput) (any, error) {
	site := o.UnitAt(r.InputRule)
	n, ok := r.Default, true
	if s != "" {
		n, ok = number(s)
	} else {
		theirs = r.Unit // the default of the tool is in the unit of the tool
	}
	if theirs != site {
		n, _ = spec.Convert(n, theirs, site)
	}
	if r.Whole {
		n = math.Ceil(n)
	}
	least, most := r.LimitsAt(o)
	if ok && s == "" && r.Default == 0 && !f.Required {
		return n, nil // nobody said it
	}
	if ok && n >= least && (most == 0 || n <= most) {
		return n, nil
	}
	shown := func(x float64) string {
		if theirs == "" {
			return Text(x)
		}
		x, _ = spec.Convert(x, site, theirs)
		return Text(math.Round(x*100)/100) + " " + theirs
	}
	if most == 0 {
		return nil, wrong(f.Name, "input.at_least", spec.Args{"least": shown(least)})
	}
	return nil, wrong(f.Name, "input.between", spec.Args{"least": shown(least), "most": shown(most)})
}

// Run follows the steps of a tool on a site and gives its answer. It speaks the language of the engine, unless the context
// asks for another: see spec.WithLanguage.
func (t *Tools) Run(ctx context.Context, w World, s *Site, tool string, in map[string]string, now time.Time) (spec.ToolResult, error) {
	voice := t.lang.who.Voice(ctx)
	res, err := t.run(ctx, voice, w, s, tool, in, now)
	return res, voice.Explain(err)
}

func (t *Tools) run(ctx context.Context, voice spec.Voice, w World, s *Site, tool string, in map[string]string, now time.Time) (spec.ToolResult, error) {
	none := spec.ToolResult{}
	x, ok := t.Tool(tool)
	if !ok || x.way(s) == nil {
		return none, spec.ErrNotFound
	}
	y := x.way(s)
	lang := voice.Choose(x.langs)
	r := &running{ctx: ctx, w: w, site: s, tool: x.Name, lang: lang}
	sc, err := t.follow(r, x, y, in, now)
	var wait unconfirmed
	if errors.As(err, &wait) {
		return spec.ToolResult{Message: voice.Say(spec.Phrase{Key: "tool.confirm", Args: spec.Args{"what": wait.what, "key": wait.key}}),
			Data: map[string]any{"needs_confirmation": true, "about_to": wait.what, "confirm": wait.key}}, nil
	}
	if err != nil {
		r.back()
		return none, err
	}
	failed := func(where string, err error) (spec.ToolResult, error) {
		r.back() // nobody would know that it was done
		slog.WarnContext(ctx, "a tool could not finish its answer", "tool", tool, "site", s.facts["site"], "where", where, "error", err.Error())
		return none, spec.ErrActionFailed
	}
	var say []string
	for _, m := range y.message {
		if m.when != nil {
			if v, err := m.when(sc); err != nil {
				return failed("message", err)
			} else if !yes(v) {
				continue
			}
		}
		v, err := m.say.in(lang)(sc)
		if err != nil {
			return failed("message", err)
		}
		if line := strings.TrimSpace(Text(v)); line != "" {
			say = append(say, line)
		}
	}
	out := spec.ToolResult{Message: strings.Join(say, " "), Data: map[string]any{}}
	for k, f := range y.out {
		v, err := f(sc)
		if err != nil {
			return failed(k, err)
		}
		if v != nil {
			out.Data[k] = v
		}
	}
	if out.Lines, err = x.lines(out.Data); err != nil {
		return failed("show", err)
	}
	return out, nil
}

// running remembers what a tool changed, to take it back.
type running struct {
	ctx  context.Context
	w    World
	site *Site
	tool string
	lang string // the one it speaks
	made []undoable
}

type undoable struct {
	as, undo string
	row      any
}

// unconfirmed stops a tool until the person says yes to what it is about to do.
type unconfirmed struct{ what, key string }

func (unconfirmed) Error() string { return "it waits for a yes" }

// back undoes what was done, the last first, even when who asked is gone.
func (r *running) back() {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.ctx), 20*time.Second)
	defer cancel()
	for _, x := range slices.Backward(r.made) {
		if _, err := rows(ctx, r.w, r.site.does[x.undo], Scope{"done": x.row}); err != nil {
			slog.WarnContext(ctx, "a change in an account was not undone", "site", r.site.facts["site"], "tool", r.tool, "undo", x.undo, "error", err.Error())
		}
	}
	r.made = nil
}

func (t *Tools) follow(r *running, x Tool, y *way, in map[string]string, now time.Time) (Scope, error) {
	ctx, w, s := r.ctx, r.w, r.site
	taken, err := x.take(t.lang.who, s.inputs[x.Name], in, r.lang)
	if err != nil {
		return nil, err
	}
	has := map[string]any{}
	for k := range t.shapes {
		has[k] = s.has(k)
	}
	for k := range t.acts {
		has[k] = s.has(k) || s.own != nil && s.own.does[k] != nil // a tool for everybody can tell that there is more inside
	}
	units := map[string]any{} // of each input: the one people use, and the one the site counts in
	for k, r := range x.rules {
		if r.Unit != "" {
			units[k] = map[string]any{"asked": t.lang.who.Units.Of(r.Unit), "site": s.inputs[x.Name][k].UnitAt(r.InputRule)}
		}
	}
	sc := Scope{"asked": taken, "site": s.facts, "has": has, "today": t.lang.today(now), "units": units, "words": x.words(r.lang)}
	failed := func(where string, err error) error {
		slog.WarnContext(ctx, "a tool could not follow a step", "tool", x.Name, "site", s.facts["site"], "step", where, "error", err.Error())
		return spec.ErrActionFailed
	}
	for _, d := range y.steps {
		if d.when != nil {
			v, err := d.when(sc)
			if err != nil {
				return nil, failed(d.as+d.ask, err)
			}
			if !yes(v) {
				continue
			}
		}
		if d.optional && !s.has(d.read) {
			sc[d.as] = nil
			continue
		}
		given := Scope{"today": sc["today"]}
		for k, f := range d.with {
			if given[k], err = f(sc); err != nil {
				return nil, failed(d.as, err)
			}
		}
		switch {
		case d.undo:
			r.back()
		case d.confirm != nil:
			v, err := d.confirm.in(r.lang)(sc)
			if err != nil {
				return nil, failed("confirm", err)
			}
			sum := sha256.Sum256([]byte(x.Name + "\n" + Text(s.facts["site"]) + "\n" + Text(v)))
			if key := hex.EncodeToString(sum[:4]); !strings.EqualFold(Text(taken["confirm"]), key) {
				return nil, unconfirmed{Text(v), key}
			}
		case d.do != "":
			got, err := rows(ctx, w, s.does[d.do], given)
			var no Refused
			if errors.As(err, &no) && d.ask != "" && slices.Contains([]int{400, 409, 422}, no.Status) {
				say, err := d.say.in(r.lang)(sc)
				if err != nil {
					return nil, failed(d.as, err)
				}
				return nil, ask(d.ask, Text(say))
			}
			if err != nil {
				return nil, err
			}
			if len(got) != 1 {
				return nil, spec.ErrActionFailed
			}
			sc[d.as] = got[0]
			if undo := t.acts[d.do].Undo; undo != "" {
				r.made = append(slices.DeleteFunc(r.made, func(c undoable) bool { return c.as == d.covers }), undoable{d.as, undo, got[0]})
			}
		case d.ask == "-":
			return nil, spec.ErrActionFailed
		case d.ask != "":
			say := ""
			if d.say != nil {
				v, err := d.say.in(r.lang)(sc)
				if err != nil {
					return nil, failed(d.ask, err)
				}
				say = Text(v)
			}
			return nil, ask(d.ask, say)
		case d.read != "":
			sc[d.as] = nil
			var got []any
			if f := s.rows[d.read]; f != nil {
				got, err = f(ctx, w, given)
			} else {
				got, err = rows(ctx, w, s.reads[d.read], given)
			}
			if err != nil {
				if d.optional && ctx.Err() == nil {
					continue
				}
				return nil, err
			}
			sc[d.as] = got
		default:
			if sc[d.as], err = d.let(sc); err != nil {
				return nil, failed(d.as, err)
			}
		}
	}
	return sc, nil
}

// CheckTries is Tools.CheckTries with the default settings.
//
// Deprecated: use the one of the Tools of an engine, which know its functions.
func CheckTries(own []map[string]string) error { return dialectOf(spec.Settings{}).checkTries(own) }

// CheckTries tells if the inputs a site gives for its trials can be written.
func (t *Tools) CheckTries(own []map[string]string) error { return t.lang.checkTries(own) }

func (lang *dialect) checkTries(own []map[string]string) error {
	for _, one := range own {
		for k, s := range one {
			if _, err := lang.template(s, []string{"today"}); err != nil {
				return fmt.Errorf("%s: %w", k, err)
			}
		}
	}
	return nil
}

// Tries are inputs worth trying on a real site, given what the tools before this one answered.
func (t *Tools) Tries(tool string, own []map[string]string, answers map[string]map[string]any, now time.Time) (out []map[string]string) {
	today := Scope{"today": t.lang.today(now)}
	for _, one := range own {
		in := map[string]string{}
		for k, s := range one {
			if f, err := t.lang.template(s, []string{"today"}); err == nil {
				v, _ := f(today)
				in[k] = Text(v)
			}
		}
		out = append(out, in)
	}
	if out != nil {
		return out
	}
	x, ok := t.Tool(tool)
	if !ok || x.tries == nil {
		return []map[string]string{{}}
	}
	all := map[string]any{}
	for k, v := range answers {
		all[k] = v
	}
	v, err := x.tries(Scope{"answers": all, "today": t.lang.today(now), "cities": t.lang.cities()})
	if err != nil {
		return nil
	}
	for _, one := range list(v) {
		m, _ := one.(map[string]any)
		in := map[string]string{}
		for k, v := range m {
			in[k] = Text(v)
		}
		out = append(out, in)
	}
	return out
}
