package mapping

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

func fallbackReads() []spec.Read {
	read := func(path string, other bool) spec.Read {
		return spec.Read{Fallback: other, Request: spec.DefinitionRequest{URL: "https://a.co/" + path}, Each: []string{"root as x"}, Fields: map[string]string{"id": "x.id"}}
	}
	return []spec.Read{read("one", false), read("two", true), read("three", true), read("more", false)}
}

// A read and its fallbacks count as one, and what comes after them is added as always.
func TestAFallbackIsOnlyAskedForWhatCannotBeRead(t *testing.T) {
	sets, _ := tableTools(nil)
	tools, err := CompileTools(sets)
	if err != nil {
		t.Fatal(err)
	}
	s, err := tools.Site("a.co", Scope{"site": "a.co"}, map[string][]spec.Read{"menu": fallbackReads()})
	if err != nil {
		t.Fatal(err)
	}
	busy := *spec.ErrSiteRefused
	busy.Wait = true
	for name, c := range map[string]struct {
		one  string
		no   error
		asks string
		err  error
	}{
		"it is read":              {`[{"id":"a"}]`, nil, "one more", nil},
		"it has nothing":          {`[]`, nil, "one more", nil},
		"it is not there":         {"", spec.ErrNotFound, "one two three more", nil},
		"it is closed":            {"", spec.ErrSiteRefused, "one two three more", nil},
		"it does not answer":      {"", spec.ErrActionFailed, "one two three more", nil},
		"it is not data":          {"<html>", nil, "one two three more", nil},
		"it changed":              {`[{"name":"a"}]`, nil, "one two three more", nil},
		"the site asks to wait":   {"", &busy, "one", spec.ErrSiteRefused},
		"nobody waits any longer": {"", context.Canceled, "one", context.Canceled},
	} {
		ctx, leave := context.WithCancel(t.Context())
		var asks []string
		_, err := tools.Run(ctx, asked(func(_ context.Context, r Request) ([]byte, error) {
			at := strings.TrimPrefix(r.URL, "https://a.co/")
			asks = append(asks, at)
			switch at {
			case "one":
				if errors.Is(c.no, context.Canceled) {
					leave()
				}
				return []byte(c.one), c.no
			case "two":
				return nil, spec.ErrActionFailed
			}
			return []byte(`[{"id":"` + at + `"}]`), nil
		}), s, "look", nil, time.Now())
		leave()
		if got := strings.Join(asks, " "); got != c.asks || !errors.Is(err, c.err) {
			t.Errorf("%s: %s, %v", name, got, err)
		}
	}
}

func TestAFallbackNeedsAReadBeforeIt(t *testing.T) {
	sets, does := tableTools(nil)
	tools, err := CompileTools(sets)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tools.Site("a.co", Scope{}, map[string][]spec.Read{"menu": fallbackReads()[1:]}); err == nil || !strings.Contains(err.Error(), "fallback") {
		t.Error(err)
	}
	s, err := tools.Site("a.co", Scope{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := does["table"]
	r.Fallback = true
	does["table"] = r
	if _, err := tools.Own(s, nil, does); err == nil || !strings.Contains(err.Error(), "fallback") {
		t.Error(err)
	}
}
