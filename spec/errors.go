// Package spec holds the types of the engine: definitions of sites, toolsets, platforms and what tools answer.
// It knows nothing about HTTP, databases or agent protocols.
package spec

import "errors"

// Error is a failure a person may read. Code is stable; Message is shown as is.
type Error struct {
	Code    string
	Message string
	Fields  map[string]string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Is matches by code, so a sentinel still matches a copy with another message.
func (e *Error) Is(target error) bool {
	var t *Error
	return errors.As(target, &t) && t.Code == e.Code
}

// The failures of the engine. A program whose people read another language can change their Message before the engine is
// made: errors.Is compares the Code, which never changes.
var (
	ErrBadRequest = &Error{Code: "bad_request", Message: "The request is not valid."}

	ErrNotFound = &Error{Code: "not_found", Message: "Not found."}

	ErrActionFailed = &Error{Code: "action_failed", Message: "The site did not answer as expected. Try again in a moment."}
	ErrSoldOut      = &Error{Code: "sold_out", Message: "That product is sold out."}
	ErrSiteChanged  = &Error{Code: "site_changed", Message: "The site changed how it answers. Its search is being learned again: explore it once more in about 30 seconds."}

	ErrConsentNeeded = &Error{Code: "consent_needed", Message: "Tick the boxes the site requires."}

	ErrPageUnreadable = &Error{Code: "site_unreachable", Message: "That page did not open."}
	ErrSiteRefused    = &Error{Code: "site_refused", Message: "The site does not let automated visits in. Give the person the link instead."}

	ErrToolMissing = &Error{Code: "action_unavailable", Message: "This site has no such tool."}

	ErrBlockedAddress = &Error{Code: "blocked_address", Message: "That address is not public."}

	ErrBusy = &Error{Code: "busy", Message: "Too many scans are running. Try again in a few seconds."}
)

// Invalid reports field problems, keyed by path (services.0.name).
func Invalid(fields map[string]string) *Error {
	return &Error{Code: "validation", Message: Words.Check, Fields: fields}
}
