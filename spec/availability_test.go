package spec

import "testing"

func TestWhatToOfferFirst(t *testing.T) {
	yes, no, untold := Variant{Available: new(true)}, Variant{Available: new(false)}, Variant{}
	for _, x := range []struct {
		list []Variant
		want int
	}{
		{[]Variant{no, untold, yes}, 2}, {[]Variant{no, untold, untold}, 1}, {[]Variant{no, no}, -1}, {nil, -1},
	} {
		if got := FirstToOffer(x.list); got != x.want {
			t.Errorf("%+v: %d instead of %d", x.list, got, x.want)
		}
	}
	if yes.SoldOut() || untold.SoldOut() || !no.SoldOut() {
		t.Error("only a shop that says no is sold out")
	}
}
