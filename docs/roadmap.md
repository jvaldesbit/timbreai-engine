<p align="center">
  <b>🇺🇸 English</b> · <a href="roadmap.es.md">🇨🇴 Español</a>
</p>

# Roadmap

The engine was extracted from a product that serves Colombia, and some of that still shows. This list says what is
not done, so nobody finds out the hard way.

## Known limits in 0.1

- **Categories are fixed.** A definition's `category` must be one of `spec.CatalogCategories`.
- **Some toolsets carry Colombian assumptions**: the city list used by a few inputs, the default time zone
  (`mapping.Zone`), and words in Spanish that the shop learner tries.
- **Global settings.** `fetch.UserAgent`, `spec.AgentProfile`, `spec.Country`, `spec.Language` and `mapping.Zone` are
  package variables, and the toolsets in use are shared by every engine in a process.
- **The `browser` package** expects a separate browser service for anything beyond the quick ways of learning a shop.
  That service is not published yet.
- **No UCP server.** Poppy and MCP are served; UCP is only spoken to Shopify shops.

## Next

- [ ] Categories and cities as configuration
- [ ] Per-engine settings instead of package variables
- [ ] Publish the browser service
- [x] Poppy document (0.2)
- [ ] UCP handler
- [ ] A hook to explore a site nobody described and propose actions
- [ ] More example definitions, for sites that publish an open API
- [ ] JSON Schema for definitions, toolsets and platforms
