// Command timbre serves the definitions of a folder to AI agents over MCP, OpenAPI and UCP, and checks them.
//
//	timbre serve -dir ./definitions -addr :8080
//	timbre check ./definitions/*.json
//	timbre try   ./definitions/example.com.json
//	timbre scan  -o draft.json https://www.example.com/list
//	timbre scan  -browser https://www.example.com/list
//
// They take flags that say who asks and from where, before the files: -country, -language, -timezone, -agent,
// -ucp-profile, -categories, -cities, -default-city, -units and -search-hosts; and -rules, for your own toolsets and platforms.
// detect and scan also take -signatures, to recognize more systems.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // the time zones, for systems that do not have them

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/browser"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/mcp"
	"github.com/jvaldesbit/timbreai-engine/openapi"
	"github.com/jvaldesbit/timbreai-engine/poppy"
	"github.com/jvaldesbit/timbreai-engine/scan"
	"github.com/jvaldesbit/timbreai-engine/spec"
	"github.com/jvaldesbit/timbreai-engine/ucp"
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
		domain := f.String("domain", "", "public domain that reaches this server over https: also serves its Poppy document, and puts it in the UCP profile")
		name := f.String("name", "timbreai-engine", "name of who publishes, in the Poppy document")
		shops := f.String("shops", "", "domains of shops without a definition to serve over UCP too, with commas between them: the engine learns how each one searches")
		e := start(f, func() (out []engine.Option) {
			if *shops != "" {
				out = append(out, engine.WithLearner(browser.New("", "")))
			}
			return out
		})
		files, _ := filepath.Glob(filepath.Join(*dir, "*.json"))
		for _, d := range read(files) {
			if err := e.Add(d); err != nil {
				log.Printf("left out: %s", reason(err))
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
			doc, err := poppy.New(poppy.Options{Name: *name, Domain: *domain, APIs: []poppy.API{poppy.MCPFor(e.Voice(context.Background()), "https://"+*domain+"/mcp"),
				poppy.OpenAPIFor(e.Voice(context.Background()), server+"/openapi.json")}})
			if err != nil {
				log.Fatal(err)
			}
			mux.Handle(poppy.Path, poppy.Handler(doc))
			log.Printf("Poppy document at https://%s%s", *domain, poppy.Path)
		}
		agents, err := ucp.New(e, ucp.Options{Endpoint: public(*domain, *addr) + "/ucp", Name: *name, Version: version, Shops: list(*shops)})
		if err != nil {
			log.Fatal(err)
		}
		agents.Mount(mux)
		log.Printf("UCP profile at %s%s", public(*domain, *addr), ucp.Path)
		srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
		log.Fatal(srv.ListenAndServe())
	case "detect":
		f := flag.NewFlagSet("detect", flag.ExitOnError)
		more := signatures(f)
		who, rules, err := configure(f, os.Args[2:])
		if err != nil {
			log.Fatal(err)
		}
		web, systems := scan.Client(who), detect.For(rules, *more...)
		for _, site := range f.Args() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			found, err := systems.Site(ctx, web, site)
			cancel()
			if err != nil {
				fmt.Printf("%s: could not be opened\n", site)
				continue
			}
			if len(found) == 0 {
				fmt.Printf("%s: nothing known\n", site)
			}
			for _, m := range found {
				fmt.Printf("%s: %s\n", site, built(m))
			}
		}
	case "scan":
		f := flag.NewFlagSet("scan", flag.ExitOnError)
		out := f.String("o", "", "file to write the draft in; it must not exist")
		use := f.Int("use", 0, "number of the rows to write the draft from, as they are listed; without it, the best ones")
		whole := f.Bool("json", false, "print everything as JSON")
		visit := f.Bool("browser", false, "open the page in a browser, use it a few times as a visitor would, and write the draft from what it asks for: takes up to two minutes. The browser is the Chrome or Chromium of this machine, or the one in BROWSER_PATH")
		more := signatures(f)
		e := start(f)
		if f.NArg() != 1 {
			usage()
		}
		look := arriving
		if *visit {
			look = exploring
		}
		if err := scanPage(e, look, detect.For(e.Rules(), *more...), f.Arg(0), *out, *use, *whole); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", f.Arg(0), err)
			os.Exit(1)
		}
	case "check":
		f := flag.NewFlagSet("check", flag.ExitOnError)
		e := start(f)
		bad := false
		for _, d := range read(f.Args()) {
			if err := e.Check(d); err != nil {
				fmt.Printf("%s: %s\n", d.Site, reason(err))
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
				fmt.Printf("%s: %s\n", d.Site, reason(err))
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

// public is the address that others use for this server: its domain, or this machine when it has none.
func public(domain, addr string) string {
	if domain != "" {
		return "https://" + domain
	}
	_, port, _ := net.SplitHostPort(addr)
	return "http://127.0.0.1:" + cmp.Or(port, "80")
}

// start reads the flags of a command and makes its engine with the ones that say who asks and from where. The options of more
// are asked for once the flags are read.
func start(f *flag.FlagSet, more ...func() []engine.Option) *engine.Engine {
	who, rules, err := configure(f, os.Args[2:])
	if err != nil {
		log.Fatal(err)
	}
	with := []engine.Option{engine.WithSettings(who), engine.WithRules(rules)}
	for _, x := range more {
		with = append(with, x()...)
	}
	e, err := engine.New(with...)
	if err != nil {
		log.Fatal(err)
	}
	return e
}

// configure reads the flags that every command takes, with the ones that f already has.
func configure(f *flag.FlagSet, args []string) (s spec.Settings, rules spec.Rules, err error) {
	f.StringVar(&s.Country, "country", "", "two letters of the country of the people it serves (default "+spec.Country+")")
	f.StringVar(&s.Language, "language", "", "their language, without the country (default "+spec.Language+")")
	f.StringVar(&s.UserAgent, "agent", "", "how it names itself to the sites: your program and a way to reach you")
	f.StringVar(&s.AgentProfile, "ucp-profile", "", "address of your UCP profile, which some shops ask for")
	f.StringVar(&s.DefaultCity, "default-city", "", "key of the city a tool takes when nobody says one")
	f.Func("units", "metric or imperial, for weights and sizes (default the ones of the country)", func(x string) error { s.Units = spec.Units(x); return nil })
	zone := f.String("timezone", "UTC", "where their days begin and end: the name of a time zone, as Area/City")
	categories := f.String("categories", "", "the ones a definition can have, with commas between them, instead of the usual ones")
	cities := f.String("cities", "", "file with the cities people can ask about, written as the ones of spec/places")
	hosts := f.String("search-hosts", "", "more companies that run the search box of other sites, with commas between them")
	mine := f.String("rules", "", "files or folders with your own toolsets and platforms, with commas between them. One with the name of another takes its place")
	if err = f.Parse(args); err != nil {
		return s, rules, err
	}
	if s.Zone, err = time.LoadLocation(*zone); err != nil {
		return s, rules, err
	}
	if s.Categories = list(*categories); *cities != "" {
		if err = places(&s, *cities); err != nil {
			return s, rules, fmt.Errorf("%s: %w", *cities, err)
		}
	}
	if *hosts != "" {
		s.SearchHosts = append(slices.Clone(spec.SearchHosts), list(*hosts)...)
	}
	if rules, err = ruleFiles(list(*mine)); err != nil {
		return s, rules, err
	}
	return s, rules, s.Filled().Check()
}

func list(s string) (out []string) {
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// places takes from the file of a country what the flags did not say.
func places(s *spec.Settings, file string) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	p, err := spec.ParsePlaces(raw)
	if err != nil {
		return err
	}
	if s.Country != "" && !strings.EqualFold(s.Country, p.Country) {
		return fmt.Errorf("it has the cities of %s, and -country is %s", p.Country, s.Country)
	}
	s.Country, s.Cities, s.Units = p.Country, p.Cities, cmp.Or(s.Units, p.Units)
	if len(s.Categories) == 0 && len(p.Categories) > 0 {
		s.Categories = slices.Concat(spec.CatalogCategories, p.Categories)
	}
	return nil
}

// built names a system that was found, and says whether the engine reads the site as it is.
func built(m detect.Match) string {
	out := fmt.Sprintf("%s [%s]", m.Name, m.Kind)
	switch {
	case m.Readable:
		out += "  (readable without a definition)"
	case m.Supported:
		out += "  (made with it, but this page shows no shop that the engine reads)"
	}
	return out
}

// signatures adds the flag with the systems that detect does not know yet.
func signatures(f *flag.FlagSet) *[]detect.Signature {
	out := new([]detect.Signature)
	f.Func("signatures", "file with more systems to recognize, written as detect/signatures.json. One with the id of another takes its place", func(path string) error {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		*out, err = detect.ParseSignatures(raw)
		return err
	})
	return out
}

// ruleFiles are the rules of the engine with the ones of some files or folders.
func ruleFiles(paths []string) (spec.Rules, error) {
	rules := spec.RuleFiles()
	for _, path := range paths {
		files := []string{path}
		if info, err := os.Stat(path); err != nil {
			return rules, err
		} else if info.IsDir() {
			if files, err = filepath.Glob(filepath.Join(path, "*.json")); err != nil {
				return rules, err
			}
			if len(files) == 0 {
				return rules, fmt.Errorf("%s: there are no .json files", path)
			}
		}
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				return rules, err
			}
			var is struct {
				Kind string `json:"kind"` // only a toolset has it
			}
			if err := json.Unmarshal(raw, &is); err != nil {
				return rules, fmt.Errorf("%s: %w", file, err)
			}
			f := spec.RuleFile{Kind: spec.RulePlatform, Body: raw}
			if is.Kind != "" {
				f.Kind = spec.RuleTools
			}
			if rules, err = rules.With(&f); err != nil {
				return rules, fmt.Errorf("%s: %w", file, err)
			}
		}
	}
	return rules, nil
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
		for _, x := range spec.OldFields(raw) {
			fmt.Fprintf(os.Stderr, "%s: %s\n", f, x)
		}
		out = append(out, d)
	}
	return out
}

// reason is where a definition is wrong, which the error keeps apart from its message.
func reason(err error) string {
	if e := (*spec.Error)(nil); errors.As(err, &e) && len(e.Fields) > 0 {
		out := slices.Sorted(maps.Values(e.Fields))
		return strings.Join(out, "; ")
	}
	return err.Error()
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: timbre serve [-dir definitions] [-addr 127.0.0.1:8080] [-domain example.com] [-shops shop.example,...] | detect [-agent NAME] [-signatures FILE] SITE... | scan [-browser] [-signatures FILE] [-o draft.json] [-use N] [-json] ADDRESS | check FILE... | try FILE... | version")
	fmt.Fprintln(os.Stderr, "all but version take -country, -language, -timezone, -agent, -ucp-profile, -categories, -cities, -default-city, -units, -search-hosts and -rules")
	os.Exit(2)
}
