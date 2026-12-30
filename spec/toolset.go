package spec

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
)

// Toolset is what can be done on the sites of one kind, as data that the engine interprets: which rows a site has to
// give and, for each tool, what it asks, which steps it follows and what it answers. One serves every site of its kind.
type Toolset struct {
	Kind   string                `json:"kind"`
	Rank   int                   `json:"rank"`            // the tools of a lower one are shown first
	Guide  string                `json:"guide,omitempty"` // what an agent should know before using any of them
	Reads  map[string]ReadShape  `json:"reads"`
	Does   map[string]ActShape   `json:"does,omitempty"`
	Blocks map[string][]ToolStep `json:"blocks,omitempty"` // steps that several tools share
	Tools  []ToolProgram         `json:"tools"`
	// Language is the one that the guide, the titles, the descriptions and the inputs of its tools are written in: en without
	// it. Texts has what it says in each language, that one too.
	Language string              `json:"language,omitempty"`
	Texts    map[string]SetTexts `json:"texts,omitempty"`
}

// SetTexts are the words that the tools of a set share, in one language.
type SetTexts struct {
	Guide string `json:"guide,omitempty"`
	// Say are the sentences that its steps, its messages and its rules name in their say and confirm: one that is a plain
	// name, such as sold_out, is looked up here, and any other text is said as it is, in every language.
	Say map[string]Message `json:"say,omitempty"`
}

// ReadShape is what a kind of row has, whatever the site it comes from.
type ReadShape struct {
	Fields []string `json:"fields"`
	Need   []string `json:"need"`             // a row without one of these is not one
	Given  []string `json:"given,omitempty"`  // what the tool hands to the reads of the site
	Unique string   `json:"unique,omitempty"` // two rows with the same one are the same row
}

// ActShape is something that changes the account of a person. It needs another one that undoes it, unless it is one of
// those, or nothing stays when it is left halfway.
type ActShape struct {
	ReadShape
	Undo     string `json:"undo,omitempty"` // it is given done, what this one answered
	Harmless bool   `json:"harmless,omitempty"`
}

type ToolProgram struct {
	SiteTool
	// Like is another tool of the file: this one asks and does the same, with the account of the person.
	Like  string               `json:"like,omitempty"`
	Rules map[string]InputRule `json:"rules,omitempty"`
	// Ways are the ways to answer, the best first: a site takes the first one whose reads it has.
	Ways []ToolWay `json:"ways"`
	// Tries gives inputs worth trying on a real site, from what the tools before this one answered.
	Tries string `json:"tries,omitempty"`
	// Account is the tool that does the same with the account of the person, where this one cannot.
	Account string `json:"account,omitempty"`
	// Suggest is the kind of place whose preferences of the person help with the answer.
	Suggest string `json:"suggest,omitempty"`
	// Texts are its words, by language, as many as you want, and Show the lines that people read instead of the data.
	Texts map[string]ToolTexts `json:"texts,omitempty"`
	Show  []ToolLines          `json:"show,omitempty"`
}

type ToolTexts struct {
	Title  string            `json:"title"`
	Text   string            `json:"text"`
	Job    string            `json:"job"` // two or three words for a list
	Fields map[string]string `json:"fields"`
	Help   map[string]string `json:"help"`
	Words  map[string]string `json:"words,omitempty"` // the ones that Show, the messages and the answer name
	// What only agents read, when it is not the same: Text and Help take its place. In the language that the toolset is
	// written in, agents read the description of the tool and of its inputs.
	Description string            `json:"description,omitempty"`
	Inputs      map[string]string `json:"inputs,omitempty"`
}

// ToolLines makes a line for each item of a list of the answer, called x, or only one without Each.
type ToolLines struct {
	Each   string `json:"each,omitempty"`
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
	Side   string `json:"side,omitempty"`
	Href   string `json:"href,omitempty"`
}

type AnswerLine struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Side   string `json:"side"`
	Href   string `json:"href"`
}

// InputRule says how an input is written. Without one it is a text.
type InputRule struct {
	// As is date, clock, number, names, option or city. A city is one of the engine, or of the ones the site says: the tool
	// gets its value, label, code, region, lat and lng. Where there are none it is any text, as value and label.
	As      string  `json:"as"`
	Unit    string  `json:"unit,omitempty"` // of a number: the one the limits are in, and the reads get it in
	Least   float64 `json:"least,omitempty"`
	Most    float64 `json:"most,omitempty"`
	Default float64 `json:"default,omitempty"`
	Whole   bool    `json:"whole,omitempty"`   // a number takes the next whole one
	Pattern string  `json:"pattern,omitempty"` // of each name
	Say     string  `json:"say,omitempty"`     // how to write it, when it is not: see SetTexts
}

type ToolWay struct {
	Steps   []ToolStep        `json:"steps"`
	Message []ToolSentence    `json:"message,omitempty"`
	Return  map[string]string `json:"return"`
}

// ToolStep does one thing: Read rows of the site, work out a value (Let), go back to the person (Ask) or follow a block (Use).
type ToolStep struct {
	As       string            `json:"as,omitempty"`
	Read     string            `json:"read,omitempty"`
	With     map[string]string `json:"with,omitempty"`
	Optional bool              `json:"optional,omitempty"` // a site without it, or one that fails, gives nothing here
	Let      string            `json:"let,omitempty"`
	Ask      string            `json:"ask,omitempty"` // the input to ask again; "-" says that the site cannot be read
	When     string            `json:"when,omitempty"`
	Say      string            `json:"say,omitempty"`
	Use      string            `json:"use,omitempty"`
	// Do changes something in the account of the person. With Ask and Say, a no of the site goes back to them.
	Do     string `json:"do,omitempty"`
	Covers string `json:"covers,omitempty"` // undoing this one undoes that one too
	// Confirm says what is about to be done. The steps after it wait until the person says yes to exactly that.
	Confirm string `json:"confirm,omitempty"`
	Undo    bool   `json:"undo,omitempty"` // it takes back what was done until here, and goes on
}

