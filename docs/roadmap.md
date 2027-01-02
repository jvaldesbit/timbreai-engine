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
| **Platforms**: the systems sites are built with | One signature to name it, one platform file to recognize its sites and read them | Two JSON files. A cart is still [code](extending.md#a-new-platform-technology) |
| **Industries**: what a kind of site lets you do | One toolset per trade | One JSON file |
| **Countries**: language, currency, addresses, time | One file per country and settings per engine, nothing fixed in the code | One JSON file |

The engine itself stays agnostic. A test fails if the interpreter names a trade or a site, and another one if anything
outside the data of each country and each language names a country, a city or a currency.

## Two questions, two files

Two things are easy to mix up, because both are called "supporting" a site:

- **How is this site read?** That is technology, and the answer is a **platform**: Shopify, VTEX, WooCommerce, Tiendanube.
  One file in [`spec/platforms`](../spec/platforms) reads every shop built on that system.
- **What can an agent do here?** That is an industry, and the answer is a **toolset**: shops, cinemas, shipments, procedures.
  One file in [`spec/toolsets`](../spec/toolsets) says what the tools of that trade ask and answer, whatever the site.

They combine. A pharmacy on VTEX is the platform `vtex` with the toolset `shop`:

| What it is (toolset) | On a platform with a file | With a definition of its own | Scanned with `timbre scan` |
|---|---|---|---|
| Shop, pharmacy or supermarket (`shop`) | ✅ nothing to write | ✅ | a draft for `shop` |
| Branches and offices (`places`) | no platform file yet | ✅ | a draft for `places` |
| Cinema (`cinema`) | no platform file yet | ✅ | only as a list: a draft for `records` |

A site can have both: a shop on a platform with a file adds its branches with
[a definition](definitions.md#a-shop-with-reads-of-its-own), and has the tools of the two.

A draft is a definition that a person still has to review. Today the fifteen platform files serve the toolset `shop` and no other.

Which one do I need?

- **A site on a system the engine reads:** nothing. The engine only needs [a learner](extending.md#shops-without-a-definition).
- **A site on one of those systems, with something its platform does not give:** [a definition](definitions.md#a-shop-with-reads-of-its-own) with only that.
- **Another site of a trade it knows:** [a definition](definitions.md), one small file for that site.
- **A system it does not read yet:** [a platform file](extending.md#a-new-platform-technology).
- **A trade it does not know yet:** [a toolset](extending.md#a-new-toolset-industry), and a definition for each site.

Countries and protocols are two more questions, apart from these: where the people are, and how an agent reaches the engine.

## Platforms

The technology: how a site is read. The engine recognizes a system with `detect`, and reads it when it has a platform file.

| System | Recognized | Read without a definition |
|---|---|---|
| Shopify | ✅ | ✅ through its UCP entrance |
| VTEX | ✅ | ✅ |
| WooCommerce | ✅ | ✅ |
| Tiendanube / Nuvemshop | ✅ | ✅ |
| Adobe Commerce (Magento) | ✅ | ✅ through its GraphQL |
| PrestaShop | ✅ | ✅ version 1.7 and later; one combination at a time |
| Jumpseller | ✅ | ✅ through its public MCP entrance; without it, search and products by its pages, in the themes that mark them like the official ones |
| BigCommerce | ✅ | ✅ products with their options, in its Stencil themes; search too, where the shop lets automated visits in |
| OpenCart | ✅ | ✅ search and products, in the default theme of versions 2.3 to 4.1 and the ones that mark them like it. Each shop writes its own text for what is not in stock: where it says neither yes nor no, as `2-3 Days`, `available` comes empty |
| Shopware | ✅ | ✅ version 6, in the shops that keep its own storefront; one variant at a time |
| Wix Stores | ✅ | ✅ products with their options, on a domain of their own; search only where the site has the Wix Site Search app at `/search`, and often just its first three products. Its pages are read up to 8 MiB, because its server writes the data of the whole page in them |
| Odoo | ✅ | ✅ search and products, in versions 16 to 19; every variant in 19, and the one shown in the others, whose pages do not say whether there is any: its `available` comes empty |
| Salesforce Commerce Cloud | ✅ | planned |
| SAP Commerce | ✅ | planned |
| Mercado Shops | ✅ | planned |
| Ecwid | ✅ | ✅ its Instant Sites, on `company.site` or a domain of their own: products with their options, price and stock, the categories that the site shows first, and the first products of each one. No search by words: their `robots.txt` closes it to programs. A store that scripts draw inside another site is recognized and not read |
| Squarespace | ✅ | ✅ products with their variants, and the products of a shop page, by its address, in the themes that mark them like versions 7.0 (Brine) and 7.1. No search by words: its `robots.txt` closes it to programs |
| Webflow Ecommerce | ✅ | ✅ products with their options and the price of their default variant, the products of any page that lists them, and the categories that the home page links. The prices of the other variants are not in the page. No search by words: where a site has one, it gives no prices |
| VTEX FastStore | ✅ as VTEX | ✅ as VTEX, in the shops whose own host answers its catalog; products also by the links of its pages, which end in the id of a variant, except translated ones |
| Headless shops of other systems | by their framework at most, such as Next.js | no: [what works today](#headless-shops) |

### Headless shops

In a headless shop the window is an application of its own, and the system behind it may be any. There is no file for all of them, because
nothing in their addresses or their data is common. What the engine can do today:

- **When the window passes on the public API of its system**, and its home page has a sign of that system, the platform file reads it
  as any other shop. FastStore is that case. Its `/api/graphql` is not used: it only takes queries registered when each shop is
  built, by a hash that changes with them.
- **Without a definition**, the learner can find the search, from a form or by watching the page in a browser, and read its results from
  that call, or from the JSON-LD, the `__NEXT_DATA__` or the links of the page. Then there is only `search_site`.
- **With a definition**, `jsonld` reads the products that a page describes for search engines, and `script` with the key `__NEXT_DATA__`
  or `state` the data it carries for its own scripts. [`timbre scan`](scanning.md) writes the first draft, and
  [`timbre scan -browser`](scanning.md#a-draft-from-a-browser) finds the calls for data that the page makes to its own host.

What it cannot do: tell which system is behind a window that does not say it, call an API on another host or one that needs a key, or fill a cart
there. JSON-LD often has one price and not every variant, and what `__NEXT_DATA__` holds changes when the shop changes its application.

## Industries

What an agent can do on a site, whatever it is built with.

| Trade | Toolset | Status |
|---|---|---|
| Shops | `shop` | ✅ |
| Shipments | `shipments` | ✅ |
| Cinemas | `cinema` | ✅ |
| Public offices and procedures | `procedures` | ✅ |
| Trips | `trips` | ✅ |
| Hotels and stays | `hotels` | ✅ |
| Branches and offices | `places` | ✅ |
| Car workshops | `workshops` | ✅ |
| Wholesale prices | `wholesale` | ✅ |
| Any list or table, whatever it is about | `records` | ✅ |
| Mobile plans and SIM cards | `mobile`; the phones are `shop` | ✅ plans and prices; coverage of a place, planned |
| Restaurants | `restaurants`, with `places` for branches and opening hours | ✅ |
| Health appointments | `health`: only what is public, and nothing of a patient | ✅ |
| Events and tickets | `events` | ✅ |
| Banks and insurance | `finance`: only what is published, without advice and with nothing of a person | ✅ |
| Jobs, real estate and vehicles | `jobs`, `homes`, `vehicles`: they apply to nothing and contact nobody | ✅ |

**Pharmacies and supermarkets are not missing.** They are shops, and `shop` already works for them as for any other shop.
What is planned is only what makes them different:

| Trade | Works today with | Planned on top |
|---|---|---|
| Pharmacies | ✅ `shop`, and `pharmacy` for stock by branch and pharmacies on duty | nothing else for now |
| Supermarkets | ✅ `shop`, `grocery` for the price in a store or an area and the delivery and pickup windows, and `check_branch_stock` of `pharmacy` for stock by store | nothing else for now |

## Countries

The engine was extracted from a product that serves Colombia. To work everywhere it needs:

- [x] Settings per engine, not package variables: country, language, time zone, agent identity
- [x] Categories and cities as configuration, not fixed lists
- [x] Prices with their currency, and numbers and hours read and written as each country does
- [x] Searching, comparing and writing addresses with texts in any script
- [ ] Phone numbers and whole addresses by country, besides the city, the region and the postal code
- [x] The words that the engine recognizes in a page, and the ones the shop learner tries, [as data of each language](words.md)
- [x] What the engine says, per engine and in any language, [as data](messages.md)
- [ ] Words for more languages than Spanish, English, Portuguese, German, French, Italian and some Japanese
- [x] Cities, units and categories of a country [as data](extending.md#a-new-country), and what a site says of its own
- [x] Example definitions and tests for sites in at least five countries

## Scanning a site nobody described

- [x] Tell what a site is built with (`detect`, 0.3)
- [x] Learn the search of a shop on a known platform
- [x] Find the public data of a page on its own: embedded JSON, structured data, tables ([`scan`](scanning.md))
- [x] Propose a definition for a site, for a person to review
- [ ] Read what a page asks for after it loads, in a browser, and propose a definition from those calls ([#68](https://github.com/jvaldesbit/timbreai-engine/issues/68))
- [ ] Notice when a site changed and say what broke

## Protocols

- [x] MCP (0.1)
- [x] Poppy discovery document (0.2)
- [x] OpenAPI, plain HTTP (0.3)
- [x] [UCP server](ucp.md) for shopping agents: catalog search and lookup, over REST and MCP
- [ ] In UCP, the options of a product one by one, browsing by category without words, and older versions of the protocol
- [ ] `llms.txt` and agent cards, where they help an agent find the engine

## Known limits today

- **Cities of nine countries.** [`spec/places`](../spec/places) has the main ones of Argentina, Brazil, Chile, Colombia, Germany,
  Mexico, Peru, Spain and the United States. Elsewhere, give yours in `Settings.Cities`. Without them, a carrier takes any
  text as a city, `estimate_delivery` asks for the postal code, and `find_stores` is not offered. A `note` in a file says
  which of its codes nobody checked.
- **Units.** Weights and sizes are asked for in the units of the engine, and each site gets them in its own. Two are always
  the same, as their names say: `distance_km` of `find_stores` and the size of an engine, in cc.
- **A delivery is asked in the country of the engine**, not in the one of the shop.
- **A currency can be a guess.** VTEX does not say it in its products: it is the one of the definition or of the recipe, else
  the one of the country of the engine, until a cart asks the shop. The other platforms say theirs. A plain `$` in a page
  leaves the currency empty.
- **The sales channel of VTEX goes in the cart and its prices.** The search, the products and the estimate of
  a delivery are the ones of the main channel.
- **It speaks three languages:** Spanish, English and Portuguese. In another one, [add what it says](messages.md); until then it speaks
  English. The notes of `timbre scan` about what it could not read, and what is wrong with a definition or a rule, are for whoever
  writes them and stay in English.
- **The `browser` package** expects a separate browser service for anything beyond the fast ways to learn a shop.
  That service is not published yet.
- **Pages that are not in UTF-8** are read, and searched, in the encoding they declare. A page that declares none and is not in
  UTF-8 is read as windows-1252, so one in Japanese or Russian that says nothing is not understood. In the links of a page in
  another encoding, letters that are not escaped after the `?` are taken as UTF-8.
- **Words stuck together.** In Arabic and Hebrew the article and some prepositions are part of the word: `قاهرة` does not find
  `القاهرة`. `Muenchen` does not find `München` either.
- **Seven languages.** In a page in another one, the engine does not know which fields of a form ask for personal data, nor
  which button pays. [Add its words](words.md) before you let an agent send forms there.
- **Recognizing is not reading.** `detect` names more than twenty systems; the engine reads fifteen of them, and the ones you [add](extending.md#a-new-platform-technology). Of those, `detect` also says whether the page shows a shop that is read.
- **Carts are code.** The ones of VTEX, Shopify and WooCommerce, and the stores and deliveries of VTEX, are Go. A platform added as data
  has search, products and what else its file reads, without a cart.
- **Tiendanube has search and products only.** Categories and carts are missing, a search gives the first page of results,
  and of a shop that sells in several countries only the main one is read.
  A theme that does not mark its products like the others looks like a search without results.
- **Read only, by design.** The engine does not sign in, buy or book. That is not on this roadmap.

## How to help

Pick a row that says "next" or "planned" and open an issue. A platform or a trade is JSON:
see [Extending the engine](extending.md).
