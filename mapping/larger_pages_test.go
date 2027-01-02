package mapping

import (
	"bytes"
	"context"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Only a page can ask for more, and nothing can ask for as much as it wants.
func TestOnlyPagesAskForMore(t *testing.T) {
	lang := dialectOf(spec.Settings{})
	for _, c := range []struct {
		r  spec.DefinitionRequest
		as who
		ok bool
	}{
		{spec.DefinitionRequest{Format: "lines"}, anybody, true},
		{spec.DefinitionRequest{Format: "lines", MaxMiB: 3}, anybody, true},
		{spec.DefinitionRequest{Format: "jsonld", MaxMiB: 8}, anybody, true},
		{spec.DefinitionRequest{Format: "lines", MaxMiB: 9}, anybody, false},
		{spec.DefinitionRequest{Format: "lines", MaxMiB: 1 << 50}, anybody, false},
		{spec.DefinitionRequest{Format: "lines", MaxMiB: 2}, anybody, false},
		{spec.DefinitionRequest{Format: "lines", MaxMiB: -1}, anybody, false},
		{spec.DefinitionRequest{MaxMiB: 8}, anybody, false},
		{spec.DefinitionRequest{Format: "json", MaxMiB: 8}, anybody, false},
		{spec.DefinitionRequest{Watch: &spec.DefinitionBrowse{Answers: "https://a.example/api"}, MaxMiB: 8}, anybody, false},
		{spec.DefinitionRequest{MaxMiB: 8}, person, false},
	} {
		c.r.URL = "https://a.example/"
		out, err := lang.compileRequest("a.example", c.r, nil, c.as)
		if (err == nil) != c.ok || c.ok && out.max != c.r.MaxMiB<<20 {
			t.Errorf("%+v: %d %v", c.r, out.max, err)
		}
	}
}

type onePage struct {
	World
	size int
}

func (p onePage) Ask(context.Context, Request) ([]byte, error) {
	return bytes.Repeat([]byte("x"), p.size), nil
}

// The larger pages wait for their turn to be parsed, and the others do not.
func TestLargerPagesAreParsedInTurns(t *testing.T) {
	r, err := dialectOf(spec.Settings{}).compileRequest("a.example", spec.DefinitionRequest{URL: "https://a.example/", Format: "tables", MaxMiB: 8}, nil, anybody)
	if err != nil {
		t.Fatal(err)
	}
	over := onePage{size: fetch.MaxBody + 1}
	if _, err := r.ask(t.Context(), over, Scope{}); err != nil || len(opening) != 0 {
		t.Fatal(err, len(opening))
	}
	for range cap(opening) {
		opening <- struct{}{}
		defer func() { <-opening }()
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.ask(gone, over, Scope{}); !spec.ErrActionFailed.Is(err) {
		t.Error("it did not wait:", err)
	}
	if _, err := r.ask(t.Context(), onePage{size: fetch.MaxBody}, Scope{}); err != nil {
		t.Error(err)
	}
}
