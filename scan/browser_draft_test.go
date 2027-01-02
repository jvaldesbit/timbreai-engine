package scan_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/browser"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/scan"
)

// answering is an invented site: what it says to each request, or nothing when it does not know it.
type answering func(u *url.URL, body map[string]any) string

func (f answering) Send(_ context.Context, r fetch.Request, _ http.CookieJar) (*fetch.Response, error) {
	u, err := url.Parse(r.URL)
	if err != nil {
		return nil, err
	}
	out := &fetch.Response{URL: u, Status: 200, Header: http.Header{}}
	if out.Body = []byte(f.to(r.URL, string(r.Body))); len(out.Body) == 0 {
		out.Status = 404
	}
	return out, nil
}

func (f answering) to(address, body string) string {
	u, _ := url.Parse(address)
	var sent map[string]any
	_ = json.Unmarshal([]byte(body), &sent)
	return f(u, sent)
}

// seen is what a browser would have told of these calls, each one an address and, after a space, a body.
func (f answering) seen(d browser.DataCall, calls ...string) browser.Exploration {
	x := browser.Exploration{}
	x.Recording.Calls = []browser.Call{{Order: 1, Kind: "document", Method: "GET", URL: "https://www.shop.test/", Status: 200, Sample: "<title>Things - Shop</title>", Whole: true}}
	for i, c := range calls {
		address, body, _ := strings.Cut(c, " ")
		one := browser.Call{Order: i + 2, Kind: "fetch", Method: "GET", URL: address, Body: body, Status: 200, Whole: true, Sample: f.to(address, body)}
		if body != "" {
			one.Method = "POST"
		}
		x.Recording.Calls = append(x.Recording.Calls, one)
		d.Orders = append(d.Orders, i+2)
	}
	d.Order = 2
	x.Data = []browser.DataCall{d}
	return x
}

func proposeSeen(t *testing.T, f answering, x browser.Exploration) (*scan.Draft, *engine.Engine) {
	t.Helper()
	p, err := scan.Explored(x)
	if err != nil {
		t.Fatal(err)
	}
	e, err := engine.New(engine.WithSender(f))
	if err != nil {
		t.Fatal(err)
	}
	d, err := p.Propose(e)
	if err != nil {
		t.Fatalf("%v %v", err, p.Notes)
	}
	raw, _ := json.MarshalIndent(d, "", " ")
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("%s", raw)
		}
	})
	raw2, _ := json.Marshal(d.Definition)
	var plain any
	_ = json.Unmarshal(raw2, &plain)
	if err := schema(t).Validate(plain); err != nil {
		t.Error("schema:", err)
	}
	if err := e.Add(d.Definition); err != nil {
		t.Fatal(err)
	}
	return d, e
}

func firstTitle(t *testing.T, e *engine.Engine, tool string, in map[string]string) string {
	t.Helper()
	res, err := e.Use(t.Context(), "shop.test", tool, in)
	if err != nil {
		return err.Error()
	}
	raw, _ := json.Marshal(res.Data)
	var data struct{ Records, Items, Offices []map[string]any }
	_ = json.Unmarshal(raw, &data)
	if all := append(append(data.Records, data.Items...), data.Offices...); len(all) > 0 {
		return fmt.Sprint(all[0]["title"], all[0]["name"])
	}
	return ""
}

// rows say in their titles what was asked, so a request that is written wrong is seen.
func rows(asked ...any) string {
	name := strings.TrimSpace(fmt.Sprintln(asked...))
	raw, _ := json.Marshal(map[string]any{"items": []map[string]any{{"title": "One " + name, "room": "A"}, {"title": "Two " + name, "room": "B"}}})
	return string(raw)
}

func confirmed(kind browser.ParameterKind, in, name string, path []string, values ...string) browser.Parameter {
	return browser.Parameter{Kind: kind, Place: browser.Place{In: in, Name: name, Path: path}, Values: values, Confirmed: true}
}

var towns = []browser.Option{{Value: "lima", Label: "Lima"}, {Value: "quito", Label: "Quito"}, {Value: "cali", Label: "Cali"}}

