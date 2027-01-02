package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Engine is what the server uses. It never runs a browser itself: strangers' pages open in another
// service, which holds nothing worth stealing.
type Engine struct {
	learner Learner
	given   bool   // somebody said the settings of the learner
	browser string // address of that service; empty when there is none
	token   string
	http    *http.Client
}

func New(browser, token string) *Engine {
	return &Engine{learner: Learner{Fetch: Fetcher(), Settings: spec.Settings{}.Filled()}, browser: strings.TrimRight(browser, "/"), token: token, http: &http.Client{Timeout: LearnTimeout + 20*time.Second}}
}

// With is the same one with the settings of an engine: how it names itself and the country whose prices it reads. Give an
// engine.Engine and its learner the same ones, or none to the learner: it takes the ones of the engine. The browser service is
// another program: it is told the country, the language and the name, and Learner.Asked works with them there.
func (e *Engine) With(s spec.Settings) *Engine {
	out := *e
	out.learner, out.given = e.learner.With(s), true
	return &out
}

// For is the same one with the settings of the engine that is going to use it, unless With gave it others.
func (e *Engine) For(s spec.Settings) spec.Learner {
	if e.given {
		return e
	}
	return e.With(s)
}

// WithPlatforms is the same one that knows at sight the sites of these platforms, and of no others. An engine.Engine gives its
// own to a learner that has none. Who uses an engine.Core gives them here, again when its rules change:
// WithPlatforms(core.Rules().Platforms).
func (e *Engine) WithPlatforms(list []spec.Platform) *Engine {
	out := *e
	out.learner.Platforms = append([]spec.Platform{}, list...)
	return &out
}

// ForPlatforms is the same one with the platforms of the engine that is going to use it, unless WithPlatforms gave it others.
func (e *Engine) ForPlatforms(list []spec.Platform) spec.Learner {
	if e.learner.Platforms != nil {
		return e
	}
	return e.WithPlatforms(list)
}

// What the browser service is told of who asks, in every request.
const (
	headerCountry  = "Engine-Country"
	headerLanguage = "Engine-Language"
	headerAgent    = "Engine-Agent"
)

// Asked is the learner of the browser service with the country, the language and the name of the engine that made a request to
// it, so several engines can share one service. What the request does not say, or is not valid, stays as it is.
func (l Learner) Asked(r *http.Request) Learner {
	s := l.Settings
	for name, to := range map[string]*string{headerCountry: &s.Country, headerLanguage: &s.Language, headerAgent: &s.UserAgent} {
		if v := r.Header.Get(name); v != "" && len(v) <= 300 {
			*to = v
		}
	}
	if s.Filled().Check() != nil {
		return l
	}
	return l.With(s)
}

// Fetcher reads bigger answers than a scan does: some shops send their whole page of results in one.
func Fetcher() *fetch.Client {
	c := fetch.New()
	c.Max = 6 << 20
	return c
}

// Learn tries the quick ways first and the browser only when they are not enough. On a platform whose file does not find anything
// in this shop, what is learned is the search, and the file keeps the other reads: see spec.Recipe.PlatformAt. When nothing can be
// learned there, the recipe is the one of the file alone.
func (e *Engine) Learn(ctx context.Context, host string) (spec.Recipe, error) {
	site := "https://" + host
	quick, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	hosts := e.learner.Settings.Filled().SearchHosts
	o, k, err := e.learner.quick(quick, site, nil, e.browser != "")
	if err == nil {
		return o.Recipe, o.Recipe.CheckWith(host, hosts)
	}
	var r spec.Recipe
	if !errors.Is(err, ErrRefused) && e.browser != "" {
		if err = e.Ask(ctx, "/learn", map[string]string{"site": site}, &r); err == nil {
			r = k.beside(r)
			err = r.CheckWith(host, hosts) // the browser met the page: what it says is checked like anything else from outside
		}
	}
	if err != nil && k != nil && k.alone != nil { // its products can still be read
		return *k.alone, k.alone.CheckWith(host, hosts)
	}
	return r, err
}

// ErrStarted marks a failure after the browser took the job: it may have done it.
var ErrStarted = errors.New("the browser took the job and did not answer")

// Ask gives the browser service a job of its own path, in JSON. It is not repeated: ErrStarted means it may have been done.
// What it learns comes from strangers and is checked by whoever asked.
//
// The service is told the country, the language and the name of who asks: see Learner.Asked.
func (e *Engine) Ask(ctx context.Context, path string, in, out any) error {
	err := e.ask(ctx, path, in, out)
	if err == nil {
		return nil
	}
	return e.learner.Settings.Voice(ctx).Explain(err)
}

