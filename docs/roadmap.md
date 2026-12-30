<p align="center">
  <b>🇺🇸 English</b> · <a href="roadmap.es.md">🇨🇴 Español</a>
</p>

# Roadmap

## Where this is going

**Any website, in any industry, in any country, usable by any AI agent.**

The engine should be able to look at a site it has never seen, tell what it is built with, and give an agent tools
for it. A site built with a known system needs no work at all. A trade the engine knows needs one small file per site.
A new trade needs one file, and no change to the engine.

Three things have to grow for that, and each one grows as data, not as code:

| Grows | How | A contribution is |
|---|---|---|
| **Platforms**: the systems sites are built with | One signature to recognize it, one platform file to read it | Two JSON files |
| **Industries**: what a kind of site lets you do | One toolset per trade | One JSON file |
| **Countries**: language, currency, addresses, time | Settings per engine, nothing fixed in the code | Configuration |

The engine itself stays agnostic. A test fails if the interpreter names a trade or a site.

## Platforms

The engine recognizes a system with `detect`, and reads it when it has a platform file.

| System | Recognized | Read without a definition |
|---|---|---|
| Shopify | ✅ | ✅ through its UCP entrance |
| VTEX | ✅ | ✅ |
| WooCommerce | ✅ | ✅ |
| Tiendanube / Nuvemshop | ✅ | ✅ through its sitemap |
| Adobe Commerce (Magento) | ✅ | next |
| PrestaShop | ✅ | next |
| Jumpseller | ✅ | planned |
| BigCommerce | ✅ | planned |
| Salesforce Commerce Cloud | ✅ | planned |
| SAP Commerce | ✅ | planned |
| Mercado Shops, Ecwid, OpenCart, Shopware, Odoo | ✅ | planned |
| Wix, Squarespace, Webflow | ✅ | planned |
| VTEX FastStore and other headless shops | not yet | planned |

"Next" are the ones with the most shops in Latin America and Europe after the four already read.

## Industries

| Trade | Toolset | Status |
|---|---|---|
| Shops | `shop` | ✅ |
| Shipments | `shipments` | ✅ |
| Cinemas | `cinema` | ✅ |
| Public offices and procedures | `procedures` | ✅ |
| Trips | `trips` | ✅ |
| Branches and offices | `places` | ✅ |
| Car workshops | `workshops` | ✅ |
| Wholesale prices | `wholesale` | ✅ |
| Pharmacies | availability by branch, on-duty pharmacies | planned |
| Supermarkets | price by store, delivery windows | planned |
| Mobile plans and SIM cards | plans, coverage, prices | planned |
| Hotels and stays | availability and price by date | planned |
| Restaurants | menu, opening hours, booking | planned |
| Health appointments | specialties, free slots | planned |
| Events and tickets | dates, places, prices | planned |
| Banks and insurance | public rates and products | planned |
| Other search engines | jobs, real estate, cars | planned |

Pharmacies and supermarkets are shops today: `shop` already searches them. What is planned is what makes them
different, such as stock by branch.

## Countries

The engine was extracted from a product that serves Colombia. To work everywhere it needs:

- [x] Settings per engine, not package variables: country, language, time zone, agent identity
- [x] Categories and cities as configuration, not fixed lists
- [ ] Prices with their currency, and numbers written as each country writes them
- [ ] Addresses and phone numbers by country
- [ ] The words the shop learner tries, in more languages than Spanish
- [ ] Example definitions and tests for sites in at least five countries

## Scanning a site nobody described

- [x] Tell what a site is built with (`detect`, 0.3)
- [x] Learn the search of a shop on a known platform
- [ ] Find the public data of a page on its own: embedded JSON, structured data, tables
- [ ] Propose a definition for a site, for a person to review
- [ ] Notice when a site changed and say what broke

## Protocols

- [x] MCP (0.1)
- [x] Poppy discovery document (0.2)
- [x] OpenAPI, plain HTTP (0.3)
- [ ] UCP server for shopping agents: catalog search and lookup
- [ ] `llms.txt` and agent cards, where they help an agent find the engine

## Known limits today

- **Some toolsets speak of Colombia.** `cinema`, `shipments`, `trips`, `wholesale` and `workshops` answer prices in COP and
  name its cities in their texts or in their options. For another country, pass your own with `engine.WithRules`.
- **Cities only for Colombia.** Elsewhere, `find_stores` and `estimate_delivery` need the ones of `Settings.Cities`. The
  field `bogota` of a definition also stays from there.
- **Still of the whole program:** `spec.Words`, the messages of the errors, `browser.ProductPages` and the functions of
  `mapping.Register`.
- **The `browser` package** expects a separate browser service for anything beyond the fast ways to learn a shop.
  That service is not published yet.
- **Recognizing is not reading.** `detect` names more than twenty systems; the engine reads four of them.
- **Tiendanube is searched by the addresses of its products.** Its `robots.txt` closes the shop's own search, so the
  engine looks for the words in the sitemap and opens at most 8 products. A product whose address does not say the word
  is not found, and neither is a shop whose sitemap is over 2 MB (some 2,500 products). Categories and carts are missing.
- **Read only, by design.** The engine does not sign in, buy or book. That is not on this roadmap.

## How to help

Pick a row that says "next" or "planned" and open an issue. A platform or a trade is JSON:
see [Extending the engine](extending.md).
