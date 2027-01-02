package browser

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	formOpen   = 14 * time.Second // for the page to show its forms
	formAnswer = 20 * time.Second // for the site to say something after the button
	FormTime   = 55 * time.Second // all of it
)

var ErrUnreachable = errors.New("the page did not open")

// ReadForms opens a page and describes its forms. It types nothing.
func (l Learner) ReadForms(ctx context.Context, path, at string, more ...chromedp.ExecAllocatorOption) (list []spec.PageForm, err error) {
	err = l.open(ctx, path, more, func(l Learner) error {
		v, shut, err := l.enter(ctx, at)
		if err != nil {
			return err
		}
		defer shut()
		list, err = v.forms(func(l []spec.PageForm) bool { return len(l) > 0 })
		return err
	})
	return list, err
}

// SendForm fills one form and presses its button once. The error means the button was never pressed.
func (l Learner) SendForm(ctx context.Context, path string, f spec.SiteForm, fills []spec.Fill, more ...chromedp.ExecAllocatorOption) (res spec.FormResult, err error) {
	err = l.open(ctx, path, more, func(l Learner) error {
		v, shut, err := l.enter(ctx, f.Page)
		if err != nil {
			return err
		}
		defer shut()
		res, err = v.send(f, fills)
		return err
	})
	return res, err
}

type post struct {
	status int64
	failed bool
}

// Page is one page open in a browser, for a program that does something of its own in it: see Learner.Open.
type Page struct {
	tab   context.Context
	words *spec.Vocabulary

	mu      sync.Mutex
	home    int64 // how the site answered the visit
	pressed bool
	posts   map[network.RequestID]*post
	alert   string // what a dialog said
}

// enter opens a page. What goes along is done in its tab before the visit.
func (l Learner) enter(ctx context.Context, at string, along ...func(tab context.Context) error) (*Page, func(), error) {
	l.Proxy.open.Add(1)
	life, stop := context.WithTimeout(l.Browser, cmp.Or(l.life, FormTime))
	tab, shut := chromedp.NewContext(life, chromedp.WithNewBrowserContext(), chromedp.WithNewWindow(true))
	unhook := context.AfterFunc(ctx, stop)
	leave := func() { unhook(); shut(); stop(); l.Proxy.open.Add(-1) }
	v := &Page{tab: tab, words: l.words(), posts: map[network.RequestID]*post{}}
	err := chromedp.Listen(tab, v.on)
	if err == nil {
		_, err = chromedp.Call(tab, network.Enable, network.EnableParams{})
	}
	if err == nil {
		_, err = chromedp.Call(tab, page.Enable, page.EnableParams{})
	}
	for _, do := range along {
		if err == nil {
			err = do(tab)
		}
	}
	if err == nil {
		err = identify(tab, l.agent())
	}
	if err == nil {
		res, failed := chromedp.Call(tab, page.Navigate, page.NavigateParams{URL: at})
		if err = failed; err == nil && !opened(res.ErrorText) {
			err = fmt.Errorf("%w: %s", ErrUnreachable, res.ErrorText)
		}
	}
	if err != nil {
		leave()
		return nil, nil, err
	}
	return v, leave, nil
}

// Tab is the context for chromedp. It ends with the page.
func (v *Page) Tab() context.Context { return v.tab }

// Refused is ErrRefused when the site answered the visit with a no. A site that says no is left alone.
func (v *Page) Refused() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return refused(v.home)
}

// Follow starts to watch what the page sends. Call it right before pressing a button; Sent tells how it went.
func (v *Page) Follow() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.pressed = true
}

// Press clicks what has exactly that text. It is false when there is nothing like it, or it is already chosen.
func (v *Page) Press(text string) (bool, error) {
	arg, err := json.Marshal(text)
	if err != nil {
		return false, err
	}
	return chromedp.Run(v.tab, chromedp.Evaluate[bool](pressText+"("+string(arg)+")"))
}

func (v *Page) on(ev any) {
	v.mu.Lock()
	defer v.mu.Unlock()
	switch e := ev.(type) {
	case *page.EventJavascriptDialogOpening: // a page stops until somebody answers
		if v.pressed && v.alert == "" {
			v.alert = e.Message
		}
		go func() {
			_, _ = chromedp.Call(v.tab, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: true})
		}()
	case *network.EventRequestWillBeSent:
		if old := v.posts[e.RequestID]; old != nil && e.RedirectResponse != nil { // "thank you" pages come this way
			return
		}
		if v.pressed && !tracker.MatchString(e.Request.URL) && e.Request.Method != "OPTIONS" &&
			(e.Request.Method != "GET" || e.Type == network.ResourceTypeDocument) {
			v.posts[e.RequestID] = &post{}
		}
	case *network.EventResponseReceived:
		if v.home == 0 && e.Type == network.ResourceTypeDocument {
			v.home = e.Response.Status
		}
		if p := v.posts[e.RequestID]; p != nil {
			p.status = e.Response.Status
		}
	case *network.EventLoadingFailed:
		if p := v.posts[e.RequestID]; p != nil {
			p.failed = p.status == 0
		}
	}
}

