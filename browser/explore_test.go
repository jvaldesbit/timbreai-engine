package browser

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// stations are what an invented site has: 24, in three cities, each with its own name.
var stations = func() (out []map[string]any) {
	names := strings.Fields("Amber Birch Cedar Dune Ember Fjord Grove Heron Islet Juniper Kelp Lagoon Maple Nectar Orchid Pebble Quartz River Sable Tulip Umber Violet Willow Zephyr")
	for i, n := range names {
		out = append(out, map[string]any{"id": i + 1, "name": n + " station", "city": []string{"lima", "quito", "cuenca"}[i%3], "fee": 1010 + 37*i, "open": true})
	}
	return out
}()

func stationsOf(word, city string, skip, n int) []map[string]any {
	out := []map[string]any{}
	for _, s := range stations {
		if (city == "" || s["city"] == city) && strings.Contains(strings.ToLower(s["name"].(string)), strings.ToLower(word)) {
			out = append(out, s)
		}
	}
	return out[min(skip, len(out)):min(skip+n, len(out))]
}

func whole(s string, or int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return or
	}
	return n
}

// site is an invented one that writes down what it is asked.
type site struct {
	mu    sync.Mutex
	asked []string
}

func (s *site) all() []string { s.mu.Lock(); defer s.mu.Unlock(); return slices.Clone(s.asked) }

func (s *site) count(has string) (n int) {
	for _, a := range s.all() {
		if strings.Contains(a, has) {
			n++
		}
	}
	return n
}

func explore(t *testing.T, h func(w http.ResponseWriter, r *http.Request, body string)) (Exploration, *site, error) {
	t.Helper()
	path := os.Getenv("BROWSER_PATH")
	if path == "" {
		t.Skip("BROWSER_PATH is not set")
	}
	s := &site{}
	srv, _ := shop(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.asked = append(s.asked, r.Method+" "+r.Host+r.URL.RequestURI()+" "+string(raw))
		s.mu.Unlock()
		if r.Method == "OPTIONS" || r.Host != "shop.test" {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Headers", "*")
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		h(w, r, string(raw))
	})
	p := NewProxy()
	p.Dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	x, err := Learner{Proxy: p}.Explore(t.Context(), path, "https://shop.test/", chromedp.IgnoreCertErrors, chromedp.NoSandbox)
	if t.Failed() || testing.Verbose() {
		for _, tr := range x.Trials {
			t.Log(tr.Did, tr.Calls)
		}
	}
	if len(x.Verdicts) != len(x.Recording.Calls) {
		t.Fatal(len(x.Verdicts), len(x.Recording.Calls))
	}
	return x, s, err
}

