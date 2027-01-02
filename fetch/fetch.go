// Package fetch is the only way the scanner touches the network. URLs come from
// strangers, so it refuses non-public addresses at dial time (after DNS), which
// also covers redirects and DNS rebinding.
package fetch

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"

	"github.com/jvaldesbit/timbreai-engine/internal/charset"
)

// UserAgent is how a Client without a name of its own names itself to the sites. New copies it. An engine can have another:
// see spec.Settings. Put the name of your own program and a way to reach you.
var UserAgent = "timbreai-engine/0.1 (+https://github.com/jvaldesbit/timbreai-engine)"

// MaxBody is what a Client reads of an answer on its own, and MaxPage the most that a request can ask for with its Max.
const (
	MaxBody = 2 << 20
	MaxPage = 8 << 20
)

var ErrBlocked = errors.New("address is not public")

// Ranges that netip's own predicates do not cover.
var reserved = func() (out []netip.Prefix) {
	for _, s := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		// IPv6 forms that can embed or tunnel to an IPv4 address, plus documentation.
		"::/96", "64:ff9b::/96", "64:ff9b:1::/48", "2001::/32", "2001:db8::/32", "2002::/16", "fec0::/10",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return
}()

func Public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, p := range reserved {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

func control(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil || !Public(ap.Addr()) || (ap.Port() != 80 && ap.Port() != 443) {
		return ErrBlocked
	}
	return nil
}

type Response struct {
	URL    *url.URL // after redirects
	Status int
	Header http.Header
	// Body is what the site sent, in UTF-8 when it is text, whatever the encoding it came in. What is not text comes as it is.
	Body []byte
	// Raw is what the site sent, byte by byte. It is nil when Body is just that: Received gives the right one.
	Raw []byte
	// Charset is the encoding that the answer declares, such as shift_jis, or empty when it declares none.
	Charset   string
	Truncated bool // Max counts what arrives, so a Body that was read from another encoding can be longer
	Insecure  bool // some hop was not HTTPS
}

// Received is what the site sent, before reading its encoding.
func (r *Response) Received() []byte {
	if r.Raw != nil {
		return r.Raw
	}
	return r.Body
}

// Text gives in UTF-8 an answer that arrived by other means, and the encoding it declares: what a Client does with every
// answer. The encoding is the one of its byte order mark, of the header Content-Type or of the page itself, in that order,
// as in browsers. A Sender that is not a Client should use it.
func Text(contentType string, raw []byte) (text []byte, declared string) {
	return charset.Text(contentType, raw, false)
}

type Client struct {
	HTTP *http.Client
	// Max is how many bytes to read of any answer, whatever its Request asks for. When it is zero, the request tells, and
	// MaxBody is for the ones that do not.
	Max int
	// UserAgent is how it names itself to the sites. Without it, the variable UserAgent.
	UserAgent string
}

// Dialer only connects to public addresses, on the web's own ports.
func Dialer() *net.Dialer { return &net.Dialer{Timeout: 5 * time.Second, Control: control} }

// Request is a call exactly as a recipe describes it.
type Request struct {
	Method, URL string
	Headers     map[string]string
	Body        []byte
	// Max is how many bytes the answer may need, when they are more than MaxBody: a Client without a Max of its own reads up
	// to that, and never over MaxPage. A Sender that is not a Client can leave it aside.
	Max int
}

// Send performs a recipe's call. Cookies live in the jar the caller passes, for this call only.
func (c *Client) Send(ctx context.Context, r Request, jar http.CookieJar) (*Response, error) {
	hc := *c.HTTP
	hc.Jar = jar
	return (&Client{HTTP: &hc, Max: cmp.Or(c.Max, min(max(r.Max, MaxBody), MaxPage)), UserAgent: c.UserAgent}).do(ctx, r.Method, r.URL, r.Body, r.Headers, r.Method == http.MethodGet)
}

// Some public sites forget to send the intermediate certificate that browsers find on their own. Every
// certificate is still checked: these only complete the chain to an authority the system already trusts.
//
//go:embed intermediates.pem
var intermediates []byte

func authorities() *x509.CertPool {
	pool, err := x509.SystemCertPool()
	if err != nil {
		return nil // the system's own check, without the extra ones
	}
	pool.AppendCertsFromPEM(intermediates)
	return pool
}

func New() *Client {
	d := Dialer()
	return &Client{UserAgent: UserAgent, HTTP: &http.Client{
		Timeout: 12 * time.Second,
		Transport: &http.Transport{ // no Proxy: a proxy would bypass control
			TLSClientConfig: &tls.Config{RootCAs: authorities(), MinVersion: tls.VersionTLS12},
			DialContext:     d.DialContext, TLSHandshakeTimeout: 5 * time.Second,
			ResponseHeaderTimeout: 10 * time.Second, MaxIdleConnsPerHost: 4,
			IdleConnTimeout: 15 * time.Second, ForceAttemptHTTP2: true,
		},
	}}
}

func (c *Client) Get(ctx context.Context, u string) (*Response, error) {
	return c.do(ctx, http.MethodGet, u, nil, nil, true)
}

// PostJSON never follows redirects.
func (c *Client) PostJSON(ctx context.Context, u string, body []byte, headers map[string]string) (*Response, error) {
	return c.do(ctx, http.MethodPost, u, body, headers, false)
}

func (c *Client) do(ctx context.Context, method, raw string, body []byte, headers map[string]string, follow bool) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, raw, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if req.URL.Scheme != "https" && req.URL.Scheme != "http" {
		return nil, fmt.Errorf("scheme not allowed: %q", req.URL.Scheme)
	}
	req.Header.Set("User-Agent", cmp.Or(c.UserAgent, UserAgent))
	req.Header.Set("Accept", "*/*")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	insecure := req.URL.Scheme != "https"
	hc := *c.HTTP
	hc.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if !follow {
			return http.ErrUseLastResponse
		}
		if len(via) >= 6 {
			return errors.New("too many redirects")
		}
		if r.URL.Scheme != "https" {
			insecure = true
		}
		return nil
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	limit := cmp.Or(c.Max, MaxBody)
	b, err := io.ReadAll(io.LimitReader(res.Body, int64(limit)+1))
	// An event stream may stay open after its first message: keep what arrived.
	if err != nil && len(b) == 0 {
		return nil, err
	}
	out := &Response{URL: res.Request.URL, Status: res.StatusCode, Header: res.Header, Insecure: insecure}
	if len(b) > limit {
		b, out.Truncated = b[:limit], true
	}
	out.Body = b
	if res.Header.Get("Content-Encoding") != "" { // still packed, because the caller asked for it so
		return out, nil
	}
	if out.Body, out.Charset = charset.Text(res.Header.Get("Content-Type"), b, err != nil || out.Truncated); !bytes.Equal(out.Body, b) {
		out.Raw = b
	}
	return out, nil
}
