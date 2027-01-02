package spec

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// Platform is how every site built on the same system is read. A site on it needs no reads of its own.
type Platform struct {
	Name    string            `json:"name"`
	Title   string            `json:"title"`
	Matches []string          `json:"matches"` // pieces of the address that answers the search of its sites; none when only Recipe.Platform tells
	Learn   *PlatformLearn    `json:"learn,omitempty"`
	Reads   map[string][]Read `json:"reads"` // their addresses start by platformHost
}

const platformHost = "https://HOST"

// ReadsAt are the reads for the site at a host, with the default settings.
//
// Deprecated: use ReadsWith, which takes the ones of an engine.
func (p Platform) ReadsAt(host string) (map[string][]Read, error) {
	return p.ReadsWith(host, Settings{}.Filled())
}

// ReadsWith are the reads for the site at a host, asked by an engine with those settings, which are already Filled. A platform file can name three
// of them: AGENT_PROFILE, COUNTRY and LANGUAGE.
func (p Platform) ReadsWith(host string, s Settings) (out map[string][]Read, err error) {
	raw, err := json.Marshal(p.Reads)
	if err != nil {
		return nil, err
	}
	raw = bytes.ReplaceAll(raw, []byte(platformHost), []byte("https://"+host))
	for mark, value := range map[string]string{`"AGENT_PROFILE"`: s.AgentProfile, `"COUNTRY"`: s.Country, `"LANGUAGE"`: s.Language} {
		quoted, _ := json.Marshal(value)
		raw = bytes.ReplaceAll(raw, []byte(mark), quoted)
	}
	return out, json.Unmarshal(raw, &out)
}

func (p Platform) Match(path string) bool {
	for _, x := range p.Matches {
		if strings.Contains(path, x) {
			return true
		}
	}
	return false
}

//go:embed platforms/*.json
var platformFiles embed.FS

// PlatformFiles are the ones that come with the program.
var PlatformFiles = sync.OnceValue(func() (out []Platform) {
	list, err := platformFiles.ReadDir("platforms")
	if err != nil {
		panic(err)
	}
	for _, f := range list {
		raw, err := platformFiles.ReadFile("platforms/" + f.Name())
		if err != nil {
			panic(err)
		}
		p, err := ParsePlatform(raw)
		if err != nil || p.Name+".json" != f.Name() {
			panic(fmt.Sprint(f.Name(), ": ", err)) // embedded: a test reads them
		}
		out = append(out, p)
	}
	return out
})

func ParsePlatform(raw []byte) (p Platform, err error) { return p, Decode(raw, MaxRule, &p) }
