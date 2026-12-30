package mapping

import "github.com/jvaldesbit/timbreai-engine/spec"

// What this file exports is for a program that keeps more in its definitions than this module reads, and wants to check
// and work it out with the same rules.

// Value works out an expression from what the scope has.
type Value func(Scope) (any, error)

// Compile checks an expression once. It can only name what is in names and call the functions of the engine.
func Compile(expr string, names ...string) (Value, error) {
	v, _, err := expression(expr, names)
	return Value(v), err
}

// CompileBody checks the body of a request and gives what fills it. A value that is a whole hole, such as "{user}",
// keeps its type; the others stay as they are.
func CompileBody(body map[string]any, names ...string) (func(Scope) ([]byte, error), error) {
	return bodyOf(body, names)
}

// CheckOwnRequest tells if a request for one person is well written: it stays on the site, holds no keys, names only
// what is in names, and has no method, watch, format or keep.
func CheckOwnRequest(site string, r spec.DefinitionRequest, names ...string) error {
	_, err := compileRequest(site, r, names, person)
	return err
}

// NamesSecret tells if a text looks like the name of a key or a password, which definitions do not hold.
func NamesSecret(s string) bool { return secret.MatchString(s) }
