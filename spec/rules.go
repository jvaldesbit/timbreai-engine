package spec

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

// Rules are what serves many sites: the tools of each kind and how each platform is read.
type Rules struct {
	Toolsets  []Toolset
	Platforms []Platform
}

type RuleKind string

const (
	RuleTools    RuleKind = "tools"
	RulePlatform RuleKind = "platform"

	MaxRule = 256 << 10
)

// RuleFile is one of them as it is written and kept.
type RuleFile struct {
	Kind RuleKind        `json:"kind"`
	Name string          `json:"name"`
	Body json.RawMessage `json:"body"`
}

// RuleTrial is how one real site did with a change.
type RuleTrial struct {
	Site    string      `json:"site"`
	OK      bool        `json:"ok"`      // nothing that worked stopped working
	Already bool        `json:"already"` // something fails, but it fails the same without the change
	Answers []ToolTrial `json:"answers"`
	Problem string      `json:"problem"`
	TookMs  int64       `json:"took_ms"`
}

func (f *RuleFile) read(r *Rules) error {
	switch f.Kind {
	case RuleTools:
		t, err := ParseToolset(f.Body)
		if err != nil {
			return err
		}
		if f.Name == "" {
			f.Name = t.Kind
		}
		if t.Kind != f.Name || !ruleName(f.Name) {
			return errors.New("kind: it must be its name, in lowercase letters")
		}
		r.Toolsets = append(slices.DeleteFunc(slices.Clone(r.Toolsets), func(x Toolset) bool { return x.Kind == t.Kind }), t)
	case RulePlatform:
		p, err := ParsePlatform(f.Body)
		if err != nil {
			return err
		}
		if f.Name == "" {
			f.Name = p.Name
		}
		if p.Name != f.Name || !ruleName(f.Name) {
			return errors.New("name: it must be its name, in lowercase letters")
		}
		r.Platforms = append(slices.DeleteFunc(slices.Clone(r.Platforms), func(x Platform) bool { return x.Name == p.Name }), p)
	default:
		return fmt.Errorf("there is no kind of rule %q", f.Kind)
	}
	return nil
}

func ruleName(s string) bool {
	return s != "" && len(s) <= 40 && !strings.ContainsFunc(s, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' })
}

// With is the same rules with one changed or added. It names the file by what is inside.
func (r Rules) With(f *RuleFile) (Rules, error) {
	err := f.read(&r)
	return r, err
}

// Files writes the rules as they are kept.
func (r Rules) Files() (out []RuleFile, err error) {
	add := func(kind RuleKind, name string, v any) {
		raw, bad := json.Marshal(v)
		err = errors.Join(err, bad)
		out = append(out, RuleFile{kind, name, raw})
	}
	for _, t := range r.Toolsets {
		add(RuleTools, t.Kind, t)
	}
	for _, p := range r.Platforms {
		add(RulePlatform, p.Name, p)
	}
	return out, err
}

// RuleFiles are the ones that come with the program.
var RuleFiles = sync.OnceValue(func() Rules { return Rules{Toolsets: ToolsetFiles(), Platforms: PlatformFiles()} })

// Ready gives every tool its steps and puts the kinds in order.
func (r Rules) Ready() (Rules, error) {
	out := Rules{}
	for _, t := range r.Toolsets {
		x, err := t.expand()
		if err != nil {
			return out, err
		}
		out.Toolsets = append(out.Toolsets, x)
	}
	out.Platforms = slices.SortedStableFunc(slices.Values(r.Platforms), func(a, b Platform) int { return strings.Compare(a.Name, b.Name) })
	slices.SortStableFunc(out.Toolsets, func(a, b Toolset) int { return cmp.Or(a.Rank-b.Rank, strings.Compare(a.Kind, b.Kind)) })
	return out, nil
}

// For is the same rules, which are Ready, in an engine with these settings, which are Filled: what people read of an amount
// says the unit they have to write it in, in every language of its Messages.
func (r Rules) For(s Settings) Rules {
	r.Toolsets = s.Messages.Fill(r.Toolsets)
	for i, t := range r.Toolsets {
		t.Tools = slices.Clone(t.Tools)
		for j, p := range t.Tools {
			t.Tools[j].Texts = p.textsIn(s.Units)
		}
		r.Toolsets[i] = t
	}
	return r
}

// labelled says the unit once, however many times it is asked.
func labelled(label, unit string) string {
	if unit = " (" + unit + ")"; unit == " ()" || strings.HasSuffix(label, unit) {
		return label
	}
	return label + unit
}

func (p ToolProgram) textsIn(u Units) map[string]ToolTexts {
	out := maps.Clone(p.Texts)
	for l, x := range out {
		x.Fields = maps.Clone(x.Fields)
		for name, label := range x.Fields {
			x.Fields[name] = labelled(label, u.Of(p.Rules[name].Unit))
		}
		out[l] = x
	}
	return out
}

// Breaks tells what an agent that knows the tools of before would miss with the ones of now.
func Breaks(before, now []Toolset) (out []string) {
	find := func(name string) (SiteTool, bool) {
		for _, s := range now {
			for _, p := range s.Tools {
				if p.Name == name {
					return p.SiteTool, true
				}
			}
		}
		return SiteTool{}, false
	}
	for _, s := range before {
		for _, p := range s.Tools {
			x, ok := find(p.Name)
			if !ok {
				out = append(out, p.Name+" is gone")
				continue
			}
			for _, f := range p.Input {
				if !slices.ContainsFunc(x.Input, func(o ActionField) bool { return o.Name == f.Name }) {
					out = append(out, p.Name+" no longer takes "+f.Name)
				}
			}
			for _, f := range x.Input {
				i := slices.IndexFunc(p.Input, func(o ActionField) bool { return o.Name == f.Name })
				if f.Required && (i < 0 || !p.Input[i].Required) {
					out = append(out, p.Name+" now needs "+f.Name)
				}
			}
			for _, o := range p.Output {
				if !slices.ContainsFunc(x.Output, func(n ToolOutput) bool { return n.Name == o.Name }) {
					out = append(out, p.Name+" no longer gives "+o.Name)
				}
			}
		}
	}
	return out
}

// Names are the tools it describes, or the reads it gives.
func (f RuleFile) Names() []string {
	var x struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
		Reads map[string]json.RawMessage `json:"reads"`
	}
	out := []string{}
	if json.Unmarshal(f.Body, &x) != nil {
		return out
	}
	for _, t := range x.Tools {
		out = append(out, t.Name)
	}
	if f.Kind == RulePlatform {
		out = append(out, slices.Sorted(maps.Keys(x.Reads))...)
	}
	return out
}
