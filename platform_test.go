package engine_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// known is a learner that already worked out how a shop is asked. Nobody should need it again.
type known struct {
	t *testing.T
	r spec.Recipe
}

func (k known) Learn(context.Context, string) (spec.Recipe, error) { return k.r, nil }

func (k known) Search(context.Context, string, spec.Recipe, string) (spec.ActionResult, error) {
	k.t.Error("the file of the platform was not enough")
	return spec.ActionResult{}, spec.ErrSiteChanged
}

// noted remembers what was asked. A fragment is never sent, so it is not part of it.
type noted struct {
	pages
	asked *[]string
}

func (n noted) Send(ctx context.Context, r fetch.Request, jar http.CookieJar) (*fetch.Response, error) {
	*n.asked = append(*n.asked, r.URL)
	return n.pages.Send(ctx, r, jar)
}

func nubeList(at ...string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
	for _, u := range at {
		b.WriteString(`<url><loc>` + u + `</loc><xhtml:link rel="alternate" hreflang="es-ar" href="` + u + `" />` +
			`<image:image><image:loc>https://cdn.example/lampara.webp</image:loc></image:image></url>`)
	}
	return b.String() + `</urlset>`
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

func nube(t *testing.T, site pages) (*engine.Engine, *[]string) {
	t.Helper()
	asked := &[]string{}
	r := spec.Recipe{Site: "https://nube.example", Search: spec.Step{Method: "GET", URL: "https://www.nube.example/sitemap.xml#{query}"}, Probe: "-"}
	if err := r.Check("nube.example"); err != nil || !r.Listed() {
		t.Fatal(err, r.Listed())
	}
	e, err := engine.New(engine.WithSender(noted{site, asked}), engine.WithLearner(known{t, r}))
	if err != nil {
		t.Fatal(err)
	}
	return e, asked
}

const nubeAt = "https://www.nube.example"

func nubeShop() pages {
	return pages{
		nubeAt + "/sitemap.xml": nubeList(nubeAt+"/", nubeAt+"/contacto/", nubeAt+"/lamparas/", nubeAt+"/productos/",
			nubeAt+"/productos/pantalla-para-lampara/", nubeAt+"/productos/lampara-de-pie/", nubeAt+"/productos/lampara-de-pie/",
			nubeAt+"/us/products/lampara-floor/", nubeAt+"/productos/lampara-retirada/", nubeAt+"/productos/te-verde/",
			nubeAt+"/productos/mesa-baja/", nubeAt+"/produtos/luminaria-azul/", nubeAt+"/productos/silla-a-pedido/"),
		nubeAt + "/productos/pantalla-para-lampara/": nubePage("Pantalla para lámpara", "tiendanube", "900", "$900,50 ARS",
			`[{"id":1,"price_number":900.5,"compare_at_price_number":null,"available":false}]`),
		nubeAt + "/productos/lampara-de-pie/": nubePage("Lámpara de pie", "tiendanube", "12000", "$12.000 ARS",
			`[{"id":21,"option0":"Roja","option1":"Alta","option2":null,"price_number":12000,"compare_at_price_number":15000,"available":false},
			  {"id":22,"option0":"Azul","option1":"Alta","option2":null,"price_number":13000,"compare_at_price_number":0,"available":true}]`),
		nubeAt + "/productos/te-verde/":       nubePage("Té verde", "tiendanube", "45", "$45.00 MXN", `[{"id":3,"price_number":45,"available":true}]`),
		nubeAt + "/produtos/luminaria-azul/":  nubePage("Luminária azul", "nuvemshop", "44.9", "R$44,90", `[{"id":4,"price_number":44.9,"available":true}]`),
		nubeAt + "/productos/silla-a-pedido/": nubePage("Silla a pedido", "tiendanube", "0", "", `[{"id":5,"price_number":0,"contact":true,"available":true}]`),
	}
}

func TestTiendanubeSearch(t *testing.T) {
	e, asked := nube(t, nubeShop())
	search := func(q string) []spec.ResultItem {
		t.Helper()
		res, err := e.Use(t.Context(), "nube.example", spec.ToolSearch, map[string]string{"query": q})
		if err != nil {
			t.Fatal(q, err)
		}
		return res.Data["items"].([]spec.ResultItem)
	}
	yes, no := true, false
	same := func(q string, got []spec.ResultItem, want ...spec.ResultItem) {
		t.Helper()
		if !slices.EqualFunc(got, want, func(a, b spec.ResultItem) bool {
			return a.Title == b.Title && a.URL == b.URL && a.Price == b.Price && a.Currency == b.Currency && a.Image == b.Image &&
				a.Description == b.Description && a.Available != nil && *a.Available == *b.Available
		}) {
			t.Errorf("%s: %+v", q, got)
		}
	}
	const about = "Made by hand & with care"
	// The one that starts with the word goes first, one that was taken down is left out, and the price is of what is left.
	same("lámparas", search("Lámparas"),
		spec.ResultItem{Title: "Lámpara de pie", URL: nubeAt + "/productos/lampara-de-pie/", Price: "13000", Currency: "ARS", Image: "https://cdn.example/tiendanube.webp", Description: about, Available: &yes},
		spec.ResultItem{Title: "Pantalla para lámpara", URL: nubeAt + "/productos/pantalla-para-lampara/", Price: "900.5", Currency: "ARS", Image: "https://cdn.example/tiendanube.webp", Description: about, Available: &no})
	same("luminária", search("luminária"),
		spec.ResultItem{Title: "Luminária azul", URL: nubeAt + "/produtos/luminaria-azul/", Price: "44.9", Currency: "BRL", Image: "https://cdn.example/nuvemshop.webp", Description: about, Available: &yes})
	same("té", search("té"),
		spec.ResultItem{Title: "Té verde", URL: nubeAt + "/productos/te-verde/", Price: "45", Currency: "MXN", Image: "https://cdn.example/tiendanube.webp", Description: about, Available: &yes})
	same("silla", search("silla"),
		spec.ResultItem{Title: "Silla a pedido", URL: nubeAt + "/productos/silla-a-pedido/", Image: "https://cdn.example/tiendanube.webp", Description: about, Available: &yes})
	before := len(*asked)
	for _, q := range []string{"helicoptero", "!!", "productos"} {
		if got := search(q); len(got) != 0 {
			t.Errorf("%s: %+v", q, got)
		}
	}
	if len(*asked) != before {
		t.Error("the list was already known:", (*asked)[before:])
	}
	for _, u := range *asked {
		if strings.Contains(u, "/search") || strings.Contains(u, "?") {
			t.Error("robots.txt closes the search of these shops:", u)
		}
	}
}

func TestTiendanubeAsksForFewPages(t *testing.T) {
	site, list := pages{}, []string{}
	for _, c := range "abcdefghijkl" {
		u := nubeAt + "/productos/taza-" + string(c) + "/"
		list = append(list, u)
		site[u] = nubePage("Taza "+string(c), "tiendanube", "10", "$10 COP", `[{"id":1,"price_number":10,"available":true}]`)
	}
	site[nubeAt+"/sitemap.xml"] = nubeList(list...)
	e, asked := nube(t, site)
	res, err := e.Use(t.Context(), "nube.example", spec.ToolSearch, map[string]string{"query": "taza"})
	if err != nil || len(res.Data["items"].([]spec.ResultItem)) != 8 || len(*asked) != 9 {
		t.Error(res, err, *asked)
	}
}

func TestTiendanubeProduct(t *testing.T) {
	e, _ := nube(t, nubeShop())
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
		!slices.Equal(p.Variants, []spec.Variant{
			{ID: "21", Name: "Roja / Alta", Price: "12000", ListPrice: "15000"},
			{ID: "22", Name: "Azul / Alta", Price: "13000", Available: true},
		}) {
		t.Errorf("%+v", p)
	}
	for _, at := range []string{"/productos/nada/", "/contacto/", "/search/?q=mesa"} {
		if _, err := e.Use(t.Context(), "nube.example", spec.ToolProduct, map[string]string{"product": nubeAt + at}); err == nil {
			t.Error("it is not a product:", at)
		}
	}
}

// Without its list there is nothing else to ask: what went wrong is told, and no other way is tried.
func TestTiendanubeWithoutItsList(t *testing.T) {
	e, asked := nube(t, pages{})
	if _, err := e.Use(t.Context(), "nube.example", spec.ToolSearch, map[string]string{"query": "mesa"}); !errors.Is(err, spec.ErrNotFound) || len(*asked) != 1 {
		t.Error(err, *asked)
	}
}
