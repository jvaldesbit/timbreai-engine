package browser

import (
	"context"
	"net"
	"net/http"
	"sync"
	"time"

	cdpbrowser "github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/chromedp"
)

// Visit opens a browser of its own for one site and learns how it searches.
func (l Learner) Visit(ctx context.Context, path, site string, words []string, more ...chromedp.ExecAllocatorOption) (out Outcome, err error) {
	err = l.open(ctx, path, more, func(l Learner) error {
		out, err = l.Learn(ctx, site, words)
		return err
	})
	return out, err
}

// Open opens a page in a browser of its own, which keeps nothing when it closes, and hands it over. It is for what a
// program does with the permission of a person; the engine itself signs in nowhere. The page closes when do returns, or
// after FormTime.
func (l Learner) Open(ctx context.Context, path, at string, do func(*Page) error, more ...chromedp.ExecAllocatorOption) error {
	return l.open(ctx, path, more, func(l Learner) error {
		p, shut, err := l.enter(ctx, at)
		if err != nil {
			return err
		}
		defer shut()
		return do(p)
	})
}

// open starts a browser and closes it at the end, so one site never shares a browser with another.
// Everything it opens goes through the proxy, loopback included.
func (l Learner) open(ctx context.Context, path string, more []chromedp.ExecAllocatorOption, do func(Learner) error) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	way := &http.Server{Handler: l.Proxy, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = way.Serve(ln) }()
	defer way.Close()

	who := l.Settings.Filled()
	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ProxyServer("http://"+ln.Addr().String()),
		chromedp.Flag("proxy-bypass-list", "<-loopback>"), chromedp.Flag("disable-quic", true),
		chromedp.Flag("force-webrtc-ip-handling-policy", "disable_non_proxied_udp"),
		chromedp.WindowSize(1280, 900), chromedp.Flag("lang", who.Locale()), chromedp.Flag("accept-lang", who.Locale()+","+who.Language))
	if path != "" {
		opts = append(opts, chromedp.ExecPath(path))
	}
	opts = append(opts, more...)
	name, known := names.Load(path)
	if !known {
		// The name a browser gives is only known once it runs: the first time, one is started to ask.
		agent, err := ownName(ctx, opts)
		if err != nil {
			return err
		}
		name, _ = names.LoadOrStore(path, agent)
	}
	// The name goes in at the start, for the whole browser: what is set on a page does not reach what a browser
	// asks for on its own, like the icon of a site.
	alloc, stop := chromedp.NewExecAllocator(ctx, append(opts, chromedp.UserAgent(name.(string)+" "+l.agent()))...)
	defer stop()
	root, shut := chromedp.NewContext(alloc)
	defer shut()
	if err := chromedp.Do(root); err != nil {
		return err
	}
	l.Browser = root
	return do(l)
}

// names keeps, for each browser by its path, how it names itself. Ours is added each time: it depends on the settings.
var names sync.Map

// ownName starts the browser only to learn how it names itself.
func ownName(ctx context.Context, opts []chromedp.ExecAllocatorOption) (string, error) {
	alloc, stop := chromedp.NewExecAllocator(ctx, opts...)
	defer stop()
	root, shut := chromedp.NewContext(alloc)
	defer shut()
	if err := chromedp.Do(root); err != nil {
		return "", err
	}
	res, err := chromedp.Call(root, cdpbrowser.GetVersion, cdp.Empty{})
	if err != nil {
		return "", err
	}
	return res.UserAgent, nil
}
