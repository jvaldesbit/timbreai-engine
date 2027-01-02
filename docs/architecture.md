<p align="center">
  <b>🇺🇸 English</b> · <a href="architecture.es.md">🇨🇴 Español</a>
</p>

# Architecture

The engine has three kinds of data and one interpreter.

```
 definition (one per site)      toolset (one per trade)        platform (one per shop system)
        │ how the site is read          │ what tools do                 │ how all its shops are read
        └──────────────┬────────────────┴───────────────┬───────────────┘
                       ▼                                ▼
                 mapping: compiles expressions, runs the steps, reads the rows
                       │
                       ▼
                 fetch: guarded HTTP        browser: optional, for pages that need one
```

A platform and a toolset answer different questions: how a site is read, which is technology, and what an agent can do there,
which is an industry. See [Two questions, two files](roadmap.md#two-questions-two-files).

## Packages

| Package | What it is |
|---|---|
| `engine` (root) | `Engine`: add definitions, list the tools of a site, use one. `Core`: what it is built on, for programs whose definitions say more or whose rules change while they run |
| `spec` | The types: `Definition`, `Toolset`, `Platform`, `Rules`, `ToolResult`, errors. Also the toolsets and platform files that come with the engine |
| `mapping` | The interpreter: expressions, functions, page formats, steps |
| `fetch` | The HTTP client: public addresses only, size limits, no proxy |
| `shop` | What the shop platforms need code for: carts, stores, delivery |
| `browser` | Works out how a shop searches; opens pages that only show data in a browser |
| `detect` | Tells what a site is built with, from signatures kept as data |
| `scan` | Tells which data a page publishes and writes a draft of its definition, for a person to review |
| `openapi` | The same actions over plain HTTP, with an OpenAPI document |
| `poppy` | The discovery document personal agents look for at `/.well-known/poppy.json` |
| `ucp` | The shops as one catalog for shopping agents, over the [Universal Commerce Protocol](ucp.md): search and look up. A program adds its own cart or checkout |
| `mcp` | `http.Handler` that serves an engine over the Model Context Protocol |
| `cmd/timbre` | A small program: `check`, `try`, `serve`, `detect`, `scan` |

## How a site gets its tools

1. A toolset declares **reads**: named shapes such as `tracking` with fields `status`, `place`, `date`.
2. A definition says how its site answers some of those reads, and a platform file how all the sites of a system do. A shop can have
   both: then the definition goes first, read by read, and the platform gives the others.
3. Each tool has one or more **ways**, and each way needs some reads. A site is offered a tool when it can answer every
   read of at least one way.

So a definition never names a tool, and a toolset never names a site. `mapping/agnostic_test.go` fails if the
interpreter names a trade.

## How a tool runs

`Engine.Use` finds the site, picks the first way the site can meet and follows its steps: read the site, work
something out, stop and ask the agent for a missing input, return. Reads are cached for a few minutes, so many agents
asking the same thing do not become many visits.

## What is deliberately not here

Signing in to sites, storing credentials, placing orders, a database, a scheduler and a catalog of sites. The engine
is a library: it keeps nothing and runs nothing on its own. Those belong to the program that uses it.
