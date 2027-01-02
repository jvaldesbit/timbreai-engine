package browser

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	mostCalls   = 200       // calls a recording keeps
	mostAddress = 16 << 10  // the longest address it keeps
	mostSent    = 64 << 10  // the longest body of a request that the browser tells
	mostRead    = 2 << 20   // the biggest answer it takes a sample of
	mostSample  = 256 << 10 // of one answer
	mostSamples = 4 << 20   // of all of them
	recordTime  = 20 * time.Second
	quietTime   = 1500 * time.Millisecond // without anything new, the page has what it came for
)

// Recording is what a page asked for while it was open, in the order in which it asked.
//
// It has no cookies, and of the headers that could carry a secret only their names. An address, a body or a sample is as the
// page sent or got it, and can have a token of that one visit: a recording is to be read, not to be published.
type Recording struct {
	Page   string `json:"page"`   // the address of its first call: the page itself
	Status int    `json:"status"` // how the site answered it
	Calls  []Call `json:"calls"`
	// Dropped are the calls for data that were too many, or whose address was too long, to be kept.
	Dropped int `json:"dropped,omitempty"`
}

// Call is one request for data: a document, or what a script asked for. Images, styles, fonts and scripts are not calls.
type Call struct {
	Order  int    `json:"order"` // its place among all that the page asked for, so there are gaps
	Kind   string `json:"kind"`  // document, xhr or fetch
	Method string `json:"method"`
	URL    string `json:"url"`
	// Frame is that a page inside the page asked for it, or is it. When that one is of another site, the browser may open it
	// apart: then there is no sample of it, and what it asks for is not seen.
	Frame bool `json:"frame,omitempty"`
	// Headers are the ones of the request that say what it sends and accepts, in lower case. Withheld are the names of all
	// the others, whose values are never kept.
	Headers  map[string]string `json:"headers,omitempty"`
	Withheld []string          `json:"withheld,omitempty"`
	Body     string            `json:"body,omitempty"`
	// BodyMissing is that it sent something which the browser did not tell: too long, or a file.
	BodyMissing bool `json:"body_missing,omitempty"`

	Status      int    `json:"status,omitempty"` // zero when nobody answered
	ContentType string `json:"content_type,omitempty"`
	Redirected  bool   `json:"redirected,omitempty"` // the next call to another address is where it was sent
	SetsCookies bool   `json:"sets_cookies,omitempty"`
	Error       string `json:"error,omitempty"` // why the browser did not get the answer
	Size        int64  `json:"size,omitempty"`  // bytes of the answer, once decompressed
	// Sample is how the answer begins, when it is text and went well. Whole is that it is all of it.
	Sample string `json:"sample,omitempty"`
	Whole  bool   `json:"whole,omitempty"`
}

// CookiesBefore are the calls sent before the one of that order whose answers set cookies: what may have opened the session
// it was made with. The browser does not say which cookie came from where, so they are candidates and not a proof.
func (r Recording) CookiesBefore(order int) []Call {
	out := []Call{}
	for _, c := range r.Calls {
		if c.Order < order && c.SetsCookies {
			out = append(out, c)
		}
	}
	return out
}

// Record opens a public page as any visitor, in a browser of its own, and returns the calls for data it made until it was
// quiet. It types nothing, signs in nowhere and repeats no call. A page that answers 401, 403 or 429 is ErrRefused.
//
// do is optional: it gets the page once it is quiet, to do something in it while the recorder goes on, and calls Settle to
// wait for what came of it. When it fails, what was recorded comes along with its error.
func (l Learner) Record(ctx context.Context, path, at string, do func(*Page, *Recorder) error, more ...chromedp.ExecAllocatorOption) (out Recording, err error) {
	err = l.open(ctx, path, more, func(l Learner) error {
		var r *Recorder
		p, shut, err := l.enter(ctx, at, func(tab context.Context) (err error) {
			r, err = NewRecorder(tab)
			return err
		})
		if err != nil {
			return err
		}
		defer shut()
		if err := r.Settle(ctx); err != nil {
			return err
		}
		if r.home() == 0 {
			return ErrUnreachable
		}
		if do != nil {
			err = do(p, r)
		}
		out = r.Recording()
		return err
	})
	return out, err
}