// told writes the parameters of a call for data in short.
func told(d DataCall) (out []string) {
	for _, p := range d.Parameters {
		s := fmt.Sprintf("%s %s %s", p.Kind, p.Place.In, cmp.Or(strings.Join(append([]string{p.Place.Name}, p.Place.Path...), "."), "-"))
		if !p.Confirmed {
			s += " ?"
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

func dump(v any) string { raw, _ := json.MarshalIndent(v, "", " "); return string(raw) }

func param(t *testing.T, d DataCall, kind ParameterKind) Parameter {
	t.Helper()
	for _, p := range d.Parameters {
		if p.Kind == kind {
			return p
		}
	}
	t.Fatalf("no %s in %s", kind, dump(d))
	return Parameter{}
}

const draw = `const list=document.querySelector('#list'),state={page:1,city:'',q:'',date:''};
const show=(items,add)=>{const t=items.map(s=>'<div class="one"><h3>'+s.name+'</h3><span>'+s.city.toUpperCase()+'</span> <b>$ '+s.fee.toLocaleString('de-DE')+'</b></div>').join('');if(add)list.insertAdjacentHTML('beforeend',t);else list.innerHTML=t};
`

// A page with everything around its data: a tracker, a font, settings, texts, a session, an ad and a menu.
func TestExploreWithBrowser(t *testing.T) {
	t.Parallel()
	x, s, err := explore(t, func(w http.ResponseWriter, r *http.Request, body string) {
		switch r.Host + r.URL.Path {
		case "shop.test/api/stations":
			q := r.URL.Query()
			size := whole(q.Get("size"), 5)
			reply(w, map[string]any{"asked": r.URL.RawQuery, "data": map[string]any{"items": stationsOf(q.Get("q"), q.Get("city"), (whole(q.Get("page"), 1)-1)*size, size)}})
		case "shop.test/session":
			http.SetCookie(w, &http.Cookie{Name: "guest", Value: "x", Path: "/"})
			reply(w, map[string]any{"token": "abc"})
		case "shop.test/me":
			w.WriteHeader(http.StatusUnauthorized)
		case "shop.test/config":
			reply(w, map[string]any{"theme": "dark", "flags": map[string]bool{"chat": true}, "title": "Water stations"})
		case "shop.test/menu":
			reply(w, []map[string]string{{"label": "Home page"}, {"label": "Our story"}, {"label": "Contact us"}})
		case "shop.test/a.woff2":
			w.Header().Set("Content-Type", "font/woff2")
			fmt.Fprint(w, "x")
		case "stats.other.test/collect":
			reply(w, map[string]any{"ok": true})
		case "ads.other.test/":
			fmt.Fprint(w, `<p>Buy this</p>`)
		case "shop.test/":
			fmt.Fprint(w, `<header><nav id="menu"></nav></header><main><h1>Water stations</h1>
<form onsubmit="event.preventDefault();Object.assign(state,{q:this.q.value,page:1});load()"><input type="search" name="q" placeholder="Search"></form>
<label>City <select id="city" onchange="Object.assign(state,{city:this.value,page:1});load()"><option value="">All</option><option value="lima">Lima</option><option value="quito">Quito</option></select></label>
<div id="list"></div><div><button onclick="state.page++;load()">Siguiente</button><button onclick="go(1)">1</button><button onclick="go(2)">2</button><button onclick="go(3)">3</button></div></main>
<iframe src="https://ads.other.test/"></iframe><script>`+draw+`
const tell=what=>fetch('https://stats.other.test/collect',{method:'POST',body:JSON.stringify({what,page:location.href,screen:'1280x900',state})}).catch(()=>{});
const load=async()=>{tell('load');show((await(await fetch('/api/stations?'+new URLSearchParams({page:state.page,size:5,city:state.city,q:state.q,_:Date.now()}))).json()).data.items)};
const go=n=>{state.page=n;load()};
(async()=>{await fetch('/session');fetch('/me');fetch('/config');fetch('/a.woff2');
document.querySelector('#menu').innerHTML=(await(await fetch('/menu')).json()).map(m=>'<a href="/x">'+m.label+'</a>').join(' ');load()})()</script>`)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	why := map[string]Reason{}
	for i, c := range x.Recording.Calls[:10] {
		if x.Verdicts[i].Order != c.Order {
			t.Error(c.Order, x.Verdicts[i])
		}
		at, _, _ := strings.Cut(strings.TrimPrefix(c.URL, "https://"), "?")
		if _, had := why[at]; !had {
			why[at] = x.Verdicts[i].Reason
		}
		if at == "stats.other.test/collect" && why[at] != x.Verdicts[i].Reason && x.Verdicts[i].Reason != ReasonHeld || x.Verdicts[i].Data != (at == "shop.test/api/stations") {
			t.Errorf("%s %+v", at, x.Verdicts[i])
		}
	}
	for at, want := range map[string]Reason{"shop.test/": ReasonShell, "shop.test/session": ReasonSession, "shop.test/me": ReasonRefused, "shop.test/config": ReasonSettings,
		"shop.test/a.woff2": ReasonFormat, "shop.test/menu": ReasonAround, "stats.other.test/collect": ReasonTracking, "ads.other.test/": ReasonFrame, "shop.test/api/stations": ""} {
		if got, ok := why[at]; !ok || got != want {
			t.Errorf("%s: %q and not %q", at, got, want)
		}
	}
	if len(x.Data) != 1 || strings.Join(x.Data[0].Path, ".") != "data.items" {
		t.Fatal(dump(x.Data))
	}
	d := x.Data[0]
	if got := told(d); !slices.Equal(got, []string{"choice query city", "page query page", "varies query _ ?", "words query q"}) {
		t.Error(got, dump(d))
	}
	if p := param(t, d, KindPage); p.Step != 1 || !slices.Equal(p.Values, []string{"1", "2"}) || len(p.Orders) != 2 {
		t.Errorf("%+v", p)
	}
	if p := param(t, d, KindChoice); p.Label != "City" || len(p.Options) != 2 || p.Options[1] != (Option{"quito", "Quito"}) || !slices.Equal(p.Values, []string{"lima", "quito"}) {
		t.Errorf("%+v", p)
	}
	if p := param(t, d, KindWords); len(p.Values) != 2 || len(p.Orders) != 2 {
		t.Errorf("%+v", p)
	}
	if len(x.Trials) != 5 || x.Cut || x.Held == 0 {
		t.Error(dump(x.Trials), x.Cut, x.Held)
	}
	if n := s.count("stats.other.test"); n != 1 { // the one of the visit
		t.Error("the tracker was told of the trials:", s.all())
	}
}

// A site that writes its pages itself: the page is the call for data.
func TestExploreWrittenPagesWithBrowser(t *testing.T) {
	t.Parallel()
	x, _, err := explore(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		q := r.URL.Query()
		page := whole(q.Get("page"), 1)
		rows := ""
		for _, s := range stationsOf(q.Get("q"), q.Get("city"), (page-1)*5, 5) {
			rows += fmt.Sprintf(`<tr><td>%s</td><td>%s</td><td>%d</td></tr>`, s["name"], s["city"], s["fee"])
		}
		pick := func(c string) string {
			if q.Get("city") == c {
				return " selected"
			}
			return ""
		}
		fmt.Fprintf(w, `<h1>Stations</h1><form><input type="search" name="q" value="%s"><select name="city" title="Place"><option value="">All</option><option%s>lima</option><option%s>quito</option></select><button>Go</button></form>
<table>%s</table><nav><a href="/?q=%[1]s&city=%[5]s&page=%[6]d" rel="next">&gt;</a></nav>`, q.Get("q"), pick("lima"), pick("quito"), rows, q.Get("city"), page+1)
	})
	if err != nil || len(x.Data) != 1 {
		t.Fatal(err, dump(x.Data))
	}
	if got := told(x.Data[0]); !slices.Equal(got, []string{"choice query city", "page query page", "words query q"}) {
		t.Error(got, dump(x.Data), dump(x.Trials))
	}
}

// Reads that share an address, sent with POST, and a cursor. The button of a vote sends, and nothing of it gets out.
func TestExplorePostsWithBrowser(t *testing.T) {
	t.Parallel()
	x, s, err := explore(t, func(w http.ResponseWriter, r *http.Request, body string) {
		switch r.URL.Path {
		case "/graphql":
			var ask struct {
				Query     string
				Variables struct {
					Filter      struct{ Words, After string }
					Area, After string
				}
			}
			_ = json.Unmarshal([]byte(body), &ask)
			if !strings.Contains(ask.Query, "stations") {
				reply(w, map[string]any{"data": map[string]any{"ok": true}})
				return
			}
			skip := whole(strings.TrimPrefix(ask.Variables.After, "after-"), 0)
			reply(w, map[string]any{"data": map[string]any{"stations": map[string]any{"end": fmt.Sprint("after-", skip+4), "edges": stationsOf(ask.Variables.Filter.Words, "", skip, 4)}}})
		case "/":
			fmt.Fprint(w, `<main><input type="search" name="q" onkeydown="if(event.key==='Enter'){state.q=this.value;load()}"><div id="list"></div><button class="btn-next" onclick="load(end)">›</button>
<select id="vote" title="Your vote" onchange="ask('mutation Vote($v:Int){ vote(v:$v) { ok } }',{v:this.value});fetch('/votes/1',{method:'PUT',body:this.value});fetch('/vote',{method:'POST',body:this.value})"><option value="1">One</option><option value="2">Two</option></select></main><script>`+draw+`let end;
const ask=async(query,variables)=>(await(await fetch('/graphql',{method:'POST',headers:{'content-type':'application/json'},body:JSON.stringify({query,variables})})).json()).data;
const load=async after=>{const d=(await ask('query List($after:String,$filter:Filter){ stations(after:$after,filter:$filter) { end edges } }',{after,filter:{words:state.q}})).stations;end=d.end;show(d.edges)};load()</script>`)
		}
	})
	if err != nil || len(x.Data) != 1 {
		t.Fatal(err, dump(x.Data))
	}
	if got := told(x.Data[0]); !slices.Equal(got, []string{"cursor body .variables.after", "words body .variables.filter.words"}) {
		t.Error(got, dump(x.Data), dump(x.Trials))
	}
	if s.count("mutation") != 0 || s.count("vote") != 0 || s.count("PUT") != 0 || x.Held < 3 {
		t.Error(x.Held, s.all())
	}
}

// What changes is in the path, in a date and in how many records go before; there is no button for more.
func TestExploreOtherPlacesWithBrowser(t *testing.T) {
	t.Parallel()
	x, _, err := explore(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		var city string
		if n, _ := fmt.Sscanf(r.URL.Path, "/v1/%s", &city); n == 1 {
			q := r.URL.Query()
			city, _, _ = strings.Cut(city, "/")
			list := stationsOf("", strings.TrimSuffix(city, "-city"), whole(q.Get("skip"), 0), 3)
			out := []map[string]any{}
			for _, s := range list {
				fee := s["fee"].(int) + len(out)
				if d := q.Get("when"); d != "" {
					fee += 1000 * int(d[9])
				}
				out = append(out, map[string]any{"name": s["name"], "city": s["city"], "fee": fee})
			}
			reply(w, out)
			return
		}
		fmt.Fprint(w, `<main><fieldset><legend>Where</legend><label><input type="radio" name="where" value="1" checked onclick="pick('lima')">Lima</label><label><input type="radio" name="where" value="2" onclick="pick('quito')">Quito</label></fieldset>
<label>Day <input type="date" value="2027-03-04" onchange="state.date=this.value;start()"></label>
<label>Birth date <input type="date" name="birth"></label><div id="list"></div></main><style>.one{height:500px}</style><script>`+draw+`
let skip=0,busy;state.city='lima';state.date='2027-03-04';
const load=async add=>{if(busy)return;busy=true;show(await(await fetch('/v1/'+state.city+'-city/list?skip='+skip+'&when='+state.date+'T00:00:00')).json(),add);busy=false};
const start=()=>{skip=0;load()},pick=c=>{state.city=c;start()};
addEventListener('scroll',()=>{if(innerHeight+scrollY>=document.body.scrollHeight-20&&!busy){skip+=3;load(true)}});load()</script>`)
	})
	if err != nil || len(x.Data) != 1 {
		t.Fatal(err, dump(x.Data))
	}
	if got := told(x.Data[0]); !slices.Equal(got, []string{"choice path 2", "date query when", "offset query skip"}) {
		t.Error(got, dump(x.Data), dump(x.Trials))
	}
	if p := param(t, x.Data[0], KindDate); p.Written != "{}T00:00:00" || p.Values[len(p.Values)-1] != "2027-03-05" {
		t.Errorf("%+v", p)
	}
	if p := param(t, x.Data[0], KindOffset); p.Step != 3 {
		t.Errorf("%+v", p)
	}
}

// A site that says no in the middle is left alone at once.
func TestExploreStopsWithBrowser(t *testing.T) {
	t.Parallel()
	for _, status := range []int{401, 403, 429} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			t.Parallel()
			x, s, err := explore(t, func(w http.ResponseWriter, r *http.Request, _ string) {
				if r.URL.Path == "/api" {
					if r.FormValue("page") != "1" {
						w.WriteHeader(status)
						return
					}
					reply(w, stationsOf("", "", 0, 5))
					return
				}
				fmt.Fprint(w, `<input type="search" name="q" onchange="load(1)"><select onchange="load(1)"><option>lima</option><option>quito</option></select><div id="list"></div><a rel="next" href="javascript:load(2)">More</a><script>`+draw+`
const load=async n=>show(await(await fetch('/api?page='+n)).json());load(1)</script>`)
			})
			if !errors.Is(err, ErrRefused) {
				t.Fatal(err, dump(x))
			}
			if n := s.count("/api"); n != 2 || len(x.Trials) != 1 || len(x.Data) != 1 {
				t.Error(n, dump(x.Trials), dump(x.Data))
			}
		})
	}
	t.Run("from the start", func(t *testing.T) {
		t.Parallel()
		x, s, err := explore(t, func(w http.ResponseWriter, r *http.Request, _ string) {
			if r.URL.Path == "/api" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			fmt.Fprint(w, `<input type="search" name="q" onchange="fetch('/api')"><script>fetch('/api')</script>`)
		})
		if !errors.Is(err, ErrRefused) || s.count("/api") != 1 || len(x.Trials) != 0 || len(x.Recording.Calls) != 2 {
			t.Error(err, s.all(), dump(x))
		}
	})
}

// What makes no difference is not confirmed, and what nothing in the page changes is only a guess.
func TestExploreDoubtsWithBrowser(t *testing.T) {
	t.Parallel()
	x, _, err := explore(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		if r.URL.Path == "/api" {
			reply(w, map[string]any{"asked": r.URL.RawQuery, "items": stationsOf("", "", 0, 5)})
			return
		}
		fmt.Fprint(w, `<select name="order" onchange="load(this.value)"><option value="a">Near</option><option value="b">Far</option></select><div id="list"></div><script>`+draw+`
const load=async o=>show((await(await fetch('/api?page=1&day=2027-01-02&order='+o)).json()).items);load('a')</script>`)
	})
	if err != nil || len(x.Data) != 1 {
		t.Fatal(err, dump(x))
	}
	if got := told(x.Data[0]); !slices.Equal(got, []string{"choice query order ?", "date query day ?", "page query page ?"}) {
		t.Error(got)
	}
	for _, p := range x.Data[0].Parameters {
		if p.Note == "" {
			t.Errorf("%+v", p)
		}
	}
}

