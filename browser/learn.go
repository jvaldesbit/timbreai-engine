package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
	"golang.org/x/text/unicode/norm"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/internal/charset"
	"github.com/jvaldesbit/timbreai-engine/internal/words"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const LearnTimeout = 40 * time.Second

var (
	ErrNoSearch = errors.New("no search box found")
	ErrNoCall   = errors.New("the search made no request we could read")
	ErrRefused  = errors.New("the site does not let automated browsers in")
)

// Learner watches a page search once. Browser is a context from a chromedp allocator.
type Learner struct {
	Browser context.Context
	Fetch   *fetch.Client
	Proxy   *Proxy
	Trace   func(format string, args ...any) // optional
	// Settings say how it names itself, the language its browser asks for and the country whose prices it reads. What is
	// empty takes its default. See Engine.With.
	Settings spec.Settings
	// Platforms are the ones Shortcut knows at sight, as their files say in learn. Without any (nil), the ones that come with
	// the engine. See Engine.WithPlatforms.
	Platforms []spec.Platform
}

// With is the same learner with the settings of an engine.
func (l Learner) With(s spec.Settings) Learner {
	l.Settings = s.Filled()
	if l.Fetch != nil && s.UserAgent != "" {
		c := *l.Fetch
		c.UserAgent = s.UserAgent
		l.Fetch = &c
	}
	return l
}

// agent is the name that goes with the one of the browser.
func (l Learner) agent() string {
	if l.Settings.UserAgent != "" {
		return l.Settings.UserAgent
	}
	if l.Fetch != nil && l.Fetch.UserAgent != "" {
		return l.Fetch.UserAgent
	}
	return fetch.UserAgent
}

func (l Learner) words() *spec.Vocabulary { return l.Settings.Filled().Vocabulary }

type seen struct {
	step    Step
	kind    network.ResourceType
	status  int64
	items   []spec.ResultItem
	cookies bool // its answer set some
	told    bool // the headers of its answer came
	order   int
	moved   bool // answered with a redirect
	note    string
}

// Outcome tells what was learned and how long each part took.
type Outcome struct {
	Recipe     spec.Recipe
	Words      [2]string
	Sample     []spec.ResultItem
	Learn, Run time.Duration
	Tried      []string // why each candidate was dropped
}

