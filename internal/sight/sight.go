// Package sight has the platforms whose sites are known by their home page, the same ones for the learner and for detect.
package sight

import (
	"slices"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Platforms are the ones of an engine; without any (nil), the ones that come with it. A file that says nothing of learn and takes
// the place of one that comes with the engine is known as that one is.
func Platforms(list []spec.Platform) []spec.Platform {
	own := spec.RuleFiles().Platforms
	if list == nil {
		return own
	}
	out := slices.Clone(list)
	for i, p := range out {
		if j := slices.IndexFunc(own, func(o spec.Platform) bool { return o.Name == p.Name }); p.Learn == nil && j >= 0 {
			out[i].Learn = own[j].Learn
		}
	}
	return out
}
