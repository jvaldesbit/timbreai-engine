package engine_test

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// known is a learner that already worked out how a shop is asked. again counts the times it had to ask on its own.
type known struct {
	r     spec.Recipe
	again *int
}

func (k known) Learn(context.Context, string) (spec.Recipe, error) { return k.r, nil }

func (k known) Search(context.Context, string, spec.Recipe, string) (spec.ActionResult, error) {
	*k.again++
	return spec.ActionResult{Items: []spec.ResultItem{}}, nil
}

// noted remembers what was asked, and refuses everything when it is told to.
type noted struct {
	pages
	asked  *[]string
	status int
}

func (n noted) Send(ctx context.Context, r fetch.Request, jar http.CookieJar) (*fetch.Response, error) {
	*n.asked = append(*n.asked, r.URL)
	res, err := n.pages.Send(ctx, r, jar)
	if n.status != 0 {
		res.Status = n.status
	}
	return res, err
}

// nubeCard is a product in the results: its photo, a button for scripts, its name and what its scripts read.
func nubeCard(id, name, href, variants string) string {
	return `<div class="item" data-product-type="list" data-product-id="` + id + `"><div data-variants="` + strings.ReplaceAll(variants, `"`, "&quot;") + `">
		<a href="` + href + `?variant=1" title="` + name + `"><img src="data:image/gif;base64,AA=="></a>
		<a href="#" title="Quick buy of ` + name + `">+</a><a href="` + href + `" title="` + name + `"><div>` + name + `</div><span>$1</span></a></div></div>`
}

// nubePage is a product page: what it tells social networks, its variants, and another product it recommends.
func nubePage(name, platform, price, said, variants string) string {
	quoted := strings.ReplaceAll(variants, `"`, "&quot;")
	return `<html><head><meta name="description" content="x"><meta property="og:title" content="` + name + `" />
		<meta property="og:description" content="Made by hand &amp;amp; with care" />
		<meta property="og:image" content="http://cdn.example/` + platform + `.webp" />
		<meta property="og:image:secure_url" content="https://cdn.example/` + platform + `.webp" />
		<meta property="` + platform + `:price" content="` + price + `" />
		<meta name="twitter:data1" content="` + said + `"></head><body>
		<div id="single-product" class="js-product-container" data-variants="` + quoted + `"><h1>` + name + `</h1></div>
		<div class="js-product-container" data-variants="[{&quot;price_number&quot;:1,&quot;available&quot;:true}]"><b>Another</b></div></body></html>`
}

const nubeAt = "https://www.nube.example"

func nube(t *testing.T, site pages, status int) (e *engine.Engine, asked *[]string, again *int) {
	t.Helper()
	asked, again = &[]string{}, new(int)
	r := spec.Recipe{Site: "https://nube.example", Search: spec.Step{Method: "GET", URL: nubeAt + "/search/?q={query}"}, Probe: "-", Platform: "tiendanube"}
	e, err := engine.NewForTest(engine.WithSender(noted{site, asked, status}), engine.WithLearner(known{r, again}))
	if err != nil {
		t.Fatal(err)
	}
	return e, asked, again
}

func nubeShop() pages {
	shell := `<div class="modal" data-product-id=""><div data-variants="[]"></div></div>`
	return pages{
		// What the shop finds by its own means: neither the names nor the addresses need to say the word.
		nubeAt + "/search/?q=caf%C3%A9%20%26%20t%C3%A9": `<nav><a href="` + nubeAt + `/productos/oferta/" title="Menu">Menu</a></nav><h1>Resultados</h1>` +
			nubeCard("21", "Libra en grano", nubeAt+"/productos/libra-1/", `[
				{"id":1,"price_number":12000,"price_long":"$12.000 COP","available":false,"image_url":"//cdn.example/a.webp"},
				{"id":2,"price_number":13000.5,"price_long":"$13.000,50 COP","available":true,"image_url":"//cdn.example/b.webp"}]`) +
			nubeCard("22", "Té &amp; miel", nubeAt+"/productos/te-y-miel/", `[{"id":3,"price_number":45,"price_long":"$45.00 MXN","available":false,"image_url":"//cdn.example/c.webp"}]`) +
			nubeCard("23", "A pedido", nubeAt+"/productos/a-pedido/", `[{"id":4,"price_number":0,"price_long":"","contact":true,"available":true,"image_url":null}]`) + shell,
		nubeAt + "/search/?q=luminaria": nubeCard("31", "Luminária azul", nubeAt+"/produtos/luminaria-azul/", `[{"id":5,"price_number":44.9,"price_long":"R$44,90","available":true,"image_url":"//cdn.example/d.webp"}]`),
		nubeAt + "/search/?q=nada":      `<h1>Resultados</h1>` + shell,
		nubeAt + "/productos/lampara-de-pie/": nubePage("Lámpara de pie", "tiendanube", "12000", "$12.000 ARS",
			`[{"id":21,"option0":"Roja","option1":"Alta","option2":null,"price_number":12000,"compare_at_price_number":15000,"available":false},
			  {"id":22,"option0":"Azul","option1":"Alta","option2":null,"price_number":13000,"compare_at_price_number":0,"available":true}]`),
	}
}

