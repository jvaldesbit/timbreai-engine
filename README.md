<p align="center">
  <a href="https://timbreai.co">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset=".github/assets/banner-dark.png">
      <img src=".github/assets/banner-light.png" alt="TimbreAI Engine — Your agent rings. The web answers." width="100%">
    </picture>
  </a>
</p>

<p align="center">
  <b>🇺🇸 English</b> · <a href="README.es.md">🇨🇴 Español</a>
</p>

<p align="center">
  <a href="https://github.com/jvaldesbit/timbreai-engine/actions/workflows/ci.yml"><img src="https://github.com/jvaldesbit/timbreai-engine/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://pkg.go.dev/github.com/jvaldesbit/timbreai-engine"><img src="https://img.shields.io/badge/go-reference-14224a?logo=go&logoColor=cfe3ff" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-14224a" alt="License"></a>
  <img src="https://img.shields.io/badge/status-alpha-dd3b28" alt="Status: alpha">
  <img src="https://img.shields.io/badge/protocols-Poppy%20%C2%B7%20MCP%20%C2%B7%20OpenAPI%20%C2%B7%20UCP-cfe3ff?labelColor=14224a" alt="Poppy, MCP, OpenAPI and UCP">
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/definitions.md">Write a definition</a> ·
  <a href="docs/extending.md">Extend</a> ·
  <a href="docs/architecture.md">Architecture</a> ·
  <a href="docs/roadmap.md">Roadmap</a> ·
  <a href="https://timbreai.co">timbreai.co</a>
</p>

# timbreai-engine

**Turn any website into tools for AI agents, from a JSON file.**

`timbreai-engine` is a Go library. You describe a site in a **definition** — where its data is and which field is
which — and the engine gives that site tools an agent can call: search products, track a shipment, read showtimes,
look up a procedure. No code per site.

