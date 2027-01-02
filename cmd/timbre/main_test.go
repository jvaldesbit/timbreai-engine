package main

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

func flags(args ...string) (spec.Settings, spec.Rules, error) {
	f := flag.NewFlagSet("x", flag.ContinueOnError)
	f.SetOutput(&strings.Builder{})
	return configure(f, args)
}

func TestTheFlagsOfAProgram(t *testing.T) {
	dir := t.TempDir()
	write := func(name, raw string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	cities := write("towns.txt", `{"country":"NZ","units":"imperial","categories":["marae"],"cities":[{"key":"nelson","name":"Nelson","region":"Nelson","code":"7010","lat":-41.27,"lng":173.28}]}`)
	write("mine.json", `{"kind":"mine","reads":{"thing":{"fields":["name"],"need":["name"]}},"tools":[]}`)
	write("sys.json", `{"name":"sys","title":"Sys","matches":["/sys/search"],"reads":{}}`)

	s, rules, err := flags("-cities", cities, "-default-city", "nelson", "-agent", "me/1", "-search-hosts", "finder.example", "-rules", dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Country != "NZ" || len(s.Cities) != 1 || s.Units != spec.Imperial || s.DefaultCity != "nelson" || s.UserAgent != "me/1" ||
		!slices.Contains(s.Categories, "marae") || !slices.Contains(s.Categories, "books") || !slices.Contains(s.SearchHosts, "finder.example") || len(s.SearchHosts) != len(spec.SearchHosts)+1 {
		t.Errorf("%+v", s)
	}
	if len(rules.Toolsets) != len(spec.RuleFiles().Toolsets)+1 || len(rules.Platforms) != len(spec.RuleFiles().Platforms)+1 {
		t.Error("the rules of the program are not there")
	}
	if s, _, err := flags(); err != nil || s.Cities != nil || s.Units != "" {
		t.Errorf("%+v %v", s, err)
	}
	for _, args := range [][]string{{"-cities", cities, "-country", "MX"}, {"-cities", "nowhere.json"}, {"-units", "stones"}, {"-default-city", "atlantis"}, {"-rules", filepath.Join(dir, "none")}, {"-agent", "a\nb"}, {"-rules", cities}} {
		if _, _, err := flags(args...); err == nil {
			t.Error("it took", args)
		}
	}
}

func TestWhatIsSaidOfASystem(t *testing.T) {
	for want, m := range map[string]detect.Match{
		"Sys [cms]": {Name: "Sys", Kind: "cms"},
		"Sys [cms]  (made with it, but this page shows no shop that the engine reads)": {Name: "Sys", Kind: "cms", Supported: true},
		"Sys [cms]  (readable without a definition)":                                   {Name: "Sys", Kind: "cms", Supported: true, Readable: true},
	} {
		if got := built(m); got != want {
			t.Error(got)
		}
	}
}

func TestTheSystemsOfAProgram(t *testing.T) {
	path := filepath.Join(t.TempDir(), "signatures.json")
	if err := os.WriteFile(path, []byte(`[{"id":"sys","name":"Sys","kind":"cms","html":["made with sys"]}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	f := flag.NewFlagSet("x", flag.ContinueOnError)
	f.SetOutput(&strings.Builder{})
	more := signatures(f)
	if _, _, err := configure(f, []string{"-signatures", path}); err != nil || len(*more) != 1 || (*more)[0].ID != "sys" {
		t.Error(*more, err)
	}
	if err := f.Parse([]string{"-signatures", "nowhere.json"}); err == nil {
		t.Error("it took a file that is not there")
	}
}