// A page that is only a search box, whose answers have pages of their own.
func TestExploreOnlyASearchWithBrowser(t *testing.T) {
	t.Parallel()
	x, _, err := explore(t, func(w http.ResponseWriter, r *http.Request, body string) {
		if r.URL.Path == "/search" {
			var ask struct {
				Text string
				From int
			}
			_ = json.Unmarshal([]byte(body), &ask)
			reply(w, map[string]any{"found": stationsOf("", cmp.Or(ask.Text, "none"), ask.From, 2)})
			return
		}
		fmt.Fprint(w, `<nav><a href="/1">Lima</a> <a href="/2">Quito</a></nav><form onsubmit="event.preventDefault();state.q=this.q.value;from=0;load()"><input type="search" name="q"></form><div id="list"></div><a href="#" class="next" onclick="from+=2;load()">+</a><script>`+draw+`let from=0;
const load=async()=>show((await(await fetch('/search',{method:'POST',body:JSON.stringify({text:state.q,from})})).json()).found)</script>`)
	})
	if err != nil || len(x.Data) != 1 {
		t.Fatal(err, dump(x))
	}
	got := told(x.Data[0])
	if !slices.Equal(got, []string{"offset body .from", "words body .text"}) {
		t.Error(got, dump(x.Data), dump(x.Trials))
	}
}

