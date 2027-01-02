package engine_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/mcp"
	"github.com/jvaldesbit/timbreai-engine/openapi"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

func init() {
	const loan = `"slug":"libre-inversion","nombre":"Libre Inversión","linea":"Créditos","tasas":[{"valor":"21,50 % E.A.","modalidad":"Fija","plazo":"De 12 a 60 meses"}],
		"tarifas":[{"concepto":"Estudio de crédito","valor":"Sin costo"}],"monto_minimo":"$ 1.000.000","monto_maximo":"$ 80.000.000","plazos":"De 12 a 60 meses","documentos":["Documento de identidad"]`
	maps.Copy(trialPages, map[string]string{
		"https://bancocaracola.example/api/productos": `{"vigencia":"2026-12-01","productos":[{` + loan + `},
			{"slug":"cdt-marea","nombre":"CDT Marea","linea":"CDT","tasas":[{"valor":"9,10 % E.A.","modalidad":"Fija","plazo":"180 días"},{"valor":"8,75 % N.M.V.","modalidad":"Fija","plazo":"360 días"}]}]}`,
		"https://bancocaracola.example/api/seguros":                                           `{"seguros":[{"slug":"hogar","nombre":"Seguro Hogar","prima_desde":"$ 32.500","cubre":["Incendio"],"no_cubre":["Desgaste"],"deducible":"10 % de la pérdida"}]}`,
		"https://bancocaracola.example/api/producto/libre-inversion":                          `{` + loan + `,"vigencia":"2026-12-01","descripcion":"Para lo que necesites.","condiciones":["Sujeto a estudio de crédito"],"letra_pequena":"La tasa puede cambiar cada mes."}`,
		"https://bancocaracola.example/api/simulador/libre-inversion?monto=20000000&meses=48": `{"monto":20000000,"meses":48,"cuota":609300,"total":29246400,"tasa":"21,50 % E.A.","incluye":["Seguro de vida"],"fecha":"2026-12-30"}`,
	})
}

// bankSite is a made-up bank. What it says of its country and its currency comes first, and then the reads besides the list.
const bankSite = `{"site":"bank.test","name":"Bank","category":"banking","home":"https://bank.test/",%s"reads":{
	"finance_products":[
		{"when":"kind == ''","request":{"url":"https://bank.test/api/products"},` + bankRows + `}},
		{"when":"kind != ''","request":{"url":"https://bank.test/api/products?kind={kind}"},` + bankRows + `}}]%s}}`

const bankRows = `"each":["root as p"],"fields":{"name":"p.name","kind":"p.kind","type":"p.type","about":"p.about","rates":"p.rates","fees":"p.fees","currency":"p.money","min_amount":"amount(p.least)","max_amount":"amount(p.most)",
	"terms":"p.terms","requirements":"p.asks","documents":"p.papers","coverage":"p.covers","exclusions":"p.not","deductible":"p.deductible","stated_on":"p.on","url":"=https://bank.test/p/{key(p.id)}","apply_url":"=https://bank.test/apply/{key(p.form)}"`

const bankProduct = `,"finance_product":[{"request":{"url":"https://bank.test/api/product/{key(trimSuffix(after(pathof(product), '/p/'), '/'))}"},"absent":true,` + bankRows + `,
	"description":"p.text","conditions":"p.conditions","fine_print":"p.small","terms_url":"=https://bank.test/terms/{key(p.terms_id)}"}}]`

const bankExamples = `,"loan_examples":[
	{"when":"amount == 0 || months == 0","request":{"url":"https://bank.test/api/example/{key(after(pathof(product), '/p/'))}"},` + bankPayments + `},
	{"when":"amount > 0 && months > 0","request":{"url":"https://bank.test/api/simulator/{key(after(pathof(product), '/p/'))}?amount={amount}&months={months}"},` + bankPayments + `}]`

const bankPayments = `"absent":true,"each":["root as x"],"fields":{"amount":"x.amount","months":"x.months","payment":"x.payment","charged":"x.every","payments":"x.count","total":"x.total","rates":"x.rates",
	"includes":"x.with","note":"x.note","date":"x.on","source":"x.source"}`

