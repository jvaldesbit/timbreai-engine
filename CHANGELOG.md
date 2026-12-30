# Changelog

This project follows [Semantic Versioning](https://semver.org). Before 1.0, minor versions can break the API.

## Unreleased

- Tiendanube / Nuvemshop shops are read without a definition: `search_site` and `get_product` (#8). Their `robots.txt`
  closes the search of the shop, so the engine looks for the words in the sitemap and opens at most 8 products.
- `browser`: `Learner.Shortcut` no longer uses the search form of those shops. Without a sitemap the answer is `ErrRefused`.
- `spec`: `Recipe.Listed` tells a recipe whose site is never told what is searched, because the words go in the fragment.

## 0.5.1 — 2026-12-30

- `browser`: the engine's name is now on every request of the browser, not only on those of the page. With the full
  Chrome, requests the browser makes on its own, like the icon of a site, went out without it (#19).
- `browser`: an answer like 403 with nothing in it is `ErrRefused` with the full Chrome too, where it was a page that
  did not open (#19).

## 0.5.0 — 2026-12-30

- A JSON Schema for definitions, `schemas/definition.schema.json`, for completion and structural checks in an editor.
  A test fails when it and the engine stop naming the same fields. Thanks to @youssef061204 (#13).
- CI: static analysis, tests on Windows on every change and on macOS every week, CodeQL, OpenSSF Scorecard, and build provenance for the downloads.
- CI now runs the tests that drive a real browser.
- Contributors sign a [CLA](CLA.md) once, on their first pull request.

## 0.4.0 — 2026-12-29

For programs that keep more than the engine reads:

- `mapping`: `Tools.Own`, `Site.Inside` and `Tools.OwnOffers` add what a site reads and changes for one person, with the
  same checks. The engine never calls them, and it refuses any request marked `Own` or with a `Method`.
- `mapping`: `Compile`, `CompileBody`, `CheckOwnRequest` and `NamesSecret` check fields of your own with the rules of the
  engine.
- `spec.Decode`: the strict reader of definitions, for a type that adds fields to one.
- `spec.Words`: the sentences about a wrong input can be changed. The ones that were still in Spanish are now in English.
- `shop`: `PlatformOf`, `Shop.Find`, `Shop.CartLink` and `Host` let a program prepare a cart its own way. `Line`, `Plain`,
  `Money` and `Link` are what the package itself uses.
- `browser`: `Learner.Open` hands over a `Page` to work on, with `LinesScript`, `News` and `Complains` to read what it says.
  `Learner.Search` asks a site without an engine. `Engine.Ask` and `ErrStarted` give the browser service other jobs.
- `engine`: `NewCore` makes the `Core` an `Engine` is built on. It loads any `Definition`, an interface for types that add to
  `spec.Definition`; `Plain` is the one that adds nothing. `Core.Loaded` gives a site in use with what was added to it,
  `Core.World` what the engine can reach, `Core.Rules` the rules in use, and `Core.Now` is its clock.
- `engine`: adding definitions prepares only the ones that changed.
- `engine`: `New` gives no engine when the rules of `WithRules` do not pass. Before, it gave one with the rules of the
  engine, besides the error.
- `spec.Words.Site`: the domain shown as an example when the one of a definition is wrong.
- `spec.VariantMark`: what `VariantID` puts between a product and its variant.

## 0.3.0 — 2026-12-29

- `detect` package and `timbre detect`: tell what a site is built with. More than twenty systems, as data.
- `openapi` package: the same actions over plain HTTP, with an OpenAPI 3.1 document. `timbre serve` mounts it at `/v1`.
- Roadmap rewritten: platforms, industries, countries.

## 0.2.0 — 2026-12-29

- `poppy` package: write and serve the Poppy discovery document, so personal agents find the engine from a domain.
- `timbre serve -domain`: serves the Poppy document next to MCP.

## 0.1.0 — 2026-12-29

First public version, extracted from TimbreAI.

- `engine.Engine`: add definitions, list the tools of a site, use one.
- Toolsets: shop, shipments, cinema, procedures, trips, places, workshops, wholesale.
- Platforms: Shopify (UCP), VTEX, WooCommerce.
- `mcp.Handler`: serve an engine to agents.
- `timbre` command: `check`, `try`, `serve`.
