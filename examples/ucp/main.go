// Command ucp serves some shops to shopping agents, over the Universal Commerce Protocol.
//
//	go run ./examples/ucp your-shop.com another-shop.com
//	curl http://127.0.0.1:8080/.well-known/ucp
//	curl http://127.0.0.1:8080/ucp/catalog/search -d '{"query":"coffee"}' \
//	  -H 'UCP-Agent: profile="http://127.0.0.1:8080/ucp/agent.json"'
//
// Only serve shops you run or that allow it, and name yourself in the settings.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/browser"
	"github.com/jvaldesbit/timbreai-engine/spec"
	"github.com/jvaldesbit/timbreai-engine/ucp"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: ucp DOMAIN...")
	}
	e, err := engine.New(engine.WithLearner(browser.New("", "")),
		engine.WithSettings(spec.Settings{Country: "MX", Language: "es", UserAgent: "my-agent/0.1 (+https://example.com/contact)"}))
	if err != nil {
		log.Fatal(err)
	}
	s, err := ucp.New(e, ucp.Options{Endpoint: "http://127.0.0.1:8080/ucp", Shops: os.Args[1:]}) // https://your-domain.com/ucp, for others to reach it
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	s.Mount(mux)
	log.Print("http://127.0.0.1:8080" + ucp.Path)
	log.Fatal((&http.Server{Addr: "127.0.0.1:8080", Handler: mux, ReadHeaderTimeout: 10 * time.Second}).ListenAndServe())
}