// Learn opens the site, searches for a word found on it and keeps the request that answered, once
// asking again without the browser, for two words, gives fitting answers.
func (l *Learner) Learn(ctx context.Context, site string, words []string) (Outcome, error) {
	out, host := Outcome{}, ""
	if u, err := url.Parse(site); err == nil {
		host = u.Host
	}
	start := time.Now()
	l.Proxy.open.Add(1)
	defer l.Proxy.open.Add(-1)
	life, stop := context.WithTimeout(l.Browser, LearnTimeout)
	defer stop()
	tab, shut := chromedp.NewContext(life, chromedp.WithNewBrowserContext(), chromedp.WithNewWindow(true))
	defer shut()
	defer context.AfterFunc(ctx, stop)()

	script := boxes(l.words())
	w := &watcher{tab: tab, script: script, site: host, reading: readingOf(l.Settings), open: map[network.RequestID]*seen{}, early: map[network.RequestID]bool{}, found: make(chan struct{}, 1)}
	if err := chromedp.Listen(tab, w.on); err != nil {
		return out, err
	}
	post := int64(64 << 10)
	if _, err := chromedp.Call(tab, network.Enable, network.EnableParams{MaxPostDataSize: &post}); err != nil {
		return out, err
	}
	if err := identify(tab, l.agent()); err != nil {
		return out, err // we say who we are, or we do not go in
	}
	// Navigate only starts the visit: many pages never finish loading, and there is no need to wait for that.
	if res, err := chromedp.Call(tab, page.Navigate, page.NavigateParams{URL: site}); err != nil {
		return out, err
	} else if !opened(res.ErrorText) {
		return out, fmt.Errorf("the page did not open: %s", res.ErrorText)
	}
	box := false
	for range 30 { // pages build themselves: ask again until the box is there
		if err := chromedp.Do(tab, chromedp.Sleep(400*time.Millisecond)); err != nil {
			return out, err
		}
		if st := w.home(); st == 401 || st == 403 || st == 429 {
			return out, fmt.Errorf("%w: HTTP %d", ErrRefused, st)
		}
		if box, _ = chromedp.Run(tab, chromedp.Evaluate[bool](script)); box {
			break
		}
	}
	if !box {
		return out, ErrNoSearch
	}
	for range 15 { // a box drawn by the server is deaf until the page's scripts are in
		if ready, _ := chromedp.Run(tab, chromedp.Evaluate[bool](`document.readyState==='complete'`)); ready {
			break
		}
		if err := chromedp.Do(tab, chromedp.Sleep(400*time.Millisecond)); err != nil {
			return out, err
		}
	}
	if len(words) < 2 {
		links, _ := chromedp.Run(tab, chromedp.Evaluate[[]string](siteWords))
		words = append(words, pickWords(l.words(), links, 5, host)...)
	}
	if len(words) < 2 {
		words = append(words, l.words().Trials(l.Settings.Filled().Language)...)
	}
	if len(words) < 2 {
		return out, errors.New("no words to try were found on the page")
	}
	out.Words = [2]string{words[0], words[1]}
	for _, word := range words[:2] { // some words lead to a page made by hand instead of to a search
		if err := w.ask(word); err != nil {
			return out, err
		}
		if len(w.candidates()) > 0 {
			break
		}
	}
	out.Learn = time.Since(start)
	stop() // the browser's part is over

	list := w.candidates()
	if l.Trace != nil {
		w.mu.Lock()
		l.Trace("%s: %d requests seen, %d finished, word %q", site, w.order, len(w.done), w.probe)
		for _, s := range w.all {
			if carries(s.step, w.probe, w.encoding) {
				l.Trace("   %s %s %d items=%d about=%d %s %.110s | %.60s", s.kind, s.step.Method, s.status, len(s.items), about(s.items, w.probe), s.note, s.step.URL, s.step.Body)
			}
		}
		w.mu.Unlock()
	}
	if len(list) == 0 {
		return out, ErrNoCall
	}
	for _, c := range list[:min(len(list), 6)] {
		for _, before := range w.openings(c) {
			o, err := l.prove(ctx, spec.Recipe{Site: site, Before: before, Search: c.step}, words)
			if err == nil {
				o.Learn, o.Tried = out.Learn, out.Tried
				return o, nil
			}
			out.Tried = append(out.Tried, fmt.Sprintf("%s %s (%d before): %v", c.step.Method, spec.Truncate(c.step.URL, 90), len(before), err))
			if !errors.Is(err, errStatus) {
				break // a session would not change this
			}
		}
	}
	return out, ErrNoCall
}

// opened is whether the visit started. A browser with its whole interface calls an answer like 403 with nothing
// in it a failure to open: the site did answer, and what it said is read from the answer itself.
func opened(text string) bool {
	return text == "" || text == "net::ERR_HTTP_RESPONSE_CODE_FAILURE"
}

// identify adds our name to the browser's, on a page of a browser that was started without it.
func identify(tab context.Context, name string) error {
	agent, err := chromedp.Run(tab, chromedp.Evaluate[string]("navigator.userAgent"))
	if err != nil {
		return err
	}
	if strings.Contains(agent, name) {
		return nil
	}
	_, err = chromedp.Call(tab, emulation.SetUserAgentOverride, emulation.SetUserAgentOverrideParams{UserAgent: agent + " " + name})
	return err
}

// ask types like a person and looks at what happened: a page that was still waking up gets another try.
func (w *watcher) ask(word string) error {
	w.word(word)
	for try := range 4 {
		if err := chromedp.Do(w.tab, chromedp.Sleep(time.Duration(400+600*try)*time.Millisecond)); err != nil {
			return err
		}
		if ok, _ := chromedp.Run(w.tab, chromedp.Evaluate[bool](w.script)); !ok {
			continue
		}
		if of, err := chromedp.Run(w.tab, chromedp.Evaluate[[]string](boxEncoding)); err == nil && len(of) == 4 {
			w.mu.Lock()
			w.encoding, w.form = charset.Form(of[1], of[0]), of[2] != "" && (w.declared || of[3] != "")
			w.mu.Unlock()
		}
		if err := chromedp.Do(w.tab, chromedp.KeyEvent(word), chromedp.Sleep(900*time.Millisecond)); err != nil {
			return err
		}
		typed, _ := chromedp.Run(w.tab, chromedp.Evaluate[string](whatIsTyped))
		if !strings.EqualFold(typed, word) && !w.asked() {
			continue
		}
		if err := chromedp.Do(w.tab, chromedp.KeyEvent(kb.Enter)); err != nil {
			return err
		}
		for range 10 {
			if w.asked() {
				w.settle(w.tab, 7*time.Second)
				return nil
			}
			if err := chromedp.Do(w.tab, chromedp.Sleep(300*time.Millisecond)); err != nil {
				return err
			}
		}
	}
	return nil
}

