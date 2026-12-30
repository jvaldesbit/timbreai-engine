// Package charset reads text in the encoding a site sends it in, and writes words in the one a site expects them. Names are
// the ones of the standard of browsers (https://encoding.spec.whatwg.org), in lower case.
package charset

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding"
)

const (
	utf8Name = "utf-8"
	western  = "windows-1252" // what browsers take when nothing tells
)

// lookup gives nil for a label nobody knows, and for the old ones that browsers refuse to read.
func lookup(label string) (encoding.Encoding, string) {
	e, name := charset.Lookup(label)
	if name == "replacement" {
		return nil, ""
	}
	return e, name
}

// Text gives the text of an answer in UTF-8 and the encoding that the answer declares, which is empty when it declares none.
// cut tells that the answer goes on after what arrived. What is not text, and what is already in UTF-8, comes back as it is,
// only without its byte order mark.
//
// As browsers do, it believes the byte order mark first, then the header, and then the page itself: its meta or its XML
// declaration. A page in UTF-8 that says it is in another encoding is therefore read wrong, as people see it. JSON is the
// exception, also as in browsers: what is good UTF-8 stays so whatever its label says. When nothing tells, what reads as
// UTF-8 is UTF-8 and the rest is windows-1252.
func Text(contentType string, raw []byte, cut bool) (text []byte, declared string) {
	kind := kindOf(contentType, raw)
	if kind == other {
		return raw, ""
	}
	for _, b := range []struct{ mark, name string }{{"\xef\xbb\xbf", utf8Name}, {"\xfe\xff", "utf-16be"}, {"\xff\xfe", "utf-16le"}} {
		if rest, ok := bytes.CutPrefix(raw, []byte(b.mark)); ok {
			return decode(b.name, rest), b.name
		}
	}
	label := ""
	if m := inHeader.FindStringSubmatch(contentType); m != nil {
		_, label = lookup(m[1])
	}
	first := bytes.TrimLeft(raw, " \t\r\n")
	if !strings.HasPrefix(label, "utf-16") && !bytes.HasPrefix(first, []byte("<")) && binary(raw) {
		return raw, ""
	}
	if kind == data || len(first) > 0 && (first[0] == '{' || first[0] == '[') {
		// Neither control character can be in JSON: they are how other encodings write letters with the bytes of ASCII.
		if label != "" && label != utf8Name && valid(raw, cut) && !bytes.ContainsAny(raw, "\x00\x1b") {
			return raw, utf8Name
		}
		if label == "" && kind == data {
			return raw, ""
		}
	}
	if label == "" && kind == markup {
		label = inPage(raw)
	}
	switch {
	case label != "":
		return decode(label, raw), label
	case valid(raw, cut) || mostly(raw):
		return raw, ""
	}
	return decode(western, raw), ""
}

func decode(name string, raw []byte) []byte {
	e, _ := lookup(name)
	if name == utf8Name || e == nil {
		return raw
	}
	out, err := e.NewDecoder().Bytes(raw)
	if err != nil {
		return raw
	}
	return out
}

type kind int

const (
	other  kind = iota // not text, or a kind that is always in UTF-8
	plain              // only its header tells
	data               // JSON
	markup             // it can tell by itself
)

func kindOf(contentType string, raw []byte) kind {
	t, _, _ := strings.Cut(contentType, ";")
	t, _, _ = strings.Cut(strings.ToLower(strings.TrimSpace(t)), ",")
	switch {
	case t == "text/event-stream":
		return other
	case strings.HasSuffix(t, "/json") || strings.HasSuffix(t, "+json"):
		return data
	case strings.HasSuffix(t, "html") || strings.HasSuffix(t, "/xml") || strings.HasSuffix(t, "+xml"):
		return markup
	case t == "" && bytes.HasPrefix(bytes.TrimLeft(raw, " \t\r\n"), []byte("<")):
		return markup
	case t == "" || strings.HasPrefix(t, "text/") || strings.HasSuffix(t, "javascript"):
		return plain
	}
	return other
}

// binary tells a file from a text by its first bytes, for a server that calls everything text.
func binary(raw []byte) bool {
	return bytes.HasPrefix(raw, []byte("%PDF-")) || bytes.ContainsFunc(raw[:min(len(raw), 512)], func(r rune) bool {
		return r < ' ' && !strings.ContainsRune("\t\n\f\r\x1b", r)
	})
}

