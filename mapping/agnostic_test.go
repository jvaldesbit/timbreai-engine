package mapping

import (
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// The engine names no trade and no site. If this fails, what you are adding goes in
// a toolset or in the definition of a site, not here.
func TestTheEngineNamesNoTradeAndNoSite(t *testing.T) {
	words := []string{"cinema", "movie", "film", "theater", "seat", "ticket", "showtime", "bus", "flight", "hotel", "restaurant", "shipment", "parcel", "carrier", "workshop"}
	for _, set := range spec.RuleFiles().Toolsets {
		words = append(words, set.Kind)
		for _, p := range set.Tools {
			words = append(words, p.Name)
		}
	}
	bad := regexp.MustCompile(`(?i)(^|[^a-z])(` + strings.Join(words, "|") + `)s?($|[^a-z])`)
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var s scanner.Scanner
		set := token.NewFileSet()
		s.Init(set.AddFile(f, set.Base(), len(raw)), raw, nil, 0)
		for {
			pos, tok, text := s.Scan()
			if tok == token.EOF {
				break
			}
			if (tok == token.IDENT || tok == token.STRING) && bad.MatchString(text) {
				t.Errorf("%s: %s", set.Position(pos), text)
			}
		}
	}
}
