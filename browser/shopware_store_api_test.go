package browser

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

const (
	swKey    = "SWSCAAAABBBBCCCCDDDDEEEE12"
	swSwiss  = "SWSCZZZZYYYYXXXXWWWWVVVV34"
	swParent = "0123456789abcdef0123456789abcdef"
)

// shopwareKeyed is a product page with its choices inside the form that changes the variant, and what the theme prints.
func shopwareKeyed(printed string) string {
	page := strings.Replace(shopwareNew(true), `<fieldset`, `<form data-variant-switch="true" data-variant-switch-options="{&quot;url&quot;:&quot;https:\/\/shop.test\/detail\/`+swParent+`\/switch&quot;}"><fieldset`, 1)
	return strings.Replace(page, `</select></div>`, `</select></div></form>`, 1) + `<script>window.accessKey = '` + printed + `';</script>`
}

// What the Store API answers: a variant with its price, one with a former price and sold out, one with a price by quantity, one without
// a price for everybody, and one whose options the page does not have.
const shopwareElements = `{"apiAlias":"dal_entity_search_result","total":6,"elements":[
	{"id":"0a14","optionIds":["4","2"],"available":true,"calculatedPrice":{"unitPrice":9,"listPrice":null},"calculatedPrices":[{"unitPrice":11.5,"quantity":9},{"unitPrice":9,"quantity":10}]},
	{"id":"0a11","optionIds":["1","4"],"available":true,"calculatedPrice":{"unitPrice":1234.56,"listPrice":{"price":1500}},"calculatedPrices":[]},
	{"id":"0a12","optionIds":["3","1"],"available":false,"calculatedPrice":{"unitPrice":10,"listPrice":{"price":12.5}},"calculatedPrices":[]},
	{"id":"0a15","optionIds":["2","3"],"calculatedPrice":{"unitPrice":0,"listPrice":null}},
	{"id":"0a16","optionIds":["8","9"],"available":true,"calculatedPrice":{"unitPrice":7},"calculatedPrices":[]}]}`

func TestShopwareStoreAPI(t *testing.T) {
	shown := spec.Variant{ID: "0a11", Name: "White / M", Price: "1234.56", ListPrice: "1500", Available: new(true)}
	every := []spec.Variant{shown, {ID: "0a14", Name: "Black / M", Price: "11.5", Available: new(true)},
		{ID: "0a12", Name: "White / S", Price: "10", ListPrice: "12.5", Available: new(false)}, {ID: "0a15", Name: "Black / S"}}
	alone := []spec.Variant{shown}
	for name, c := range map[string]struct {
		page   string
		status int
		answer string
		asks   int // of the Store API
		want   []spec.Variant
	}{
		"every variant":              {shopwareKeyed(swKey), 200, shopwareElements, 1, every},
		"the page prints no key":     {shopwareKeyed(""), 200, shopwareElements, 0, alone},
		"it prints two":              {shopwareKeyed(swKey + " " + swSwiss), 200, shopwareElements, 0, alone},
		"it prints one of a program": {shopwareKeyed("SWIA" + swKey[4:]), 200, shopwareElements, 0, alone},
		"a product without variants": {strings.Replace(shopwareKeyed(swKey), "data-variant-switch-options", "data-x", 1), 200, shopwareElements, 0, alone},
		"the shop refuses":           {shopwareKeyed(swKey), 401, `{"errors":[{"detail":"` + swKey + `"}]}`, 1, alone},
		"the shop asks to wait":      {shopwareKeyed(swKey), 429, ``, 1, alone},
		"it is not there":            {shopwareKeyed(swKey), 404, ``, 1, alone},
		"it is not data":             {shopwareKeyed(swKey), 200, `<html>`, 1, alone},
		"nothing in it":              {shopwareKeyed(swKey), 200, `{"elements":[]}`, 1, alone},
		"something else in it":       {shopwareKeyed(swKey), 200, `{"elements":{"a":1}}`, 1, alone},
		"prices in another currency": {shopwareKeyed(swKey), 200, strings.Replace(shopwareElements, "1234.56", "1300", 1), 1, alone},
	} {
		asks := 0
		_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/":
				fmt.Fprint(w, shopwareHome)
			case "/Linen-shirt/SW10.1":
				if r.Header.Get("sw-access-key") != "" {
					t.Error(name, "the page was asked for with the key")
				}
				fmt.Fprint(w, c.page)
			case "/store-api/product":
				asks++
				var in struct {
					Limit  int
					Filter []map[string]string
				}
				if err := json.NewDecoder(r.Body).Decode(&in); err != nil || r.Method != http.MethodPost || in.Limit != 100 ||
					!reflect.DeepEqual(in.Filter, []map[string]string{{"type": "equals", "field": "parentId", "value": swParent}}) {
					t.Error(name, r.Method, in, err)
				}
				if r.Header.Get("sw-access-key") != swKey || r.Header.Get("sw-context-token")+r.Header.Get("Cookie")+r.Header.Get("Authorization") != "" {
					t.Error(name, r.Header)
				}
				w.WriteHeader(c.status)
				fmt.Fprint(w, c.answer)
			default:
				t.Error(name, r.URL)
			}
		})
		l := New("", "")
		l.learner.Fetch = web
		e, err := engine.New(engine.WithSender(web), engine.WithLearner(l))
		if err != nil {
			t.Fatal(err)
		}
		res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test/Linen-shirt/SW10.1"})
		if err != nil {
			t.Error(name, err)
			continue
		}
		if got := res.Data["product"].(spec.Product).Variants; !reflect.DeepEqual(got, c.want) || asks != c.asks {
			t.Errorf("%s: %+v in %d requests", name, got, asks)
		}
		if raw, err := json.Marshal(res); err != nil || strings.Contains(string(raw), swKey) {
			t.Errorf("%s: the answer shows the key: %s %v", name, raw, err)
		}
	}
}

