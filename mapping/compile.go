package mapping

import "github.com/jvaldesbit/timbreai-engine/spec"

// What this file exports is for a program that keeps more in its definitions than this module reads, and wants to check
// and work it out with the same rules.

// Value works out an expression from what the scope has.
type Value func(Scope) (any, error)

// Compile checks an expression once. It can only name what is in names and call the functions of the engine, with the
// default settings.
//
// Deprecated: use Tools.Compile, which has the ones of its engine.
func Compile(expr string, names ...string) (Value, error) {
	return compileValue(dialectOf(spec.Settings{}), expr, names)
}

// Compile is the function Compile with the time zone and the numbers of the engine of these tools.
func (t *Tools) Compile(expr string, names ...string) (Value, error) {
	return compileValue(t.lang, expr, names)
}

func compileValue(lang *dialect, expr string, names []string) (Value, error) {
	v, _, err := lang.expression(expr, names)
	return Value(v), err
}

// CompileBody checks the body of a request and gives what fills it. A value that is a whole hole, such as "{user}",
// keeps its type; the others stay as they are. It works with the default settings.
//
// Deprecated: use Tools.CompileBody, which has the ones of its engine.
func CompileBody(body map[string]any, names ...string) (func(Scope) ([]byte, error), error) {
	return dialectOf(spec.Settings{}).bodyOf(body, names)
}

// CompileBody is the function CompileBody with the time zone and the numbers of the engine of these tools.
func (t *Tools) CompileBody(body map[string]any, names ...string) (func(Scope) ([]byte, error), error) {
	return t.lang.bodyOf(body, names)
}

// CheckOwnRequest tells if a request for one person is well written: it stays on the site, holds no keys, names only
// what is in names, and has no method, watch, format or keep. It works with the default settings.
//
// Deprecated: use Tools.CheckOwnRequest, which has the ones of its engine.
func CheckOwnRequest(site string, r spec.DefinitionRequest, names ...string) error {
	_, err := dialectOf(spec.Settings{}).compileRequest(site, r, names, person)
	return err
}

// CheckOwnRequest is the function CheckOwnRequest with the settings of the engine of these tools.
func (t *Tools) CheckOwnRequest(site string, r spec.DefinitionRequest, names ...string) error {
	_, err := t.lang.compileRequest(site, r, names, person)
	return err
}

// NamesSecret tells if a text looks like the name of a key or a password, which definitions do not hold.
func NamesSecret(s string) bool { return secret.MatchString(s) }