func TestInputsOfEveryKind(t *testing.T) {
	t.Parallel()
	city := confirmed(browser.KindChoice, "path", "2", nil, "lima", "quito")
	city.Written, city.Options = "in-{}", towns
	day := confirmed(browser.KindDate, "query", "day", nil, "04/03/2027", "05/03/2027")
	skip := confirmed(browser.KindOffset, "query", "skip", nil, "20", "40")
	skip.Step = 20
	words := confirmed(browser.KindWords, "query", "v", []string{"text"}, "bee", "ant")
	words.Written = "{}*"
	f := answering(func(u *url.URL, _ map[string]any) string {
		var v struct {
			Text string
			Mode string
		}
		if json.Unmarshal([]byte(u.Query().Get("v")), &v) != nil || v.Mode != "x y" {
			return ""
		}
		if _, sent := u.Query()["skip"]; sent && u.Query().Get("skip") == "0" {
			return "" // the page never sends it
		}
		return rows(u.Path, u.Query().Get("day"), u.Query().Get("skip"), v.Text)
	})
	at := func(city, day, skip, text string) string {
		v, _ := json.Marshal(map[string]string{"text": text, "mode": "x y"})
		out := "https://api.shop.test/v1/in-" + city + "/?day=" + url.QueryEscape(day) + "&v=" + url.QueryEscape(string(v))
		if skip != "" {
			out += "&skip=" + skip
		}
		return out
	}
	x := f.seen(browser.DataCall{Path: []string{"items"}, Parameters: []browser.Parameter{city, day, skip, words}},
		at("lima", "04/03/2027", "", ""), at("lima", "04/03/2027", "20", ""), at("lima", "04/03/2027", "40", ""), at("quito", "04/03/2027", "", ""), at("quito", "05/03/2027", "", "bee*"))
	d, e := proposeSeen(t, f, x)
	for _, c := range []struct {
		in   map[string]string
		want string
	}{
		{map[string]string{"date": "2027-03-04"}, "One /v1/in-lima/ 04/03/2027"},
		{map[string]string{"date": "2027-12-31", "page": "4", "choice": "Cali"}, "One /v1/in-cali/ 31/12/2027 60"},
		{map[string]string{"date": "2027-12-31", "query": `a "b" & {c}`}, "One /v1/in-lima/ 31/12/2027 a b & {c}*"},
	} {
		if got := firstTitle(t, e, "browse_records", c.in); got != c.want+"<nil>" {
			t.Errorf("%v: %q, not %q", c.in, got, c.want)
		}
	}
	if got := firstTitle(t, e, "browse_records", map[string]string{"choice": "Oslo"}); strings.Contains(got, "One") {
		t.Error("it takes an option that is not one:", got)
	}
	in := d.Definition.Inputs["browse_records"]
	if in["choice"].Default != "lima" || len(d.Definition.Reads["listed"]) != 2 || in["date"].Example != "2027-03-05" {
		t.Errorf("%+v", d.Definition)
	}
	if said := strings.Join(d.Guesses, "\n"); strings.Contains(said, "not written the same") || !strings.Contains(said, "asks for today") || !strings.Contains(said, "tries.date") {
		t.Error(said)
	}
}

// What a tool has no place for, or nobody confirmed, stays as the page had it, and is told.
func TestWhatIsLeftForAPerson(t *testing.T) {
	t.Parallel()
	const secret = "9f86d081884c7d659a2feaa0c55ad015"
	f := answering(func(_ *url.URL, body map[string]any) string {
		if body["sort"] != "new" || body["size"] != 20.0 {
			return ""
		}
		where, _ := body["filters"].([]any)
		if len(where) != 1 {
			return ""
		}
		return rows(where[0].(map[string]any)["is"], body["after"])
	})
	ask := func(city, after, visit string) string {
		return `https://shop.test/list?k=` + secret + ` {"filters":[{"of":"city","is":"` + city + `"}],"sort":"new","size":20,"after":"` + after + `","access_token":"` + secret + `","at":"` + visit + `"}`
	}
	city := confirmed(browser.KindChoice, "body", "", []string{"filters", "0", "is"}, "lima", "quito")
	city.Options = towns
	d, e := proposeSeen(t, f, func() browser.Exploration {
		x := f.seen(browser.DataCall{Path: []string{"items"}, Doubts: []string{"it is odd"}, Parameters: []browser.Parameter{city, confirmed(browser.KindCursor, "body", "", []string{"after"}, "a2", "a3"),
			{Kind: browser.KindVaries, Place: browser.Place{In: "body", Path: []string{"at"}}, Values: []string{"1", "2"}},
			{Kind: browser.KindPage, Place: browser.Place{In: "body", Path: []string{"size"}}, Values: []string{"20"}}}}, ask("lima", "", "1"), ask("lima", "a2", "2"), ask("quito", "", "3"))
		for i := range x.Recording.Calls {
			x.Recording.Calls[i].Withheld = []string{"cookie", "user-agent", "sec-fetch-mode", "x-client"}
		}
		return x
	}())
	if got := firstTitle(t, e, "browse_records", map[string]string{"choice": "cali"}); got != "One cali <nil><nil>" {
		t.Error(got)
	}
	if got := firstTitle(t, e, "browse_records", map[string]string{"page": "2"}); strings.Contains(got, "One") {
		t.Error("a site without pages gives the first one as the second:", got)
	}
	raw, _ := json.Marshal(d)
	if strings.Contains(string(raw), secret) {
		t.Error("the draft has a token")
	}
	said := strings.Join(d.Guesses, "\n")
	for _, want := range []string{"query.k” may be a key", "body.access_token” may be a key", "body.at” changed", "body.after” says where the next page starts", "body.size” may be of the kind page", "headers x-client,", "it is odd"} {
		if !strings.Contains(said, want) {
			t.Errorf("no guess says %q:\n%s", want, said)
		}
	}
}

