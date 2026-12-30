package browser

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/jvaldesbit/timbreai-engine/spec"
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

	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ProxyServer("http://"+ln.Addr().String()),
		chromedp.Flag("proxy-bypass-list", "<-loopback>"), chromedp.Flag("disable-quic", true),
		chromedp.Flag("force-webrtc-ip-handling-policy", "disable_non_proxied_udp"),
		chromedp.WindowSize(1280, 900), chromedp.Flag("lang", spec.Language+"-"+spec.Country))
	if path != "" {
		opts = append(opts, chromedp.ExecPath(path))
	}
	alloc, stop := chromedp.NewExecAllocator(ctx, append(opts, more...)...)
	defer stop()
	root, shut := chromedp.NewContext(alloc)
	defer shut()
	if err := chromedp.Do(root); err != nil {
		return err
	}
	l.Browser = root
	return do(l)
}