// forms waits until the page shows what we came for; pages build themselves.
func (v *Page) forms(ready func([]spec.PageForm) bool) ([]spec.PageForm, error) {
	list := []spec.PageForm{}
	for end := time.Now().Add(formOpen); time.Now().Before(end); {
		if err := chromedp.Do(v.tab, chromedp.Sleep(500*time.Millisecond)); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrUnreachable, err)
		}
		if err := v.Refused(); err != nil {
			return nil, err
		}
		now, err := chromedp.Run(v.tab, chromedp.Evaluate[[]spec.PageForm](readForms))
		if err != nil { // the page is moving
			continue
		}
		loaded, _ := chromedp.Run(v.tab, chromedp.Evaluate[bool](`document.readyState==='complete'`))
		// Scripts often add captchas and fields late: what is read must be the same twice.
		if loaded && ready(now) && same(list, now) {
			return now, nil
		}
		list = now
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.home == 0 {
		return nil, ErrUnreachable
	}
	if v.home >= 400 {
		return nil, fmt.Errorf("%w: HTTP %d", ErrUnreachable, v.home)
	}
	return list, nil
}

func same(a, b []spec.PageForm) bool {
	return slices.EqualFunc(a, b, func(x, y spec.PageForm) bool {
		return x.Index == y.Index && x.Captcha == y.Captcha && x.Fingerprint() == y.Fingerprint()
	})
}

func notSent(reason, message string) spec.FormResult {
	return spec.FormResult{Status: spec.SubmissionNotSent, Reason: reason, Message: spec.Truncate(spec.CleanLine(message), 300)}
}

func (v *Page) send(f spec.SiteForm, fills []spec.Fill) (spec.FormResult, error) {
	none := spec.FormResult{}
	is := func(p spec.PageForm) bool { return p.Index == f.Index && p.Fingerprint() == f.Fingerprint }
	list, err := v.forms(func(l []spec.PageForm) bool { return slices.ContainsFunc(l, is) })
	if err != nil {
		return none, err
	}
	i := slices.IndexFunc(list, is)
	if i < 0 || !samePlace(list[i].Page, f.Page) {
		return notSent(spec.ReasonChanged, ""), nil
	}
	if list[i].Captcha {
		return notSent(spec.ReasonChanged, "captcha"), nil
	}
	arg, err := json.Marshal(map[string]any{"index": f.Index, "fills": fills})
	if err != nil {
		return none, err
	}
	bad, err := chromedp.Run(v.tab, chromedp.Evaluate[string]("("+fillForm+")("+string(arg)+")"))
	if err != nil {
		return none, err
	}
	if bad != "" {
		return notSent(spec.ReasonRejected, bad), nil
	}
	if err := chromedp.Do(v.tab, chromedp.Sleep(700*time.Millisecond)); err != nil {
		return none, err
	}
	before, err := chromedp.Run(v.tab, chromedp.Evaluate[[]string](LinesScript))
	if err != nil {
		return none, err
	}
	v.Follow()
	// From here on nothing is an error: it may have left.
	pressed, err := chromedp.Run(v.tab, chromedp.Evaluate[string](fmt.Sprintf("(%s)(%d)", pressButton, f.Index)))
	if err == nil && pressed != "ok" {
		return notSent(spec.ReasonRejected, pressed), nil
	}
	return v.outcome(f, before), nil
}

func samePlace(a, b string) bool {
	x, err1 := url.Parse(a)
	y, err2 := url.Parse(b)
	return err1 == nil && err2 == nil && x.Host == y.Host
}

// Complains tells whether a text sounds like the site did not take what it was given, in any of the languages that come
// with the engine.
func Complains(text string) bool { return spec.DefaultVocabulary().Complains(text) }

// Complains is the function Complains with the words of the engine of this page.
func (v *Page) Complains(text string) bool { return v.words.Complains(text) }

