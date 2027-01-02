// Package spec holds the types of the engine: definitions of sites, toolsets, platforms and what tools answer.
// It knows nothing about HTTP, databases or agent protocols.
package spec

import "errors"

// Error is a failure a person may read. Code is stable; Message is shown as is. The ones that an engine returns are in its
// language: see Voice.Explain.
type Error struct {
	Code    string
	Message string
	Fields  map[string]string
	// Wait says that the site asked for fewer visits, so its data is not looked for in another part of it: see Read.Fallback.
	Wait bool

	// What the engine says in them, to say it again in another language, and what it wrote. A program can write its own words
	// in Message and Fields: they are different from what was written, and stay.
	said    Phrase
	wrote   string
	phrases map[string]Phrase
	wroteIn map[string]string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Is matches by code, so a sentinel still matches a copy with another message.
func (e *Error) Is(target error) bool {
	var t *Error
	return errors.As(target, &t) && t.Code == e.Code
}

// failure is an error with the sentence of its code, in English until a Voice explains it.
func failure(code string) *Error {
	p := Phrase{Key: "error." + code}
	s := Voice{}.Say(p)
	return &Error{Code: code, Message: s, said: p, wrote: s}
}

// The failures of the engine, to compare with errors.Is, which looks at the Code. The ones here are in English and are shared by
// the whole program: an engine returns a copy in its language.
var (
	ErrBadRequest     = failure("bad_request")
	ErrNotFound       = failure("not_found")
	ErrActionFailed   = failure("action_failed")
	ErrSoldOut        = failure("sold_out")
	ErrSiteChanged    = failure("site_changed")
	ErrConsentNeeded  = failure("consent_needed")
	ErrPageUnreadable = failure("site_unreachable")
	ErrSiteRefused    = failure("site_refused")
	ErrToolMissing    = failure("action_unavailable")
	ErrBlockedAddress = failure("blocked_address")
	ErrBusy           = failure("busy")
)

// Invalid reports field problems, keyed by path (services.0.name), in words that are already written. See Mistaken.
func Invalid(fields map[string]string) *Error {
	e := failure("validation")
	e.Fields = fields
	return e
}

// Mistaken reports field problems that the engine explains in the language of each one.
func Mistaken(fields map[string]Phrase) *Error {
	e := failure("validation")
	e.Fields, e.wroteIn, e.phrases = map[string]string{}, map[string]string{}, fields
	for at, p := range fields {
		s := Voice{}.Say(p)
		e.Fields[at], e.wroteIn[at] = s, s
	}
	return e
}
