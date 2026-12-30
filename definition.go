package engine

import (
	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Definition is what a Core loads of a site. Plain is the one that says only what the engine reads. A program that keeps
// more of its sites, such as how a person signs in, writes its own, usually a type that embeds spec.Definition and adds
// fields. What it adds is checked, prepared and changed together with the rest, so a tool never runs with half of a version.
//
// It must be data that encoding/json writes whole: Load does not prepare again one that is written as it was before.
type Definition interface {
	// Reading is the part that the engine reads.
	Reading() spec.Definition
	// Check looks at the fields that the program added. It is called when the listing is right and before the reads are.
	Check() error
	// Extend adds to the site what those fields say, for instance with mapping.Tools.Own, and may give something to keep
	// next to it, which Core.Loaded returns. The site is nil when the definition only lists it.
	Extend(*mapping.Tools, *mapping.Site) (site *mapping.Site, extra any, err error)
}

// Plain is a Definition with nothing added.
type Plain struct{ spec.Definition }

// Reading gives all of it.
func (p Plain) Reading() spec.Definition { return p.Definition }

// Check has nothing to look at.
func (Plain) Check() error { return nil }

// Extend leaves the site as it is.
func (Plain) Extend(_ *mapping.Tools, s *mapping.Site) (*mapping.Site, any, error) {
	return s, nil, nil
}

// Loaded is a site in use. All of it is of the same version: take it once for each thing you do with it.
type Loaded struct {
	Definition Definition
	Extra      any            // what Extend gave
	Site       *mapping.Site  // nil when it is only listed
	Tools      *mapping.Tools // the ones it was prepared with
}

// Loaded gives the site with that bare domain, or with that other name of its definition.
func (g *Core) Loaded(domain string) (Loaded, bool) {
	now := g.state.Load()
	x, ok := now.defined[domain]
	return Loaded{x.from, x.extra, x.site, now.rules.tools}, ok
}
