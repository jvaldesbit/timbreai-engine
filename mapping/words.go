package mapping

import (
	"strings"

	"github.com/expr-lang/expr"

	"github.com/jvaldesbit/timbreai-engine/internal/words"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// worded are the functions that depend on the words of an engine.
func worded(s spec.Settings) []expr.Option {
	var k kit
	k.text("singular", func(text string) string { // of what the people of the engine write, in their language
		list := words.Of(text)
		for i, w := range list {
			list[i] = s.Vocabulary.Singular(s.Language, w)
		}
		return strings.Join(list, " ")
	})
	return k.options
}

// Lines is the function Lines with the words of the engine of these tools.
func (t *Tools) Lines(raw []byte) ([]any, error) { return linesWith(t.lang.who.Vocabulary, raw) }
