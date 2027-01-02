package mapping

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	pageKey  = "SWSCAAAABBBBCCCCDDDDEEEE12"
	otherKey = "SWSCZZZZYYYYXXXXWWWWVVVV34"
)

// keyRead reads a page and then asks the public API of the same site with the value that the page prints.
func keyRead() spec.Read {
	return spec.Read{
		Request: spec.DefinitionRequest{URL: "https://a.co/page", Format: "lines"},
		Also: []spec.DefinitionDetail{{As: "api", Request: spec.DefinitionRequest{URL: "https://a.co/api", Body: map[string]any{"q": "x"},
			Header: &spec.DefinitionHeader{Name: "sw-access-key", From: "root", Like: "SWSC[A-Z0-9_-]{22}"}}}},
		Each: []string{"api.rows as x"}, Fields: map[string]string{"id": "x.id"},
	}
}

func TestWhatAHeaderFromAPageCanBe(t *testing.T) {
	lang := dialectOf(spec.Settings{})
	shape := spec.ReadShape{Fields: []string{"id"}, Given: []string{"query"}}
	head := func(f func(*spec.DefinitionHeader)) func(*spec.Read) {
		return func(r *spec.Read) { f(r.Also[0].Request.Header) }
	}
	named := func(s string) func(*spec.Read) { return head(func(h *spec.DefinitionHeader) { h.Name = s }) }
	like := func(s string) func(*spec.Read) { return head(func(h *spec.DefinitionHeader) { h.Like = s }) }
	from := func(s string) func(*spec.Read) { return head(func(h *spec.DefinitionHeader) { h.From = s }) }
	for name, c := range map[string]struct {
		change func(*spec.Read)
		ok     bool
	}{
		"as it is": {func(*spec.Read) {}, true},
		"from a page of also": {func(r *spec.Read) {
			r.Also = append([]spec.DefinitionDetail{{As: "second", Request: r.Request}}, r.Also...)
			r.Also[1].Request.Header.From = "second"
		}, true},
		"authorization":            {named("authorization"), false},
		"Authorization":            {named("Authorization"), false},
		"proxy-authorization":      {named("proxy-authorization"), false},
		"cookie":                   {named("Cookie"), false},
		"host":                     {named("Host"), false},
		"x-forwarded-for":          {named("X-Forwarded-For"), false},
		"forwarded":                {named("Forwarded"), false},
		"x-real-ip":                {named("X-Real-IP"), false},
		"user-agent":               {named("User-Agent"), false},
		"the token of a person":    {named("sw-context-token"), false},
		"another way to write it":  {named("SW-Access-Key"), false},
		"two headers in one":       {named("sw-access-key\r\nCookie"), false},
		"no name":                  {named(""), false},
		"from what was asked":      {from("query"), false},
		"from today":               {from("today"), false},
		"from itself":              {from("api"), false},
		"from nothing":             {from(""), false},
		"anything":                 {like(".+"), false},
		"two fixed letters":        {like("SW.+"), false},
		"no pattern":               {like(""), false},
		"it is not a pattern":      {like("SWSC("), false},
		"it closes the group":      {like("SWSC)|(.+"), false},
		"too long":                 {like("SWSC" + strings.Repeat("A", 100)), false},
		"another host":             {func(r *spec.Read) { r.Also[0].Request.URL = "https://b.co/api" }, false},
		"another part of the site": {func(r *spec.Read) { r.Also[0].Request.URL = "https://api.a.co/api" }, false},
		"the page of another part": {func(r *spec.Read) { r.Request.URL = "https://www.a.co/page" }, false},
		"without a body":           {func(r *spec.Read) { r.Also[0].Request.Body = nil }, false},
		"from data":                {func(r *spec.Read) { r.Request.Format = "json" }, false},
		"from a page with a body":  {func(r *spec.Read) { r.Request.Body = map[string]any{"q": "{query}"} }, false},
		"from a page in a browser": {func(r *spec.Read) {
			r.Request.Format, r.Request.Watch = "", &spec.DefinitionBrowse{Answers: "https://a.co/x"}
		}, false},
		"in the first request": {func(r *spec.Read) {
			r.Request = r.Also[0].Request
			r.Also = nil
			r.Each = []string{"[root] as x"}
		}, false},
		"once for each row": {func(r *spec.Read) {
			r.Detail, r.Also, r.Each = &r.Also[0], nil, []string{"[root] as x"}
		}, false},
	} {
		r := keyRead()
		c.change(&r)
		if _, err := lang.compileRead("a.co", r, shape, anybody); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := CheckOwnRequest("a.co", keyRead().Also[0].Request); err == nil {
		t.Error("a request inside an account took a header from a page")
	}
	r := keyRead()
	r.Request.Format = ""
	if _, err := lang.compileRead("a.co", r, shape, person); err == nil {
		t.Error("a read inside an account took a header from a page")
	}
}

func TestTheValueOfAHeaderComesFromThePageAlone(t *testing.T) {
	lang := dialectOf(spec.Settings{})
	for name, c := range map[string]struct {
		page, query, sent string
	}{
		"in a script":             {`<script>window.accessKey = '` + pageKey + `';</script>`, "shirt", pageKey},
		"twice the same":          {`<a data-k="` + pageKey + `"></a><script>k("` + pageKey + `")</script>`, "shirt", pageKey},
		"none":                    {`<script>window.accessKey = '';</script>`, "shirt", ""},
		"two of them":             {pageKey + " " + otherKey, "shirt", ""},
		"what the person wrote":   {`Results for ` + pageKey, pageKey, ""},
		"in other capitals":       {`Results for ` + pageKey, "my " + strings.ToLower(pageKey), ""},
		"written over the site's": {`Results for ` + otherKey + `<script>k("` + pageKey + `")</script>`, otherKey, ""},
		"a piece of a longer one": {`x` + pageKey, "shirt", ""},
		"the key of a program":    {`SWIA` + pageKey[4:], "shirt", ""},
	} {
		for _, optional := range []bool{false, true} {
			r := keyRead()
			r.Also[0].Optional = optional
			ready, err := lang.compileRead("a.co", r, spec.ReadShape{Fields: []string{"id"}, Given: []string{"query"}}, anybody)
			if err != nil {
				t.Fatal(err)
			}
			sent, asks := "", 0
			out, err := ready.read(t.Context(), asked(func(_ context.Context, r Request) ([]byte, error) {
				if asks++; r.Body == nil {
					if r.Header != (Header{}) {
						t.Error(name, "the page was asked for with a header")
					}
					return []byte(c.page), nil
				}
				sent = r.Header.Value()
				return []byte(`{"rows":[{"id":"1"},{"id":"it is ` + strings.ToLower(pageKey) + `"}]}`), nil
			}), Scope{"query": c.query})
			if sent != c.sent || c.sent == "" && asks != 1 {
				t.Errorf("%s: sent %q in %d requests", name, sent, asks)
			}
			if (err == nil) != (c.sent != "" || optional) {
				t.Errorf("%s, optional %v: %v", name, optional, err)
			}
			if got := fmt.Sprint(out); c.sent != "" && got != "[map[id:1] map[]]" || strings.Contains(strings.ToLower(got), strings.ToLower(pageKey)) {
				t.Errorf("%s: %s", name, got)
			}
		}
	}
}

func TestAHeaderDoesNotTellItsValue(t *testing.T) {
	r := Request{URL: "https://a.co/api", Header: Header{"sw-access-key", pageKey}}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{string(raw), fmt.Sprint(r), fmt.Sprintf("%v %+v %#v %s %q %x %d", r, r, r, r.Header, r.Header, r.Header, r.Header), fmt.Sprintf("%+v", &r)} {
		if strings.Contains(strings.ToLower(s), "aaaabbbb") || strings.Contains(s, fmt.Sprintf("%x", pageKey)) || !strings.Contains(s, "sw-access-key") {
			t.Error(s)
		}
	}
}
