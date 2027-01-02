package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/browser"
	"github.com/jvaldesbit/timbreai-engine/detect"
	"github.com/jvaldesbit/timbreai-engine/scan"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// look is a way to see what a page publishes.
type look func(e *engine.Engine, hints *scan.Hints, address string) (*scan.Page, error)

// arriving reads what the page brings when it arrives.
func arriving(e *engine.Engine, hints *scan.Hints, address string) (*scan.Page, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return hints.Site(ctx, scan.Client(e.Settings()), address)
}

// exploring reads what the page asks for, in a browser of this machine.
func exploring(e *engine.Engine, hints *scan.Hints, address string) (*scan.Page, error) {
	address = "https://" + strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(address), "http://"), "https://")
	if err := spec.OfficialPage(address); err != nil {
		return nil, err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt) // or the browser would stay open
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, browser.ExploreTime+30*time.Second) // it takes a moment to start
	defer cancel()
	fmt.Fprintln(os.Stderr, "opening the page in a browser: it can take up to two minutes")
	x, err := browser.Learner{Proxy: browser.NewProxy()}.With(e.Settings()).Explore(ctx, os.Getenv("BROWSER_PATH"), address)
	if err != nil { // also when the site said no in the middle: then it is left alone
		return nil, err
	}
	return hints.Explored(x)
}

// scanPage tells what a page publishes and writes a draft of its definition, for a person to review.
func scanPage(e *engine.Engine, see look, systems detect.Detector, address, file string, use int, whole bool) error {
	hints := scan.DefaultHints()
	hints.Detector = systems
	p, err := see(e, hints, address)
	if err != nil {
		return err
	}
	var only []scan.Records
	if use != 0 {
		if use < 0 || use > len(p.Found) {
			return fmt.Errorf("-use: there are %d kinds of rows", len(p.Found))
		}
		only = p.Found[use-1 : use]
	}
	draft, failed := p.Propose(e, only...)
	if whole {
		out := struct {
			Page  *scan.Page  `json:"page"`
			Draft *scan.Draft `json:"draft"` // null when the page has nothing to read
		}{p, draft}
		if err := printJSON(out); err != nil {
			return err
		}
	} else {
		tell(p)
		if failed != nil {
			fmt.Printf("\nNo draft: %v.\n", failed)
		} else {
			fmt.Println("\nTo review, because the scan only guesses:")
			for _, g := range draft.Guesses {
				fmt.Println("  -", spec.CleanLine(g))
			}
			fmt.Println("\nRead from this page with the draft:")
			for _, a := range draft.Answers {
				fmt.Printf("  %s: %d rows\n", a.Tool, a.Rows)
			}
			if file == "" {
				fmt.Println("\nDraft:")
				if err := printJSON(draft.Definition); err != nil {
					return err
				}
			}
		}
	}
	if file == "" || failed != nil {
		return nil
	}
	// It never takes the place of a definition that somebody already reviewed.
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	x := json.NewEncoder(f)
	x.SetEscapeHTML(false)
	x.SetIndent("", "  ")
	if err := x.Encode(draft.Definition); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "draft written in %s: review it, then use timbre check and timbre try\n", file)
	return nil
}

func printJSON(v any) error {
	x := json.NewEncoder(os.Stdout)
	x.SetEscapeHTML(false)
	x.SetIndent("", "  ")
	return x.Encode(v)
}

func tell(p *scan.Page) {
	fmt.Println(p.Address)
	for _, m := range p.Built {
		note := ""
		if m.Readable {
			note = "  (readable without a definition)"
		}
		fmt.Printf("Built with %s [%s]%s\n", m.Name, m.Kind, note)
	}
	for _, n := range p.Notes {
		fmt.Println("Not read:", n)
	}
	if len(p.Found) == 0 {
		fmt.Println("No rows were found that a definition can read: no JSON, no structured data and no tables. Of a page that asks for its data once it is open, see -browser.")
	}
	const most = 8
	for i, r := range p.Found {
		if i == most {
			fmt.Printf("\n…and %d more: use -json to see them all\n", len(p.Found)-most)
			break
		}
		from := r.Source.Format
		if from == "" {
			from = "json"
		}
		fmt.Printf("\n%d. %d rows from %s\n", i+1, r.Count, spec.CleanLine(strings.Join([]string{from, r.Source.Key, r.Type, r.Title}, " ")))
		if r.Call != "" {
			fmt.Printf("   call: %s\n", r.Call)
		}
		fmt.Printf("   each: %s\n", spec.CleanLine(strings.Join(r.Each, "; ")))
		for j, f := range r.Fields {
			if j == 15 {
				fmt.Printf("   …and %d more fields\n", len(r.Fields)-j)
				break
			}
			fmt.Printf("   %-28s %-8s %d/%d  %s  → %s\n", spec.Truncate(f.Name, 28), f.Kind, f.Have, r.Count, spec.CleanLine(f.Path), spec.Truncate(f.Sample, 60))
		}
	}
}