func (e *Engine) ask(ctx context.Context, path string, in, out any) error {
	if e.browser == "" {
		return spec.ErrPageUnreadable
	}
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.browser+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+e.token)
	req.Header.Set("Content-Type", "application/json")
	if who := e.learner.Settings; e.given {
		req.Header.Set(headerCountry, who.Country)
		req.Header.Set(headerLanguage, who.Language)
		req.Header.Set(headerAgent, e.learner.agent())
	}
	res, err := e.http.Do(req)
	if err != nil {
		var dial *net.OpError
		if errors.As(err, &dial) && dial.Op == "dial" {
			return spec.ErrBusy // it never got there: probably restarting
		}
		return fmt.Errorf("%w: %v", ErrStarted, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStarted, err)
	}
	switch res.StatusCode {
	case http.StatusOK:
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("%w: %v", ErrStarted, err)
		}
		return nil
	case http.StatusServiceUnavailable:
		return spec.ErrBusy
	case http.StatusForbidden:
		return spec.ErrSiteRefused
	case http.StatusBadGateway:
		return spec.ErrPageUnreadable
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusNotFound, http.StatusUnprocessableEntity: // it did not begin
		return fmt.Errorf("browser: HTTP %d %s", res.StatusCode, spec.Truncate(spec.CleanLine(string(raw)), 200))
	}
	return fmt.Errorf("%w: HTTP %d", ErrStarted, res.StatusCode)
}

// Forms reads the forms of a page.
func (e *Engine) Forms(ctx context.Context, at string) ([]spec.PageForm, error) {
	list := []spec.PageForm{}
	err := e.Ask(ctx, "/forms", map[string]string{"page": at}, &list)
	return list, err
}

// Submission is what the browser needs to send a form.
type Submission struct {
	Form  spec.SiteForm `json:"form"`
	Fills []spec.Fill   `json:"fills"`
}

// Submit sends a form. Whenever it could have left, the answer is a result and not an error.
func (e *Engine) Submit(ctx context.Context, f spec.SiteForm, fills []spec.Fill) (spec.FormResult, error) {
	var r spec.FormResult
	err := e.Ask(ctx, "/submit", Submission{f, fills}, &r)
	switch {
	case errors.Is(err, ErrStarted):
		return spec.FormResult{Status: spec.SubmissionUncertain}, nil
	case spec.ErrSiteRefused.Is(err):
		return spec.FormResult{Status: spec.SubmissionNotSent, Reason: spec.ReasonRefused}, nil
	case spec.ErrPageUnreadable.Is(err):
		return spec.FormResult{Status: spec.SubmissionNotSent, Reason: spec.ReasonUnreachable}, nil
	}
	return r, err
}

// Search asks the site. spec.ErrSiteChanged means the recipe no longer works.
func (e *Engine) Search(ctx context.Context, host string, r spec.Recipe, word string) (spec.ActionResult, error) {
	return e.learner.Search(ctx, host, r, word)
}

// Search asks the site what a recipe says, without a browser. spec.ErrSiteChanged means the recipe no longer works.
func (l Learner) Search(ctx context.Context, host string, r spec.Recipe, word string) (spec.ActionResult, error) {
	voice := l.Settings.Voice(ctx)
	res, err := l.search(ctx, voice, host, r, word)
	return res, voice.Explain(err)
}

func (l Learner) search(ctx context.Context, voice spec.Voice, host string, r spec.Recipe, word string) (spec.ActionResult, error) {
	if err := r.CheckWith(host, l.Settings.Filled().SearchHosts); err != nil {
		return spec.ActionResult{}, spec.ErrSiteChanged
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	list, res, err := l.ask(ctx, r, word)
	switch {
	case err == nil:
		out := spec.ActionResult{Message: voice.Say(spec.Phrase{Key: "search.results", Args: spec.Args{"n": len(list)}}), Items: list}
		if r.Search.Method == http.MethodGet && strings.Contains(res.Header.Get("Content-Type"), "html") {
			out.URL = res.URL.String()
		}
		return out, nil
	case errors.Is(err, errEmpty):
		if list, _, err := l.ask(ctx, r, r.Probe); err == nil && len(list) > 0 {
			return spec.ActionResult{Message: voice.Say(spec.Phrase{Key: "search.none"}), Items: []spec.ResultItem{}}, nil
		}
		return spec.ActionResult{}, spec.ErrSiteChanged
	case errors.Is(err, errStatus) && (res.Status == 429 || res.Status >= 500): // tired, not different
		return spec.ActionResult{}, spec.ErrActionFailed
	case errors.Is(err, errStatus):
		return spec.ActionResult{}, spec.ErrSiteChanged
	case errors.Is(err, fetch.ErrBlocked):
		return spec.ActionResult{}, spec.ErrBlockedAddress
	}
	return spec.ActionResult{}, spec.ErrActionFailed // slow or unreachable: nothing says it changed
}