func TestReading(t *testing.T) {
	x := &explorer{site: "https://www.shop.test/", hosts: map[string]bool{"data.other.test": true}, doing: &act{kind: KindWords, values: []string{"maple"}},
		reads: map[string]bool{endpoint(Call{Method: "POST", URL: "https://data.other.test/g", Body: `{"operationName":"List"}`}) + "/g": true}}
	for _, c := range []struct {
		method, url, body string
		kind              network.ResourceType
		sends, want       bool
	}{
		{"GET", "https://cdn.other.test/a.js", "", network.ResourceTypeScript, false, true},
		{"GET", "https://shop.test/?q=maple", "", network.ResourceTypeDocument, false, true},
		{"GET", "https://other.test/?q=maple", "", network.ResourceTypeDocument, false, false},
		{"POST", "https://data.other.test/g", `{"operationName":"List","v":2}`, network.ResourceTypeFetch, true, true},
		{"POST", "https://data.other.test/g", `{"operationName":"Save","v":2}`, network.ResourceTypeFetch, true, false},
		{"POST", "https://data.other.test/g", `{"operationName":"List","query":"mutation List { a }"}`, network.ResourceTypeFetch, true, false},
		{"POST", "https://api.shop.test/search", `{"q":"maple"}`, network.ResourceTypeXHR, true, true},
		{"POST", "https://api.shop.test/search", `{"q":"cedar"}`, network.ResourceTypeXHR, true, false},
		{"POST", "https://api.shop.test/search?q=maple", "", network.ResourceTypeXHR, true, false}, // its body was not told
		{"POST", "https://shop.test/search", "q=maple", network.ResourceTypeDocument, true, false},
		{"POST", "https://stats.test/search", `{"q":"maple"}`, network.ResourceTypePing, true, false},
		{"DELETE", "https://shop.test/search?q=maple", "", network.ResourceTypeXHR, false, false},
	} {
		if got := x.reading(Call{Method: c.method, URL: c.url, Body: c.body}, c.kind, true, c.sends); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func TestSpots(t *testing.T) {
	c := Call{URL: `https://shop.test/a%20b/c?q=x&tag=1&tag=2&v={"page":3,"in":["lima"]}`, Body: "n=5&w=two+words"}
	got := []string{}
	for _, s := range spots(c) {
		got = append(got, strings.Join(append([]string{s.In, s.Name}, s.Path...), " ")+"="+s.value)
	}
	want := []string{"path 1=a b", "path 2=c", "query q=x", "query tag 0=1", "query tag 1=2", "query v in 0=lima", "query v page=3", "body n=5", "body w=two words"}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if k, ok := (&explorer{words: spec.DefaultVocabulary()}).guess(spot{Place{In: "query", Name: "q"}, "x"}); !ok || k != KindWords {
		t.Error(k, ok)
	}
}

func TestExplains(t *testing.T) {
	page := &act{kind: KindPage}
	lima := &act{kind: KindChoice, values: []string{"7", "San José", "san-jose"}}
	words := &act{kind: KindWords, values: []string{"maple"}}
	for _, c := range []struct {
		a        *act
		was, now string
		sample   string
		kind     ParameterKind
		written  string
	}{
		{page, "1", "2", "", KindPage, ""},
		{page, "", "2", "", KindPage, ""},
		{page, "20", "40", "", KindOffset, ""},
		{page, "", "20", "", KindOffset, ""},
		{page, "3", "1", "", "", ""},
		{page, "1700000001", "1700000009", "", "", ""},
		{page, "", "eyJh/1", `{"next":"eyJh\/1"}`, KindCursor, ""},
		{page, "", "other", "", "", ""},
		{page, "104", "1980", `[{"id":1980}]`, KindCursor, ""},
		{lima, "6", "7", "", KindChoice, ""},
		{lima, "x", "San Jose", "", KindChoice, ""},
		{lima, "x", "san-jose", "", KindChoice, ""},
		{lima, "x", "17", "", "", ""},
		{lima, "x", "in-san-jose.html", "", KindChoice, "in-{}.html"},
		{words, "", "name:Maple*", "", KindWords, "name:{}*"},
		{words, "cedar", "map", "", "", ""},
	} {
		kind, _, written, ok := c.a.explains(c.was, c.now, true, c.sample, 20)
		if kind != c.kind || written != c.written || ok != (c.kind != "") {
			t.Errorf("%q to %q: %q %q %v", c.was, c.now, kind, written, ok)
		}
	}
}