// Recorder writes down what a page asks for. It only looks: it changes no request and makes none.
type Recorder struct {
	tab  context.Context
	mu   sync.Mutex
	open map[network.RequestID]*seen
	// early has the headers that came before their request was announced, and whether they set cookies: the two events come
	// from different processes of the browser, in any order.
	early map[network.RequestID]bool
	done  []*seen
	all   []*seen
	order int
	first int64       // how the site answered the visit
	frame cdp.FrameID // of the page itself

	declared bool // the header of the page says its encoding
	// probe is the word the page is being asked, and encoding the one in which its search box sends it, when it is not
	// UTF-8: a call that carries the word is not one that opens a session.
	probe    string
	encoding string

	// read says what to do with an answer that has just come, or nil to leave it. It is called with mu held, and what it
	// gives is called without it.
	read func(s *seen, e *network.EventLoadingFinished) func(body []byte)

	most    int // calls for data to keep; with zero, all there is, of any kind
	dropped int
	samples int64 // bytes of samples that were given out
	busy    int   // answers being read
	last    time.Time
}

// seen is a call as the browser told it, with what is needed to repeat it. It stays inside: Call is what goes out.
type seen struct {
	step    Step
	kind    network.ResourceType
	status  int64
	cookies bool // its answer set some
	told    bool // the headers of its answer came
	order   int
	moved   bool // answered with a redirect
	note    string

	inner   bool     // of a page inside the page
	names   []string // of its headers
	unsaid  bool     // it sent a body that the browser did not tell
	content string
	size    int64
	ended   bool
	failed  string
	sample  string
	whole   bool

	items []spec.ResultItem // what the learner read in its answer
}

// NewRecorder starts to record a tab, the context of a page. What was asked before is not seen, so it goes before visiting.
func NewRecorder(tab context.Context) (*Recorder, error) {
	r := newRecorder(tab)
	r.most, r.read = mostCalls, r.take
	return r, r.start()
}

func newRecorder(tab context.Context) *Recorder {
	return &Recorder{tab: tab, open: map[network.RequestID]*seen{}, early: map[network.RequestID]bool{}, last: time.Now()}
}

func (r *Recorder) start() error {
	if err := chromedp.Listen(r.tab, r.on); err != nil {
		return err
	}
	post := int64(mostSent)
	_, err := chromedp.Call(r.tab, network.Enable, network.EnableParams{MaxPostDataSize: &post})
	return err
}

// Settle waits until the page is quiet: nothing on its way, and nothing new for a moment. A page that never is, because it
// asks again and again, is waited for some seconds and no more; that is not an error.
func (r *Recorder) Settle(ctx context.Context) error { return r.settle(ctx, recordTime, nil) }

// settle is Settle with a limit, and with something more to look at while it waits, whose error ends it.
func (r *Recorder) settle(ctx context.Context, most time.Duration, also func() error) error {
	r.mu.Lock()
	r.last = time.Now() // what was just done in the page may take a moment to ask
	r.mu.Unlock()
	end := time.NewTimer(most)
	defer end.Stop()
	look := time.NewTicker(100 * time.Millisecond)
	defer look.Stop()
	for {
		if err := refused(r.home()); err != nil {
			return err
		}
		if also != nil {
			if err := also(); err != nil {
				return err
			}
		}
		if r.quiet() {
			return nil
		}
		select {
		case <-look.C:
		case <-end.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-r.tab.Done():
			return r.tab.Err()
		}
	}
}

func (r *Recorder) quiet() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.busy == 0 && time.Since(r.last) >= quietTime && !slices.ContainsFunc(r.all, (*seen).going)
}