// asked tells whether a request that can bring results has carried the word.
func (w *watcher) asked() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.ContainsFunc(w.all, func(s *seen) bool {
		return (s.kind == network.ResourceTypeXHR || s.kind == network.ResourceTypeFetch || s.kind == network.ResourceTypeDocument) && !tracker.MatchString(s.step.URL) && carries(s.step, w.probe, w.encoding)
	})
}

var hint = regexp.MustCompile(`(?i)(suggest|autocomplete|typeahead)`)

var tracker = regexp.MustCompile(`(?i)(google|doubleclick|facebook|tiktok|clarity|hotjar|insider|segment\.|newrelic|nr-data|datadog|sentry|analytics|collect|/events?\b|pixel|telemetry|kevel)`)

type watcher struct {
	tab    context.Context
	script string // finds the search box
	mu     sync.Mutex
	open   map[network.RequestID]*seen
	// early has the headers that came before their request was announced, and whether they set cookies: the two events come
	// from different processes of the browser, in any order.
	early map[network.RequestID]bool
	done  []*seen
	all   []*seen
	probe string
	site  string // its host
	// encoding is the one in which the page of the search box sends its words, when it is not UTF-8.
	encoding string
	declared bool // the header of the page says its encoding
	form     bool // the box is in a form of a page that says its encoding
	reading  reading
	order    int
	first    int64 // how the site answered the visit
	found    chan struct{}
}

func (w *watcher) word(s string) { w.mu.Lock(); w.probe = s; w.mu.Unlock() }

func sameSite(u, host string) bool {
	p, err := url.Parse(u)
	return err == nil && spec.OwnHost(p.Hostname(), host)
}

func (w *watcher) home() int64 { w.mu.Lock(); defer w.mu.Unlock(); return w.first }

// Headers a visitor's page chooses by itself. Cookies are never kept: they belong to one visit.
var keepHeader = regexp.MustCompile(`(?i)^(accept|accept-language|content-type|origin|referer|x-.*|api-?key|apikey|client.*|channel|country|store.*|site.*|locale)$`)

// What could tell one visitor from another stays out, so a recipe never shares a session.
var sessionHeader = regexp.MustCompile(`(?i)(auth|token|session|csrf|xsrf|user|visitor|cart|device)`)

func (w *watcher) on(ev any) {
	w.mu.Lock()
	defer w.mu.Unlock()
	switch e := ev.(type) {
	case *network.EventRequestWillBeSent:
		w.order++
		s := &seen{kind: e.Type, order: w.order, step: Step{Method: e.Request.Method, URL: e.Request.URL, Headers: map[string]string{}}}
		for k, v := range e.Request.Headers {
			if t, ok := v.(string); ok && keepHeader.MatchString(k) && !sessionHeader.MatchString(k) && len(t) < 3000 {
				s.step.Headers[k] = t
			}
		}
		for _, p := range e.Request.PostDataEntries {
			s.step.Body += string(p.Bytes)
		}
		if old := w.open[e.RequestID]; old != nil && e.RedirectResponse != nil {
			old.moved = true
		}
		if cookies, ok := w.early[e.RequestID]; ok {
			s.cookies, s.told = cookies, true
			delete(w.early, e.RequestID)
		}
		w.open[e.RequestID] = s
		w.all = append(w.all, s)
	case *network.EventResponseReceivedExtraInfo:
		cookies := false
		for k := range e.Headers {
			cookies = cookies || strings.EqualFold(k, "set-cookie")
		}
		s := w.open[e.RequestID]
		if s == nil || s.told { // of a request, or of the next step of a redirect, still to be announced
			w.early[e.RequestID] = w.early[e.RequestID] || cookies
		}
		if s != nil {
			s.cookies, s.told = s.cookies || cookies, true
		}
	case *network.EventResponseReceived:
		if s := w.open[e.RequestID]; s != nil {
			s.status = e.Response.Status
			if w.first == 0 && e.Type == network.ResourceTypeDocument {
				w.first = s.status
				for k, v := range e.Response.Headers {
					t, _ := v.(string)
					w.declared = w.declared || strings.EqualFold(k, "content-type") && strings.Contains(strings.ToLower(t), "charset=")
				}
			}
		}
	case *network.EventLoadingFinished:
		s := w.open[e.RequestID]
		if s == nil || s.kind != network.ResourceTypeXHR && s.kind != network.ResourceTypeFetch && s.kind != network.ResourceTypeDocument {
			return
		}
		w.done = append(w.done, s)
		if w.probe == "" || s.status != 200 || !carries(s.step, w.probe, w.encoding) || e.EncodedDataLength > 6<<20 {
			return
		}
		probe := w.probe
		go func() { // an answer is lost once the page moves on, so it is read right away
			res, err := chromedp.Call(w.tab, network.GetResponseBody, network.GetResponseBodyParams{RequestID: e.RequestID})
			if err != nil {
				w.mu.Lock()
				s.note = err.Error()
				w.mu.Unlock()
				return
			}
			body := res.Body
			base, err := url.Parse(s.step.URL)
			if err != nil {
				return
			}
			got := w.reading.items(base, body)
			w.mu.Lock()
			s.items = got
			w.mu.Unlock()
			if about(got, probe) >= 3 {
				select {
				case w.found <- struct{}{}:
				default:
				}
			}
		}()
	}
}

