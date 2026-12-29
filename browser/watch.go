package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	mostPresses  = 10
	mostAnswers  = 12
	mostAnswer   = 1 << 20
	firstAnswer  = 9 * time.Second
	pressAnswer  = 4 * time.Second
	openAttempts = 3 // some pages ask too soon, with half an address, and only opening them again helps
)

// pressText presses what has exactly that text, unless it is already chosen. Dots and spaces do not count.
const pressText = `(want=>{const plain=s=>(s||'').toLowerCase().replace(/[.\s]+/g,'').replace(/^0+/,'');
const e=[...document.querySelectorAll('button,a,li,div,span,[role=tab]')].filter(e=>plain(e.innerText)===plain(want)).pop();
if(!e||e.closest('[class*="--selected"],[aria-selected=true]'))return false;e.click();return true})`

// Watch opens a public page as any visitor and returns what it received. It types nothing and signs in nowhere.
func (l Learner) Watch(ctx context.Context, path string, job spec.PageWatch, more ...chromedp.ExecAllocatorOption) ([]spec.PageAnswer, error) {
	if u, err := url.Parse(job.Answers); err != nil || u.Scheme != "https" || u.Host == "" || len(job.Press) > mostPresses || len(job.Until) > 100 {
		return nil, errors.New("that page cannot be watched")
	}
	out := []spec.PageAnswer{}
	err := l.open(ctx, path, more, func(l Learner) error {
		v, shut, err := l.enter(ctx, job.Page)
		if err != nil {
			return err
		}
		defer shut()
		var mu sync.Mutex
		open := map[network.RequestID]string{}
		got := make(chan spec.PageAnswer, 32)
		nothing := make(chan struct{}, 1)
		err = chromedp.Listen(v.tab, func(ev any) {
			mu.Lock()
			defer mu.Unlock()
			switch e := ev.(type) {
			case *network.EventResponseReceived:
				if e.Response.Status == 200 && strings.HasPrefix(e.Response.URL, job.Answers) {
					open[e.RequestID] = e.Response.URL
				}
				// A page that tells when it is done also tells, this way, that there is nothing to show.
				if s := e.Response.Status; job.Until != "" && (s == 400 || s == 404 || s == 422) && strings.HasPrefix(e.Response.URL, job.Answers) {
					select {
					case nothing <- struct{}{}:
					default:
					}
				}
			case *network.EventLoadingFinished:
				at := open[e.RequestID]
				if at == "" {
					return
				}
				delete(open, e.RequestID)
				go func() { // an answer is lost once the page moves on, so it is read right away
					res, err := chromedp.Call(v.tab, network.GetResponseBody, network.GetResponseBodyParams{RequestID: e.RequestID})
					if err != nil || len(res.Body) == 0 || len(res.Body) > mostAnswer {
						return
					}
					select {
					case got <- spec.PageAnswer{URL: at, Body: string(res.Body)}:
					default:
					}
				}()
			}
		})
		if err != nil {
			return err
		}
		none := false
		wait := func(most time.Duration) bool {
			select {
			case x := <-got:
				out = append(out, x)
				return true
			case <-nothing:
				none = true
			case <-time.After(most):
			case <-v.tab.Done():
			}
			return false
		}
		for try := 0; ; try++ {
			answered := wait(firstAnswer)
			v.mu.Lock()
			home := v.home
			v.mu.Unlock()
			if home == 401 || home == 403 || home == 429 {
				out = nil // a site that says no is left alone, whatever its page still sends
				return fmt.Errorf("%w: HTTP %d", ErrRefused, home)
			}
			if none {
				return nil
			}
			if answered {
				break
			}
			switch {
			case v.tab.Err() != nil || try == openAttempts-1:
				return ErrUnreachable
			}
			if _, err := chromedp.Call(v.tab, page.Reload, page.ReloadParams{}); err != nil {
				return ErrUnreachable
			}
		}
		for !none && !strings.Contains(out[len(out)-1].Body, job.Until) && len(out) < mostAnswers && wait(firstAnswer) {
		}
		for _, text := range job.Press {
			arg, err := json.Marshal(text)
			if err != nil {
				return err
			}
			pressed, err := chromedp.Run(v.tab, chromedp.Evaluate[bool](pressText+"("+string(arg)+")"))
			if err != nil {
				return ErrUnreachable
			}
			if pressed {
				wait(pressAnswer)
			}
		}
		return nil
	})
	if len(out) > 0 {
		return out, nil // what was already read is good
	}
	return nil, err
}

// Watch asks the browser service.
func (e *Engine) Watch(ctx context.Context, job spec.PageWatch) ([]spec.PageAnswer, error) {
	var out []spec.PageAnswer
	err := e.ask(ctx, "/watch", job, &out)
	return out, err
}