// going tells whether its answer is still on its way.
func (s *seen) going() bool {
	apart := s.inner && s.kind == network.ResourceTypeDocument && s.status != 0 // its end may be told elsewhere
	return !s.ended && !s.moved && !apart
}

// Recording is what there is until now. It can be asked for more than once, and does not change afterwards.
func (r *Recorder) Recording() Recording {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := Recording{Status: int(r.first), Calls: []Call{}, Dropped: r.dropped}
	for _, s := range r.all {
		if isData(s.kind) {
			out.Calls = append(out.Calls, s.call())
		}
	}
	if len(out.Calls) > 0 {
		out.Page = out.Calls[0].URL
	}
	return out
}

// plainHeader are the only headers whose values go out. A name that looks harmless is not enough: a site calls its keys as
// it wants.
var plainHeader = regexp.MustCompile(`(?i)^(accept|accept-language|content-type|x-requested-with)$`)

func (s *seen) call() Call {
	c := Call{Order: s.order, Kind: strings.ToLower(string(s.kind)), Method: s.step.Method, URL: s.step.URL, Frame: s.inner, Body: s.step.Body, BodyMissing: s.unsaid,
		Status: int(s.status), ContentType: s.content, Redirected: s.moved, SetsCookies: s.cookies, Error: s.failed, Size: s.size, Sample: s.sample, Whole: s.whole}
	for _, k := range s.names {
		v, kept := s.step.Headers[k]
		if !kept || !plainHeader.MatchString(k) {
			c.Withheld = append(c.Withheld, strings.ToLower(k))
			continue
		}
		if c.Headers == nil {
			c.Headers = map[string]string{}
		}
		c.Headers[strings.ToLower(k)] = v
	}
	slices.Sort(c.Withheld)
	return c
}

func isData(k network.ResourceType) bool {
	return k == network.ResourceTypeXHR || k == network.ResourceTypeFetch || k == network.ResourceTypeDocument
}

// refused is ErrRefused when a site answered a visit with a no. A site that says no is left alone.
func refused(status int64) error {
	if status == 401 || status == 403 || status == 429 {
		return fmt.Errorf("%w: HTTP %d", ErrRefused, status)
	}
	return nil
}

// since tells whether there are calls for data after the one of that order.
func (r *Recorder) since(order int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.all) > 0 && r.all[len(r.all)-1].order > order
}

// pending tells whether the answer of some call after the one of that order is still on its way, or being read.
func (r *Recorder) pending(order int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.busy > 0 || slices.ContainsFunc(r.all, func(s *seen) bool { return s.order > order && s.going() })
}

func (r *Recorder) home() int64 { r.mu.Lock(); defer r.mu.Unlock(); return r.first }

// Headers a visitor's page chooses by itself. Cookies are never kept: they belong to one visit.
var keepHeader = regexp.MustCompile(`(?i)^(accept|accept-language|content-type|origin|referer|x-.*|api-?key|apikey|client.*|channel|country|store.*|site.*|locale)$`)

// What could tell one visitor from another stays out, so a recipe never shares a session.
var sessionHeader = regexp.MustCompile(`(?i)(auth|token|session|csrf|xsrf|user|visitor|cart|device)`)

// keep tells whether a call has a place in the recording.
func (r *Recorder) keep(e *network.EventRequestWillBeSent) bool {
	if r.most == 0 {
		return true
	}
	if !isData(e.Type) || !strings.HasPrefix(e.Request.URL, "http") { // data: and blob: are of the page itself
		return false
	}
	if len(r.all) >= r.most || len(e.Request.URL) > mostAddress {
		r.dropped++
		return false
	}
	return true
}

