package mapping

import (
	"testing"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// A hole right after the host takes the whole path of an address of that host, and nothing else of it.
func TestTheWholePathOfAnAddress(t *testing.T) {
	link, err := dialectOf(spec.Settings{}).template("https://a.test{x.at}?as={x.as}", []string{"x"})
	if err != nil {
		t.Fatal(err)
	}
	for at, want := range map[string]string{
		"https://a.test/p":               "/p",
		"https://a.test/p/":              "/p/",
		"https://www.A.test/p/q":         "/p/q",
		"http://a.test/1/2/3/4/5/6/":     "/1/2/3/4/5/6/",
		"/1/2/3/4":                       "/1/2/3/4",
		"https://a.test/p?q=1&as=z#top":  "/p",
		"https://a.test/caf%C3%A9/a%2Fb": "/caf%C3%A9/a%2Fb",
		"https://a.test/café con leche":  "/caf%C3%A9%20con%20leche",
		"https://a.test/a%3Fas=z%23b":    "/a%3Fas=z%23b",
		"https://a.test/%E9t%E9":         "/%E9t%E9", // not in UTF-8
		// Another host, or something that is not a plain address of this one.
		"https://b.test/p": "", "https://a.test.b.test/p": "", "https://m.a.test/p": "", "//b.test/p": "", "https://a.test@b.test/p": "", "https://u:p@a.test/p": "",
		"https://a.test:8443/p": "", "ftp://a.test/p": "", "mailto:p@a.test": "", ".b.test/p": "", "@b.test/p": "", "p": "", ":8443/p": "",
		// No path, or one that could end in another place.
		"": "", "/": "", "https://a.test": "", "https://a.test/": "", "https://a.test/?p=1": "", "/a/../b": "", "/a/..": "", "/./a": "", "/a/%2e%2E/b": "", "/a/..%2Fb": "",
		"/a/..%5Cb": "", `/a\..\b`: "", "/a//b": "", "https://a.test//b.test/p": "", "/a%0d%0ab": "", "/a\nb": "", "/a%zz": "",
	} {
		if want != "" {
			want = "https://a.test" + want + "?as=z"
		}
		if got, err := link(Scope{"x": map[string]any{"at": at, "as": "z"}}); err != nil || got != want {
			t.Errorf("%q gave %q %v, not %q", at, got, err, want)
		}
	}
}

func TestOnlyAPathGoesRightAfterTheHost(t *testing.T) {
	for s, want := range map[string]bool{
		"https://a.test{x}": true, "https://www.a.test{x}?b=1": true, "https://a.test{before(x, '/')}/b": true,
		"https://b.test{x}": false, "https://{x}": false, "https://{x}.a.test/b": false, "https://a.test:{x}": false, "https://a{x}.test/b": false, "http://a.test{x}": false, "https://a.test{x}#b": false,
	} {
		if err := OwnAddress("a.test", s); (err == nil) != want {
			t.Error(s, err)
		}
	}
	// Any other hole is still one piece.
	link, err := dialectOf(spec.Settings{}).template("https://a.test/p/{x}", []string{"x"})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := link(Scope{"x": "/a/b"}); err != nil || got != "" {
		t.Error(got, err)
	}
}
