package spec

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// DefinitionInput is what one site says of an input of a tool, when the tool alone cannot know: what it can choose, its
// limits, what it takes when nobody says and an example that means something there. What is empty stays as the tool says.
type DefinitionInput struct {
	// Options are the only values it takes. For a city, they go in place of the ones of the engine.
	Options []Option `json:"options,omitempty"`
	// Least, Most and Default are in Unit, and money is in the currency of the site.
	Least   float64 `json:"least,omitempty"`
	Most    float64 `json:"most,omitempty"`
	Default string  `json:"default,omitempty"`
	Example string  `json:"example,omitempty"`
	// Unit is the one the site counts in, such as lb: the reads get the number in it, whatever people wrote it in.
	Unit string `json:"unit,omitempty"`
}

// UnitAt is the one that the reads of a site get an input in.
func (o DefinitionInput) UnitAt(r InputRule) string {
	if o.Unit != "" && r.Unit != "" {
		return o.Unit
	}
	return r.Unit
}

// Check tells what is wrong with what a site says of an input that has this rule.
func (o DefinitionInput) Check(r InputRule) error {
	if o.Unit != "" {
		if _, ok := Convert(1, r.Unit, o.Unit); !ok {
			return fmt.Errorf("unit: %q cannot take the place of %q", o.Unit, r.Unit)
		}
	}
	if (o.Least != 0 || o.Most != 0) && (r.As != "number" || o.Most != 0 && o.Most < o.Least) {
		return errors.New("least and most: they are of a number, and least goes first")
	}
	if len(o.Options) > 0 && r.As != "" && r.As != "option" && r.As != "city" || len(o.Options) > 500 {
		return errors.New("options: they are of a text or a city, up to 500")
	}
	for i, x := range o.Options {
		if x.Value == "" || x.Label == "" || slices.ContainsFunc(o.Options[:i], func(y Option) bool { return y.Value == x.Value }) {
			return fmt.Errorf("options: %q has no value or no label, or comes twice", x.Value)
		}
	}
	if len(o.Example) > 200 || len(o.Default) > 200 {
		return errors.New("example or default: too long")
	}
	return nil
}

func (s Settings) cityOptions() []Option {
	out := []Option{}
	for _, c := range s.Cities {
		out = append(out, Option{c.Key, c.Name})
	}
	return out
}

// Asks are the inputs of a tool as people see them with these settings, which are already Filled, on a site that says own
// of them: the cities to choose, the limits, and each amount in the units that those people use.
func (p ToolProgram) Asks(s Settings, own map[string]DefinitionInput) []ActionField {
	out := make([]ActionField, len(p.Input))
	for i, f := range p.Input {
		r, o := p.Rules[f.Name], own[f.Name]
		f.Options = append([]Option{}, f.Options...)
		if r.As == "city" {
			f.Options = s.cityOptions()
		}
		if len(o.Options) > 0 {
			f.Options = slices.Clone(o.Options)
		}
		switch {
		case r.As == "city" && len(f.Options) == 0:
			f.Type = FieldText
		case r.As == "city" || len(o.Options) > 0:
			f.Type = FieldSelect
		}
		site, theirs := o.UnitAt(r), s.Units.Of(r.Unit)
		if theirs != "" {
			f.Label, f.Unit = labelled(f.Label, theirs), theirs
		}
		f.Min, f.Max = r.LimitsAt(o)
		f.Example = o.Example
		if theirs != site {
			f.Min, _ = Convert(f.Min, site, theirs)
			f.Max, _ = Convert(f.Max, site, theirs)
			f.Min, f.Max = math.Round(f.Min*100)/100, math.Round(f.Max*100)/100
			f.Example = "" // it is written in the unit of the site
		}
		if o.Default != "" {
			f.Required = false
		}
		out[i] = f
	}
	return out
}

// LimitsAt are the least and the most that a site takes, in the unit it counts in. Zero is no limit.
func (r InputRule) LimitsAt(o DefinitionInput) (least, most float64) {
	least, most = r.Least, r.Most
	if at := o.UnitAt(r); at != r.Unit {
		least, _ = Convert(least, r.Unit, at)
		most, _ = Convert(most, r.Unit, at)
	}
	if o.Least != 0 {
		least = o.Least
	}
	if o.Most != 0 {
		most = o.Most
	}
	return least, most
}