func (r *Recorder) on(ev any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch e := ev.(type) {
	case *network.EventRequestWillBeSent:
		r.last = time.Now()
		r.order++
		if r.frame == "" && e.Type == network.ResourceTypeDocument {
			r.frame = e.FrameID
		}
		s := &seen{kind: e.Type, order: r.order, inner: e.FrameID != r.frame}
		if old := r.open[e.RequestID]; old != nil && e.RedirectResponse != nil {
			old.moved, old.status = true, e.RedirectResponse.Status
		}
		if cookies, ok := r.early[e.RequestID]; ok {
			s.cookies, s.told = cookies, true
			delete(r.early, e.RequestID)
		}
		r.open[e.RequestID] = s // also when it is not kept: what comes about it is not of another one
		if !r.keep(e) {
			return
		}
		s.step = Step{Method: e.Request.Method, URL: e.Request.URL, Headers: map[string]string{}}
		for k, v := range e.Request.Headers {
			s.names = append(s.names, k)
			if t, ok := v.(string); ok && keepHeader.MatchString(k) && !sessionHeader.MatchString(k) && len(t) < 3000 {
				s.step.Headers[k] = t
			}
		}
		for _, p := range e.Request.PostDataEntries {
			s.step.Body += string(p.Bytes)
		}
		s.unsaid = e.Request.HasPostData && s.step.Body == ""
		r.all = append(r.all, s)
	case *network.EventResponseReceivedExtraInfo:
		cookies := false
		for k := range e.Headers {
			cookies = cookies || strings.EqualFold(k, "set-cookie")
		}
		s := r.open[e.RequestID]
		if s == nil || s.told { // of a request, or of the next step of a redirect, still to be announced
			r.early[e.RequestID] = r.early[e.RequestID] || cookies
		}
		if s != nil {
			s.cookies, s.told = s.cookies || cookies, true
		}
	case *network.EventResponseReceived:
		r.last = time.Now()
		if s := r.open[e.RequestID]; s != nil {
			s.status, s.content = e.Response.Status, e.Response.MimeType
			for k, v := range e.Response.Headers {
				if t, _ := v.(string); t != "" && strings.EqualFold(k, "content-type") {
					s.content = t
				}
			}
			if r.first == 0 && e.Type == network.ResourceTypeDocument {
				r.first = s.status
				r.declared = strings.Contains(strings.ToLower(s.content), "charset=")
			}
		}
	case *network.EventDataReceived:
		if s := r.open[e.RequestID]; s != nil {
			s.size += e.DataLength
		}
	case *network.EventLoadingFailed:
		r.last = time.Now()
		if s := r.open[e.RequestID]; s != nil {
			s.ended, s.failed = true, e.ErrorText
		}
	case *network.EventLoadingFinished:
		r.last = time.Now()
		s := r.open[e.RequestID]
		if s == nil || !isData(s.kind) || s.step.URL == "" {
			return
		}
		s.ended = true
		r.done = append(r.done, s)
		if r.read == nil {
			return
		}
		use := r.read(s, e)
		if use == nil {
			return
		}
		r.busy++
		go func() { // an answer is lost once the page moves on, so it is read right away
			res, err := chromedp.Call(r.tab, network.GetResponseBody, network.GetResponseBodyParams{RequestID: e.RequestID})
			if err == nil {
				use(res.Body)
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			if err != nil {
				s.note = err.Error()
			}
			r.busy--
			r.last = time.Now()
		}()
	}
}

// textual are the answers that are text.
var textual = regexp.MustCompile(`(?i)json|text|xml|javascript|urlencoded`)

// take keeps how an answer begins, when it went well, is text and there is still room.
func (r *Recorder) take(s *seen, _ *network.EventLoadingFinished) func([]byte) {
	room := min(s.size, mostSample)
	if s.status < 200 || s.status > 299 || !textual.MatchString(s.content) || s.size > mostRead || r.samples+room > mostSamples {
		return nil
	}
	r.samples += room
	return func(body []byte) {
		text := string(body[:min(len(body), mostSample)])
		if len(body) > mostSample {
			text = strings.ToValidUTF8(text, "") // the last letter may be cut in half
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		s.sample, s.whole = text, len(body) <= mostSample
	}
}
