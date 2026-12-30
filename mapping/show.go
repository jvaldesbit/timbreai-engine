package mapping

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

type lines struct{ each, title, detail, side, href value }

var languages = []string{"es", "en"}

// compileShow checks that a tool can be read by people in every language: its name, its inputs and its answer.
func (lang *dialect) compileShow(p spec.ToolProgram) (out []lines, err error) {
	if len(p.Texts) == 0 && len(p.Show) == 0 {
		return nil, nil
	}
	for _, l := range languages {
		x := p.Texts[l]
		if x.Title == "" || x.Text == "" || x.Job == "" {
			return nil, fmt.Errorf("texts: %s needs title, text and job", l)
		}
		all := []string{x.Title, x.Text, x.Job}
		for _, f := range p.Input {
			if x.Fields[f.Name] == "" || x.Help[f.Name] == "" {
				return nil, fmt.Errorf("texts: %s does not tell what %s is", l, f.Name)
			}
			all = append(all, x.Fields[f.Name], x.Help[f.Name])
		}
		if strings.ContainsAny(strings.Join(all, ""), "{}@|<>") {
			return nil, errors.New("texts: only words, without { } @ | < or >")
		}
		for k := range p.Texts[languages[0]].Words {
			if x.Words[k] == "" {
				return nil, fmt.Errorf("texts: %s lacks the word %s", l, k)
			}
		}
	}
	for i, s := range p.Show {
		var x lines
		names := []string{"data", "words"}
		if s.Each != "" {
			if x.each, _, err = lang.expression(s.Each, names); err != nil {
				return nil, fmt.Errorf("show[%d].each: %w", i, err)
			}
			names = append(names, "x")
		}
		for _, f := range []struct {
			from string
			to   *value
		}{{s.Title, &x.title}, {s.Detail, &x.detail}, {s.Side, &x.side}, {s.Href, &x.href}} {
			if f.from == "" {
				continue
			}
			if *f.to, _, err = lang.expression(f.from, names); err != nil {
				return nil, fmt.Errorf("show[%d]: %w", i, err)
			}
		}
		if x.title == nil {
			return nil, fmt.Errorf("show[%d]: it needs a title", i)
		}
		out = append(out, x)
	}
	return out, nil
}

// lines are the answer as people read it, in each language. One without a title is left out.
func (x Tool) lines(data map[string]any) (map[string][]spec.AnswerLine, error) {
	if len(x.show) == 0 {
		return nil, nil
	}
	out := map[string][]spec.AnswerLine{}
	for _, l := range languages {
		words := map[string]any{}
		for k, v := range x.Texts[l].Words {
			words[k] = v
		}
		out[l] = []spec.AnswerLine{}
		for _, s := range x.show {
			items := []any{nil}
			if s.each != nil {
				v, err := s.each(Scope{"data": data, "words": words})
				if err != nil {
					return nil, err
				}
				items = list(v)
			}
			for _, item := range items {
				var line spec.AnswerLine
				for _, f := range []struct {
					from value
					to   *string
				}{{s.title, &line.Title}, {s.detail, &line.Detail}, {s.side, &line.Side}, {s.href, &line.Href}} {
					if f.from == nil {
						continue
					}
					v, err := f.from(Scope{"data": data, "words": words, "x": item})
					if err != nil {
						return nil, err
					}
					*f.to = spec.CleanLine(Text(v))
				}
				if line.Title != "" {
					out[l] = append(out[l], line)
				}
			}
		}
	}
	return out, nil
}
