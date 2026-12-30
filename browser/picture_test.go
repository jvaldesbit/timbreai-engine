package browser

import (
	"net/url"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Each shop keeps the photo in its own place. What a chat cannot open is left out.
func TestPicture(t *testing.T) {
	base, _ := url.Parse("https://shop.co/search")
	const p = `"name":"Mesa redonda","price":10,"url":"/mesa"`
	for name, x := range map[string]struct{ body, want string }{
		"text":         {`[{` + p + `,"image":"//img.co/a.jpg"}]`, "https://img.co/a.jpg"},
		"list":         {`[{` + p + `,"images":[{"src":"http://img.co/a.jpg"},{"src":"/b.jpg"}]}]`, "https://img.co/a.jpg"},
		"first item":   {`[{` + p + `,"items":[{"images":[{"imageLabel":"x","imageUrl":"https://img.co/v.jpg"}]}]}]`, "https://img.co/v.jpg"},
		"data":         {`[{` + p + `,"image":"data:image/png;base64,AA/A"}]`, ""},
		"file name":    {`[{` + p + `,"image":"a.jpg"}]`, ""},
		"script":       {`[{` + p + `,"image":"javascript://x/alert(1)"}]`, ""},
		"options":      {`[{` + p + `,"attributes":[{"name":"Sabor","terms":[{"name":"Especial"},{"name":"Carnes"},{"name":"Frutas"},{"name":"Hawaiana"},{"name":"Napolitana"},{"name":"Vegetariana"},{"name":"Jalapena"}]}]}]`, ""},
		"none":         {`[{` + p + `}]`, ""},
		"card":         {`<main><div><img src="data:x" data-src="/a.jpg?w=1&amp;h=2"><a href="/mesa-redonda">Mesa redonda de roble</a> $ 10.000</div></main>`, "https://shop.co/a.jpg?w=1&h=2"},
		"card without": {`<main><div><a href="/mesa-redonda">Mesa redonda de roble</a> $ 10.000</div></main>`, ""},
	} {
		if got := readingOf(spec.Settings{Country: "US"}).items(base, []byte(x.body)); len(got) != 1 || got[0].Image != x.want {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
