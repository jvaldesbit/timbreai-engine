package ucp_test

import (
	"slices"
	"testing"
)

// The protocol has no word for what a shop does not tell: the field is left out and a note says why.
func TestAvailabilityThatTheShopDoesNotTell(t *testing.T) {
	valid := official(t)
	s, w := town(t, nil)
	const tea = "https://teas.example/p/quiet"
	w.pages["https://teas.example/d?id=quiet"] = `{"name":"Quiet","url":"` + tea + `","sizes":[{"id":"s","name":"50 g","price":"980","stock":false},{"id":"m","name":"100 g","price":"1800"}]}`
	w.pages["https://teas.example/s?q=quiet"] = `[{"name":"Quiet","url":"` + tea + `","price":"980"}]`

	a := rest(t, s, "/catalog/product", `{"id":"`+tea+`"}`)
	valid("shopping/catalog_lookup.json#/$defs/get_product_response", a.body)
	first, second := at(a.body, "product", "variants", 0).(obj), at(a.body, "product", "variants", 1)
	if _, told := first["availability"]; told || first["id"] != tea+"#variant=m" || at(second, "availability", "status") != "out_of_stock" {
		t.Error(a.body)
	}
	if got := codes(at(a.body, "messages")); !slices.Equal(got, []string{"availability_not_told"}) {
		t.Error(got)
	}

	a = rest(t, s, "/catalog/lookup", `{"ids":["`+tea+`"]}`)
	valid("shopping/catalog_lookup.json#/$defs/lookup_response", a.body)
	if got := codes(at(a.body, "messages")); !slices.Equal(got, []string{"availability_not_told"}) || at(a.body, "products", 0, "variants", 0, "availability") != nil {
		t.Error(a.body)
	}
	a = rest(t, s, "/catalog/lookup", `{"ids":["`+tea+`#variant=s"]}`) // the shop does tell about this one
	if got := codes(at(a.body, "messages")); len(got) != 0 || at(a.body, "products", 0, "variants", 0, "availability", "available") != false {
		t.Error(a.body)
	}

	a = rest(t, s, "/catalog/search", `{"query":"quiet"}`)
	found := false
	for i := range size(at(a.body, "products")) {
		if at(a.body, "products", i, "id") == tea {
			found = true
			if at(a.body, "products", i, "variants", 0, "availability") != nil {
				t.Error(a.body)
			}
		}
	}
	if !found {
		t.Error(a.body)
	}
}
