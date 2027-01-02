package browser

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

var stationSight = Sight{
	Lines:  []string{"Water stations", "North Gate", "$ 1.250.000", "South Pier", "$ 980.000", "Old Mill", "$ 2.100.000", "Open every day"},
	Around: []string{"Home", "Contact us", "Our story", "Invented Stations Ltd", "Call 601 555 0100"},
}

func answered(order int, method, url, body, sample string) Call {
	return Call{Order: order, Kind: "fetch", Method: method, URL: url, Body: body, Status: 200, ContentType: "application/json", Size: int64(len(sample)), Sample: sample, Whole: true}
}

func TestJudge(t *testing.T) {
	const rows = `[{"id":1,"name":"North Gate","price":1250000,"city":"Lima"},{"id":2,"name":"South Pier","price":980000,"city":"Lima"},{"id":3,"name":"Old Mill","price":2100000,"city":"Lima"}]`
	many := []string{}
	for i := range 40 {
		many = append(many, fmt.Sprintf(`"text.%d":"Label number %d"`, i, i))
	}
	for _, c := range []struct {
		name string
		call Call
		why  Reason // empty when it brings the data
		path string
		sure bool // without doubts
	}{
		{"a list", answered(2, "GET", "https://shop.test/api/stations", "", `{"data":{"items":`+rows+`}}`), "", "data items", true},
		{"the answer is the list", answered(2, "GET", "https://shop.test/api/stations", "", rows), "", "", true},
		{"from another site", answered(2, "POST", "https://api.other.test/x", `{"a":1}`, rows), "", "", true},
		{"an address like the one of a tracker", answered(2, "GET", "https://shop.test/collections/events", "", rows), "", "", false},
		{"marks before the JSON", answered(2, "GET", "https://shop.test/api", "", ")]}',\n"+rows), "", "", true},
		{"records by their id", answered(2, "GET", "https://shop.test/api", "", `{"all":{"7":{"name":"North Gate","n":1},"8":{"name":"South Pier","n":2},"9":{"name":"Old Mill","n":3}}}`), "", "all", true},
		{"lists in a list", answered(2, "GET", "https://shop.test/api", "", `{"areas":[{"area":"x","list":[{"name":"North Gate"},{"name":"South Pier"}]},{"area":"y","list":[{"name":"Old Mill"}]}]}`), "", "areas * list", true},
		{"a piece of a page", answered(2, "GET", "https://shop.test/part", "", `<div><p><b>North Gate</b> <i>$ 1.250.000</i></p><p><b>South Pier</b> <i>$ 980.000</i></p></div>`), "", "", true},
		{"one record", answered(2, "GET", "https://shop.test/api/1", "", `{"name":"North Gate","about":"Open every day","near":"Old Mill","price":1250000}`), "", "", false},
		{"cut", func() Call {
			c := answered(2, "GET", "https://shop.test/api", "", `{"items":`+rows[:len(rows)-30])
			c.Whole = false
			return c
		}(), "", "items", false},

		{"other records", answered(2, "GET", "https://shop.test/api/offers", "", `{"items":[{"name":"Blue Hill","n":1},{"name":"Red Sand","n":2}]}`), ReasonUnseen, "", true},
		{"records that only share a word", answered(2, "GET", "https://shop.test/api/tests", "", `[{"name":"first","text":"Open every day"},{"name":"second","text":"Open every day"},{"name":"third","text":"Open every day"}]`), ReasonUnseen, "", true},
		{"settings", answered(2, "GET", "https://shop.test/config", "", `{"theme":"dark","flags":{"chat":true},"title":"Water stations"}`), ReasonSettings, "", true},
		{"the texts of the page", answered(2, "GET", "https://shop.test/en.json", "", `{"a":"Water stations","b":"Open every day","c":"Old Mill",`+strings.Join(many, ",")+`}`), ReasonSettings, "", true},
		{"a menu", answered(2, "GET", "https://shop.test/menu", "", `[{"label":"Home","to":"/"},{"label":"Contact us","to":"/c"},{"label":"Our story","to":"/s"}]`), ReasonAround, "", true},
		{"a visitor", answered(2, "GET", "https://shop.test/me", "", `{"user":null,"cart":{"n":0}}`), ReasonSession, "", true},
		{"cookies", func() Call {
			c := answered(2, "GET", "https://shop.test/hello", "", `{"ok":true}`)
			c.SetsCookies = true
			return c
		}(), ReasonSession, "", true},
		{"a tracker", answered(2, "POST", "https://stats.other.test/v1", `{"page":"/","visitor":"x","screen":"1280x900"}`, `{"ok":true}`), ReasonTracking, "", true},
		{"a tracker of the site", answered(2, "GET", "https://shop.test/analytics?x=1", "", `{"ok":true}`), ReasonTracking, "", true},
		{"a search with nothing", answered(2, "POST", "https://shop.test/api/search", `{"words":"something that is not there"}`, `{"items":[]}`), ReasonEmpty, "", true},
		{"nothing", answered(2, "GET", "https://shop.test/api", "", ""), ReasonEmpty, "", true},
		{"a font", Call{Order: 2, Kind: "fetch", Method: "GET", URL: "https://shop.test/a.woff2", Status: 200, ContentType: "font/woff2", Size: 9000}, ReasonFormat, "", true},
		{"too big", Call{Order: 2, Kind: "fetch", Method: "GET", URL: "https://shop.test/all", Status: 200, ContentType: "application/json", Size: 9 << 20}, ReasonUnread, "", true},
		{"refused", Call{Order: 2, Kind: "fetch", Method: "GET", URL: "https://shop.test/all", Status: 403}, ReasonRefused, "", true},
		{"broken", Call{Order: 2, Kind: "fetch", Method: "GET", URL: "https://shop.test/all", Status: 500}, ReasonFailed, "", true},
		{"lost", Call{Order: 2, Kind: "fetch", Method: "GET", URL: "https://shop.test/all", Error: "net::ERR_FAILED"}, ReasonFailed, "", true},
		{"moved", Call{Order: 2, Kind: "fetch", Method: "GET", URL: "https://shop.test/all", Status: 302, Redirected: true}, ReasonMoved, "", true},
		{"an ad", func() Call {
			c := answered(2, "GET", "https://ads.other.test/", "", `<p>Buy this</p>`)
			c.Frame, c.Kind = true, "document"
			return c
		}(), ReasonFrame, "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			v := Recording{Page: "https://www.shop.test/", Calls: []Call{c.call}}.Judge(stationSight)[0]
			if v.Data != (c.why == "") || v.Reason != c.why || v.Why == "" || v.Order != 2 || strings.Join(v.Path, " ") != c.path || (len(v.Doubts) == 0) != c.sure {
				t.Errorf("%+v", v)
			}
		})
	}
}

