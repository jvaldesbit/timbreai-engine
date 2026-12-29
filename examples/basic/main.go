// Command basic loads one definition and lists the tools its site gets.
//
//	go run ./examples/basic
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	engine "github.com/jvaldesbit/timbreai-engine"
)

func main() {
	e, err := engine.New()
	if err != nil {
		log.Fatal(err)
	}
	raw, err := os.ReadFile("examples/definitions/swiftparcel.example.json")
	if err != nil {
		log.Fatal(err)
	}
	if err := e.AddJSON(raw); err != nil {
		log.Fatal(err)
	}
	tools, err := e.Tools(context.Background(), "swiftparcel.example")
	if err != nil {
		log.Fatal(err)
	}
	for _, t := range tools {
		fmt.Printf("%s — %s\n", t.Name, t.Description)
		for _, f := range t.Input {
			fmt.Printf("  in: %s (%s)\n", f.Name, f.Type)
		}
	}
	// Swift Parcel is made up, so using the tool would find no site. With a real definition:
	//   res, err := e.Use(ctx, "swiftparcel.example", "track_shipment", map[string]string{"number": "SP123456"})
}
