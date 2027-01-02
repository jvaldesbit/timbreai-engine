package engine_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/mcp"
	"github.com/jvaldesbit/timbreai-engine/openapi"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// An invented shop that says of some of its sizes whether there is any, and of others nothing.
const quietShop = `{"site":"quiet.example","name":"Quiet","category":"home","currency":"USD","home":"https://quiet.example","reads":{"product":[{
	"request":{"url":"https://quiet.example/d?id={escape(last(split(pathof(product), '/')))}"},"each":["[root] as p"],
	"fields":{"name":"p.name","variants":"map(p.sizes, ({id: .id, name: .id, price: '5', available: .stock}))"}}]}}`

// What a page does not tell is null everywhere, with a sentence that says so, and never a yes or a no.
func TestAvailabilityThatNobodyTells(t *testing.T) {
	t.Parallel()
	for lang, note := range map[string]string{"en": "does not say whether there is any", "es": "la página no dice si hay", "pt": "a página não diz se há"} {
		e, err := engine.NewForTest(engine.WithSettings(spec.Settings{Language: lang}), engine.WithSender(pages{
			"https://quiet.example/d?id=lamp": `{"name":"Lamp","sizes":[{"id":"s","stock":false},{"id":"m"},{"id":"l","stock":true}]}`,
			"https://quiet.example/d?id=desk": `{"name":"Desk","sizes":[{"id":"s","stock":false},{"id":"l","stock":true}]}`,
		}))
		if err != nil {
			t.Fatal(err)
		}
		if err := e.AddJSON([]byte(quietShop)); err != nil {
			t.Fatal(err)
		}
		for id, want := range map[string]string{"lamp": "[false,null,true]", "desk": "[false,true]"} {
			type answer struct {
				Message string
				Data    struct {
					Product struct {
						Variants []map[string]any
					}
				}
			}
			check := func(by string, a answer) {
				t.Helper()
				got := []any{}
				for _, v := range a.Data.Product.Variants {
					is, said := v["available"]
					if !said {
						t.Errorf("%s left the field out: %v", by, v)
					}
					got = append(got, is)
				}
				if raw, _ := json.Marshal(got); string(raw) != want {
					t.Errorf("%s in %s says %s of the %s", by, lang, raw, id)
				}
				if strings.Contains(a.Message, note) != (id == "lamp") {
					t.Errorf("%s in %s: %s", by, lang, a.Message)
				}
			}
			input := `{"product":"https://quiet.example/p/` + id + `"}`
			var plain answer
			w := httptest.NewRecorder()
			openapi.Handler(e, openapi.Options{}).ServeHTTP(w, httptest.NewRequest("POST", "/sites/quiet.example/actions/get_product", strings.NewReader(`{"input":`+input+`}`)))
			if err := json.Unmarshal(w.Body.Bytes(), &plain); err != nil || w.Code != 200 {
				t.Fatal(w.Code, w.Body.String(), err)
			}
			check("openapi", plain)

			q := httptest.NewRequest("POST", "https://agents.test/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"use_site_action","arguments":{"site":"quiet.example","action":"get_product","input":`+input+`}}}`))
			q.Header.Set("Content-Type", "application/json")
			q.Header.Set("Accept", "application/json, text/event-stream")
			w = httptest.NewRecorder()
			mcp.Handler(e, mcp.Options{}).ServeHTTP(w, q)
			var said struct {
				Result struct{ StructuredContent answer }
			}
			if err := json.Unmarshal(w.Body.Bytes(), &said); err != nil {
				t.Fatal(w.Body.String(), err)
			}
			check("mcp", said.Result.StructuredContent)
		}
	}
}
