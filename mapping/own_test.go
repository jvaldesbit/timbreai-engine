package mapping

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// An invented trade that changes something, to try what the engine imposes on all of them.
func tableTools(change func(*spec.ToolProgram)) (sets []spec.Toolset, does map[string]spec.Read) {
	p := spec.ToolProgram{SiteTool: spec.SiteTool{Name: "book", Effect: spec.KindWrite, Login: true,
		Input:  []spec.ActionField{{Name: "size"}, {Name: "confirm"}},
		Output: []spec.ToolOutput{{Name: "code", Type: "text"}, {Name: "kept", Type: "boolean"}}},
		Ways: []spec.ToolWay{{Steps: []spec.ToolStep{
			{Confirm: "Book a table for {asked.size}."},
			{As: "table", Do: "table", With: map[string]string{"size": "asked.size"}, Ask: "size", Say: "There is none for {asked.size}."},
			{As: "dish", Do: "dish", With: map[string]string{"table": "table"}},
			{As: "bill", Do: "bill", With: map[string]string{"table": "table"}, Covers: "table"},
			{Undo: true, When: "bill.id == 'none'"},
		}, Return: map[string]string{"code": "bill.id", "kept": "bill.id != 'none'"}}}}
	if change != nil {
		change(&p)
	}
	look := spec.ToolProgram{SiteTool: spec.SiteTool{Name: "look", Effect: spec.KindRead, Output: []spec.ToolOutput{{Name: "more", Type: "boolean"}, {Name: "id", Type: "text"}}},
		Ways: []spec.ToolWay{{Steps: []spec.ToolStep{{As: "menu", Read: "menu"}}, Return: map[string]string{"more": "has.table", "id": "menu[0].id"}}}}
	shape := func(given string) spec.ReadShape {
		return spec.ReadShape{Fields: []string{"id"}, Need: []string{"id"}, Given: []string{given}}
	}
	undo := spec.ActShape{ReadShape: spec.ReadShape{Given: []string{"done"}}}
	sets = []spec.Toolset{{Kind: "table", Reads: map[string]spec.ReadShape{"menu": {Fields: []string{"id"}, Need: []string{"id"}}}, Does: map[string]spec.ActShape{
		"table": {ReadShape: shape("size"), Undo: "free"}, "dish": {ReadShape: shape("table"), Undo: "no_dish"}, "bill": {ReadShape: shape("table"), Undo: "void"},
		"free": undo, "no_dish": undo, "void": undo}, Tools: []spec.ToolProgram{p, look}}}
	post := func(path, id string) spec.Read {
		return spec.Read{Request: spec.DefinitionRequest{Method: "POST", URL: "https://a.co/" + path}, Fields: map[string]string{"id": id}}
	}
	back := func(path string) spec.Read {
		return spec.Read{Request: spec.DefinitionRequest{Method: "DELETE", URL: "https://a.co/" + path + "/{done.id}"}}
	}
	return sets, map[string]spec.Read{"table": post("table", "root.id"), "dish": post("dish", "root.id"), "bill": post("bill", "root.id"),
		"free": back("table"), "no_dish": back("dish"), "void": back("bill")}
}

func menu(path string) map[string][]spec.Read {
	return map[string][]spec.Read{"menu": {{Request: spec.DefinitionRequest{URL: "https://a.co/" + path}, Each: []string{"[root] as x"}, Fields: map[string]string{"id": "x.id"}}}}
}

// asked is a World that answers from a function.
type asked func(context.Context, Request) ([]byte, error)

func (f asked) Ask(ctx context.Context, r Request) ([]byte, error) { return f(ctx, r) }
func (asked) Watch(context.Context, spec.PageWatch, time.Duration) ([]spec.PageAnswer, error) {
	return nil, spec.ErrPageUnreadable
}

