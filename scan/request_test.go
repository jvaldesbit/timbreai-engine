package scan

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/browser"
)

func TestClosed(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		raw  string
		deep int
		want string
	}{
		{`{"a":{"x":1,"y":2},"items":[{"n":"a,}"},{"n":"b","tags":["x","y"]},{"n":"c","ta`, 2, `{"a":{"x":1,"y":2},"items":[{"n":"a,}"},{"n":"b","tags":["x","y"]}]}`},
		{`[{"n":1},{"n":2},{"n`, 1, `[{"n":1},{"n":2}]`},
		{`{"blocks":[{"k":1},{"rows":[{"n":"\"["},{"n":2},{"n":`, 4, `{"blocks":[{"k":1},{"rows":[{"n":"\"["},{"n":2}]}]}`},
		{`{"a":1,"b":[1`, 9, `{"a":1}`},
	} {
		got := string(closed([]byte(c.raw), c.deep))
		if got != c.want || !json.Valid([]byte(got)) {
			t.Errorf("%s is %s", c.raw, got)
		}
	}
}

func TestSecretive(t *testing.T) {
	t.Parallel()
	for name, v := range map[string]string{"api_key": "x", "accessToken": "x", "sid": "1", "sessionId": "1", "csrf": "1", "q": "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.abc", "k": "AIzaSyA1234567890abcdefghijklmnopqrstu"} {
		if !secretive(name, v) {
			t.Error(name, "is not taken as a secret")
		}
	}
	for name, v := range map[string]string{"q": "a long search of 24 letters or more", "author": "jane", "category": "extendable-oak-dining-tables-of-6-seats", "size": "20", "store": "1b4e28ba-2fa1-11d2-883f-0016d3cca427",
		"sha256Hash": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08", "query": "query List($a: Int) { things_of_the_shop_number1234(a: $a) { id } }"} {
		if secretive(name, v) {
			t.Error(name, "is taken as a secret")
		}
	}
}

func TestLayouts(t *testing.T) {
	t.Parallel()
	for want, v := range map[string][]string{"2006-01-02": {"2027-03-04", "2027-03-05"}, "20060102": {"20270304", "20270305"}, "02/01/2006": {"04/03/2027", "05/03/2027"},
		"01/02/2006": {"03/04/2027", "03/05/2027"}, "": {"soon", "later"}} {
		if got := layoutOf(v); got != want {
			t.Errorf("%v is %q", v, got)
		}
	}
	p := &param{kind: browser.KindDate, layout: "2/1/2006", given: "date"}
	if got := p.text(); got != "trimzero(split(date, '-')[2]) + '/' + trimzero(split(date, '-')[1]) + '/' + split(date, '-')[0]" {
		t.Error(got)
	}
}

func TestPiecesOfARequest(t *testing.T) {
	t.Parallel()
	r, err := piecesOf("GET", `https://shop.test/a%20b/c/?q=x&tag=1&tag=2&v=%7B%22page%22%3A3%2C%22in%22%3A%5B%22lima%22%5D%7D`, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		place browser.Place
		want  any
	}{
		{browser.Place{In: "path", Name: "1"}, "a b"}, {browser.Place{In: "query", Name: "tag", Path: []string{"1"}}, "2"},
		{browser.Place{In: "query", Name: "v", Path: []string{"in", "0"}}, "lima"}, {browser.Place{In: "query", Name: "v", Path: []string{"page"}}, 3.0},
	} {
		if got, ok := r.get(keysOfPlace(x.place)); !ok || got != x.want {
			t.Errorf("%v: %v", x.place, got)
		}
	}
	out, err := r.write()
	if err != nil {
		t.Fatal(err)
	}
	again, err := piecesOf("GET", out.URL, "")
	if err != nil || again.key() != r.key() {
		t.Error(out.URL, err)
	}
	if !r.drop([]string{"query", "tag", "0"}) || r.drop([]string{"path", "0"}) {
		t.Error("what can be left out")
	}
	if out, _ = r.write(); !strings.Contains(out.URL, "?q=x&tag=2&v=") {
		t.Error(out.URL)
	}
	for _, c := range [][3]string{{"PUT", "https://shop.test/a", "{}"}, {"POST", "https://shop.test/a", ""}, {"POST", "https://shop.test/a", "q=1"}, {"POST", "https://shop.test/a", "[1]"}} {
		if _, err := piecesOf(c[0], c[1], c[2]); err == nil {
			t.Error("a definition cannot write", c)
		}
	}
}

func TestChoose(t *testing.T) {
	t.Parallel()
	list := []browser.Option{{Value: "7", Label: "San José"}, {Value: "8", Label: "Lima"}}
	for _, c := range []struct {
		seen  []string
		want  []string
		codes bool
	}{
		{[]string{"7", "8"}, []string{"7", "8"}, false}, {[]string{"San Jose", "Lima"}, []string{"San Jose", "Lima"}, false},
		{[]string{"san-jose"}, []string{"san-jose", "lima"}, false}, {[]string{"A1", "B2"}, []string{"A1", "B2"}, true},
	} {
		p := &param{Parameter: browser.Parameter{Values: c.seen, Options: list}}
		p.choose("")
		got := []string{}
		for _, o := range p.options {
			got = append(got, o.Value)
		}
		if !slices.Equal(got, c.want) || p.codes != c.codes {
			t.Errorf("%v: %v %v", c.seen, got, p.codes)
		}
	}
}
