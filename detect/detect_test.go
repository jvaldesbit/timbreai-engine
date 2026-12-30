package detect

import (
	"net/http"
	"testing"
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
		"tiendanube":  {nil, `<script>LS.store = {id: 1}</script><img src="https://acdn.mitiendanube.com/x.png">`, "tiendanube", false},
		"magento":     {http.Header{"Set-Cookie": {"mage-cache-sessid=true; path=/"}}, `<script type="text/x-magento-init">{}</script>`, "magento", false},
		"prestashop":  {nil, `<meta name="generator" content="PrestaShop">`, "prestashop", false},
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
