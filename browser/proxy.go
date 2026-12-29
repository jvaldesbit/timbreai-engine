package browser

import (
	"context"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/jvaldesbit/timbreai-engine/fetch"
)

// Proxy is the browser's only way out. Pages come from strangers, so every connection they open goes
// through the same dialer as the scanner: public addresses only. It answers only while a page is open.
type Proxy struct {
	Dial func(ctx context.Context, network, address string) (net.Conn, error)
	open atomic.Int32
}

func NewProxy() *Proxy { return &Proxy{Dial: fetch.Dialer().DialContext} }

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if p.open.Load() == 0 {
		http.Error(w, "no page is open", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodConnect { // plain HTTP: nothing we need travels without TLS
		http.Error(w, "https only", http.StatusForbidden)
		return
	}
	out, err := p.Dial(r.Context(), "tcp", r.Host)
	if err != nil {
		http.Error(w, "unreachable", http.StatusBadGateway)
		return
	}
	defer out.Close()
	h, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "unsupported", http.StatusInternalServerError)
		return
	}
	in, buf, err := h.Hijack()
	if err != nil {
		return
	}
	defer in.Close()
	end := time.Now().Add(2 * LearnTimeout) // no tunnel outlives the page that opened it
	_ = in.SetDeadline(end)
	_ = out.SetDeadline(end)
	if _, err := io.WriteString(in, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	go func() {
		_, _ = io.Copy(out, buf)
		if t, ok := out.(*net.TCPConn); ok {
			_ = t.CloseWrite()
		}
	}()
	_, _ = io.Copy(in, out)
}
