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
		"prestashop":  {nil, `<meta name="generator" content="PrestaShop"><script>var prestashop = {};</script>`, "prestashop", true},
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

// A system that is known, and a shop of it that is read, are two things: the signs of its platform file tell the second.
func TestMadeWithASystemIsNotAShopThatIsRead(t *testing.T) {
	for name, c := range map[string]struct{ id, body, sign string }{
		"wix without a shop":     {"wix", `<img src="https://static.wixstatic.com/media/a.png">`, `<script src="/wixstores-client-gallery/a.js"></script>`},
		"webflow without a shop": {"webflow", `<html data-wf-site="1">`, `<div data-node-type="commerce-cart-wrapper">`},
		"ecwid in another site":  {"ecwid", `<script src="https://app.ecwid.com/script.js?1"></script>`, `<body class="ec-instant-site">`},
	} {
		if got := Page(nil, []byte(c.body), nil); len(got) != 1 || got[0].ID != c.id || !got[0].Supported || got[0].Readable {
			t.Errorf("%s: %+v", name, got)
		}
		if got := Page(nil, []byte(c.body+c.sign), nil); len(got) != 1 || got[0].ID != c.id || !got[0].Supported || !got[0].Readable {
			t.Errorf("the shop of %s: %+v", name, got)
		}
	}
	if got := Page(nil, []byte("demandware.static"), nil); len(got) != 1 || got[0].Supported || got[0].Readable {
		t.Errorf("no file reads it: %+v", got)
	}
}

// Whatever the platform file, detect says that a site is readable when the learner knows it by the same page.
func TestEveryPlatformGoesByItsSigns(t *testing.T) {
	sigs := []Signature{}
	for _, p := range spec.RuleFiles().Platforms {
		sigs = append(sigs, Signature{ID: p.Name, Name: p.Title, Kind: "commerce", HTML: []string{"made-by-" + p.Name + "."}})
	}
	for _, p := range spec.RuleFiles().Platforms {
		at := "made-by-" + p.Name + "."
		for _, page := range append([]string{""}, p.Learn.Signs...) {
			page = at + page
			if got := Page(nil, []byte(page), sigs); len(got) != 1 || !got[0].Supported || got[0].Readable != p.Learn.In([]byte(page)) {
				t.Errorf("%s: %+v", page, got)
			}
		}
	}
	// A file that says nothing of learn takes the signs of the one it replaces, and one without signs reads every site of its system.
	for raw, want := range map[string]bool{`{"name":"wix","title":"Mine","reads":{}}`: false, `{"name":"wix","title":"Mine","learn":{},"reads":{}}`: true} {
		p, err := spec.ParsePlatform([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if got := For(spec.Rules{Platforms: []spec.Platform{p}}).Page(nil, []byte("static.wixstatic.com")); len(got) != 1 || !got[0].Supported || got[0].Readable != want {
			t.Errorf("%s: %+v", raw, got)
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
	if got := d.Page(nil, []byte("made-by-me cdn.shopify.com")); len(got) != 1 || got[0].Name != "Mine" || !got[0].Readable || len(d.Signatures) != len(Signatures()) {
		t.Errorf("%+v", got)
	}
	if _, err := ParseSignatures(builtin); err != nil {
		t.Error(err)
	}
}
