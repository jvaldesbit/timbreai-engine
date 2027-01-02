package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/mcp"
	"github.com/jvaldesbit/timbreai-engine/openapi"
	"github.com/jvaldesbit/timbreai-engine/poppy"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// speaker is an engine that knows a carrier without parcels and a shop that finds nothing and sells one table.
func speaker(t *testing.T, lang string, more ...engine.Option) *engine.Engine {
	t.Helper()
	shop := pages{
		"https://shop.example/api/ucp/mcp": `{"result":{"structuredContent":{"products":[{"handle":"table","title":"Table","variants":[{"id":"gid://shopify/ProductVariant/7","title":"Red","price":{"amount":10000,"currency":"COP"},"availability":{"available":true}}]}]}}}`,
	}
	r := spec.Recipe{Site: "https://shop.example", Search: spec.Step{Method: "GET", URL: "https://shop.example/search/suggest.json?q={query}"}, Probe: "-", Platform: "shopify"}
	e, err := engine.NewForTest(append([]engine.Option{engine.WithSender(shop), engine.WithLearner(known{r, new(int)}), engine.WithSettings(spec.Settings{Country: "CO", Language: lang, AgentProfile: "https://me.example/ucp"})}, more...)...)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("examples/definitions/swiftparcel.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON(raw); err != nil {
		t.Fatal(err)
	}
	return e
}

func askIn(ctx context.Context, h http.Handler, method, path, body string) string {
	r := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	raw, _ := io.ReadAll(w.Body)
	return string(raw)
}

// said is one sentence of each kind that an engine gives.
func said(ctx context.Context, e *engine.Engine) map[string]string {
	out := map[string]string{}
	tools, err := e.Tools(ctx, "swiftparcel.example")
	if err != nil {
		return map[string]string{"tools": err.Error()}
	}
	out["name"], out["title"], out["input"] = tools[0].Name, tools[0].Title, tools[0].Input[0].Label
	res, err := e.Use(ctx, "swiftparcel.example", "track_shipment", map[string]string{"number": "SP000000"})
	out["message"] = res.Message
	if err != nil {
		out["message"] = err.Error()
	}
	field := func(err error) (string, string) {
		var x *spec.Error
		if !errors.As(err, &x) {
			return "", ""
		}
		for _, s := range x.Fields {
			return x.Message, s
		}
		return x.Message, ""
	}
	_, err = e.Use(ctx, "swiftparcel.example", "track_shipment", nil)
	out["check"], out["rule"] = field(err)
	_, err = spec.FoundAction{Fields: []spec.ActionField{{Name: "city", Required: true}}}.CheckInput(nil)
	_, out["required"] = field(e.Voice(ctx).Explain(err))
	_, err = e.Use(ctx, "swiftparcel.example", spec.ToolShowtimes, nil)
	out["failure"], _ = field(err)
	_, err = e.Use(ctx, "shop.example", spec.ToolCart, map[string]string{"product": "https://shop.example/table", "quantity": "90"})
	_, out["shop input"] = field(err)

	res, err = e.Use(ctx, "shop.example", spec.ToolCart, map[string]string{"product": "https://shop.example/products/table"})
	out["shop"] = res.Message
	if err != nil {
		out["shop"] = err.Error()
	}

	h := mcp.Handler(e, mcp.Options{Name: "x", Version: "1"})
	var list struct {
		Result struct {
			Tools []struct {
				Name, Description string
				InputSchema       struct {
					Properties map[string]struct{ Description string }
				}
			}
		}
	}
	_ = json.Unmarshal([]byte(askIn(ctx, h, http.MethodPost, "/", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)), &list)
	for _, x := range list.Result.Tools {
		if x.Name == "explore_site" {
			out["mcp"], out["mcp input"] = x.Description, x.InputSchema.Properties["site"].Description
		}
	}
	var doc struct {
		Paths map[string]map[string]struct{ Summary string }
	}
	_ = json.Unmarshal([]byte(askIn(ctx, openapi.Handler(e, openapi.Options{Server: "https://x.example", Version: "1"}), http.MethodGet, "/openapi.json", "")), &doc)
	out["openapi"] = doc.Paths["/sites"]["get"].Summary
	out["poppy"] = poppy.OpenAPIFor(e.Voice(ctx), "https://x.example").Description
	return out
}

