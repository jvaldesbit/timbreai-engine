// Command timbre serves the definitions of a folder to AI agents over MCP, and checks them.
//
//	timbre serve -dir ./definitions -addr :8080
//	timbre check ./definitions/*.json
//	timbre try   ./definitions/example.com.json
//	timbre scan  -o draft.json https://www.example.com/list
//
// The four take flags that say who asks and from where, before the files: -country, -language, -timezone, -agent,
// -ucp-profile and -categories.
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
	"strings"
	"time"
	_ "time/tzdata" // the time zones, for systems that do not have them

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
	switch os.Args[1] {
	case "serve":
		f := flag.NewFlagSet("serve", flag.ExitOnError)
		dir := f.String("dir", "definitions", "folder with one JSON definition for each site")
		addr := f.String("addr", "127.0.0.1:8080", "where to listen")
		domain := f.String("domain", "", "public domain that reaches this server over https: also serves its Poppy document")
		name := f.String("name", "timbreai-engine", "name of who publishes, in the Poppy document")
		e := start(f)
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
	case "scan":
		f := flag.NewFlagSet("scan", flag.ExitOnError)
		out := f.String("o", "", "file to write the draft in; it must not exist")
		use := f.Int("use", 0, "number of the rows to write the draft from, as they are listed; without it, the best ones")
		whole := f.Bool("json", false, "print everything as JSON")
		e := start(f)
		if f.NArg() != 1 {
			usage()
		}
		if err := scanPage(e, f.Arg(0), *out, *use, *whole); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", f.Arg(0), err)
			os.Exit(1)
		}
	case "check":
		f := flag.NewFlagSet("check", flag.ExitOnError)
		e := start(f)
		bad := false
		for _, d := range read(f.Args()) {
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
		f := flag.NewFlagSet("try", flag.ExitOnError)
		e := start(f)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		for _, d := range read(f.Args()) {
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

// start reads the flags of a command and makes its engine with the ones that say who asks and from where.
func start(f *flag.FlagSet) *engine.Engine {
	var s spec.Settings
	f.StringVar(&s.Country, "country", "", "two letters of the country of the people it serves (default US)")
	f.StringVar(&s.Language, "language", "", "their language, without the country (default en)")
	f.StringVar(&s.UserAgent, "agent", "", "how it names itself to the sites: your program and a way to reach you")
	f.StringVar(&s.AgentProfile, "ucp-profile", "", "address of your UCP profile, which some shops ask for")
	zone := f.String("timezone", "UTC", "where their days begin and end, such as America/Mexico_City")
	categories := f.String("categories", "", "the ones a definition can have, with commas between them, instead of the usual ones")
	_ = f.Parse(os.Args[2:])
	var err error
	if s.Zone, err = time.LoadLocation(*zone); err != nil {
		log.Fatal(err)
	}
	if *categories != "" {
		for _, c := range strings.Split(*categories, ",") {
			s.Categories = append(s.Categories, strings.TrimSpace(c))
		}
	}
	e, err := engine.New(engine.WithSettings(s))
	if err != nil {
		log.Fatal(err)
	}
	return e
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
	fmt.Fprintln(os.Stderr, "usage: timbre serve [-dir definitions] [-addr 127.0.0.1:8080] [-domain example.com] | detect SITE... | scan [-o draft.json] [-use N] [-json] ADDRESS | check FILE... | try FILE... | version")
	fmt.Fprintln(os.Stderr, "serve, scan, check and try also take -country, -language, -timezone, -agent, -ucp-profile and -categories")
	os.Exit(2)
}