// The tools of a trade take what they have a place for, and the list of the site the rest.
func TestTradesOfAnExploredPage(t *testing.T) {
	t.Parallel()
	f := answering(func(u *url.URL, _ map[string]any) string {
		q := u.Query()
		if q.Get("kind") == "" && q.Get("near") == "" {
			q.Set("kind", "all")
		}
		if q.Get("near") != "" {
			return `{"stores":[{"name":"North ` + q.Get("near") + `","address":"1 First St"},{"name":"South","address":"2 Second St"}]}`
		}
		return `{"goods":[{"name":"Mug ` + q.Get("kind") + q.Get("page") + `","price":"$ 12.50","path":"/p/1"},{"name":"Cup","price":"$ 9.00","path":"/p/2"}]}`
	})
	kind := confirmed(browser.KindChoice, "query", "kind", nil, "a", "b")
	kind.Options = []browser.Option{{Value: "a", Label: "For tea"}, {Value: "b", Label: "For coffee"}}
	page := confirmed(browser.KindPage, "query", "page", nil, "0", "1")
	page.Step = 1
	d, e := proposeSeen(t, f, f.seen(browser.DataCall{Path: []string{"goods"}, Parameters: []browser.Parameter{kind, page}},
		"https://shop.test/list?kind=&page=0", "https://shop.test/list?kind=&page=1", "https://shop.test/list?kind=a&page=0", "https://shop.test/list?kind=b&page=0"))
	if got := firstTitle(t, e, "browse_category", map[string]string{"category": "For coffee"}); got != "Mug b0<nil>" {
		t.Error(got)
	}
	if got := firstTitle(t, e, "browse_records", map[string]string{"choice": "a", "page": "3"}); got != "Mug a2<nil>" {
		t.Error(got)
	}
	if d.Definition.Reads["records"] != nil {
		t.Error("the same rows are read twice")
	}
	d, e = proposeSeen(t, f, f.seen(browser.DataCall{Path: []string{"stores"}}, "https://shop.test/stores?near=x"))
	if got := firstTitle(t, e, "find_offices", nil); got != "<nil>North x" || len(d.Definition.Reads) != 1 {
		t.Error(got, d.Definition.Reads)
	}
}

// A long answer is known only by its beginning.
func TestACutAnswer(t *testing.T) {
	t.Parallel()
	list := []string{}
	for i := range 50 {
		list = append(list, `{"title":"Row `+strconv.Itoa(i)+`","of":[{"a":1},{"a":2}],"room":"r`+strconv.Itoa(i)+`"}`)
	}
	f := answering(func(*url.URL, map[string]any) string {
		return `{"facets":[{"n":"a"},{"n":"b"}],"items":[` + strings.Join(list, ",") + `]}`
	})
	x := f.seen(browser.DataCall{Path: []string{"items"}}, "https://shop.test/list")
	c := &x.Recording.Calls[1]
	c.Sample, c.Whole = c.Sample[:900], false
	d, e := proposeSeen(t, f, x)
	if got := firstTitle(t, e, "find_records", map[string]string{"query": "r49"}); got != "Row 49<nil>" || !strings.Contains(strings.Join(d.Guesses, "\n"), "only the beginning") {
		t.Error(got, d.Guesses)
	}
}

// A page that the site writes itself is also a call, with its tables.
func TestAnExploredPageThatComesWritten(t *testing.T) {
	t.Parallel()
	f := answering(func(u *url.URL, _ map[string]any) string {
		return `<title>Bridges - Shop</title><table><tr><th>Bridge</th><th>Length</th></tr><tr><td>Old ` + u.Query().Get("p") + `</td><td>10</td></tr><tr><td>New</td><td>20</td></tr></table>`
	})
	page := confirmed(browser.KindPage, "query", "p", nil, "2", "3")
	page.Step = 1
	_, e := proposeSeen(t, f, f.seen(browser.DataCall{Parameters: []browser.Parameter{page}}, "https://shop.test/list", "https://shop.test/list?p=2", "https://shop.test/list?p=3"))
	for in, want := range map[string]string{"1": "Old<nil>", "5": "Old 5<nil>"} {
		if got := firstTitle(t, e, "browse_records", map[string]string{"page": in}); got != want {
			t.Error(in, got)
		}
	}
}

func TestCallsThatADefinitionCannotMake(t *testing.T) {
	t.Parallel()
	f := answering(func(*url.URL, map[string]any) string { return rows("x") })
	e, err := engine.New(engine.WithSender(f))
	if err != nil {
		t.Fatal(err)
	}
	for call, why := range map[string]string{
		"https://api.other.test/list":                                 "another site",
		"https://shop.test/list a=1&b=2":                              "it sends a form",
		`https://shop.test/list [{"a":1}]`:                            "it sends a list",
		"https://shop.test/eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0/list": "has a token",
	} {
		p, err := scan.Explored(f.seen(browser.DataCall{Path: []string{"items"}}, call))
		if err != nil {
			t.Fatal(err)
		}
		if said := strings.Join(p.Notes, "\n"); !strings.Contains(said, why) || strings.Contains(said, "eyJ") {
			t.Errorf("%s: %q", call, said)
		}
		if _, err := p.Propose(e); err == nil {
			t.Error("there is a draft of", call)
		}
	}
	if _, err := scan.Explored(browser.Exploration{}); err == nil {
		t.Error("nothing was read as a page")
	}
}
