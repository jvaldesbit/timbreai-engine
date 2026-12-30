package fetch

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/internal/charset"
)

func TestAnswersComeInUTF8(t *testing.T) {
	const page = "<title>靴下</title><p>メンズ"
	var header string
	var body []byte
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header()["Content-Type"] = []string{header}
		_, _ = w.Write(body)
	}))
	defer s.Close()
	c := Client{HTTP: s.Client()}
	get := func(as string, raw []byte) *Response {
		t.Helper()
		header, body = as, raw
		res, err := c.Get(t.Context(), s.URL)
		if err != nil {
			t.Fatal(err)
		}
		if c.Max == 0 && !bytes.Equal(res.Received(), raw) {
			t.Errorf("%s: what arrived was lost: %q", as, res.Received())
		}
		return res
	}
	legacy := []byte(charset.Encode("shift_jis", page))
	if res := get("text/html; charset=Shift_JIS", legacy); string(res.Body) != page || res.Charset != "shift_jis" || res.Raw == nil {
		t.Errorf("%q %s", res.Body, res.Charset)
	}
	if res := get("text/html; charset=utf-8", []byte(page)); string(res.Body) != page || res.Charset != "utf-8" || res.Raw != nil {
		t.Errorf("%q %s", res.Body, res.Charset)
	}
	picture := []byte("\x89PNG\r\n\x1a\n\x00\xe9")
	if res := get("image/png", picture); !bytes.Equal(res.Body, picture) || res.Charset != "" || res.Raw != nil {
		t.Errorf("a picture became %q", res.Body)
	}

	// The limit is of what arrives: these 40 bytes are 80 once they are read.
	c.Max = 40
	many := []byte(charset.Encode("windows-1251", strings.Repeat("я", 40)))
	if res := get("text/plain; charset=windows-1251", many); res.Truncated || string(res.Body) != strings.Repeat("я", 40) {
		t.Errorf("%v %q", res.Truncated, res.Body)
	}
	if res := get("text/plain; charset=windows-1251", append(many, many...)); !res.Truncated || len(res.Received()) != 40 || string(res.Body) != strings.Repeat("я", 40) {
		t.Errorf("%v %q", res.Truncated, res.Body)
	}
	if res := get("text/html", []byte(strings.Repeat("x", 39)+"é")); !res.Truncated || string(res.Body) != strings.Repeat("x", 39)+"\xc3" {
		t.Errorf("a letter cut in half changed the page: %q", res.Body)
	}
}

func TestWhatIsStillPackedIsNotText(t *testing.T) {
	var packed bytes.Buffer
	z := gzip.NewWriter(&packed)
	_, _ = z.Write([]byte("<p>caf\xe9"))
	_ = z.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(packed.Bytes())
	}))
	defer s.Close()
	c := Client{HTTP: s.Client()}
	if res, err := c.Get(t.Context(), s.URL); err != nil || string(res.Body) != "<p>café" {
		t.Error(res, err)
	}
	asked := Request{Method: http.MethodGet, URL: s.URL, Headers: map[string]string{"Accept-Encoding": "gzip"}}
	if res, err := c.Send(t.Context(), asked, nil); err != nil || !bytes.Equal(res.Body, packed.Bytes()) {
		t.Error(res, err)
	}
}
