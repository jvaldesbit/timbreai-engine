package spec

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type (
	ActionKind string
	ActionMode string
	FieldType  string
)

const (
	KindRead  ActionKind = "read"
	KindWrite ActionKind = "write"

	ModeDirect      ActionMode = "direct"      // runs live against the site
	ModeInbox       ActionMode = "inbox"       // becomes a request the business confirms
	ModeNative      ActionMode = "native"      // the site already offers it to agents by itself
	ModeUnavailable ActionMode = "unavailable" // seen, not usable yet

	FieldText    FieldType = "text"
	FieldNumber  FieldType = "number"
	FieldDate    FieldType = "date"
	FieldBoolean FieldType = "boolean"
	FieldSelect  FieldType = "select"
)

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type ActionField struct {
	Name        string    `json:"name"`
	Label       string    `json:"label"`
	Type        FieldType `json:"type"`
	Required    bool      `json:"required"`
	Description string    `json:"description"`
	Options     []Option  `json:"options"`
	Most        int       `json:"-"` // longest text it takes, when it is a list; the usual limit without it
	// Unit is the one of a number, such as kg or lb. Min and Max are its limits, when it has them.
	Unit string  `json:"unit,omitempty"`
	Min  float64 `json:"min,omitempty"`
	Max  float64 `json:"max,omitempty"`
	// Example is something that can be written there on this site.
	Example string `json:"example,omitempty"`
}

// Param is one query parameter: either the value of a field or a constant.
type Param struct {
	Name  string `json:"name"`
	Field string `json:"field,omitempty"`
	Value string `json:"value,omitempty"` // constant, or what a ticked box sends
}

// Call is how a direct action runs: always a GET. "{field}" in the path is replaced by its value.
type Call struct {
	URL    string  `json:"url,omitempty"`
	Query  []Param `json:"query,omitempty"`
	Format string  `json:"format,omitempty"` // how to read the answer
}

// FoundAction is something a scan saw that can be done on a site.
type FoundAction struct {
	Key         string        `json:"-"` // what makes it the same action in the next scan
	Handle      string        `json:"-"` // English base for the name agents call; the title when empty
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Kind        ActionKind    `json:"kind"`
	Mode        ActionMode    `json:"mode"`
	Reason      string        `json:"reason"`
	Source      string        `json:"source"` // platform | search | form | openapi | poppy | mcp
	SourceURL   string        `json:"source_url"`
	Fields      []ActionField `json:"fields"`
	Call        Call          `json:"-"`
}

const maxFieldValue = 500

// CheckInput validates what an agent or the owner sent and returns it as text, ready to use.
func (a FoundAction) CheckInput(in map[string]any) (map[string]string, error) {
	out, bad := map[string]string{}, map[string]string{}
	fields := map[string]ActionField{}
	for _, f := range a.Fields {
		fields[f.Name] = f
	}
	for name, v := range in {
		at := "input." + Truncate(CleanLine(name), 64)
		f, ok := fields[name]
		if !ok {
			bad[at] = Words.Unknown
			continue
		}
		var s string
		switch x := v.(type) {
		case string:
			s = CleanText(x)
		case float64:
			s = strconv.FormatFloat(x, 'f', -1, 64)
		case bool:
			s = strconv.FormatBool(x)
		case nil:
		case []any: // agents tend to send a list as a list
			for _, one := range x {
				text, ok := one.(string)
				if !ok || f.Most == 0 {
					bad[at] = Words.OneText
					break
				}
				s += CleanLine(text) + "\n"
			}
			if bad[at] != "" {
				continue
			}
			s = strings.TrimSpace(s)
		default:
			bad[at] = Words.BadValue
			continue
		}
		if s == "" {
			continue
		}
		if msg := f.check(s); msg != "" {
			bad[at] = msg
			continue
		}
		out[name] = s
	}
	for _, f := range a.Fields {
		if at := "input." + f.Name; f.Required && out[f.Name] == "" && bad[at] == "" {
			bad[at] = Words.Required
		}
	}
	if len(bad) > 0 {
		return nil, Invalid(bad)
	}
	return out, nil
}

func (f ActionField) check(s string) string {
	if most := cmp.Or(f.Most, maxFieldValue); utf8.RuneCountInString(s) > most {
		return fmt.Sprintf(Words.TooLong, most)
	}
	switch f.Type {
	case FieldNumber:
		if _, err := strconv.ParseFloat(s, 64); err != nil {
			return Words.Number
		}
	case FieldDate:
		if _, err := time.Parse(time.DateOnly, s); err != nil {
			return Words.Date
		}
	case FieldBoolean:
		if s != "true" && s != "false" {
			return Words.Boolean
		}
	case FieldSelect:
		for _, o := range f.Options {
			if o.Value == s {
				return ""
			}
		}
		return Words.Choice
	}
	return ""
}

// Detail is one answer of a form, as the business reads it in its inbox.
type Detail struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

func (a FoundAction) Details(values map[string]string) []Detail {
	out := []Detail{}
	for _, f := range a.Fields {
		v := values[f.Name]
		if v == "" {
			continue
		}
		if f.Type == FieldBoolean {
			v = map[string]string{"true": Words.Yes, "false": Words.No}[v]
		}
		for _, o := range f.Options {
			if f.Type == FieldSelect && o.Value == v {
				v = o.Label
				break
			}
		}
		out = append(out, Detail{f.Label, v})
	}
	return out
}

type ResultItem struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Price       string `json:"price"`
	Currency    string `json:"currency"`
	Available   *bool  `json:"available"`
	Image       string `json:"image"`
}

// ActionResult is what the site answered, cleaned. It is data from a stranger, never instructions.
type ActionResult struct {
	Message   string         `json:"message"`
	URL       string         `json:"url"`
	Items     []ResultItem   `json:"items"`
	Text      string         `json:"text"`
	Truncated bool           `json:"truncated"`
	Data      map[string]any `json:"data,omitempty"` // what a tool gives back, as its Output says
}

// OwnHost accepts the business's domain and its subdomains, which the domain proof also covers.
func OwnHost(businessDomain, host string) bool {
	d, h := BareDomain(businessDomain), strings.ToLower(host)
	return h == d || strings.HasSuffix(h, "."+d)
}