// settle waits for an answer about the word, plus a moment for a better one.
func (w *watcher) settle(ctx context.Context, most time.Duration) {
	select {
	case <-w.found:
	case <-time.After(most):
		return
	case <-ctx.Done():
		return
	}
	for range 2 {
		select {
		case <-w.found:
		case <-time.After(1500 * time.Millisecond):
		case <-ctx.Done():
			return
		}
	}
}

// spellings are the ways to write a word in a request, in UTF-8 and in the encoding of the page when it has another.
func spellings(word, encoding string) []string {
	out := []string{word, url.QueryEscape(word), url.PathEscape(word)}
	if encoding != "" {
		out = append(out, charset.Query(encoding, word), charset.Path(encoding, word))
	}
	return out
}

// split parts an address after its host: a shop's name in its domain is not the word it was asked.
func split(u string) (host, path string) {
	if _, rest, ok := strings.Cut(u, "://"); ok {
		if i := strings.IndexAny(rest, "/?"); i >= 0 {
			at := len(u) - len(rest) + i
			return u[:at], u[at:]
		}
	}
	return u, ""
}

func carries(s Step, word, encoding string) bool {
	_, path := split(s.URL)
	all := strings.ToLower(path + " " + s.Body)
	return slices.ContainsFunc(spellings(word, encoding), func(x string) bool { return strings.Contains(all, strings.ToLower(x)) })
}

// generic is the same request for any word. A word that is written the same in both encodings, as camisa is, does not tell
// which one the site expects: a form sends the one of its page, and a script sends UTF-8.
func generic(s Step, word, encoding string, form bool) Step {
	if encoding != "" && !carries(s, word, "") || form && charset.Encode(encoding, word) == word {
		s.Charset = encoding
	}
	for _, x := range spellings(word, encoding) {
		re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(x))
		host, path := split(s.URL)
		s.URL, s.Body = host+re.ReplaceAllLiteralString(path, mark), re.ReplaceAllLiteralString(s.Body, mark)
	}
	h := map[string]string{}
	for k, v := range s.Headers {
		if !slices.ContainsFunc(spellings(word, encoding), func(x string) bool { return strings.Contains(strings.ToLower(v), strings.ToLower(x)) }) {
			h[k] = v
		}
	}
	s.Headers = h
	return s
}

// candidates are the requests that carried the word and got results about it, best first. The address the
// page ended on is one more: many sites answer there with the results already in the page.
func (w *watcher) candidates() []*seen {
	w.mu.Lock()
	defer w.mu.Unlock()
	out, had := []*seen{}, map[string]bool{}
	for _, s := range w.all {
		if w.probe == "" || !carries(s.step, w.probe, w.encoding) || tracker.MatchString(s.step.URL) {
			continue
		}
		// A search for one word may lead to a page made by hand; other words will tell.
		search := s.kind == network.ResourceTypeDocument && s.step.Method == "GET" && (s.moved || s.status == 200) && sameSite(s.step.URL, w.site)
		if !search && (s.status != 200 || about(s.items, w.probe) == 0) {
			continue
		}
		c := *s
		c.step = generic(s.step, w.probe, w.encoding, w.form && s.kind == network.ResourceTypeDocument)
		if k := c.step.Method + c.step.URL + c.step.Body + c.step.Charset; !had[k] {
			had[k] = true
			out = append(out, &c)
		}
	}
	value := func(s *seen) int {
		n := about(s.items, w.probe)*2 + priced(s.items)
		if s.kind != network.ResourceTypeDocument {
			n += 6 // data is smaller and steadier than a page
		}
		if hint.MatchString(s.step.URL) {
			n -= 30 // what the box offers while typing, not the search itself
		}
		return n
	}
	slices.SortStableFunc(out, func(a, b *seen) int { return value(b) - value(a) })
	return out
}

