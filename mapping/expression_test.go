package mapping

import (
	"testing"
	"time"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// What a site answers never changes where a request or a link goes.
func TestAddressesStayInTheirPlace(t *testing.T) {
	link, err := dialectOf(spec.Settings{}).template("https://a.co/p/{x.id}/{x.n}", []string{"x"})
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"7": "https://a.co/p/7/1", "..": "", "a/b": "", "a?b": "", "a#b": "", "a b": "", "": "", "a\\b": "", "a\nb": ""} {
		if got, err := link(Scope{"x": map[string]any{"id": id, "n": 1.0}}); err != nil || got != want {
			t.Errorf("%q gave %q %v", id, got, err)
		}
	}
}

func TestExpressions(t *testing.T) {
	x := map[string]any{"day": "2026-12-25T02:30:00.000Z", "ms": "/Date(1798050600000)/", "big": 1026.0, "zero": 0.0, "name": "Río Azul", "min": "150 min", "fake": "3000000",
		"kinds": []any{map[string]any{"name": "Drama"}, map[string]any{"name": ""}, map[string]any{"name": "Terror"}}}
	lang := dialectOf(spec.Settings{Zone: time.FixedZone("west", -5*3600)})
	for s, want := range map[string]string{
		"day(x.day)": "2026-12-24", "hour(x.day)": "9:30 PM", "utchour(x.day)": "2:30 AM", "cut(x.day, 4)": "2026", "msday(x.ms, -6)": "2026-12-23", "positive(x.big)": "1026",
		"positive(x.zero)": "", "uuid(x.day)": "", "join(map(x.kinds, .name), ', ')": "Drama, Terror", "slug(x.name)": "rio-azul", "x.lost.deep": "", "upper(x.lost)": "", "join(x.lost, ', ')": "",
		"before(x.min, 'min')": "150", "phone(x.fake)": "", "lower(upper(x.name))": "río azul", "day(x.name)": "",
		"nearday('2026-12-23', 1, 4)": "2027-01-04", "nearday('2027-01-02', 12, 30)": "2026-12-30", "nextdays('2026-12-31', 2)[1].date": "2027-01-01",
	} {
		f, _, err := lang.expression(s, []string{"x"})
		if err != nil {
			t.Fatal(err)
		}
		v, err := f(Scope{"x": x})
		if got := spec.CleanLine(Text(v)); err != nil || got != want {
			t.Errorf("%s gave %q %v, not %q", s, got, err, want)
		}
	}
}

func TestWhatPeopleWrite(t *testing.T) {
	for s, want := range map[string]int{"7:30 PM": 1170, "19:30": 1170, "7 p. m.": 1140, "12:05 AM": 5, "12:00 p.m.": 720,
		"19h30": 1170, "19 h 30": 1170, "19h": 1140, "19.30": 1170, "19:30 Uhr": 1170, "19 Uhr": 1140, "19:30:00": 1170, "kl. 19.30": 1170, "19:30 hs": 1170, "7.30pm": 1170, "19時30分": 1170, "午後7時30分": 1170, "오후 7:30": 1170} {
		if n, ok := Minutes(s); !ok || n != want {
			t.Error(s, n, ok)
		}
	}
	for _, s := range []string{"", "tonight", "25:00", "13 PM", "7:99", "19.5", "1930", "AM 7 PM", "19:30 or later"} {
		if _, ok := Minutes(s); ok {
			t.Error("took", s)
		}
	}
	tools, err := CompileTools(spec.RuleFiles().Toolsets)
	if err != nil {
		t.Fatal(err)
	}
	x, _ := tools.Tool(spec.ToolSeats)
	if in, err := x.take(spec.Settings{}.Filled(), nil, map[string]string{"seats": "f10, F-11; f 12,F10"}, "en"); err != nil || len(in["seats"].([]any)) != 3 || in["seats"].([]any)[1] != "F11" {
		t.Error(in, err)
	}
	if _, err := x.take(spec.Settings{}.Filled(), nil, map[string]string{"seats": "the good ones"}, "en"); err == nil {
		t.Error("took words for seats")
	}
}

// The daily check quotes a show it has just found; without showtimes, it asks for the rates of a theater.
func TestTries(t *testing.T) {
	tools, err := CompileTools(spec.RuleFiles().Toolsets)
	if err != nil {
		t.Fatal(err)
	}
	movies := map[string]any{"movies": []any{map[string]any{"title": "Dune", "showing": true}}}
	shows := map[string]any{"movie": "Dune", "date": "2026-12-25", "theaters": []any{
		map[string]any{"name": "Bima", "shows": []any{map[string]any{"times": []any{}}}},
		map[string]any{"name": "Salitre", "shows": []any{map[string]any{"format": "2D", "room": "Sala 1", "times": []any{"6:15 PM"}}}}}}
	places := map[string]any{"offices": []any{map[string]any{"name": "Multiplaza"}}}
	for _, x := range []struct{ answers, want map[string]map[string]any }{
		{map[string]map[string]any{"list_movies": movies, "get_showtimes": shows}, map[string]map[string]any{"": {"movie": "Dune", "theater": "Salitre", "date": "2026-12-25", "time": "6:15 PM", "format": "2D Sala 1"}}},
		{map[string]map[string]any{"list_movies": movies, "find_offices": places}, map[string]map[string]any{"": {"movie": "Dune", "theater": "Multiplaza"}}},
	} {
		got := tools.Tries(spec.ToolTickets, nil, x.answers, time.Now())
		if len(got) != 1 || len(got[0]) != len(x.want[""]) {
			t.Fatal(got)
		}
		for k, v := range x.want[""] {
			if got[0][k] != v {
				t.Error(k, got[0][k], v)
			}
		}
	}
	own := []map[string]string{{"from": "Bogota", "date": "{nextdays(today, 2)[1].date}"}}
	if got := tools.Tries(spec.ToolTickets, own, nil, time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)); len(got) != 1 || got[0]["from"] != "Bogota" || got[0]["date"] != "2027-01-01" {
		t.Error("a site says what to try:", got)
	}
	if got := tools.Tries(spec.ToolShowtimes, nil, nil, time.Now()); len(got) != 0 {
		t.Error("tried without knowing any movie:", got)
	}
}
