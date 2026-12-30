# Changelog

This project follows [Semantic Versioning](https://semver.org). Before 1.0, minor versions can break the API.

## Unreleased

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