// The same page is the data or only what is around it, by what the other calls bring.
func TestJudgePage(t *testing.T) {
	page := func(html string) Call {
		c := answered(1, "GET", "https://shop.test/", "", html)
		c.Kind, c.ContentType = "document", "text/html"
		return c
	}
	list := answered(2, "GET", "https://shop.test/api", "", `[{"name":"North Gate"},{"name":"South Pier"},{"name":"Old Mill"}]`)
	const menu = `<nav><a>Home</a><a>Contact us</a></nav><h1>Water stations</h1>`
	table := page(menu + `<table><tr><td>North Gate</td><td>$ 1.250.000</td></tr><tr><td>South Pier</td><td>$ 980.000</td></tr></table>`)
	for _, c := range []struct {
		name  string
		calls []Call
		want  []bool
	}{
		{"written by the site", []Call{table}, []bool{true}},
		{"written by the site, with a call beside", []Call{table, list}, []bool{true, true}},
		{"written by a script", []Call{page(menu + `<p>Open every day</p><div id="app"></div>`), list}, []bool{false, true}},
		{"written by a script with what came inside", []Call{page(menu + `<script>start([["North Gate","$ 1.250.000"],["South Pier","$ 980.000"],["Old Mill","$ 2.100.000"]])</script>`)}, []bool{true}},
		{"empty", []Call{page(menu)}, []bool{false}},
	} {
		got := []bool{}
		list := Recording{Page: "https://shop.test/", Calls: c.calls}.Judge(stationSight)
		for _, v := range list {
			got = append(got, v.Data)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v", c.name, list)
		}
	}
}

func TestJudgeInAnotherScript(t *testing.T) {
	s := Sight{Lines: []string{"大阪の靴下", "¥1,200", "東京の傘", "¥3,400"}}
	c := answered(1, "GET", "https://shop.test/api", "", `{"items":[{"n":"大阪の靴下","p":1200},{"n":"東京の傘","p":3400}]}`)
	if v := (Recording{Page: "https://shop.test/", Calls: []Call{c}}).Judge(s)[0]; !v.Data || v.Seen != 2 {
		t.Errorf("%+v", v)
	}
}

func FuzzAnswer(f *testing.F) {
	for _, s := range []string{`{"a":[1,{"b":"c"}`, `<ul><li>a<li>b</ul>`, `)]}'[[1]]`, `for(;;);{"a":1}`, "", `{"a"`, `[[[`} {
		f.Add(s)
	}
	main := sightOf(stationSight.Lines)
	f.Fuzz(func(t *testing.T, s string) {
		answerOf(Call{Sample: s}).in(main)
	})
}
