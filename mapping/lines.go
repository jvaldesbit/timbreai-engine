package mapping

import (
	"bytes"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	maxLines = 150
	maxText  = 12000
)

var ownLine = map[string]bool{"address": true, "article": true, "blockquote": true, "dd": true, "div": true, "dl": true, "dt": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"li": true, "main": true, "ol": true, "p": true, "section": true, "table": true, "tbody": true, "td": true, "th": true, "tr": true, "ul": true}

var skipped = map[string]bool{"nav": true, "header": true, "footer": true, "form": true, "script": true, "style": true, "noscript": true, "aside": true, "svg": true, "template": true}

// Buttons to share or print, which many pages put among their text.
var chrome = map[string]bool{"buscar": true, "compartir": true, "compartir en:": true, "facebook": true, "imprimir": true, "inicio": true, "linkedin": true, "twitter": true, "whatsapp": true}

// tooShort is the size of a page that only gave its frame.
const tooShort = 300

// Lines returns what the main part of a page says. Some offices wrap the whole page in a form, or leave
// the main part empty: when little comes out, the whole page is read.
func Lines(raw []byte) ([]any, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	out := linesOf(doc, false)
	if size(out) < tooShort {
		if more := linesOf(doc, true); size(more) > size(out) {
			out = more
		}
	}
	return list(out), nil
}

func size(list []string) (n int) {
	for _, x := range list {
		n += len(x)
	}
	return n
}

// linesOf reads a page without its menus, each line once. whole also reads its forms and what is outside the main part.
func linesOf(doc *html.Node, whole bool) []string {
	root := doc
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && n.Data == "body" {
			root = n
		}
		if !whole && n.Type == html.ElementNode && (n.Data == "main" || attribute(n, "id") == "main-content") {
			root = n
			break
		}
	}
	out, seen, size := []string{}, map[string]bool{}, 0
	add := func(line string) {
		if len(line) < 3 || seen[line] || chrome[spec.Fold(line)] || len(out) >= maxLines || size+len(line) > maxText {
			return
		}
		seen[line] = true
		size += len(line)
		out = append(out, line)
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		inline := "" // text and links side by side are one line
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.Type == html.TextNode:
				inline += c.Data + " "
			case c.Type != html.ElementNode || skipped[c.Data] && (!whole || c.Data != "form"):
			case ownLine[c.Data] || hasBlock(c):
				add(oneLine(inline))
				inline = ""
				walk(c)
			case c.Data == "br":
				add(oneLine(inline))
				inline = ""
			default:
				inline += written(c) + " "
			}
		}
		add(oneLine(inline))
	}
	walk(root)
	// What comes just before the title is the trail of the page.
	if titles := titlesOf(root); len(titles) > 0 {
		if i := slices.Index(out, oneLine(written(titles[0]))); i > 0 && i < 6 {
			return out[i:]
		}
	}
	return out
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\u200b", "")), " ")
}

func hasBlock(n *html.Node) bool {
	for x := range n.Descendants() {
		if x.Type == html.ElementNode && ownLine[x.Data] {
			return true
		}
	}
	return false
}

func titlesOf(root *html.Node) (out []*html.Node) {
	for x := range root.Descendants() {
		if x.Type == html.ElementNode && x.Data == "h1" {
			out = append(out, x)
		}
	}
	return out
}