var spoken = map[string]map[string]string{
	"en": {"name": "track_shipment", "title": "Track a shipment", "input": "Tracking number", "message": "The carrier has no shipment with that number. Check the number, or whether another carrier takes it.",
		"check": "Check the marked fields.", "required": "This field is required.", "rule": "Write the tracking number, without words.", "failure": "Not found.",
		"shop input": "Use a whole number between 1 and 20.",
		"shop":       "The person opens this link to review the cart and pay. Nothing was bought. The shop may change prices with the delivery address.", "mcp": "Tells what can be done on a website through this server: each action with its input and what it answers.",
		"mcp input": "address of the website, for example: www.example.com", "openapi": "Sites this server knows how to read", "poppy": "The same actions over plain HTTP, for agents that do not speak MCP. Read only, no sign-in"},
	"es": {"name": "track_shipment", "title": "Rastrear un envío", "input": "Número de guía", "message": "La transportadora no tiene un envío con ese número. Revisa el número, o si lo lleva otra transportadora.",
		"check": "Revisa los campos marcados.", "required": "Este campo es obligatorio.", "rule": "Escribe el número de guía, sin palabras.", "failure": "No se encontró.",
		"shop input": "Usa un número entero entre 1 y 20.",
		"shop":       "La persona abre este enlace para revisar el carrito y pagar. No se compró nada. La tienda puede cambiar los precios según la dirección de entrega.", "mcp": "Dice qué se puede hacer en un sitio web por medio de este servidor: cada acción con lo que recibe y lo que responde.",
		"mcp input": "dirección del sitio web, por ejemplo: www.example.com", "openapi": "Sitios que este servidor sabe leer", "poppy": "Las mismas acciones por HTTP simple, para agentes que no hablan MCP. Solo lectura, sin iniciar sesión"},
	"pt": {"name": "track_shipment", "title": "Rastrear um envio", "input": "Código de rastreio", "message": "",
		"check": "Confira os campos marcados.", "required": "Este campo é obrigatório.", "rule": "", "failure": "Não encontrado.",
		"shop input": "Use um número inteiro entre 1 e 20.",
		"shop":       "A pessoa abre este link para revisar o carrinho e pagar. Nada foi comprado. A loja pode mudar os preços conforme o endereço de entrega.", "mcp": "Diz o que dá para fazer em um site por meio deste servidor: cada ação com o que recebe e o que responde.",
		"mcp input": "endereço do site, por exemplo: www.example.com", "openapi": "Sites que este servidor sabe ler", "poppy": "As mesmas ações por HTTP simples, para agentes que não falam MCP. Só leitura, sem entrar em uma conta"},
}

func speaks(t *testing.T, lang string, got map[string]string) {
	t.Helper()
	for kind, want := range spoken[lang] {
		if want == "" { // the ones of the toolset, which are not repeated here: only that they are not in another language
			if got[kind] == "" || got[kind] == spoken["en"][kind] || got[kind] == spoken["es"][kind] {
				t.Errorf("%s: %s: %q", lang, kind, got[kind])
			}
		} else if got[kind] != want {
			t.Errorf("%s: %s: %q, not %q", lang, kind, got[kind], want)
		}
	}
}

// Engines of one program answer at the same time, each one in its own language.
func TestTwoEnginesSpeakTheirOwnLanguages(t *testing.T) {
	t.Parallel()
	var wg sync.WaitGroup
	for _, lang := range []string{"es", "pt", "en"} {
		e := speaker(t, lang)
		for range 8 {
			wg.Go(func() { speaks(t, lang, said(t.Context(), e)) })
		}
	}
	wg.Wait()
}

// One engine answers a person who writes in another language, and the next call is in its own again.
func TestACallAsksForAnotherLanguage(t *testing.T) {
	t.Parallel()
	e := speaker(t, "es")
	var wg sync.WaitGroup
	for _, lang := range []string{"en", "es", "pt"} {
		for range 4 {
			wg.Go(func() { speaks(t, lang, said(spec.WithLanguage(t.Context(), lang), e)) })
			wg.Go(func() { speaks(t, "es", said(t.Context(), e)) })
		}
	}
	wg.Wait()
	speaks(t, "pt", said(spec.WithLanguage(t.Context(), "pt-BR"), e))
	speaks(t, "es", said(spec.WithLanguage(t.Context(), "fi"), e)) // nobody wrote it: the one of the engine
	speaks(t, "es", said(spec.WithLanguage(t.Context(), "not a language"), e))
}

func TestAnErrorKeepsItsIdentityInEveryLanguage(t *testing.T) {
	t.Parallel()
	_, err := speaker(t, "es").Use(t.Context(), "swiftparcel.example", spec.ToolShowtimes, nil)
	if !errors.Is(err, spec.ErrNotFound) || !spec.ErrNotFound.Is(err) || err.(*spec.Error).Code != spec.ErrNotFound.Code {
		t.Error(err)
	}
	if spec.ErrNotFound.Message != "Not found." {
		t.Error("the one that everybody shares changed:", spec.ErrNotFound)
	}
}

