package spec

import (
	"bytes"
	"errors"
	"net/url"
	"strings"
)

// PlatformLearn is how a site nobody described is known to be on a platform, by its home page, and where it is searched.
type PlatformLearn struct {
	Signs  []string `json:"signs,omitempty"`  // pieces of its home page, whatever their capitals. One is enough
	Search []string `json:"search,omitempty"` // addresses that answer a search, the best first. They start by platformHost and have QueryMark
}

// Check tells what is wrong with it. None, or an empty one, is right: the sites of the platform are not known at sight.
func (l *PlatformLearn) Check() error {
	if l == nil || len(l.Signs)+len(l.Search) == 0 {
		return nil
	}
	if len(l.Signs) == 0 || len(l.Search) == 0 {
		return errors.New("learn: it needs both signs and search")
	}
	for _, s := range l.Signs {
		if len(strings.TrimSpace(s)) < 4 {
			return errors.New("learn: each of its signs has at least 4 letters")
		}
	}
	for _, s := range l.Search {
		if _, err := url.Parse(strings.ReplaceAll(s, QueryMark, "x")); err != nil || !strings.HasPrefix(s, platformHost+"/") || !strings.Contains(s, QueryMark) {
			return errors.New("learn: each address of its search starts by " + platformHost + "/ and has " + QueryMark)
		}
	}
	return nil
}

// In tells whether a home page has one of the signs.
func (l *PlatformLearn) In(page []byte) bool {
	if l == nil {
		return false
	}
	page = bytes.ToLower(page)
	for _, s := range l.Signs {
		if bytes.Contains(page, []byte(strings.ToLower(s))) {
			return true
		}
	}
	return false
}

// SearchAt are the addresses of its search for the site at a host.
func (l *PlatformLearn) SearchAt(host string) (out []string) {
	if l == nil {
		return nil
	}
	for _, s := range l.Search {
		out = append(out, "https://"+host+strings.TrimPrefix(s, platformHost))
	}
	return out
}
