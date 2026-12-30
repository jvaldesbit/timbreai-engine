package ucp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	platformLife  = 10 * time.Minute
	failureLife   = time.Minute // a profile that did not open is not asked for again before
	mostPlatforms = 500
	mostReading   = 8         // profiles at the same time, however many agents nobody knows arrive
	maxProfile    = 128 << 10 // what the protocol says to accept at least
	profileTime   = 6 * time.Second
	maxAddress    = 2000
)

// problems are the ones of finding out who asks, with the sentence of each.
var problems = map[string]string{
	"invalid_profile_url": "ucp.invalid_profile_url",
	"profile_unreachable": "ucp.profile_unreachable",
	"profile_malformed":   "ucp.profile_malformed",
	"version_unsupported": "ucp.version_unsupported",
}

// platform is what the profile of an agent says.
type platform struct {
	version string
	can     map[string][]string // the versions of each capability
	until   time.Time
	failed  *Error
	refused error // the one of Options.Profiles, in its own words. It is not kept
}

type platforms struct {
	mu      sync.Mutex
	list    map[string]platform
	reading int
}

func (p *platforms) get(at string) (platform, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	x, ok := p.list[at]
	return x, ok && time.Now().Before(x.until)
}

func (p *platforms) put(at string, x platform) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.list == nil {
		p.list = map[string]platform{}
	}
	if len(p.list) >= mostPlatforms {
		for k, old := range p.list { // the ones that are over, and one more if there are none
			if time.Now().After(old.until) || len(p.list) >= mostPlatforms {
				delete(p.list, k)
			}
		}
	}
	p.list[at] = x
}

// turn is one of the few places to read a profile. It says no when all are taken.
func (p *platforms) turn() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.reading >= mostReading {
		return false
	}
	p.reading++
	return true
}

func (p *platforms) leave() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reading--
}

// negotiate reads who asks, and gives the capabilities that both sides have, with the version of each.
func (s *Server) negotiate(ctx context.Context, at string) (map[string]string, error) {
	fail := func(status int, code string) *Error {
		return &Error{greeting: true, Status: status, Code: code, Content: s.say(ctx, problems[code], spec.Args{"version": Version, "example": s.o.Endpoint + AgentPath}), ContinueURL: s.o.Home}
	}
	u, err := url.Parse(at)
	if err != nil || u.Host == "" || u.User != nil || len(at) > maxAddress || s.o.Profiles == nil && u.Scheme != "https" && at != s.o.Endpoint+AgentPath {
		return nil, fail(http.StatusBadRequest, "invalid_profile_url")
	}
	p, ok := s.platforms.get(at)
	if !ok {
		if !s.platforms.turn() {
			return nil, &Error{Status: http.StatusServiceUnavailable, Code: "busy", Content: s.say(ctx, "ucp.busy", nil), RetryAfter: 5}
		}
		p = s.read(ctx, at)
		s.platforms.leave()
		if p.refused != nil {
			return nil, p.refused
		}
		if ctx.Err() == nil { // who asked did not hang up: it says something about the profile
			s.platforms.put(at, p)
		}
	}
	if p.failed != nil {
		return nil, fail(p.failed.Status, p.failed.Code)
	}
	if p.version != Version {
		return nil, fail(http.StatusUnprocessableEntity, "version_unsupported")
	}
	return s.common(p.can), nil
}

func (s *Server) read(ctx context.Context, at string) platform {
	bad := func(status int, code string) platform {
		return platform{until: time.Now().Add(failureLife), failed: &Error{Status: status, Code: code}}
	}
	raw, err := s.agent, error(nil)
	if at != s.o.Endpoint+AgentPath {
		read := s.o.Profiles
		if read == nil {
			read = s.publicProfile
		}
		ctx, cancel := context.WithTimeout(ctx, profileTime)
		defer cancel()
		raw, err = read(ctx, at)
	}
	if mine := (*Error)(nil); errors.As(err, &mine) {
		x := *mine
		x.greeting, x.ContinueURL = true, cmp.Or(x.ContinueURL, s.o.Home)
		return platform{refused: &x}
	}
	if err != nil {
		return bad(http.StatusFailedDependency, "profile_unreachable")
	}
	p, ok := parsePlatform(raw)
	if !ok {
		return bad(http.StatusUnprocessableEntity, "profile_malformed")
	}
	p.until = time.Now().Add(platformLife)
	return p
}

func parsePlatform(raw []byte) (platform, bool) {
	var doc struct {
		UCP *struct {
			Version      string                     `json:"version"`
			Services     map[string]json.RawMessage `json:"services"`
			Handlers     map[string]json.RawMessage `json:"payment_handlers"`
			Capabilities map[string][]struct {
				Version string `json:"version"`
				Schema  string `json:"schema"`
			} `json:"capabilities"`
		} `json:"ucp"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.UCP == nil || !date.MatchString(doc.UCP.Version) || doc.UCP.Services == nil || doc.UCP.Handlers == nil {
		return platform{}, false
	}
	p := platform{version: doc.UCP.Version, can: map[string][]string{}}
	for name, list := range doc.UCP.Capabilities {
		for _, c := range list {
			switch {
			case c.Schema != "" && !ownedBy(name, c.Schema): // it speaks in the name of others
			case strings.HasPrefix(name, own) && c.Version != p.version: // the protocol does not mix its versions
			default:
				p.can[name] = append(p.can[name], c.Version)
			}
		}
	}
	return p, true
}

// common are the capabilities that both have in the same version, without the ones that extend something that is not there.
func (s *Server) common(theirs map[string][]string) map[string]string {
	out := map[string]string{}
	for name, c := range s.capabilities {
		if slices.Contains(theirs[name], c.Version) {
			out[name] = c.Version
		}
	}
	for again := true; again; {
		again = false
		for name := range out {
			if !s.stands(name, out) {
				delete(out, name)
				again = true
			}
		}
	}
	return out
}

func (s *Server) stands(name string, active map[string]string) bool {
	parents := s.capabilities[name].Extends
	return len(parents) == 0 || slices.ContainsFunc(parents, func(p string) bool { return active[p] != "" })
}

// relevant are the active capabilities that an answer tells: the one of the operation and the ones that extend it.
func (s *Server) relevant(root string, active map[string]string) object {
	out := object{}
	for again := true; again; {
		again = false
		for name, version := range active {
			if out[name] == nil && (name == root || slices.ContainsFunc(s.capabilities[name].Extends, func(p string) bool { return out[p] != nil })) {
				out[name], again = []object{{"version": version}}, true
			}
		}
	}
	return out
}

// steady is a transport that goes nowhere but where it is told.
type steady struct{ http.RoundTripper }

var errMoved = errors.New("the address sends somewhere else")

func (t steady) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := t.RoundTripper.RoundTrip(r)
	if err == nil && res.StatusCode >= 300 && res.StatusCode < 400 {
		_ = res.Body.Close()
		return nil, errMoved
	}
	return res, err
}

// profiles only reach public addresses: see fetch.New.
var profiles = sync.OnceValue(func() *fetch.Client {
	c := fetch.New()
	c.HTTP.Transport, c.Max = steady{c.HTTP.Transport}, maxProfile
	return c
})

func (s *Server) publicProfile(ctx context.Context, at string) ([]byte, error) {
	c := *profiles()
	if s.settings.UserAgent != "" {
		c.UserAgent = s.settings.UserAgent
	}
	res, err := c.Get(ctx, at)
	if err != nil {
		return nil, err
	}
	if res.Status != http.StatusOK || res.Truncated {
		return nil, errors.New("it did not answer with a profile")
	}
	return res.Body, nil
}
