// Command timbre serves the definitions of a folder to AI agents over MCP, and checks them.
//
//	timbre serve -dir ./definitions -addr :8080
//	timbre check ./definitions/*.json
//	timbre try   ./definitions/example.com.json
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/mcp"
	"github.com/jvaldesbit/timbreai-engine/openapi"
	"github.com/jvaldesbit/timbreai-engine/poppy"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

var version = "dev"

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	e, err := engine.New()
	if err != nil {
		log.Fatal(err)
	}
	switch os.Args[1] {
	case "serve":
		f := flag.NewFlagSet("serve", flag.ExitOnError)
		dir := f.String("dir", "definitions", "folder with one JSON definition for each site")
		addr := f.String("addr", "127.0.0.1:8080", "where to listen")
		domain := f.String("domain", "", "public domain that reaches this server over https: also serves its Poppy document")
		name := f.String("name", "timbreai-engine", "name of who publishes, in the Poppy document")
		_ = f.Parse(os.Args[2:])
		files, _ := filepath.Glob(filepath.Join(*dir, "*.json"))
		for _, d := range read(files) {
			if err := e.Add(d); err != nil {
				log.Printf("left out: %v", err)
			}
		}
		log.Printf("%d sites at http://%s/mcp", len(e.Sites()), *addr)
		mux := http.NewServeMux()
		mux.Handle("/mcp", mcp.Handler(e, mcp.Options{Version: version}))
		server := ""
		if *domain != "" {
			server = "https://" + *domain + "/v1"
		}
		mux.Handle("/v1/", http.StripPrefix("/v1", openapi.Handler(e, openapi.Options{Version: version, Server: server})))
		if *domain != "" {
			doc, err := poppy.New(poppy.Options{Name: *name, Domain: *domain, APIs: []poppy.API{poppy.MCP("https://"+*domain+"/mcp", ""),
				{Type: "openapi", URL: server + "/openapi.json", Description: "The same actions over plain HTTP, for agents that do not speak MCP. Read only, no sign-in"}}})
			if err != nil {
				log.Fatal(err)
			}
			mux.Handle(poppy.Path, poppy.Handler(doc))
			log.Printf("Poppy document at https://%s%s", *domain, poppy.Path)
		}
		srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
		log.Fatal(srv.ListenAndServe())
	case "detect":
		for _, site := range os.Args[2:] {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			found, err := detect.Site(ctx, fetch.New(), site)
			cancel()
			if err != nil {
				fmt.Printf("%s: could not be opened\n", site)
				continue
			}
			if len(found) == 0 {
				fmt.Printf("%s: nothing known\n", site)
			}
			for _, m := range found {
				note := ""
				if m.Readable {
					note = "  (readable without a definition)"
				}
				fmt.Printf("%s: %s [%s]%s\n", site, m.Name, m.Kind, note)
			}
		}
	case "check":
		bad := false
		for _, d := range read(os.Args[2:]) {
			if err := e.Check(d); err != nil {
				fmt.Printf("%s: %v\n", d.Site, err)
				bad = true
				continue
			}
			fmt.Printf("%s: ok\n", d.Site)
		}
		if bad {
			os.Exit(1)
		}
	case "try":
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		for _, d := range read(os.Args[2:]) {
			res, err := e.Try(ctx, d)
			if err != nil {
				fmt.Printf("%s: %v\n", d.Site, err)
				continue
			}
			out, _ := json.MarshalIndent(res, "", "  ")
			fmt.Printf("%s: %s\n", d.Site, out)
		}
	case "version":
		fmt.Println(version)
	default:
		usage()
	}
}

func read(files []string) (out []spec.Definition) {
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			log.Fatal(err)
		}
		d, err := spec.ParseDefinition(raw)
		if err != nil {
			log.Fatalf("%s: %v", f, err)
		}
		out = append(out, d)
	}
	return out
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: timbre serve [-dir definitions] [-addr 127.0.0.1:8080] [-domain example.com] | detect SITE... | check FILE... | try FILE... | version")
	os.Exit(2)
}
