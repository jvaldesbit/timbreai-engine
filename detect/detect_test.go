package detect

import (
	"net/http"
	"slices"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

func TestPageNamesTheSystem(t *testing.T) {
	cases := map[string]struct {
		header http.Header
		body   string
		want   string
		read   bool
	}{
		"shopify":     {http.Header{"X-Shopid": {"1"}}, `<script src="https://cdn.shopify.com/s/files/a.js">`, "shopify", true},
		"vtex":        {nil, `<link href="https://shop.vtexassets.com/_v/public/x.css">`, "vtex", true},
		"woocommerce": {nil, `<body class="woocommerce-no-js"><link href="/wp-content/plugins/woocommerce/a.css">`, "woocommerce", true},
		"tiendanube":  {nil, `<script>LS.store = {id: 1}</script><img src="https://acdn.mitiendanube.com/x.png">`, "tiendanube", true},
		"magento":     {http.Header{"Set-Cookie": {"mage-cache-sessid=true; path=/"}}, `<script type="text/x-magento-init">{}</script>`, "magento", true},
		"prestashop":  {nil, `<meta name="generator" content="PrestaShop">`, "prestashop", true},
		"next":        {http.Header{"X-Powered-By": {"Next.js"}}, `<script id="__NEXT_DATA__">{}</script>`, "nextjs", false},
	}
	for name, c := range cases {
		got := Page(c.header, []byte(c.body), nil)
		if len(got) == 0 || got[0].ID != c.want || got[0].Readable != c.read {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

func TestShopSystemComesBeforeItsCMS(t *testing.T) {
	got := Page(nil, []byte(`<link href="/wp-content/plugins/woocommerce/a.css"><script src="/wp-includes/x.js">`), nil)
	if len(got) != 2 || got[0].ID != "woocommerce" || got[1].ID != "wordpress" {
		t.Fatalf("got %+v", got)
	}
}

// Both keep their files in a folder whose name begins the same.
func TestStaticFoldersTellTheirSystem(t *testing.T) {
	for body, want := range map[string]string{
		`<link href="https://static1.squarespace.com/static/versioned-site-css/1/site.css">`: "squarespace",
		`<link href="/static/version1735689600/frontend/a/b/en_US/css/styles.css">`:          "magento",
	} {
		if got := Page(nil, []byte(body), nil); len(got) != 1 || got[0].ID != want {
			t.Errorf("%s: %+v", want, got)
		}
	}
}

func TestNothingKnown(t *testing.T) {
	if got := Page(nil, []byte(`<html><body>Hello</body></html>`), nil); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestSignaturesAreWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range Signatures() {
		if s.ID == "" || s.Name == "" || s.Kind == "" || seen[s.ID] || len(s.HTML)+len(s.Headers)+len(s.Cookies) == 0 {
			t.Errorf("bad signature: %+v", s)
		}
		seen[s.ID] = true
	}
	if len(seen) < 20 {
		t.Fatalf("only %d signatures were read", len(seen))
	}
}

func TestReadableIsWhatTheEngineReads(t *testing.T) {
	page := []byte(`<link href="/wp-content/plugins/woocommerce/a.css"><script>demandware.static</script>`)
	read := func(d Detector) (out []string) {
		for _, m := range d.Page(nil, page) {
			if m.Readable {
				out = append(out, m.ID)
			}
		}
		return out
	}
	rules := spec.RuleFiles()
	mine := spec.Platform{Name: "salesforce_commerce"} // the name of a rule has no hyphens
	for name, c := range map[string]struct {
		d    Detector
		want []string
	}{
		"as it comes":  {Detector{}, []string{"woocommerce"}},
		"no platforms": {For(spec.Rules{}), nil},
		"one more":     {For(spec.Rules{Platforms: append(slices.Clone(rules.Platforms), mine)}), []string{"woocommerce", "salesforce-commerce"}},
	} {
		if got := read(c.d); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestSignaturesOfYours(t *testing.T) {
	for _, raw := range []string{`{}`, `[{"id":"x","name":"X","kind":"cms"}]`, `[{"id":"x","name":"X","kind":"cms","html":[""]}]`, `[{"id":"x","name":"X","html":["x-made"]}]`, `[{"other":1}]`} {
		if _, err := ParseSignatures([]byte(raw)); err == nil {
			t.Error("accepted", raw)
		}
	}
	mine, err := ParseSignatures([]byte(`[{"id":"shopify","name":"Mine","kind":"commerce","html":["made-by-me"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	d := For(spec.RuleFiles(), mine...)
	if got := d.Page(nil, []byte("made-by-me")); len(got) != 1 || got[0].Name != "Mine" || !got[0].Readable || len(d.Signatures) != len(Signatures()) {
		t.Errorf("%+v", got)
	}
	if _, err := ParseSignatures(builtin); err != nil {
		t.Error(err)
	}
}