// A theme can leave its groups without a title: the options are read all the same, and no attribute comes without a name.
func TestShopwareGroupWithoutTitle(t *testing.T) {
	page := strings.NewReplacer("product-detail-configurator-group-title", "x").Replace(shopwareKeyed(""))
	e, _ := shopwareEngine(t, "DE", nil, map[string]string{"/shirt": page})
	res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test/shirt"})
	if err != nil {
		t.Fatal(err)
	}
	p := res.Data["product"].(spec.Product)
	if len(p.Variants) != 1 || p.Variants[0].Name != "White / M" || !reflect.DeepEqual(p.Attributes, []spec.Attribute{{Name: "Fabric", Value: "Linen, Cotton"}}) {
		t.Errorf("%+v", p)
	}
}

// Two shops of one host ask the same with their own keys: what one was answered is not for the other. And a key does not
// follow a redirect, not even to the same company.
func TestShopwareKeyStaysInItsShop(t *testing.T) {
	var keys []string
	moved := false
	_, web := shop(t, func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("sw-access-key")
		switch {
		case r.Host != "shop.test":
			t.Error("it left its host:", r.Host, r.URL, key)
		case r.URL.Path == "/":
			fmt.Fprint(w, shopwareHome)
		case r.URL.Path == "/de/shirt":
			fmt.Fprint(w, shopwareKeyed(swKey))
		case r.URL.Path == "/ch/shirt":
			fmt.Fprint(w, shopwareKeyed(swSwiss))
		case r.URL.Path == "/store-api/product" && moved:
			http.Redirect(w, r, "https://api.shop.test/store-api/product", http.StatusTemporaryRedirect)
		case r.URL.Path == "/store-api/product":
			keys = append(keys, key)
			price := map[string]string{swKey: `"unitPrice":10`, swSwiss: `"unitPrice":20`}[key]
			fmt.Fprint(w, strings.Replace(shopwareElements, `"unitPrice":10`, price, 1))
		default:
			t.Error(r.URL)
		}
	})
	price := func(e *engine.Engine, at string) string {
		res, err := e.Use(t.Context(), "shop.test", spec.ToolProduct, map[string]string{"product": "https://shop.test" + at})
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range res.Data["product"].(spec.Product).Variants {
			if v.ID == "0a12" {
				return v.Price
			}
		}
		return ""
	}
	fresh := func() *engine.Engine {
		l := New("", "")
		l.learner.Fetch = web
		e, err := engine.New(engine.WithSender(web), engine.WithLearner(l))
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := fresh()
	for _, c := range [][2]string{{"/de/shirt", "10"}, {"/ch/shirt", "20"}, {"/de/shirt", "10"}} {
		if got := price(e, c[0]); got != c[1] {
			t.Errorf("%s: %q, not %q", c[0], got, c[1])
		}
	}
	if !reflect.DeepEqual(keys, []string{swKey, swSwiss}) {
		t.Error("each shop is asked once, with its key:", keys)
	}
	moved = true
	if got := price(fresh(), "/de/shirt"); got != "" {
		t.Error("it followed the redirect:", got)
	}
}
