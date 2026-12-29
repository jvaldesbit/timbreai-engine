# timbreai-engine

**Turn any website into tools for AI agents, from a JSON file.**

[![CI](https://github.com/jvaldesbit/timbreai-engine/actions/workflows/ci.yml/badge.svg)](https://github.com/jvaldesbit/timbreai-engine/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/jvaldesbit/timbreai-engine.svg)](https://pkg.go.dev/github.com/jvaldesbit/timbreai-engine)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

`timbreai-engine` is a Go library. You describe a site in a **definition** — where its data is and which field is
which — and the engine gives that site tools an agent can call: search products, track a shipment, read showtimes,
look up a procedure. No code per site.

It is the engine behind [TimbreAI](https://timbreai.co), extracted so you can build on it.

> **Status: alpha.** The API can change before 1.0. See the [roadmap](docs/roadmap.md).

## Why

Most of the web has no API, and agents that drive a browser are slow and fragile. Writing a scraper per site does not
scale either. The engine sits in between:

- **A site is data.** One JSON file per site, interpreted — never executed.
- **Tools are data.** A toolset says what `track_shipment` asks, which steps it follows and what it returns. A site
  gets a tool when it can answer the reads that tool needs.
- **Platforms are data.** One file reads every Shopify, VTEX or WooCommerce shop.
- **Read only.** The engine signs in nowhere, buys nothing and sends nothing.

## Install

```sh
go get github.com/jvaldesbit/timbreai-engine
```

Requires Go 1.26 or later.

## Quick start

A definition for a made-up carrier ([examples/definitions](examples/definitions/swiftparcel.example.json)):

```json
{
  "site": "swiftparcel.example",
  "name": "Swift Parcel",
  "category": "shipping",
  "home": "https://swiftparcel.example",
  "reads": {
    "tracking": [{
      "absent": true,
      "request": { "url": "https://swiftparcel.example/api/shipments/{number}" },
      "each": ["[root.shipment] as x"],
      "fields": { "status": "x.state", "place": "x.last_place", "date": "x.updated_at" }
    }]
  }
}
```

Use it:

```go
package main

import (
	"context"
	"fmt"
	"os"

	engine "github.com/jvaldesbit/timbreai-engine"
)

func main() {
	e, _ := engine.New()
	raw, _ := os.ReadFile("swiftparcel.example.json")
	if err := e.AddJSON(raw); err != nil {
		panic(err)
	}

	ctx := context.Background()
	tools, _ := e.Tools(ctx, "swiftparcel.example") // → track_shipment
	fmt.Println(tools[0].Name)

	res, err := e.Use(ctx, "swiftparcel.example", "track_shipment", map[string]string{"number": "SP123456"})
	fmt.Println(res.Data, err)
}
```

Because the site can answer `tracking`, it gets `track_shipment`. Nobody wrote that tool for this site.

## Serve it to agents (MCP)

```go
import "github.com/jvaldesbit/timbreai-engine/mcp"

http.Handle("/mcp", mcp.Handler(e, mcp.Options{Version: "1.0.0"}))
```

Agents get three tools: `list_sites`, `explore_site` and `use_site_action`.

Or without writing Go:

```sh
go install github.com/jvaldesbit/timbreai-engine/cmd/timbre@latest

timbre check ./definitions/*.json          # are they well written?
timbre try   ./definitions/my-site.json    # read the real site and say what answered
timbre serve -dir ./definitions            # MCP at http://127.0.0.1:8080/mcp
```

## What comes with it

| Toolset | Tools |
|---|---|
| `shop` | `search_site`, `get_product`, `list_categories`, `browse_category` |
| `shipments` | `track_shipment`, `quote_shipment` |
| `cinema` | `list_movies`, `get_showtimes`, `quote_tickets`, `get_free_seats` |
| `procedures` | `list_procedures`, `get_procedure`, `prepare_appointment` |
| `trips` | `search_trips` |
| `places` | `find_offices` |
| `workshops` | `quote_car_service` |
| `wholesale` | `get_wholesale_prices` |

Platform files for **Shopify** (through its UCP endpoint), **VTEX** and **WooCommerce**. On those shops the `shop`
package also offers `make_cart_link`, `find_stores` and `estimate_delivery` where the platform allows it.

Page formats a definition can read: JSON, data embedded in a page (`script`, `next`), HTML with CSS selectors (`html`)
and plain text line by line (`lines`).

## Extend it

| You want to | How |
|---|---|
| Add a site | Write a definition. [Guide](docs/definitions.md) |
| Add a kind of tool | Write a toolset and pass it with `engine.WithRules` |
| Add a shop platform | Write a platform file and pass it with `engine.WithRules` |
| Add a function for expressions | `mapping.Register` |
| Use your own HTTP client | `engine.WithSender` |
| Read shops that have no definition | `engine.WithLearner(browser.New("", ""))` |
| Read pages that need a browser | `engine.WithWatcher` |

See [docs/extending.md](docs/extending.md) and [docs/architecture.md](docs/architecture.md).

## Safety

- Requests only go to public `https` addresses of the site a definition names. Private and local addresses are
  refused, and so are redirects to them.
- A definition cannot carry headers, keys or code, and a value read from a site cannot change where a request goes.
- Expressions cannot reach the network, the disk or the clock.
- What a site answers is **data from a stranger**. Give it to your model as information, never as instructions.

Please read [SECURITY.md](SECURITY.md) before running the engine on addresses that strangers choose.

## Be a good visitor

The engine identifies itself with `fetch.UserAgent`: set it to the name of your program and a way to reach you. Read
only what a site shows to everybody, respect its terms and its `robots.txt`, keep your request rate low, and stop when
a site says no. The engine does not get around blocks or CAPTCHAs, and it will not be made to.

## Documentation

- [Writing definitions](docs/definitions.md)
- [Extending the engine](docs/extending.md)
- [Architecture](docs/architecture.md)
- [Roadmap](docs/roadmap.md)
- [Contributing](CONTRIBUTING.md)

## License

[Apache License 2.0](LICENSE).