const bankHome = `{"id":"home","form":"home","name":"Home loan","kind":"loan","type":"Mortgage","about":"To buy a house","on":"2026-12-01","least":"10,000","most":"500,000","terms":"5 to 30 years",
	"rates":[{"percent":6.25,"kind":"nominal","type":"fixed","per":"year","for":"30 years","text":"6.25%%"},{"percent":6.48,"kind":"apr","type":"fixed","per":"year","date":"2020-01-15","until":"2020-01-31"}],
	"fees":[{"name":"Origination","percent":1,"charged":"once"},{"name":"Appraisal","amount":0},{"name":"Early payment","free":true}],"asks":["Steady income"],"papers":"Identity document"%s}`

var bankPages = map[string]string{
	"/api/products": `[` + fmt.Sprintf(bankHome, "") + `,
		{"id":"quick","name":"Quick loan","kind":"loan","rates":[{"percent":2.1,"kind":"effective","type":"variable","per":"month"},"Ask us"]},
		{"id":"day","name":"Day account","kind":"account","rates":{"percent":0},"fees":[{"name":"Monthly fee","amount":"4.5","charged":"monthly","note":"Waived over 1,000"}]},
		{"id":"term","name":"Term deposit","kind":"deposit","money":"eur","least":"0","rates":[{"percent":3,"percent_to":3.5,"kind":"effective","type":"fixed","per":"year","date":"2026-12-01"}]},
		{"id":"zero","name":"Zero card","kind":"card","rates":[{"no_interest":true,"for":"First 6 months","date":"2026-12-01"}],"fees":"Ask at a branch"},
		{"id":"trip","form":"trip","name":"Trip cover","kind":"insurance","covers":["Lost bags","Delays"],"not":"Extreme sports","deductible":"50 for each claim","fees":[{"name":"Premium from","amount":12,"charged":"weekly"}]},
		{"name":"Mystery","type":"Loan for studies"}]`,
	"/api/product/home":  `[` + fmt.Sprintf(bankHome, `,"text":"Up to 80% of the price.","conditions":"Subject to approval","small":"Rates change each day.","terms_id":"home"`) + `]`,
	"/api/product/quick": `[{"name":"Quick loan","kind":"loan"}]`,
	"/api/product/trip":  `[{"id":"trip","name":"Trip cover","kind":"insurance","covers":["Lost bags"],"not":["Extreme sports"]}]`,
	// This one answers with another product.
	"/api/product/other":  `[{"id":"home","name":"Home loan","kind":"loan"}]`,
	"/api/example/home":   `[{"amount":100000,"months":360,"payment":615.72,"every":"monthly","count":360,"total":221659.2,"on":"2026-12-01","source":"published","with":["Principal","Interest"],"rates":[{"percent":6.25,"kind":"nominal","type":"fixed","per":"year"}]}]`,
	"/api/simulator/home": `[{"amount":200000,"months":240,"payment":"1461.86","source":"simulator"},{"amount":100000,"months":360,"payment":615.72},{"amount":200000,"months":240,"payment":0}]`,
	"/api/example/quick":  `[{"payment":50,"every":"monthly"}]`,
	"/api/example/trip":   `[]`,
}

// bankEngine reads that bank from a test server, over a real client, and tells what it was asked.
func bankEngine(t *testing.T, head, reads string, s spec.Settings) (*engine.Engine, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.Method+" "+r.URL.RequestURI())
		mu.Unlock()
		page, ok := bankPages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, page)
	}))
	t.Cleanup(srv.Close)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // a fake site
	tr.DialContext = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	e, err := engine.NewForTest(engine.WithSender(&fetch.Client{HTTP: &http.Client{Transport: tr}}), engine.WithSettings(s))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON(fmt.Appendf(nil, bankSite, head, reads)); err != nil {
		t.Fatal(err)
	}
	return e, func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(asked) }
}

type bankAnswer struct {
	Message string         `json:"message"`
	Data    map[string]any `json:"data"`
}

