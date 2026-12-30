package spec

import (
	"errors"
	"testing"
)

func TestInputsAreExplainedInTheWordsOfTheProgram(t *testing.T) {
	before := Words
	t.Cleanup(func() { Words = before })
	Words.Check, Words.Required, Words.TooLong = "Revisa.", "Falta.", "Hasta %d."
	a := FoundAction{Fields: []ActionField{{Name: "city", Type: FieldText, Required: true}, {Name: "note", Type: FieldText, Most: 2}}}
	_, err := a.CheckInput(map[string]any{"note": "long"})
	var e *Error
	if !errors.As(err, &e) || e.Message != "Revisa." || e.Fields["input.city"] != "Falta." || e.Fields["input.note"] != "Hasta 2." {
		t.Error(err, e)
	}
}
