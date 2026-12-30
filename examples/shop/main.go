// Command shop searches a shop that has no definition: the engine works out how it searches.
//
//	go run ./examples/shop your-shop.com "coffee"
//
// Only ask shops you run or that allow it, and name yourself in the settings.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/browser"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: shop DOMAIN WORDS")
	}
	who := spec.Settings{Country: "MX", Language: "es", UserAgent: "my-agent/0.1 (+https://example.com/contact)"}
	// No browser service: only the quick ways.
	e, err := engine.New(engine.WithSettings(who), engine.WithLearner(browser.New("", "").With(who)))
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	res, err := e.Use(ctx, os.Args[1], "search_site", map[string]string{"query": os.Args[2]})
	if err != nil {
		log.Fatal(err)
	}
	out, _ := json.MarshalIndent(res.Data, "", "  ")
	fmt.Println(res.Message)
	fmt.Println(string(out))
}