func TestChangesNeedAYesAndAreTakenBack(t *testing.T) {
	sets, does := tableTools(nil)
	tools, err := CompileTools(sets)
	if err != nil {
		t.Fatal(err)
	}
	open, err := tools.Site("a.co", Scope{"site": "a.co"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := tools.Own(open, nil, does)
	if err != nil || len(tools.Offers(s)) != 0 || len(tools.OwnOffers(open)) != 0 || !slices.Equal(tools.OwnOffers(s), []string{"book"}) {
		t.Fatal(err, tools.OwnOffers(s))
	}
	for name, x := range map[string]struct {
		answers map[string]string // the ones that are not a plain yes; an empty one is a no
		did     string
		ok      bool
	}{
		"all well":             {nil, "POST /table, POST /dish, POST /bill", true},
		"no table":             {map[string]string{"POST /table": ""}, "POST /table", false},
		"the bill fails":       {map[string]string{"POST /bill": ""}, "POST /table, POST /dish, POST /bill, DELETE /dish/7, DELETE /table/7", false},
		"an answer without id": {map[string]string{"POST /bill": `{}`}, "POST /table, POST /dish, POST /bill, DELETE /dish/7, DELETE /table/7", false},
		"it goes back itself":  {map[string]string{"POST /bill": `{"id":"none"}`}, "POST /table, POST /dish, POST /bill, DELETE /bill/none, DELETE /dish/7", true},
	} {
		var did []string
		ctx, leave := context.WithCancel(t.Context())
		w := asked(func(c context.Context, r Request) ([]byte, error) {
			if c.Err() != nil || !r.Own {
				t.Error(name, "a request that cannot arrive, or that is not marked", c.Err(), r)
			}
			key := r.Method + " " + strings.TrimPrefix(r.URL, "https://a.co")
			did = append(did, key)
			if key == "POST /bill" {
				leave() // whoever asked is gone: what was done is taken back all the same
			}
			a, ok := x.answers[key]
			switch {
			case !ok:
				a = `{"id":7}`
			case a == "":
				return nil, Refused{Status: 409, Code: "FULL"}
			}
			return []byte(a), nil
		})
		in := map[string]string{"size": "4"}
		for _, wrong := range []string{"", "yes", "ffffffff"} {
			in["confirm"] = wrong
			res, err := tools.Run(ctx, w, s.Inside(), "book", in, time.Now())
			if err != nil || len(did) != 0 || res.Data["about_to"] != "Book a table for 4." {
				t.Fatal(name, "it did something without a yes", did, res, err)
			}
			if wrong == "ffffffff" {
				in["confirm"] = res.Data["confirm"].(string)
			}
		}
		if _, err := tools.Run(ctx, w, s, "book", in, time.Now()); !errors.Is(err, spec.ErrNotFound) || len(did) != 0 {
			t.Fatal("it changed something without being inside", did, err)
		}
		other := map[string]string{"size": "5", "confirm": in["confirm"]}
		if res, _ := tools.Run(ctx, w, s.Inside(), "book", other, time.Now()); len(did) != 0 || res.Data["about_to"] == nil {
			t.Fatal("a yes to four is not a yes to five")
		}
		res, err := tools.Run(ctx, w, s.Inside(), "book", in, time.Now())
		leave()
		if got := strings.Join(did, ", "); got != x.did || (err == nil) != x.ok || strings.Contains(fmt.Sprint(res.Data), "about_to") {
			t.Error(name, got, res, err)
		}
	}
}

func TestToolsThatChangeThingsAreChecked(t *testing.T) {
	for want, spoil := range map[string]func(*spec.ToolProgram){
		"after a confirm": func(p *spec.ToolProgram) { p.Ways[0].Steps = p.Ways[0].Steps[1:] },
		"no when":         func(p *spec.ToolProgram) { p.Ways[0].Steps[0].When = "false" },
		"called confirm":  func(p *spec.ToolProgram) { p.Input = p.Input[:1] },
		"does not say":    func(p *spec.ToolProgram) { p.Effect = spec.KindRead },
		"that it writes":  func(p *spec.ToolProgram) { p.Login = false },
		"covers":          func(p *spec.ToolProgram) { p.Ways[0].Steps[3].Covers = "chair" },
		"something else":  func(p *spec.ToolProgram) { p.Ways[0].Steps[2].With["more"] = "1" },
	} {
		sets, _ := tableTools(spoil)
		if _, err := CompileTools(sets); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	sets, _ := tableTools(nil)
	x := sets[0].Does["dish"]
	x.Undo = ""
	sets[0].Does["dish"] = x
	if _, err := CompileTools(sets); err == nil || !strings.Contains(err.Error(), "undoes it") {
		t.Error("a change that nothing undoes passed", err)
	}
}

// What is for one person goes before what is for everybody, only inside, and the site as it was does not change.
func TestOwnReadsOnlyInside(t *testing.T) {
	sets, does := tableTools(nil)
	tools, err := CompileTools(sets)
	if err != nil {
		t.Fatal(err)
	}
	open, err := tools.Site("a.co", Scope{"site": "a.co"}, menu("menu"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := tools.Own(open, menu("mine"), does)
	if err != nil {
		t.Fatal(err)
	}
	w := asked(func(_ context.Context, r Request) ([]byte, error) {
		return fmt.Appendf(nil, `{"id":"%s %t %d"}`, strings.TrimPrefix(r.URL, "https://a.co/"), r.Own, r.Keep/time.Minute), nil
	})
	for name, x := range map[string]struct {
		site *Site
		want string
	}{"open": {open, "map[id:menu false 10 more:false]"}, "open with more inside": {s, "map[id:menu false 10 more:true]"},
		"inside": {s.Inside(), "map[id:mine true 10 more:true]"}, "nothing inside": {open.Inside(), "map[id:menu false 10 more:false]"}} {
		if res, err := tools.Run(t.Context(), w, x.site, "look", nil, time.Now()); err != nil || fmt.Sprint(res.Data) != x.want {
			t.Error(name, res.Data, err)
		}
	}
}

func TestOwnIsChecked(t *testing.T) {
	sets, _ := tableTools(nil)
	tools, err := CompileTools(sets)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := tools.Site("a.co", Scope{}, nil)
	for want, spoil := range map[string]func(reads map[string][]spec.Read, does map[string]spec.Read){
		"which undoes it": func(_ map[string][]spec.Read, d map[string]spec.Read) { delete(d, "free") },
		"does: there is":  func(_ map[string][]spec.Read, d map[string]spec.Read) { d["pay"] = d["bill"] },
		"reads: there is": func(r map[string][]spec.Read, _ map[string]spec.Read) { r["cards"] = r["menu"] },
		"method:":         func(r map[string][]spec.Read, _ map[string]spec.Read) { r["menu"][0].Request.Method = "POST" },
		"no watch":        func(r map[string][]spec.Read, _ map[string]spec.Read) { r["menu"][0].Request.Keep = 60 },
		"stay on the site": func(_ map[string][]spec.Read, d map[string]spec.Read) {
			x := d["bill"]
			x.Request.URL = "https://b.co/bill"
			d["bill"] = x
		},
	} {
		_, does := tableTools(nil)
		reads := menu("mine")
		spoil(reads, does)
		if _, err := tools.Own(s, reads, does); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if _, err := tools.Site("a.co", Scope{}, map[string][]spec.Read{"menu": {{Request: spec.DefinitionRequest{Method: "POST", URL: "https://a.co/x"}, Each: []string{"[1] as x"}}}}); err == nil {
		t.Error("what is for everybody can change something")
	}
}

func TestCompile(t *testing.T) {
	v, err := Compile("split(user, '@')", "user")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := v(Scope{"user": "ana@a.co"}); err != nil || fmt.Sprint(got) != "[ana a.co]" {
		t.Error(got, err)
	}
	if v, err := Compile("other", "user"); err == nil || v != nil {
		t.Error("it named what is not there")
	}
	fill, err := CompileBody(map[string]any{"u": "{user}", "n": 1.0}, "user")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := fill(Scope{"user": 7}); err != nil || string(got) != `{"n":1,"u":7}` {
		t.Error(string(got), err)
	}
	if _, err := CompileBody(map[string]any{"u": "my {user}"}, "user"); err == nil {
		t.Error("a value that is half a hole passed")
	}
	for name, r := range map[string]spec.DefinitionRequest{"elsewhere": {URL: "https://b.co/x"}, "key": {URL: "https://a.co/x?token=1"}, "method": {URL: "https://a.co/x", Method: "DELETE"},
		"name": {URL: "https://a.co/{other}"}, "format": {URL: "https://a.co/x", Format: "html"}} {
		if CheckOwnRequest("a.co", r, "user") == nil {
			t.Error(name, "passed")
		}
	}
	if err := CheckOwnRequest("a.co", spec.DefinitionRequest{URL: "https://a.co/x", Body: map[string]any{"u": "{user}"}}, "user"); err != nil {
		t.Error(err)
	}
	if !NamesSecret("X-Api-Key") || NamesSecret("x-client") {
		t.Error("what a key is called")
	}
}
