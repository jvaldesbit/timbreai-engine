package mapping

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Header is one that a request carries, with a value that the site printed in a page of the same read. It writes itself without
// the value, so what logs a Request does not tell it.
type Header struct {
	Name  string
	value string
}

// Value is for the World that sends it, to the host of the request and to no other: a redirect is not followed with it.
func (h Header) Value() string { return h.value }

func (h Header) String() string {
	if h.Name == "" {
		return ""
	}
	return h.Name + ": (from the page)"
}

// Format keeps the value out of every verb, also the ones that print the fields of a struct.
func (h Header) Format(s fmt.State, _ rune) { _, _ = fmt.Fprint(s, h.String()) }

// printed is a header that is still to be found in a page.
type printed struct {
	name, from string
	like       *regexp.Regexp
}

const (
	shortest = 8 // letters of a value: a shorter one could be any word of the page
	largest  = 200
)

// headerOf checks the header of a request. pages are the hosts of the plain pages that the read asked for before it.
func headerOf(h spec.DefinitionHeader, r spec.DefinitionRequest, pages map[string]string) (*printed, error) {
	if !spec.PageHeader(h.Name) {
		return nil, fmt.Errorf("%q is not one of the headers that a page can give", h.Name)
	}
	if r.Body == nil || r.Watch != nil {
		return nil, errors.New("only for a request with a body, which is never sent on to another address")
	}
	host, ok := pages[h.From]
	if !ok {
		return nil, fmt.Errorf("from: %q is not a page that this read asked for before", h.From)
	}
	if hostOf(r.URL) != host {
		return nil, errors.New("it only goes to the host of the page that prints it")
	}
	// The pattern is read alone first, so that it cannot close the group it goes in.
	loose, err := regexp.Compile(h.Like)
	if err != nil || len(h.Like) > 100 {
		return nil, errors.New("like: it must be a short regular expression")
	}
	if fixed, _ := loose.LiteralPrefix(); len(fixed) < 3 {
		return nil, errors.New("like: it must begin with 3 fixed letters or more")
	}
	return &printed{h.Name, h.From, regexp.MustCompile(`^(?:` + h.Like + `)$`)}, nil
}

func hostOf(address string) string {
	u, err := url.Parse(hole.ReplaceAllString(whole.ReplaceAllString(address, "https://$1/{"), "x"))
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Host)
}

// in finds the value in a page. There is none when the page prints two that fit, or one that the person wrote: a page that
// repeats what was searched does not publish it.
func (p printed) in(page []byte, given Scope) (Header, bool) {
	value := ""
	for s := range bytes.FieldsFuncSeq(page, func(r rune) bool {
		return r != '-' && r != '_' && (r < '0' || r > '9') && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z')
	}) {
		if len(s) < shortest || len(s) > largest || !p.like.Match(s) || string(s) == value {
			continue
		}
		if value != "" {
			return Header{}, false
		}
		value = string(s)
	}
	if value == "" || shows(given, value) {
		return Header{}, false
	}
	return Header{p.name, value}, true
}

// shows tells if something that is going out, or came in, has any of these values in it, whatever its capitals.
func shows(v any, values ...string) bool {
	if len(values) == 0 {
		return false
	}
	raw, err := json.Marshal(v)
	text := strings.ToLower(string(raw))
	return err != nil || slices.ContainsFunc(values, func(s string) bool { return strings.Contains(text, strings.ToLower(s)) })
}
