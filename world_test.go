package engine

import (
	"errors"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// The engine reads what is public. A request for one person, or one that changes something, never leaves it.
func TestTheEngineOnlyReadsWhatIsPublic(t *testing.T) {
	for _, r := range []mapping.Request{{URL: "https://a.example/me", Own: true}, {URL: "https://a.example/x", Method: "DELETE"}} {
		if _, err := (world{}).Ask(t.Context(), r); !errors.Is(err, spec.ErrActionFailed) {
			t.Error(r, err)
		}
	}
}