// outcome waits for the site to answer and reads it. Only a clear sign counts as sent.
func (v *Page) outcome(f spec.SiteForm, before []string) spec.FormResult {
	start := time.Now()
	fresh := ""
	gone := false
	for time.Since(start) < formAnswer {
		time.Sleep(500 * time.Millisecond)
		if v.tab.Err() != nil {
			break
		}
		if after, err := chromedp.Run(v.tab, chromedp.Evaluate[[]string](LinesScript)); err == nil {
			fresh = v.News(before, after)
		}
		if g, err := chromedp.Run(v.tab, chromedp.Evaluate[bool](fmt.Sprintf("(%s)(%d)", formGone, f.Index))); err == nil {
			gone = g
		}
		left, busy, status := v.Sent()
		said := v.said(fresh)
		quiet := time.Since(start) > 3*time.Second
		if !busy && (left && (v.words.Thanks(said) || status >= 400) || v.Complains(said) && quiet || left && gone && quiet || !left && time.Since(start) > 8*time.Second) {
			break
		}
	}
	left, busy, status := v.Sent()
	said := v.said(fresh)
	res := spec.FormResult{Status: spec.SubmissionUncertain, Message: spec.Truncate(spec.CleanLine(said), 300)}
	good := left && !busy && status >= 200 && status < 400
	switch {
	case !left:
		res.Status, res.Reason = spec.SubmissionNotSent, spec.ReasonNoRequest
		if said != "" {
			res.Reason = spec.ReasonRejected
		}
	case good && v.words.Thanks(said) && !v.Complains(said), good && gone && !v.Complains(said):
		res.Status = spec.SubmissionSent
	case !busy && status >= 400 && status < 500 && status != 408:
		res.Status, res.Reason = spec.SubmissionNotSent, spec.ReasonRejected
	}
	return res
}

func (v *Page) said(fresh string) string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return strings.TrimSpace(v.alert + " " + fresh)
}

// Sent tells, of what the page did since Follow, whether something went out, whether an answer is still missing, and the worst answer.
func (v *Page) Sent() (left, busy bool, status int64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, p := range v.posts {
		left = true
		busy = busy || p.status == 0 && !p.failed
		if p.failed {
			status = max(status, 599) // it may have arrived before breaking
		}
		status = max(status, p.status)
	}
	return left, busy, status
}

// News is the text that was not on the page before.
func News(before, after []string) string { return news(spec.DefaultVocabulary(), before, after) }

// News is the function News with the words of the engine of this page.
func (v *Page) News(before, after []string) string { return news(v.words, before, after) }

func news(v *spec.Vocabulary, before, after []string) string {
	old := map[string]bool{}
	for _, l := range before {
		old[l] = true
	}
	out := []string{}
	for _, l := range after {
		if !old[l] {
			out = append(out, l)
		}
	}
	// A new page brings its whole menu: what matters is what it says about the message.
	if len(out) > 12 {
		for i, l := range out {
			if v.Thanks(l) || v.Complains(l) {
				return strings.Join(out[i:min(i+3, len(out))], " ")
			}
		}
		return ""
	}
	return strings.Join(out, " ")
}

const controls = `const parts=f=>[...Object.getOwnPropertyDescriptor(HTMLFormElement.prototype,'elements').get.call(f)].filter(e=>/^(INPUT|SELECT|TEXTAREA)$/.test(e.tagName));
const shown=e=>{const near=e.closest('label')||(e.id&&document.querySelector('label[for="'+CSS.escape(e.id)+'"]'));const s=getComputedStyle(e);
if(s.display==='none'&&!near)return false;const ok=x=>{if(!x)return false;const b=x.getBoundingClientRect(),c=getComputedStyle(x);return b.width>4&&b.height>4&&c.visibility!=='hidden'&&b.right>0&&b.bottom+scrollY>0};
if(ok(e)&&+s.opacity>0)return true;return /^(checkbox|radio)$/.test(e.type)&&ok(near)};
const words=e=>(e&&(e.innerText||e.textContent)||'').replace(/\s+/g,' ').trim();`

