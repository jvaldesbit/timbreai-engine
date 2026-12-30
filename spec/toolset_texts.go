package spec

import (
	"cmp"
	"maps"
	"slices"
)

// codeKind is the toolset where the messages of the tools of shops that still need code are.
const codeKind = "shop"

func (s Toolset) language() string { return cmp.Or(s.Language, lastLanguage) }

// languages are the ones agents can read a tool in.
func (p ToolProgram) languages(s Toolset) []string {
	return append(slices.Sorted(maps.Keys(p.Texts)), s.language())
}

// either has everything of a, and what only b has.
func either[V any](a, b map[string]V) map[string]V {
	if len(b) == 0 {
		return a
	}
	out := maps.Clone(b)
	maps.Copy(out, a)
	return out
}

func (t SetTexts) or(o SetTexts) SetTexts {
	return SetTexts{Guide: cmp.Or(t.Guide, o.Guide), Say: either(t.Say, o.Say)}
}

func (t ToolTexts) or(o ToolTexts) ToolTexts {
	return ToolTexts{Title: cmp.Or(t.Title, o.Title), Text: cmp.Or(t.Text, o.Text), Job: cmp.Or(t.Job, o.Job), Fields: either(t.Fields, o.Fields),
		Help: either(t.Help, o.Help), Words: either(t.Words, o.Words), Description: cmp.Or(t.Description, o.Description), Inputs: either(t.Inputs, o.Inputs)}
}

// forPeople leaves out what only agents read: without it in a language, they read what people do.
func (t ToolTexts) forPeople() ToolTexts {
	t.Description, t.Inputs = "", nil
	return t
}

// Fill gives the same toolsets with what these messages add to their Texts. What a toolset says itself goes first. A tool that
// has some words in a language gets all of them: the ones that nobody wrote are the ones of another language.
func (m *Messages) Fill(sets []Toolset) []Toolset {
	sets = slices.Clone(sets)
	for i, set := range sets {
		texts, tools := maps.Clone(set.Texts), slices.Clone(set.Tools)
		if texts == nil {
			texts = map[string]SetTexts{}
		}
		for _, l := range m.Languages() {
			more, ok := m.files[l].Toolsets[set.Kind]
			if !ok {
				continue
			}
			texts[l] = texts[l].or(more.SetTexts)
			for j, p := range tools {
				own, written := p.Texts[l]
				t, ok := more.Tools[p.Name]
				if !ok && !written {
					continue
				}
				if p.Like != "" { // it asks the same, so it calls it the same
					like := more.Tools[p.Like]
					t = t.or(ToolTexts{Fields: like.Fields, Help: like.Help, Words: like.Words, Inputs: like.Inputs})
				}
				t.Words = p.known(t.Words)
				p.Texts = maps.Clone(p.Texts)
				if p.Texts == nil {
					p.Texts = map[string]ToolTexts{}
				}
				p.Texts[l] = own.or(t).or(p.another(l)).or(p.itself())
				tools[j] = p
			}
		}
		if len(texts) > 0 {
			set.Texts = texts
		}
		set.Tools = tools
		sets[i] = set
	}
	return sets
}

// known leaves out the words that a tool with texts of its own does not have: these messages may be about another version of it.
func (p ToolProgram) known(words map[string]string) map[string]string {
	if len(p.Texts) == 0 {
		return words
	}
	words = maps.Clone(words)
	maps.DeleteFunc(words, func(k, _ string) bool {
		for _, t := range p.Texts {
			if t.Words[k] != "" {
				return false
			}
		}
		return true
	})
	return words
}

// another is what a tool says to people in English, or in any language but one.
func (p ToolProgram) another(but string) ToolTexts {
	have := slices.DeleteFunc(slices.Sorted(maps.Keys(p.Texts)), func(l string) bool { return l == but })
	return p.Texts[Voice{}.Choose(have)].forPeople()
}

// itself is what a tool without texts says, as it was written.
func (p ToolProgram) itself() ToolTexts {
	t := ToolTexts{Title: p.Title, Text: p.Description, Job: p.Title, Fields: map[string]string{}, Help: map[string]string{}}
	for _, f := range p.Input {
		t.Fields[f.Name], t.Help[f.Name] = f.Label, cmp.Or(f.Description, f.Label)
	}
	return t
}

// said is the same tool in some words. Its name never changes: it is what agents call.
func (t SiteTool) said(w ToolTexts) SiteTool {
	t.Title, t.Description = cmp.Or(w.Title, t.Title), cmp.Or(w.Description, w.Text, t.Description)
	t.Input = slices.Clone(t.Input)
	for i, f := range t.Input {
		t.Input[i].Label = cmp.Or(w.Fields[f.Name], f.Label)
		t.Input[i].Description = cmp.Or(w.Inputs[f.Name], w.Help[f.Name], f.Description)
	}
	return t
}

// coded are the words of a tool that is not in the files of the toolsets.
func (v Voice) coded(name string) ToolTexts {
	out := ToolTexts{}
	add := func(t ToolTexts) {
		if out.Title != "" {
			t = t.forPeople()
		}
		out = out.or(t)
	}
	if v.messages != nil {
		for _, l := range v.order {
			add(v.messages.files[l].Toolsets[codeKind].Tools[name])
		}
	}
	add(english().Toolsets[codeKind].Tools[name])
	return out
}

// Guide is what an agent should know before using the tools of a set.
func (v Voice) Guide(set Toolset) string {
	if v.messages != nil {
		set = v.messages.Fill([]Toolset{set})[0]
	}
	have := []string{}
	for l, t := range set.Texts {
		if t.Guide != "" {
			have = append(have, l)
		}
	}
	if set.Guide != "" {
		have = append(have, set.language())
	}
	l := v.Choose(have)
	return cmp.Or(set.Texts[l].Guide, set.Guide)
}