// openings are the ways to start before asking: nothing, visiting the home page, or repeating the call
// that gave the page its anonymous session.
func (w *watcher) openings(c *seen) [][]Step {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := [][]Step{nil}
	at, err := url.Parse(c.step.URL)
	if err != nil {
		return out
	}
	var home *Step
	var session []Step
	for _, s := range w.done {
		u, err := url.Parse(s.step.URL)
		if err != nil || s.order >= c.order || !s.cookies {
			continue
		}
		if s.kind == network.ResourceTypeDocument && home == nil {
			home = &s.step
		} else if u.Host == at.Host && !carries(s.step, w.probe, w.encoding) && len(session) < 3 {
			session = append(session, s.step)
		}
	}
	for _, s := range session {
		out = append(out, []Step{s})
	}
	if home != nil {
		out = append(out, append([]Step{*home}, session...))
	}
	return out
}

// pickWords takes the words a site repeats in its own links: what it sells, in its own terms. The ones that are not of
// plain letters once folded are asked as the site writes them.
func pickWords(v *spec.Vocabulary, labels []string, n int, host string) []string {
	count, order, written := map[string]int{}, []string{}, map[string]string{}
	for _, l := range labels {
		had := map[string]bool{}
		size := utf8.RuneCountInString(l)
		if size > 90 {
			continue
		}
		for _, w := range labelWords(l) {
			f := spec.Fold(w)
			if !telling(f) || v.Skips(f) || had[f] || strings.Contains(host, f) {
				continue
			}
			had[f] = true
			if count[f] == 0 {
				order = append(order, f)
				if written[f] = f; strings.ContainsFunc(f, func(r rune) bool { return r >= utf8.RuneSelf }) {
					written[f] = strings.ToLower(w)
				}
			}
			count[f]++
			if size < 25 { // a short label is a category
				count[f]++
			}
		}
	}
	slices.SortStableFunc(order, func(a, b string) int { return count[b] - count[a] })
	out := []string{}
	for _, f := range order {
		if !slices.ContainsFunc(out, func(o string) bool { return stem(o) == stem(f) }) && len(out) < n {
			out = append(out, written[f])
		}
	}
	return out
}

// labelWords parts a label into its words, without figures. A script without spaces is parted where the way of writing
// changes, which in Japanese is often where a word does: 大阪の靴下 has 大阪 and 靴下.
func labelWords(l string) (out []string) {
	var word []rune
	var of *unicode.RangeTable
	end := func() {
		if len(word) > 0 {
			out = append(out, string(word))
		}
		word = nil
	}
	for _, r := range norm.NFC.String(l) {
		if !words.Is(r) || unicode.IsDigit(r) {
			end()
			continue
		}
		in := of
		if !unicode.IsMark(r) && r != 'ー' && r != 'ｰ' { // these belong to the letter before
			in = nil
			for _, t := range []*unicode.RangeTable{unicode.Han, unicode.Katakana, unicode.Hiragana, unicode.Hangul} {
				if unicode.Is(t, r) {
					in = t
				}
			}
		}
		if in != of {
			end()
		}
		word, of = append(word, r), in
	}
	end()
	return out
}

// telling tells whether a word is long enough to search with it, and not a whole sentence. How many letters that takes
// depends on how much each one says in its script.
func telling(w string) bool {
	letters, least := 0, 2
	for _, r := range w {
		switch {
		case unicode.IsMark(r):
			continue
		case unicode.In(r, unicode.Arabic, unicode.Hebrew, unicode.Katakana, unicode.Hiragana):
			least = 3
		case unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic):
			least = 4
		}
		letters++
	}
	return letters >= least && letters <= 14
}