type ToolSentence struct {
	When string `json:"when,omitempty"`
	Say  string `json:"say"`
	// Count is how many things it is about. It chooses the plural form of the sentence, which names it n.
	Count string `json:"count,omitempty"`
}

//go:embed toolsets/*.json
var toolsetFiles embed.FS

// ToolsetFiles are the ones that come with the program, one file for each kind.
var ToolsetFiles = sync.OnceValue(func() (out []Toolset) {
	list, err := toolsetFiles.ReadDir("toolsets")
	if err != nil {
		panic(err)
	}
	for _, f := range list {
		raw, err := toolsetFiles.ReadFile("toolsets/" + f.Name())
		if err != nil {
			panic(err)
		}
		t, err := ParseToolset(raw)
		if err != nil || t.Kind+".json" != f.Name() {
			panic(fmt.Sprint(f.Name(), ": ", err)) // embedded: a test reads them
		}
		out = append(out, t)
	}
	return out
})

// ParseToolset reads one as it is written: Expand gives each tool its own steps.
func ParseToolset(raw []byte) (t Toolset, err error) { return t, Decode(raw, MaxRule, &t) }

// expand copies what the tools that are like another one take from it.
func (s Toolset) expand() (Toolset, error) {
	s.Tools = slices.Clone(s.Tools)
	for i, p := range s.Tools {
		if p.Like == "" {
			continue
		}
		j := slices.IndexFunc(s.Tools, func(x ToolProgram) bool { return x.Name == p.Like && x.Like == "" })
		if j < 0 {
			return s, errors.New(s.Kind + ": like: there is no " + p.Like)
		}
		x := s.Tools[j]
		p.Input, p.Output, p.Rules, p.Ways, p.Show, p.Texts = x.Input, x.Output, x.Rules, x.Ways, x.Show, maps.Clone(p.Texts)
		for l, own := range p.Texts {
			own.Fields, own.Help, own.Words, own.Inputs = x.Texts[l].Fields, x.Texts[l].Help, x.Texts[l].Words, x.Texts[l].Inputs
			p.Texts[l] = own
		}
		s.Tools[i] = p
	}
	return s, nil
}

type rulesInUse struct {
	sets  []Toolset
	tools []SiteTool
}

var inUse atomic.Pointer[rulesInUse]

// UseToolsets changes what Toolsets and SiteTools give, for a program that has one list of tools for all of it. They must be
// ready and compiled before. No engine reads this list or changes it: each one has its own, which Core.Toolsets and
// Core.SiteTools give.
//
// Deprecated: one list for a whole program has one language and one country. Use the ones of each engine.
func UseToolsets(sets []Toolset) { inUse.Store(newRulesInUse(sets)) }

func newRulesInUse(sets []Toolset) *rulesInUse {
	return &rulesInUse{sets, Settings{}.Filled().Tools(context.Background(), sets)}
}

func rulesNow() *rulesInUse {
	if x := inUse.Load(); x != nil {
		return x
	}
	r, err := RuleFiles().Ready()
	if err != nil {
		panic(err) // embedded: a test reads them
	}
	inUse.CompareAndSwap(nil, newRulesInUse(r.Toolsets))
	return inUse.Load()
}

// Toolsets are the ones of the last UseToolsets, or the ones that come with the engine.
//
// Deprecated: use Toolsets of an engine or a Core.
func Toolsets() []Toolset { return rulesNow().sets }

// SiteTools are all the tools a site can have with Toolsets, in the order people see them and in the language of the default
// Settings.
//
// Deprecated: use SiteTools of a Core, or Voice.Tools.
func SiteTools() []SiteTool { return rulesNow().tools }

// ToolTrial is a tool that answered, and how many rows its longest list had.
type ToolTrial struct {
	Tool string `json:"tool"`
	Rows int    `json:"rows"`
}

// TryTools uses each tool until one of its tries answers, feeding one with what the others found. What one needs may
// come from a tool after it, so it goes over them again while there is something new.
func TryTools(names []string, tries func(string, map[string]map[string]any) []map[string]string, use func(string, map[string]string) (map[string]any, error)) map[string]map[string]any {
	good := map[string]map[string]any{}
	tried := map[string]bool{}
	for more := true; more; {
		more = false
		for _, name := range names {
			if good[name] != nil {
				continue
			}
			for _, in := range tries(name, good) {
				key := fmt.Sprint(name, in)
				if tried[key] {
					continue
				}
				tried[key] = true
				if data, err := use(name, in); err == nil {
					good[name], more = data, true
					break
				}
			}
		}
	}
	return good
}

// EmptyAnswer is true when a tool gave nothing, or some list came without rows.
func EmptyAnswer(data map[string]any) bool {
	for _, v := range data {
		if x := reflect.ValueOf(v); x.Kind() == reflect.Slice && x.Len() == 0 {
			return true
		}
	}
	return len(data) == 0
}

func AnswerRows(data map[string]any) (n int) {
	for _, v := range data {
		if x := reflect.ValueOf(v); x.Kind() == reflect.Slice {
			n = max(n, x.Len())
		}
	}
	return n
}
