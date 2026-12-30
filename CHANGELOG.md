# Changelog

This project follows [Semantic Versioning](https://semver.org). Before 1.0, minor versions can break the API.

## Unreleased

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
