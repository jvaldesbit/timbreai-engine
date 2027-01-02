package engine

import (
	"strconv"
	"testing"
	"time"

	"github.com/jvaldesbit/timbreai-engine/fetch"
)

// A few large pages take the place of many: what is kept never weighs more than a hundred of the usual ones.
func TestWhatIsKeptHasALimitInBytes(t *testing.T) {
	g := &Core{pages: map[string]page{}}
	body := make([]byte, fetch.MaxPage)
	for i := range 2 * maxPages {
		g.put(strconv.Itoa(i), body, time.Minute)
		g.put(strconv.Itoa(i), body, time.Minute) // the same one again takes the place of the first
		if _, ok := g.kept(strconv.Itoa(i)); !ok {
			t.Fatal("the last one is always kept")
		}
		sum := 0
		for _, p := range g.pages {
			sum += len(p.body)
		}
		if sum != g.held || sum > maxKept {
			t.Fatalf("%d pages weigh %d, and it counts %d", len(g.pages), sum, g.held)
		}
	}
	if len(g.pages) < 2 {
		t.Error("it keeps", len(g.pages))
	}
}
