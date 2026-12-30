package browser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Two engines share one browser service, and it works for each one from its own country and in its language.
func TestTheServiceKnowsWhoAsks(t *testing.T) {
	var service Learner
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := service.Asked(r).Settings
		fmt.Fprintf(w, `{"said":"%s %s"}`, s.Locale(), s.UserAgent)
	}))
	defer srv.Close()
	base := New(srv.URL, "token")
	var wg sync.WaitGroup
	for want, s := range map[string]spec.Settings{"es-MX one/1": {Country: "MX", Language: "es", UserAgent: "one/1"}, "pt-BR two/2": {Country: "BR", Language: "pt", UserAgent: "two/2"}} {
		e := base.For(s).(*Engine)
		wg.Go(func() {
			var out struct{ Said string }
			if err := e.Ask(t.Context(), "/mine", map[string]string{}, &out); err != nil || out.Said != want {
				t.Error(out, err)
			}
		})
	}
	wg.Wait()
}

func TestTheServiceKeepsItsOwnWhenNobodySays(t *testing.T) {
	mine := Learner{}.With(spec.Settings{Country: "CO", Language: "es"})
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	if s := mine.Asked(r).Settings; s.Locale() != "es-CO" {
		t.Error(s.Locale())
	}
	r.Header.Set("Engine-Country", "Nowhere")
	if s := mine.Asked(r).Settings; s.Locale() != "es-CO" {
		t.Error("it took a country that does not exist:", s.Locale())
	}
}

// The engine gives its settings to a learner that has none, and leaves the ones that somebody gave it.
func TestForDoesNotTakeWhatWithGave(t *testing.T) {
	theirs := spec.Settings{Country: "BR", Language: "pt"}
	if got := New("", "").For(theirs).(*Engine).learner.Settings; got.Locale() != "pt-BR" {
		t.Error(got.Locale())
	}
	mine := New("", "").With(spec.Settings{Country: "MX", Language: "es"})
	if got := mine.For(theirs).(*Engine).learner.Settings; got.Locale() != "es-MX" {
		t.Error(got.Locale())
	}
}