It is the engine behind [TimbreAI](https://timbreai.co), extracted so you can build on it.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/how-dark.png">
    <img src=".github/assets/how-light.png" alt="How it works: a personal agent finds the engine with Poppy and rings over MCP, timbreai-engine reads the public pages of any website from JSON definitions, and the web answers." width="100%">
  </picture>
</p>

> **Status: alpha.** The API can change before 1.0. See the [roadmap](docs/roadmap.md).

## Why

Most of the web has no API, and agents that drive a browser are slow and fragile. Writing a scraper per site does not
scale either. The engine sits in between:

- **A site is data.** One JSON file per site, interpreted — never executed.
- **Tools are data.** A toolset says what `track_shipment` asks, which steps it follows and what it returns. A site
  gets a tool when it can answer the reads that tool needs.
- **Platforms are data.** One file reads every Shopify, VTEX, WooCommerce, Tiendanube, Magento, PrestaShop, Jumpseller, BigCommerce, OpenCart, Shopware, Wix Stores, Odoo, Squarespace, Ecwid or Webflow shop.
- **Read only.** The engine signs in nowhere, buys nothing and sends nothing.

A platform is technology, how a site is read; a toolset is an industry, what an agent can do there. A pharmacy on VTEX uses one of
each: see [Two questions, two files](docs/roadmap.md#two-questions-two-files).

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

For a list with pages, a filter and a record of each thing, see [a site with an open API, step by step](docs/open-api.md).

## Serve it to agents (Poppy, MCP, OpenAPI and UCP)

**Poppy** is how a personal agent finds you: it looks for `/.well-known/poppy.json` on your domain and learns where
your tools are. **MCP** is how it then uses them. **OpenAPI** gives the same actions over plain HTTP, for
agents that do not speak MCP. **UCP** is how shopping agents ask what shops sell: search products and look them up. The engine
serves the four.

```go
import (
	"github.com/jvaldesbit/timbreai-engine/mcp"
	"github.com/jvaldesbit/timbreai-engine/openapi"
	"github.com/jvaldesbit/timbreai-engine/poppy"
	"github.com/jvaldesbit/timbreai-engine/ucp"
)

http.Handle("/mcp", mcp.Handler(e, mcp.Options{Version: "1.0.0"}))

doc, _ := poppy.New(poppy.Options{
	Name:   "Acme",
	Domain: "acme.com", // the domain that serves the document
	APIs:   []poppy.API{poppy.MCP("https://acme.com/mcp", "")},
})
http.Handle(poppy.Path, poppy.Handler(doc))

http.Handle("/v1/", http.StripPrefix("/v1", openapi.Handler(e, openapi.Options{Server: "https://acme.com/v1"})))

shops, _ := ucp.New(e, ucp.Options{Endpoint: "https://acme.com/ucp"})
shops.Mount(http.DefaultServeMux) // also /.well-known/ucp
```

An agent that is asked about `acme.com` reads the Poppy document, connects to `/mcp` and gets three tools:
`list_sites`, `explore_site` and `use_site_action`. It never has to open a page in a browser. UCP only searches and looks up: it sells nothing, and your
program can [add its own checkout](docs/ucp.md#add-your-cart-or-your-checkout).

Or without writing Go:

```sh
go install github.com/jvaldesbit/timbreai-engine/cmd/timbre@latest

timbre check ./definitions/*.json          # are they well written?
timbre try   ./definitions/my-site.json    # read the real site and say what answered
timbre serve -dir ./definitions            # MCP at http://127.0.0.1:8080/mcp, and UCP
timbre serve -dir ./definitions -domain acme.com   # also the Poppy document
timbre serve -shops your-shop.com          # shops without a definition, over UCP
timbre serve -country MX -language es -timezone America/Mexico_City   # who asks, and from where
timbre serve -cities nz.json -rules ./mine   # with your own cities, toolsets and platforms
timbre detect www.some-shop.com            # what is it built with? can it be read as it is?
timbre scan https://www.some-site.com/list # which data does this page publish? write a draft definition
```

## Where it is going

**Any website, in any industry, in any country.** The engine tells what a site is built with and reads it when it
knows the system:

```sh
$ timbre detect www.some-shop.com
www.some-shop.com: Shopify [commerce]  (readable without a definition)
```

It recognizes more than twenty systems today (Shopify, VTEX, WooCommerce, Tiendanube, Magento, PrestaShop, Jumpseller, Shopware…) and reads
fifteen. Platforms, industries and countries all grow as data, so each one is a JSON file somebody can contribute. The
[roadmap](docs/roadmap.md) says what is done, what is next and where help is wanted.

For a page nobody described, `timbre scan` finds the data in it (embedded JSON, JSON-LD, microdata, tables) and writes a
draft of the definition, with notes on what is a guess. A person reviews it: nothing is put to use on its own. See
[Scanning a page](docs/scanning.md).

## What comes with it

| Toolset | Tools |
|---|---|
| `shop` | `search_site`, `get_product`, `list_categories`, `browse_category` |
| `shipments` | `track_shipment`, `quote_shipment` |
| `cinema` | `list_movies`, `get_showtimes`, `quote_tickets`, `get_free_seats` |
| `procedures` | `list_procedures`, `get_procedure`, `prepare_appointment` |
| `trips` | `search_trips` |
| `hotels` | `search_stays`, `get_stay` |
| `events` | `search_events`, `get_event`: concerts, theater, sports and talks. Movies are in `cinema` |
| `mobile` | `list_mobile_plans`, `get_mobile_plan`: postpaid, prepaid, eSIM and travel plans. Phones are in `shop` |
| `places` | `find_offices` |
| `pharmacy` | `check_branch_stock`, for any shop with branches, and `find_pharmacies_on_duty` |
| `grocery` | `check_store_price` and `get_delivery_windows`, for any shop whose prices or deliveries change by store or area |
| `workshops` | `quote_car_service` |
| `wholesale` | `get_wholesale_prices` |
| `restaurants` | `get_menu`, `check_table_booking`; its branches and opening hours are `find_offices` |
| `health` | `search_health_services`, `get_health_service`, `get_appointment_slots`: professionals, exams and free times. Nothing of a patient |
| `finance` | `list_financial_products`, `get_financial_product`, `get_loan_example`: rates, fees and conditions that banks and insurers publish. No advice, and nothing of a person |
| `jobs` | `search_jobs`, `get_job`: the offers of a job board. It applies to nothing |
| `homes` | `search_homes`, `get_home`: homes for sale or for rent that many advertise. It contacts nobody |
| `vehicles` | `search_vehicles`, `get_vehicle`: vehicles that many sell. The catalog of one dealer can be `shop` |
| `records` | `find_records`, for any list or table, and `browse_records`, for one the site itself searches, filters and pages |

Platform files for **Shopify** (through its UCP endpoint), **VTEX**, **WooCommerce**,
**Tiendanube / Nuvemshop**, **Adobe Commerce (Magento)**, **PrestaShop** (1.7 and later), **Jumpseller**, **BigCommerce**, **OpenCart**, **Shopware** (6), **Wix Stores**, **Odoo** (16 to 19), **Squarespace** (products and shop pages, without search), **Ecwid** (its Instant Sites, without search) and **Webflow Ecommerce** (products and shop pages, without search). The `shop` package also offers `make_cart_link`, `find_stores` and `estimate_delivery` where
the platform allows it.

Page formats a definition can read: JSON, data embedded in a page (`script`, `state`, `next`), structured data (`jsonld`,
`microdata`), tables (`tables`), HTML with CSS selectors (`html`) and plain text line by line (`lines`).

## Extend it

| You want to | How |
|---|---|
| Add a site | Write a definition. [Guide](docs/definitions.md) |
| Add a kind of tool | Write a toolset and pass it with `engine.WithRules` |
| Add a shop platform | Write a platform file and pass it with `engine.WithRules` |
| Add a function for expressions | `spec.Settings.Functions` |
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

The engine identifies itself with the `UserAgent` of its [settings](docs/extending.md#settings): set it to the name of
your program and a way to reach you. It asks for what a tool needs when somebody uses it, and it does not crawl. It does
not read `robots.txt`: if your program goes through many pages or sites on its own, checking it is up to you, and so are
the terms of each site and the rate. When a site refuses every way it has of asking, the engine stops and says so. It
does not get around blocks or CAPTCHAs, and it will not be made to.

## Documentation

- [Writing definitions](docs/definitions.md)
- [A site with an open API, step by step](docs/open-api.md)
- [Scanning a page nobody described](docs/scanning.md)
- [Extending the engine](docs/extending.md)
- [Words of each language](docs/words.md)
- [What the engine says, and how to add a language](docs/messages.md)
- [Shops for shopping agents (UCP)](docs/ucp.md)
- [Architecture](docs/architecture.md)
- [Roadmap](docs/roadmap.md)
- [Contributing](CONTRIBUTING.md)

## Contributing

Every kind of help counts, and you do not need Go: toolsets and platform files are JSON.

- Start with a [`good first issue`](https://github.com/jvaldesbit/timbreai-engine/labels/good%20first%20issue).
- Read the [contributing guide](CONTRIBUTING.md): set up, making a change and the rules of the house.
- Ask or propose ideas in [Discussions](https://github.com/jvaldesbit/timbreai-engine/discussions), in English or Spanish.

How the project decides is in [GOVERNANCE.md](GOVERNANCE.md). If it is useful to you, a ⭐ helps others find it.

## Contributors

Thanks to everyone who has helped.

<a href="https://github.com/jvaldesbit/timbreai-engine/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=jvaldesbit/timbreai-engine" alt="Contributors">
</a>

## License

[Apache License 2.0](LICENSE).

---

<p align="center">
  <img src=".github/assets/logo.svg" width="44" alt=""><br>
  Made in Bogotá by <a href="https://timbreai.co">TimbreAI</a>
</p>