func TestTiendanubeSearch(t *testing.T) {
	t.Parallel()
	e, asked, again := nube(t, nubeShop(), 0)
	yes, no := true, false
	for q, want := range map[string][]spec.ResultItem{
		"café & té": {
			{Title: "Libra en grano", URL: nubeAt + "/productos/libra-1/", Price: "13000.5", Currency: "COP", Image: "https://cdn.example/b.webp", Available: &yes},
			{Title: "Té & miel", URL: nubeAt + "/productos/te-y-miel/", Price: "45", Currency: "MXN", Image: "https://cdn.example/c.webp", Available: &no},
			{Title: "A pedido", URL: nubeAt + "/productos/a-pedido/", Available: &yes},
		},
		"luminaria": {{Title: "Luminária azul", URL: nubeAt + "/produtos/luminaria-azul/", Price: "44.9", Currency: "BRL", Image: "https://cdn.example/d.webp", Available: &yes}},
	} {
		res, err := e.Use(t.Context(), "nube.example", spec.ToolSearch, map[string]string{"query": q})
		if err != nil {
			t.Fatal(q, err)
		}
		if got := res.Data["items"].([]spec.ResultItem); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", q, got)
		}
	}
	if len(*asked) != 2 || *again != 0 {
		t.Error("one search is one request:", *asked, *again)
	}
	res, err := e.Use(t.Context(), "nube.example", spec.ToolSearch, map[string]string{"query": "nada"})
	if err != nil || len(res.Data["items"].([]spec.ResultItem)) != 0 || *again != 0 || res.Message != "The site found no results." {
		t.Error("nothing found is an answer:", res, err, *again)
	}
}

func TestTiendanubeThatRefusesIsLeftAlone(t *testing.T) {
	t.Parallel()
	for _, status := range []int{401, 403, 429} {
		e, asked, again := nube(t, nubeShop(), status)
		if _, err := e.Use(t.Context(), "nube.example", spec.ToolSearch, map[string]string{"query": "luminaria"}); !spec.ErrSiteRefused.Is(err) || len(*asked) != 1 || *again != 0 {
			t.Error(status, err, *asked, *again)
		}
	}
}

// Many sites search at /search/: only the recipe tells which ones are of the platform.
func TestACommonSearchAddressTellsNoPlatform(t *testing.T) {
	t.Parallel()
	g, err := engine.NewCoreForTest(shop.Shop{Fetch: pages{}})
	if err != nil {
		t.Fatal(err)
	}
	r := spec.Recipe{Site: "https://other.example", Search: spec.Step{Method: "GET", URL: "https://other.example/search/?q={query}"}, Probe: "x"}
	if got := g.Offers(r); len(got) != 0 {
		t.Error(got)
	}
	r.Platform = "tiendanube"
	if got := g.Offers(r); !slices.Equal(got, []string{spec.ToolProduct}) {
		t.Error(got)
	}
}

func TestTiendanubeProduct(t *testing.T) {
	t.Parallel()
	e, _, _ := nube(t, nubeShop(), 0)
	tools, err := e.Tools(t.Context(), "nube.example")
	if err != nil || len(tools) != 2 || tools[0].Name != spec.ToolSearch || tools[1].Name != spec.ToolProduct {
		t.Fatal(tools, err)
	}
	res, err := e.Use(t.Context(), "nube.example", spec.ToolProduct, map[string]string{"product": nubeAt + "/productos/lampara-de-pie/?variant=22"})
	if err != nil {
		t.Fatal(err)
	}
	p := res.Data["product"].(spec.Product)
	if p.Name != "Lámpara de pie" || p.URL != nubeAt+"/productos/lampara-de-pie/" || p.Image != "https://cdn.example/tiendanube.webp" ||
		!reflect.DeepEqual(p.Variants, []spec.Variant{
			{ID: "21", Name: "Roja / Alta", Price: "12000", ListPrice: "15000", Available: new(false)},
			{ID: "22", Name: "Azul / Alta", Price: "13000", Available: new(true)},
		}) {
		t.Errorf("%+v", p)
	}
	for _, at := range []string{"/productos/nada/", "/contacto/", "/search/?q=mesa"} {
		if _, err := e.Use(t.Context(), "nube.example", spec.ToolProduct, map[string]string{"product": nubeAt + at}); err == nil {
			t.Error("it is not a product:", at)
		}
	}
}