const readForms = `(()=>{` + controls + `
const label=e=>{const by=(e.getAttribute('aria-labelledby')||'').split(/\s+/).filter(Boolean).map(i=>words(document.getElementById(i))).join(' ');
let own='';const l=(e.labels&&e.labels[0]);if(l){const c=l.cloneNode(true);c.querySelectorAll('select,textarea,option,script,style').forEach(x=>x.remove());own=c.textContent.replace(/\s+/g,' ').trim()}
return (own||by||e.getAttribute('aria-label')||e.placeholder||e.title||(e.tagName==='SELECT'&&e.options[0]&&!e.options[0].value?words(e.options[0]):'')||'').slice(0,300)};
const forms=[...document.forms];
return forms.map((f,index)=>{const own=parts(f);
const button=[...f.querySelectorAll('button,input[type=submit],input[type=image]')].find(b=>(b.getAttribute('type')||'submit')!=='button'&&b.type!=='reset');
let h='',at=f;for(let i=0;i<4&&at&&!h;i++){const t=[...at.querySelectorAll('h1,h2,h3,h4,legend')].find(x=>words(x));h=words(t);at=at.parentElement}
const near=/recaptcha|hcaptcha|turnstile|captcha/i;
const captcha=!!f.querySelector('.g-recaptcha,.h-captcha,.cf-turnstile,[name*=captcha i],[name*=turnstile i],[id*=captcha i],[class*=captcha i],iframe[src*=captcha i],iframe[src*="challenges.cloudflare.com"]')||[...document.scripts].some(s=>near.test(s.src));
return {page:location.href.split('#')[0],index,heading:h.slice(0,200),submit:(words(button)||(button&&(button.value||button.getAttribute('aria-label')))||'').slice(0,120),captcha,seen:f.getBoundingClientRect().height>0,
controls:own.slice(0,120).map(e=>({tag:e.tagName.toLowerCase(),type:e.tagName==='INPUT'?e.type:'',name:(e.getAttribute('name')||'').slice(0,200),id:(e.id||'').slice(0,200),label:label(e),
value:/^(checkbox|radio)$/.test(e.type)?String(e.value).slice(0,200):'',autocomplete:e.getAttribute('autocomplete')||'',required:(e.required||e.getAttribute('aria-required')==='true'||/\*\s*$/.test(label(e)))&&!e.disabled,visible:shown(e)&&!e.disabled&&!e.readOnly,
options:e.tagName==='SELECT'?[...e.options].filter(o=>o.value&&!o.disabled).slice(0,150).map(o=>({value:o.value.slice(0,300),label:words(o).slice(0,120)||o.value.slice(0,120)})):[]}))}}).filter(f=>f.seen)})()`

// fillForm returns what the page did not accept, or nothing.
const fillForm = `(a=>{` + controls + `
const f=document.forms[a.index],own=parts(f);
const put=(e,v)=>{const p=e.tagName==='SELECT'?HTMLSelectElement:e.tagName==='TEXTAREA'?HTMLTextAreaElement:HTMLInputElement;Object.getOwnPropertyDescriptor(p.prototype,'value').set.call(e,v)};
for(const x of a.fills){const e=own[x.control];if(!e)return 'missing field';e.focus();
if(x.check){if(!e.checked)e.click();if(!e.checked)return 'a box could not be ticked';continue}
put(e,x.value);for(const t of ['input','change'])e.dispatchEvent(new Event(t,{bubbles:true}));e.blur();
if(e.tagName==='SELECT'&&e.value!==x.value)return 'an option is no longer there';if(!e.value)return 'a field did not keep its value'}
if(!f.noValidate)for(const e of own)if(e.willValidate&&!e.checkValidity()){const l=e.labels&&e.labels[0];return ((l?words(l):e.name)+': '+e.validationMessage).slice(0,250)}
return ''})`

// LinesScript is the text a person sees on a page, line by line: a JavaScript expression that gives a list.
const LinesScript = `(document.body?document.body.innerText:'').slice(0,200000).split('\n').map(s=>s.trim()).filter(Boolean).slice(0,3000)`

// The answer must come to this tab: one that opens another would leave us blind.
const pressButton = `(i=>{const f=document.forms[i];f.setAttribute('target','_self');
const b=[...f.querySelectorAll('button,input[type=submit],input[type=image]')].find(b=>(b.getAttribute('type')||'submit')!=='button'&&b.type!=='reset');
if(b){b.removeAttribute('formtarget');if(b.disabled)return 'The button stayed off.';setTimeout(()=>b.click(),0)}else setTimeout(()=>f.requestSubmit(),0);return 'ok'})`

// formGone: the form left the page, or emptied itself, as pages do once they have the message.
const formGone = `(i=>{` + controls + `const f=document.forms[i];if(!f||!f.getBoundingClientRect().height)return true;
const t=parts(f).filter(e=>shown(e)&&(e.tagName==='TEXTAREA'||e.tagName==='INPUT'&&!/^(checkbox|radio|submit|button|hidden|range|color)$/.test(e.type)));return t.length>0&&t.every(e=>!e.value)})`