// whole leaves out a last letter that did not arrive complete.
func whole(raw []byte) []byte {
	for i := len(raw) - 1; i >= 0 && i >= len(raw)-utf8.UTFMax; i-- {
		if utf8.RuneStart(raw[i]) {
			if !utf8.FullRune(raw[i:]) {
				return raw[:i]
			}
			break
		}
	}
	return raw
}

func valid(raw []byte, cut bool) bool {
	if cut {
		raw = whole(raw)
	}
	return utf8.Valid(raw)
}

// mostly tells a page in UTF-8 with some broken letters, such as a text cut in half, from one in another encoding, where
// letters that also make sense in UTF-8 are rare.
func mostly(raw []byte) bool {
	good, bad := 0, 0
	for len(raw) > 0 {
		r, n := utf8.DecodeRune(raw)
		if r == utf8.RuneError && n == 1 {
			bad++
		} else if n > 1 {
			good++
		}
		raw = raw[n:]
	}
	return good > bad
}

var (
	inHeader = regexp.MustCompile(`(?i)[;,\s]charset\s*=\s*["']?([^"'\s;,]+)`)
	inMeta   = regexp.MustCompile(`(?i)charset\s*=\s*["']?([^"'\s;]+)`)
	inXML    = regexp.MustCompile(`^<\?xml\s[^>]*?encoding\s*=\s*["']([^"'>]+)["']`)
)

const (
	leastHead = 1 << 10 // what browsers look at before they begin
	mostHead  = 64 << 10
)

// inPage is the encoding that a page says it is in. Browsers begin again when they find it late, so all its head counts.
func inPage(raw []byte) string {
	z := html.NewTokenizer(bytes.NewReader(raw))
	for read := 0; read < mostHead; {
		next := z.Next()
		if next == html.ErrorToken {
			break
		}
		read += len(z.Raw())
		if next != html.StartTagToken && next != html.SelfClosingTagToken && next != html.EndTagToken {
			continue
		}
		t := z.Token()
		if read > leastHead && (t.Data == "body" || t.Data == "head" && next == html.EndTagToken) {
			break
		}
		if t.Data != "meta" || next == html.EndTagToken {
			continue
		}
		a := map[string]string{}
		for _, x := range t.Attr {
			if _, had := a[x.Key]; !had {
				a[x.Key] = x.Val
			}
		}
		label := a["charset"]
		if m := inMeta.FindStringSubmatch(a["content"]); label == "" && m != nil && strings.EqualFold(strings.TrimSpace(a["http-equiv"]), "content-type") {
			label = m[1]
		}
		if name := said(label); name != "" {
			return name
		}
	}
	if m := inXML.FindSubmatch(raw); m != nil {
		return said(string(m[1]))
	}
	return ""
}

// said is the encoding that a page means. One that could be read this far is not in UTF-16.
func said(label string) string {
	_, name := lookup(label)
	switch {
	case strings.HasPrefix(name, "utf-16"):
		return utf8Name
	case name == "x-user-defined":
		return western
	}
	return name
}

// Name is the usual name of an encoding in which words can be sent, or empty when there is none with that label.
func Name(label string) string {
	if _, name := lookup(label); !strings.HasPrefix(name, "utf-16") {
		return name
	}
	return ""
}

// Form is the encoding in which a form sends its words: the one it asks for, or the one of its page. It is empty for UTF-8.
func Form(accept, page string) string {
	name := Name(page)
	if labels := strings.Fields(accept); len(labels) > 0 {
		name = ""
		for _, l := range labels {
			if _, known := lookup(l); known != "" {
				name = Name(l)
				break
			}
		}
	}
	if name == utf8Name {
		return ""
	}
	return name
}

// Encode writes a text in an encoding, or in UTF-8 when label is empty. A letter that the encoding does not have goes as
// browsers send it: &#26085;.
func Encode(label, s string) string {
	e, name := lookup(label)
	if name = Name(name); name == "" || name == utf8Name {
		return s
	}
	out, err := e.NewEncoder().String(s)
	if err != nil {
		return s
	}
	return out
}

// Decode reads a text written in an encoding, or in UTF-8 when label is empty.
func Decode(label, s string) string { return string(decode(Name(label), []byte(s))) }

// Query is url.QueryEscape for a site that reads its addresses and its forms in an encoding.
func Query(label, s string) string { return url.QueryEscape(Encode(label, s)) }

// Path is url.PathEscape for a site that reads its addresses in an encoding.
func Path(label, s string) string { return url.PathEscape(Encode(label, s)) }