// A host adds a language with one file, and what the file does not say comes in English.
func TestAHostAddsALanguage(t *testing.T) {
	t.Parallel()
	file, err := spec.ParseMessages([]byte(`{"language": "it",
		"messages": {"input.required": "Questo campo è obbligatorio.", "search.results": {"one": "{n} risultato", "other": "{n} risultati"}},
		"toolsets": {"shipments": {
			"say": {"no_shipment": "Il corriere non ha una spedizione con quel numero."},
			"tools": {"track_shipment": {"title": "Traccia una spedizione", "fields": {"number": "Numero di spedizione"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	m, err := spec.NewMessages(append(spec.MessageFiles(), file)...)
	if err != nil {
		t.Fatal(err)
	}
	got := said(t.Context(), speaker(t, "it", engine.WithSettings(spec.Settings{Country: "IT", Language: "it", Messages: m})))
	for kind, want := range map[string]string{"title": "Traccia una spedizione", "input": "Numero di spedizione", "message": "Il corriere non ha una spedizione con quel numero.",
		"required": "Questo campo è obbligatorio.", "rule": spoken["en"]["rule"], "check": spoken["en"]["check"], "mcp": spoken["en"]["mcp"]} {
		if got[kind] != want {
			t.Errorf("%s: %q", kind, got[kind])
		}
	}
}

// Functions are of one engine: another does not know them.
func TestFunctionsAreOfAnEngine(t *testing.T) {
	t.Parallel()
	twice := spec.Function{Name: "twice", Least: 1, Most: 1, Do: func(in []any) (any, error) { return in[0].(string) + in[0].(string), nil }}
	raw := []byte(`{"site":"echo.example","name":"Echo","home":"https://echo.example/","category":"` + spec.CatalogCategories[0] + `","reads":{"records":[{"request":{"url":"https://echo.example/x.json"},"each":["root as row"],"fields":{"title":"twice(row.t)"}}]}}`)
	with, err := engine.New(engine.WithSettings(spec.Settings{Functions: []spec.Function{twice}}), engine.WithSender(pages{"https://echo.example/x.json": `[{"t":"ab"}]`}))
	if err != nil {
		t.Fatal(err)
	}
	if err := with.AddJSON(raw); err != nil {
		t.Fatal(err)
	}
	res, err := with.Use(t.Context(), "echo.example", "find_records", nil)
	if got, _ := json.Marshal(res.Data); err != nil || !strings.Contains(string(got), `"abab"`) {
		t.Error(string(got), err)
	}
	without, err := engine.New()
	if err != nil {
		t.Fatal(err)
	}
	if err := without.AddJSON(raw); err == nil {
		t.Error("the function of an engine is in another")
	}
	if _, err := engine.New(engine.WithSettings(spec.Settings{Functions: []spec.Function{{Name: "priced", Most: 1, Do: twice.Do}}})); err == nil {
		t.Error("it took the place of one of the engine")
	}
}

// settling is a learner that notes the settings it is given.
type settling struct {
	known
	got *spec.Settings
}

func (s settling) For(x spec.Settings) spec.Learner { *s.got = x; return s.known }

func TestALearnerGetsTheSettingsOfTheEngine(t *testing.T) {
	t.Parallel()
	var got spec.Settings
	if _, err := engine.New(engine.WithSettings(spec.Settings{Country: "BR", Language: "pt"}), engine.WithLearner(settling{got: &got})); err != nil {
		t.Fatal(err)
	}
	if got.Country != "BR" || got.Language != "pt" {
		t.Errorf("%+v", got)
	}
}

// A toolset has the languages it has: neither English nor Spanish is needed.
func TestAToolsetInOtherLanguages(t *testing.T) {
	t.Parallel()
	set, err := spec.ParseToolset([]byte(`{"kind":"teas","language":"pl","reads":{"teas":{"fields":["name"],"need":["name"]}},
		"texts":{"pl":{"say":{"many_teas":{"one":"{n} herbata","few":"{n} herbaty","many":"{n} herbat","other":"{n} herbaty"}}},"de":{"say":{"many_teas":{"one":"{n} Tee","other":"{n} Tees"}}}},
		"tools":[{"name":"list_teas","title":"Herbaty","description":"Jakie są herbaty.","effect":"read","input":[],"output":[{"name":"names","type":"list"}],
			"ways":[{"steps":[{"as":"rows","read":"teas"}],"message":[{"say":"many_teas","count":"len(rows)"}],"return":{"names":"map(rows, .name)"}}],
			"texts":{"pl":{"title":"Herbaty","text":"Jakie są.","job":"Zobacz","words":{"tea":"herbata"}},"de":{"title":"Tees","text":"Welche es gibt.","job":"Ansehen","words":{"tea":"Tee"}}},
			"show":[{"each":"data.names","title":"words.tea + ' ' + x"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	rules := spec.RuleFiles()
	rules.Toolsets = append(slices.Clone(rules.Toolsets), set)
	e, err := engine.New(engine.WithRules(rules), engine.WithSettings(spec.Settings{Language: "de"}), engine.WithSender(pages{"https://tea.example/t.json": `[{"n":"A"},{"n":"B"},{"n":"C"}]`}))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Add(spec.Definition{Site: "tea.example", Name: "Tea", Home: "https://tea.example/", Category: spec.CatalogCategories[0],
		Reads: map[string][]spec.Read{"teas": {{Request: spec.DefinitionRequest{URL: "https://tea.example/t.json"}, Each: []string{"root as r"}, Fields: map[string]string{"name": "r.n"}}}}}); err != nil {
		t.Fatal(err)
	}
	for lang, want := range map[string][3]string{"": {"Tees", "3 Tees", "Tee A"}, "pl": {"Herbaty", "3 herbaty", "herbata A"}, "es": {"Tees", "3 Tees", "Tee A"}} {
		ctx := spec.WithLanguage(t.Context(), lang)
		tools, err := e.Tools(ctx, "tea.example")
		if err != nil || len(tools) != 1 || tools[0].Name != "list_teas" || tools[0].Title != want[0] {
			t.Error(lang, tools, err)
		}
		res, err := e.Use(ctx, "tea.example", "list_teas", nil)
		if err != nil || res.Message != want[1] {
			t.Error(lang, res.Message, err)
		}
		in := lang
		if in != "pl" {
			in = "de"
		}
		if x := res.Lines[in]; len(x) != 3 || x[0].Title != want[2] {
			t.Error(lang, res.Lines)
		}
	}
}

// What a site says of its inputs, the units of the people and the postal code come in the language of the call too.
func TestPlacesAreSaidInTheLanguageOfTheCall(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("examples/definitions/prairieparcel.example.json")
	if err != nil {
		t.Fatal(err)
	}
	r := spec.Recipe{Site: "https://vtex.example", Search: spec.Step{Method: "GET", URL: "https://vtex.example/api/catalog_system/pub/products/search?ft={query}"}, Probe: "-", Platform: "vtex"}
	e, err := engine.NewForTest(engine.WithSettings(spec.Settings{Country: "US", Language: "es"}), engine.WithSender(pages{}), engine.WithLearner(known{r, new(int)}))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON(raw); err != nil {
		t.Fatal(err)
	}
	wrong := func(err error) string {
		var x *spec.Error
		if !errors.As(err, &x) {
			return ""
		}
		for _, s := range x.Fields {
			return s
		}
		return x.Message
	}
	for lang, want := range map[string][7]string{
		"":   {"Peso (lb)", "Di qué ciudad.", "Código postal", "Hace falta sin postal_code", "Da el código postal de la dirección, o una de las ciudades.", "Escribe solo el código postal.", "Entre 1 lb y 150 lb."},
		"pt": {"Peso (lb)", "Informe qual cidade.", "Código postal", "É preciso sem postal_code", "Informe o código postal do endereço, ou uma das cidades.", "Escreva só o código postal.", "Entre 1 lb e 150 lb."},
		"en": {"Weight (lb)", "Say which city.", "Postal code", "Needed without postal_code", "Give the postal code of the address, or one of the cities.", "Write only the postal code.", "Between 1 lb and 150 lb."},
	} {
		ctx := spec.WithLanguage(t.Context(), lang)
		got := [7]string{}
		tools, err := e.Tools(ctx, "prairieparcel.example")
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range tools {
			for _, f := range x.Input {
				if x.Name == "quote_shipment" && f.Name == "weight" {
					got[0] = f.Label
				}
			}
		}
		_, err = e.Use(ctx, "prairieparcel.example", "quote_shipment", map[string]string{"from": "atlantis", "to": "boston", "weight": "2"})
		got[1] = wrong(err)
		if tools, err = e.Tools(ctx, "vtex.example"); err != nil {
			t.Fatal(err)
		}
		for _, x := range tools {
			for _, f := range x.Input {
				if x.Name == spec.ToolDelivery && f.Name == "postal_code" {
					got[2] = f.Label
				}
				if x.Name == spec.ToolDelivery && f.Name == "city" {
					got[3] = f.Description
				}
			}
		}
		_, err = e.Use(ctx, "vtex.example", spec.ToolDelivery, map[string]string{"product": "https://vtex.example/table/p"})
		got[4] = wrong(err)
		_, err = e.Use(ctx, "vtex.example", spec.ToolDelivery, map[string]string{"product": "https://vtex.example/table/p", "postal_code": "x\"}"})
		got[5] = wrong(err)
		_, err = e.Use(ctx, "prairieparcel.example", "quote_shipment", map[string]string{"from": "boston", "to": "boston", "weight": "0"})
		got[6] = wrong(err)
		if got != want {
			t.Errorf("%q: %q", lang, got)
		}
	}
}