// says does in a page what a spec.Matcher does: finds words in a text whatever its capitals, accents and marks.
const says = `const plain={ß:'ss',æ:'ae',œ:'oe',ø:'o',ł:'l',đ:'d',ð:'d',þ:'th',ħ:'h',ŧ:'t',ı:'i',ς:'σ'};
const bare=s=>(s||'').normalize('NFKD').replace(/\p{Mn}/gu,'').toLowerCase().replace(/[ßæœøłđðþħŧıς]/g,c=>plain[c]).replace(/[^\p{L}\p{N}\p{M}]+/gu,' ').trim();
const apart=s=>(s||'').replace(/(\p{Ll})(?=\p{Lu})/gu,'$1 ').replace(/(\p{Lu})(?=\p{Lu}\p{Ll})/gu,'$1 ').replace(/(\p{L})(?=\p{N})/gu,'$1 ').replace(/(\p{N})(?=\p{L})/gu,'$1 ');
const word=w=>w.replace(/^(\^? ?)(.*?)( ?\$?)$/u,(_,a,m,z)=>a+bare(m)+z);
const says=(list,s)=>{const t='^ '+bare(s)+' $^ '+bare(apart(s))+' $';return list.some(w=>t.includes(w))};
`

// boxes is the script that finds the search box of a page and leaves it ready to write in it.
func boxes(v *spec.Vocabulary) string {
	search, names, not := v.SearchWords()
	raw, _ := json.Marshal(map[string][]string{"search": search, "names": names, "not": not}) // a map of texts can always be written
	return `(()=>{const lists=` + string(raw) + `;` + says + findBox
}

// A hidden box is behind its icon: open it first.
const findBox = `for(const k in lists)lists[k]=lists[k].map(word);
const names=new Set(lists.names.map(s=>s.replace(/ /g,''))),named=s=>names.has(bare(s).replace(/ /g,''));
const all=(r,o=[])=>{for(const e of r.querySelectorAll('*')){if(e.tagName==='INPUT')o.push(e);if(e.shadowRoot)all(e.shadowRoot,o)}return o};
const shown=e=>{const b=e.getBoundingClientRect();return b.width>20&&b.height>8&&getComputedStyle(e).visibility!=='hidden'};
const told=e=>[e.getAttribute('aria-label'),e.title,e.id];
const worth=e=>{if(!/^(text|search|)$/.test(e.getAttribute('type')||'')||e.disabled||e.readOnly)return 0;
const own=[e.name,e.placeholder,...told(e)],s=[...own,e.className,e.getAttribute('data-testid')];
if(s.some(x=>says(lists.not,x)))return 0;
return (e.type==='search'?4:0)+(own.some(named)||s.some(x=>says(lists.search,x))?3:0)+(e.closest('form[role=search],[role=search],[class*=search i]')?2:0)+(shown(e)?2:0)};
const best=()=>all(document).map(e=>[worth(e),e]).filter(x=>x[0]>2).sort((a,b)=>b[0]-a[0])[0];
let b=best();
if(!b||!shown(b[1])){const i=[...document.querySelectorAll('button,a,[role=button],svg,i,span,div')].filter(e=>{const r=e.getBoundingClientRect();if(!(r.width>8&&r.width<(e.tagName==='BUTTON'?700:140)&&r.height<90&&r.top<400)||e.querySelector('input'))return false;
const s=told(e);return s.some(x=>(x||'').length>1&&named(x))||[...s,typeof e.className==='string'?e.className:''].some(x=>says(lists.search,x))}).sort((a,b)=>(b.tagName==='BUTTON')-(a.tagName==='BUTTON'))[0];
if(i&&Date.now()-(window.__t||0)>3000){window.__t=Date.now();(i.closest('button,a,[role=button]')||i).dispatchEvent(new MouseEvent('click',{bubbles:true,cancelable:true}))}b=best()}
if(!b||!shown(b[1]))return false;b[1].focus();b[1].click();b[1].focus();if(b[1].value)b[1].select();return true})()`

const whatIsTyped = `(()=>{let a=document.activeElement;while(a&&a.shadowRoot)a=a.shadowRoot.activeElement;return (a&&a.value)||''})()`

// boxEncoding gives the encoding of the page, the one that the form of the box asks for, if it is in one, and if the page
// itself says which it is in.
const boxEncoding = `(()=>{let a=document.activeElement;while(a&&a.shadowRoot)a=a.shadowRoot.activeElement;const f=a&&a.form;
return [document.characterSet,f&&f.getAttribute('accept-charset')||'',f?'form':'',document.querySelector('meta[charset],meta[http-equiv="content-type" i]')?'said':'']})()`

const siteWords = `[...document.querySelectorAll('a[href],h2,h3')].map(e=>(e.innerText||e.getAttribute('title')||'').trim()).filter(t=>t.length>(/[^\u0000-\u024f]/.test(t)?1:4)&&t.length<90).slice(0,500)`