// askBank asks over MCP and over plain HTTP, which have to answer the same. The text is what both said.
func askBank(t *testing.T, e *engine.Engine, tool string, in map[string]any) (bankAnswer, string) {
	t.Helper()
	input, _ := json.Marshal(in)
	plain := askIn(t.Context(), openapi.Handler(e, openapi.Options{Server: "https://agents.test", Version: "1"}), http.MethodPost, "/sites/bank.test/actions/"+tool, `{"input":`+string(input)+`}`)
	over := askIn(t.Context(), mcp.Handler(e, mcp.Options{Version: "1"}), http.MethodPost, "/",
		fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"use_site_action","arguments":{"site":"bank.test","action":%q,"input":%s}}}`, tool, input))
	var a bankAnswer
	var b struct {
		Result struct {
			IsError           bool
			StructuredContent bankAnswer
		}
	}
	if err := json.Unmarshal([]byte(plain), &a); err != nil {
		t.Fatal(plain)
	}
	if err := json.Unmarshal([]byte(over), &b); err != nil {
		t.Fatal(over)
	}
	if b.Result.IsError != (a.Data == nil) || !b.Result.IsError && !reflect.DeepEqual(a, b.Result.StructuredContent) {
		t.Fatalf("they do not answer the same:\n%s\n%s", plain, over)
	}
	return a, plain + over
}

const bankInDollars = `"country":"US","currency":"USD",`

const bankHomeCard = `"name":"Home loan","kind":"loan","type":"Mortgage","about":"To buy a house","currency":"USD","rates":[
	{"percent":6.25,"percent_to":null,"no_interest":null,"kind":"nominal","type":"fixed","per":"year","for":"30 years","text":"6.25%","date":"2026-12-01","until":null},
	{"percent":6.48,"percent_to":null,"no_interest":null,"kind":"apr","type":"fixed","per":"year","for":null,"text":null,"date":"2020-01-15","until":"2020-01-31"}],
	"fees":[{"name":"Origination","amount":null,"currency":null,"percent":1,"charged":"once","free":null,"note":null},
		{"name":"Appraisal","amount":null,"currency":null,"percent":null,"charged":null,"free":null,"note":null},
		{"name":"Early payment","amount":null,"currency":null,"percent":null,"charged":null,"free":true,"note":null}],
	"min_amount":"10000","max_amount":"500000","terms":["5 to 30 years"],"requirements":["Steady income"],"documents":["Identity document"],"stated_on":"2026-12-01","apply_url":"https://bank.test/apply/home","url":"https://bank.test/p/home"`

func TestListFinancialProducts(t *testing.T) {
	t.Parallel()
	e, asked := bankEngine(t, bankInDollars, bankProduct, spec.Settings{Country: "US"})
	res, _ := askBank(t, e, "list_financial_products", map[string]any{"kind": "loan", "query": "house"})
	if got := asked()[0]; got != "GET /api/products?kind=loan" {
		t.Error("it asked", got)
	}
	sameJSON(t, "products", res.Data, `{"kind":"loan","products_found":1,"site_url":"https://bank.test/","products":[{`+bankHomeCard+`,"coverage":null,"exclusions":null,"deductible":null}]}`)
	says(t, res.Message, []string{"until of some rates has passed", "not advice or an offer", "final terms are the institution's", "with its date and its link", "never as zero, free", "nominal fixed / year; apr fixed / year", "do not convert or rank", "do not ask the person for them", "get_financial_product"},
		[]string{"ranking", "does not say the date", "can change after", "more than one currency"})

	for _, x := range []struct {
		in      map[string]any
		names   string
		yes, no []string
	}{
		// In the order of the site, without choosing any.
		{map[string]any{}, "[Home loan Quick loan Day account Term deposit Zero card Trip cover Mystery]", []string{"it is not a ranking", "not all in the same currency", "effective variable / month", "can change after", "does not say the date"}, []string{"may fit too"}},
		{map[string]any{"kind": "loan"}, "[Home loan Quick loan]", []string{"may fit too: Mystery.", "cannot be compared as they are"}, []string{"same currency"}},
		{map[string]any{"kind": "deposit"}, "[Term deposit]", nil, []string{"cannot be compared", "does not say the kind (", "does not say the date"}},
		{map[string]any{"kind": "insurance", "query": "bags"}, "[Trip cover]", nil, []string{"cannot be compared", "may fit too"}},
		{map[string]any{"query": "mortgage"}, "[Home loan]", nil, nil},
		{map[string]any{"kind": "card", "query": "student"}, "[]", []string{"What it has: Zero card."}, []string{"not advice", "never as zero"}},
	} {
		res, _ := askBank(t, e, "list_financial_products", x.in)
		if got := fmt.Sprint(namesIn(res.Data["products"])); got != x.names {
			t.Error(x.in, got)
		}
		says(t, res.Message, x.yes, x.no)
	}
}

// What the site does not say is unknown: a 0 says nothing unless the site says that it is free or without interest.
func TestUnknownsOfAFinancialProduct(t *testing.T) {
	t.Parallel()
	e, _ := bankEngine(t, bankInDollars, "", spec.Settings{Country: "US"})
	res, _ := askBank(t, e, "list_financial_products", map[string]any{})
	by := map[string]map[string]any{}
	for _, x := range res.Data["products"].([]any) {
		by[x.(map[string]any)["name"].(string)] = x.(map[string]any)
	}
	sameJSON(t, "account", map[string]any{"rates": by["Day account"]["rates"], "fees": by["Day account"]["fees"]},
		`{"rates":null,"fees":[{"name":"Monthly fee","amount":"4.5","currency":"USD","percent":null,"charged":"monthly","free":null,"note":"Waived over 1,000"}]}`)
	sameJSON(t, "card", map[string]any{"rates": by["Zero card"]["rates"], "fees": by["Zero card"]["fees"]},
		`{"rates":[{"percent":null,"percent_to":null,"no_interest":true,"kind":null,"type":null,"per":null,"for":"First 6 months","text":null,"date":"2026-12-01","until":null}],
		"fees":[{"name":null,"amount":null,"currency":null,"percent":null,"charged":null,"free":null,"note":"Ask at a branch"}]}`)
	sameJSON(t, "words instead of a rate", map[string]any{"rate": by["Quick loan"]["rates"].([]any)[1]},
		`{"rate":{"percent":null,"percent_to":null,"no_interest":null,"kind":null,"type":null,"per":null,"for":null,"text":"Ask us","date":null,"until":null}}`)
	if x := by["Term deposit"]; x["currency"] != "EUR" || x["min_amount"] != nil || x["rates"].([]any)[0].(map[string]any)["percent_to"] != 3.5 {
		t.Error(x)
	}
	if x := by["Mystery"]; x["kind"] != nil || x["fees"] != nil || x["url"] != nil || x["apply_url"] != nil {
		t.Error(x)
	}
	if x := by["Trip cover"]; !reflect.DeepEqual(x["exclusions"], []any{"Extreme sports"}) || x["deductible"] != "50 for each claim" {
		t.Error(x)
	}
	says(t, res.Message, nil, []string{"get_financial_product"}) // this site has none
}

func TestGetAFinancialProduct(t *testing.T) {
	t.Parallel()
	e, asked := bankEngine(t, bankInDollars, bankProduct+bankExamples, spec.Settings{Country: "US"})
	for _, at := range []string{"https://bank.test/p/home", "https://bank.test/p/home/"} {
		res, _ := askBank(t, e, "get_financial_product", map[string]any{"product": at})
		sameJSON(t, "product", res.Data, `{`+bankHomeCard+`,"description":"Up to 80% of the price.","conditions":["Subject to approval"],"fine_print":"Rates change each day.","terms_url":"https://bank.test/terms/home"}`)
		says(t, res.Message, []string{"not advice", "cannot be compared as they are", "without softening", "get_loan_example"}, []string{"does not say here", "gives no conditions"})
	}
	if got := asked()[0]; got != "GET /api/product/home" {
		t.Error("it asked", got)
	}
	res, _ := askBank(t, e, "get_financial_product", map[string]any{"product": "https://bank.test/p/quick"})
	sameJSON(t, "unknowns", res.Data, `{"name":"Quick loan","kind":"loan","currency":"USD","url":"https://bank.test/p/quick","apply_url":"https://bank.test/p/quick"}`)
	says(t, res.Message, []string{"does not say here: fees, rates, terms, min_amount, max_amount, requirements, documents.", "gives no conditions"}, nil)

	res, _ = askBank(t, e, "get_financial_product", map[string]any{"product": "https://bank.test/p/trip"})
	says(t, res.Message, []string{"does not say here: fees, deductible, requirements, documents.", "exclusions"}, []string{"get_loan_example"})

	for at, want := range map[string]string{"https://bank.test/p/gone": "has no product there", "https://bank.test/p/other": "has no product there", "https://other.test/p/home": "as list_financial_products returns it", "home": "as list_financial_products returns it"} {
		if res, raw := askBank(t, e, "get_financial_product", map[string]any{"product": at}); res.Data != nil || strings.Count(raw, want) < 2 {
			t.Error(at, raw)
		}
	}
}

// A payment is only the one that the site shows: without it there is none, whatever the rate.
func TestTheExampleOfALoan(t *testing.T) {
	t.Parallel()
	e, asked := bankEngine(t, bankInDollars, bankProduct+bankExamples, spec.Settings{Country: "US"})
	in := map[string]any{"product": "https://bank.test/p/home"}
	res, _ := askBank(t, e, "get_loan_example", in)
	sameJSON(t, "published", res.Data, `{"product":"https://bank.test/p/home","examples":[{"amount":"100000","months":360,"currency":"USD","payment":"615.72","charged":"monthly","payments":360,"total":"221659.2",
		"rates":[{"percent":6.25,"percent_to":null,"no_interest":null,"kind":"nominal","type":"fixed","per":"year","for":null,"text":null,"date":"2026-12-01","until":null}],
		"includes":["Principal","Interest"],"note":null,"date":"2026-12-01","source":"published","url":"https://bank.test/p/home"}]}`)
	says(t, res.Message, []string{"nothing was worked out here", "not an offer, a quote or an approval"}, []string{"None of them is for", "with which rate"})

	in["amount"], in["months"] = 200000, 240
	res, _ = askBank(t, e, "get_loan_example", in)
	if got := asked(); got[0] != "GET /api/example/home" || !slices.Contains(got, "GET /api/simulator/home?amount=200000&months=240") {
		t.Error("it asked", got)
	}
	sameJSON(t, "simulated", res.Data, `{"product":"https://bank.test/p/home","asked_amount":"200000","asked_months":240,"examples":[{"amount":"200000","months":240,"currency":"USD","payment":"1461.86","charged":null,"payments":null,
		"total":null,"rates":null,"includes":null,"note":null,"date":null,"source":"simulator","url":"https://bank.test/p/home"}]}`)
	says(t, res.Message, []string{"with which rate", "if the payment has insurance"}, []string{"None of them is for"})

	in["amount"] = 300000
	res, _ = askBank(t, e, "get_loan_example", in)
	if len(res.Data["examples"].([]any)) != 2 {
		t.Error(res.Data)
	}
	says(t, res.Message, []string{"None of them is for the amount", "do not scale it"}, nil)

	res, _ = askBank(t, e, "get_loan_example", map[string]any{"product": "https://bank.test/p/quick"})
	says(t, res.Message, []string{"does not say the amount or the months"}, nil)
	for _, at := range []string{"trip", "gone"} {
		res, _ = askBank(t, e, "get_loan_example", map[string]any{"product": "https://bank.test/p/" + at})
		if len(res.Data["examples"].([]any)) != 0 {
			t.Error(res.Data)
		}
		says(t, res.Message, []string{"Do not work out a payment"}, []string{"An illustration"})
	}
}

// Nothing of a person has where to go: not in what the tools ask, not in what a site is given, not in what it answers.
func TestNoPersonalDataInFinance(t *testing.T) {
	t.Parallel()
	var set spec.Toolset
	for _, x := range spec.ToolsetFiles() {
		if x.Kind == "finance" {
			set = x
		}
	}
	inputs := map[string][]string{"list_financial_products": {"kind", "query"}, "get_financial_product": {"product"}, "get_loan_example": {"product", "amount", "months"}}
	if len(set.Tools) != len(inputs) || len(set.Does) > 0 {
		t.Fatal("another tool, or one that changes something: say here what it asks")
	}
	sensitive := spec.DefaultVocabulary().Sensitive
	says := map[string][]string{
		"en": {"recommends nothing and applies for nothing", "with its date and link", "the final terms are the institution's", "never send an income, a document, an age, a health condition, a credit score or an account number"},
		"es": {"No recomienda ni solicita nada", "con su fecha y su enlace", "las condiciones finales son las de la entidad", "nunca envíes un ingreso, un documento, una edad, una condición de salud, un puntaje de crédito ni un número de cuenta"},
		"pt": {"Não recomenda nem solicita nada", "com a data e o link", "as condições finais são as da instituição", "nunca envie uma renda, um documento, uma idade, uma condição de saúde, uma pontuação de crédito nem um número de conta"},
	}
	for _, p := range set.Tools {
		var names []string
		for _, f := range p.Input {
			names = append(names, f.Name)
			for _, s := range []string{f.Name, f.Label, p.Texts["es"].Fields[f.Name], p.Texts["pt"].Fields[f.Name]} {
				if s == "" || sensitive(s) {
					t.Errorf("%s asks for %q", p.Name, s)
				}
			}
		}
		if !slices.Equal(names, inputs[p.Name]) || p.Effect != "read" || p.Login {
			t.Error(p.Name, names, p.Effect, p.Login)
		}
		for l, all := range says {
			text := p.Texts[l].Description
			if l == "en" {
				text = p.Description
			}
			for _, s := range all {
				if !strings.Contains(text, s) {
					t.Errorf("%s in %s does not say %q", p.Name, l, s)
				}
			}
		}
	}
	for l, advice := range map[string]string{"en": "Do not recommend a product", "es": "No recomiendes un producto", "pt": "Não recomende um produto"} {
		if guide := set.Guide + set.Texts[l].Guide; !strings.Contains(guide, advice) {
			t.Error("the guide in", l, "does not forbid advice")
		}
	}
	given := map[string][]string{"finance_products": {"kind", "query"}, "finance_product": {"product"}, "loan_examples": {"product", "amount", "months"}}
	for kind, shape := range set.Reads {
		if !slices.Equal(shape.Given, given[kind]) {
			t.Error(kind, "is given", shape.Given)
		}
		for _, f := range shape.Fields {
			if sensitive(f) && f != "documents" && f != "conditions" { // the ones that the site asks of everybody
				t.Error(kind, "has", f)
			}
		}
	}

	// What looks like the data of someone stops before the site is asked.
	e, asked := bankEngine(t, bankInDollars, bankProduct+bankExamples, spec.Settings{Country: "US"})
	for _, x := range []string{"1032456789", "1.032.456.789", "ana@mail.test", "born 12/03/1980", "+1 555 010 0199", "4111 1111 1111 1111", "١٠٣٢٤٥٦٧"} {
		if res, raw := askBank(t, e, "list_financial_products", map[string]any{"query": x}); res.Data != nil || strings.Count(raw, "nothing of the person goes here") < 2 {
			t.Error(x, raw)
		}
	}
	for _, tool := range []string{"get_financial_product", "get_loan_example"} {
		for _, x := range []string{"https://bank.test/p/1032456789", "https://bank.test/p/home?mail=ana@mail.test", "https://bank.test/p/home?mail=ana%40mail.test"} {
			if res, raw := askBank(t, e, tool, map[string]any{"product": x}); res.Data != nil || strings.Count(raw, "nothing of the person goes here") < 2 {
				t.Error(tool, x, raw)
			}
		}
		if res, raw := askBank(t, e, tool, map[string]any{"product": "1032456789"}); res.Data != nil {
			t.Error(tool, raw)
		}
	}
	for in, x := range map[string]any{"amount": "4111111111111111", "months": 9000} {
		if res, raw := askBank(t, e, "get_loan_example", map[string]any{"product": "https://bank.test/p/home", in: x}); res.Data != nil {
			t.Error(in, raw)
		}
	}
	if res, raw := askBank(t, e, "list_financial_products", map[string]any{"kind": "pension"}); res.Data != nil || strings.Count(raw, "Choose account, card, loan, deposit or insurance.") < 2 {
		t.Error(raw)
	}
	if len(asked()) > 0 {
		t.Error("it visited the site:", asked())
	}
	// An input that no tool has goes nowhere.
	askBank(t, e, "list_financial_products", map[string]any{"query": "loan", "income": "98765", "name": "Jane Roe"})
	for _, s := range asked() {
		if strings.Contains(s, "98765") || strings.Contains(s, "Jane") {
			t.Error("the site was told", s)
		}
	}
}

// The amounts are in the currency of the site, whatever the country of the engine.
func TestTheCurrencyOfAFinancialProduct(t *testing.T) {
	t.Parallel()
	for _, x := range []struct{ says, country, currency, fee string }{
		{`"country":"JP",`, "US", "JPY", "4"},
		{`"currency":"EUR",`, "MX", "EUR", "4.5"},
		{"", "US", "USD", "4.5"},
	} {
		e, _ := bankEngine(t, x.says, "", spec.Settings{Country: x.country})
		res, _ := askBank(t, e, "list_financial_products", map[string]any{"kind": "account"})
		one := res.Data["products"].([]any)[0].(map[string]any)
		fee := one["fees"].([]any)[0].(map[string]any)
		if one["currency"] != x.currency || fee["currency"] != x.currency || fee["amount"] != x.fee {
			t.Error(x, one["currency"], fee)
		}
	}
}

func TestTheExampleOfABank(t *testing.T) {
	t.Parallel()
	const site, loan = "bancocaracola.example", "https://bancocaracola.example/productos/libre-inversion"
	raw := readExample(t, site)
	g := coreIn(t, spec.Settings{Country: "CO", Language: "es"}, town{trialPages, &[]fetch.Request{}}, raw)
	d, err := spec.ParseDefinition([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := g.Try(t.Context(), engine.Plain{Definition: d}); err != nil || len(out.Answers) != 3 {
		t.Error("the three tools should answer:", out, err)
	}
	res, err := ask(t, g, site, "list_financial_products", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if x := res.Lines["es"]; len(x) != 3 || x[0].Detail != "Créditos · 21,50 % E.A., fija, De 12 a 60 meses, al 2026-12-01" {
		t.Errorf("%+v", x)
	}
	says(t, res.Message, []string{"No es un consejo", "effective fixed / year; nominal fixed / year", "no se pueden comparar tal cual"}, nil)
	res, err = ask(t, g, site, "get_loan_example", map[string]string{"product": loan, "amount": "20000000", "months": "48"})
	if err != nil {
		t.Fatal(err)
	}
	if x := res.Lines["es"]; len(x) != 1 || !strings.Contains(x[0].Title, "609.300 al mes") || !strings.Contains(x[0].Side, "29.246.400") {
		t.Errorf("%+v", x)
	}
	for l, word := range map[string]string{"en": "not advice", "es": "No es un consejo", "pt": "Não é um conselho"} {
		r, _ := g.Known(site)
		res, err := g.Use(spec.WithLanguage(t.Context(), l), r, "get_financial_product", map[string]string{"product": loan})
		if err != nil || !strings.Contains(res.Message, word) {
			t.Error(l, err, res.Message)
		}
		if x := res.Lines[l]; len(x) != 7 || x[0].Title != "Libre Inversión" || x[3].Title != "Sujeto a estudio de crédito" || x[6].Href != "https://bancocaracola.example/solicitar/libre-inversion" {
			t.Errorf("%s: %+v", l, x)
		}
	}
}
