# Changelog

This project follows [Semantic Versioning](https://semver.org). Before 1.0, minor versions can break the API.

## Unreleased

- New in `mobile`: `check_mobile_coverage` reads the coverage that an operator publishes for a city, a district or a postal code, by generation, and says `not_told` where the site does not tell. It takes no address, phone or location of a person ([#102](https://github.com/jvaldesbit/timbreai-engine/issues/102)).
- Fixed: when the search of a platform file finds nothing in a shop, or is refused, the learner goes on with the search form and the browser, and the file keeps the other reads. Such a `spec.Recipe` has the new `PlatformAt` (`platform_at`): programs that store recipes keep it too; the ones already stored work as before ([#113](https://github.com/jvaldesbit/timbreai-engine/issues/113)).
- Fixed: on BigCommerce, Ecwid, Jumpseller, Magento, OpenCart, PrestaShop, Shopify, Squarespace, Tiendanube, VTEX and Wix, `available` comes empty when the shop does not say whether there is any, and `false` only when it says so. In OpenCart, a text such as `2-3 Days` is neither ([#115](https://github.com/jvaldesbit/timbreai-engine/issues/115)).
- Changed: `detect`, `timbre detect` and `timbre scan` tell a site made with a system from a shop of it that the engine reads. `Readable` is now true only when the page has one of the `signs` of the platform file's `learn`, as for the learner, and the new `Supported` is what `Readable` was: the engine has a file for the system ([#114](https://github.com/jvaldesbit/timbreai-engine/issues/114)).

## 0.14.0 — 2027-01-02

To move from 0.13: `Available` of a `spec.Variant` is now a `*bool`. Write `new(true)` where you wrote `true`, read it with a nil check, and treat nil as "the page does not tell", not as sold out.

- New platform: **Ecwid**, in its Instant Sites, read by their pages, without a key or a search: products with their options, price, currency and stock, categories, and the first products of each one. Stores drawn by scripts inside another site are recognized, not read ([#49](https://github.com/jvaldesbit/timbreai-engine/issues/49)).
- New toolset `finance`: `list_financial_products` and `get_financial_product` read the accounts, cards, loans, deposits and insurance that a site publishes, with the kind and date of each rate, fees, requirements and coverage, and `get_loan_example` the payment example that the site itself shows. It gives no advice, applies for nothing and takes nothing of a person ([#62](https://github.com/jvaldesbit/timbreai-engine/issues/62)).
- **Breaking**: `Available` of `spec.Variant` is a `*bool`, as the one of `spec.ResultItem`: nil, `null` in JSON, when the page does not tell. The tools and `ucp` say so
  instead of a yes, and Odoo 16 to 18 leaves it empty ([#103](https://github.com/jvaldesbit/timbreai-engine/issues/103)).
- New in platform files and definitions: `max_mib`, for a page that can have more than the 2 MiB that are read of any answer, up to 8. Wix Stores declares it, so its
  products are read with the default client. Answers with data keep 2 MiB, and all that is kept in memory has a limit in bytes
  ([#101](https://github.com/jvaldesbit/timbreai-engine/issues/101)).
- New platform: **Squarespace**, read by its pages, without a key: products with their variants, price, currency and stock, and the products of a shop page. It has no search by words, and a platform without a search that can be read no longer offers `search_site`. For it, `state` also reads a dotted name without `window`, as `App.data = {…}` ([#54](https://github.com/jvaldesbit/timbreai-engine/issues/54)).
- New toolsets `jobs`, `homes` and `vehicles`, for the sites that list things posted by many: `search_jobs`, `search_homes` and `search_vehicles` filter and sort, and `get_job`, `get_home` and `get_vehicle` read one listing with its link. They apply to nothing, contact nobody and give no phone, email or name of a private advertiser. Areas have units: `m2`, `ft2`, `ha` and `acre` ([#63](https://github.com/jvaldesbit/timbreai-engine/issues/63)).
- New platform: **Webflow Ecommerce**, read by its pages, without a key: products with their options, currency, and the price and stock of their default variant, the products of any page that lists them, and the categories that the home page links. It has no search by words, and a Webflow site without a shop is not taken for one ([#55](https://github.com/jvaldesbit/timbreai-engine/issues/55)).

## 0.13.0 — 2027-01-02

- New platform: **Odoo** eCommerce, versions 16 to 19, read by its pages, without a key: search, and products with their options, price and currency, and with every variant and its stock in version 19 ([#52](https://github.com/jvaldesbit/timbreai-engine/issues/52)).
- New platform: **Wix Stores**, read by the data its pages carry, without a key: products with their options, price and currency, and search where the site has the Wix Site Search app. Pages over 2 MiB need a client with a larger `Max` ([#53](https://github.com/jvaldesbit/timbreai-engine/issues/53)).
- New: `timbre scan -browser`, step 4 of [#68](https://github.com/jvaldesbit/timbreai-engine/issues/68): a draft from what a page asks for once it is open,
  with `scan.Explored` from Go. The toolset `records` has a tool more, `browse_records`, for a list that the site itself searches, filters and
  pages. See [Scanning](docs/scanning.md#a-draft-from-a-browser).
- New toolset `mobile`: `list_mobile_plans` compares postpaid, prepaid, eSIM and travel plans by data, price, destination and days, and `get_mobile_plan` reads one with its conditions and fine print. It orders and ports nothing ([#58](https://github.com/jvaldesbit/timbreai-engine/issues/58)).
- New toolset `health`: `search_health_services` finds professionals, services and exams by specialty, city and words, `get_health_service` reads what one needs, and `get_appointment_slots` its free times. It books nothing and takes nothing of a patient ([#60](https://github.com/jvaldesbit/timbreai-engine/issues/60)).

## 0.12.0 — 2027-01-02

- New platform: **OpenCart**, read by its pages, without a key: search, and products with their options, price and currency ([#50](https://github.com/jvaldesbit/timbreai-engine/issues/50)).
- New platform: **BigCommerce**, read by the pages of its Stencil themes, without a key: products with their options, price and currency, and search where the shop lets automated visits in ([#45](https://github.com/jvaldesbit/timbreai-engine/issues/45)).
- New toolset `events`: `search_events` finds concerts, theater, sports and talks by city, days and words, and `get_event` reads one with its dates, venue, tickets and fees. It holds and pays nothing ([#61](https://github.com/jvaldesbit/timbreai-engine/issues/61)).
- Platform files can read public MCP entrances: a request with a body takes JSON or an event stream, and a read can be the `fallback` of the one
  before it. Jumpseller is now read by its entrance, also its categories, and by its pages where there is none
  ([#80](https://github.com/jvaldesbit/timbreai-engine/issues/80)).
- New toolset `grocery`, next to `shop`: `check_store_price`, what a product costs in one store or area, and `get_delivery_windows`, when an order is delivered or picked up and for how much ([#57](https://github.com/jvaldesbit/timbreai-engine/issues/57)).
- New in `browser`, steps 2 and 3 of [#68](https://github.com/jvaldesbit/timbreai-engine/issues/68): `Recording.Judge` tells which calls
  bring the data that a visitor sees, and why the others do not. `Learner.Explore` uses the page a few times to find what changes those
  calls: the words of a search, a page, a choice, a date. See [Scanning](docs/scanning.md#what-a-page-asks-for).
- New platform: **Shopware** 6, read by the pages of its storefront, without a key: search, and products with the variant that their address opens, its options, price and currency ([#51](https://github.com/jvaldesbit/timbreai-engine/issues/51)).
- `Learner.Explore` finds the next page by the words of every language of `spec/words`, such as *Siguiente*, *Próxima*, *Suivant* or *Weiter*:
  they are in the new `paging` of each file ([#92](https://github.com/jvaldesbit/timbreai-engine/issues/92)).
- PrestaShop, BigCommerce and Shopware read a product whose address has any depth, with one request and without a redirect for its final
  slash. In a definition, `https://site.example{product}` takes the whole path of an address of the site ([#89](https://github.com/jvaldesbit/timbreai-engine/issues/89)).

## 0.11.0 — 2027-01-02

- New platform: **Jumpseller**, read by its pages, without a key: search, and products with their variants, price and currency.
- PrestaShop shops, from version 1.7, are read without a definition: `search_site`, and `get_product` with the combination that its address opens (#10).
- New toolset `pharmacy`, next to `shop`: `check_branch_stock`, for any shop with branches, and `find_pharmacies_on_duty` ([#11](https://github.com/jvaldesbit/timbreai-engine/issues/11)).
- New platform file: Adobe Commerce (Magento), read through the `/graphql` that it opens to any visitor: search, products with their variants, and categories.
- New toolset `hotels`: `search_stays` finds places to stay by place and dates, and `get_stay` reads one with its rooms, rates and terms. It books nothing.
- New toolset `restaurants`: `get_menu` and `check_table_booking`, which books nothing. With a `places` read, `find_offices` gives the branches and opening hours.
- New in `browser`: `Learner.Record` opens a page and gives the calls for data it makes, as a `Recording`, and `Recorder` does it for a
  tab of yours. It is the first step of [#68](https://github.com/jvaldesbit/timbreai-engine/issues/68); the learner of shops now uses it.

## 0.10.0 — 2027-01-02

- **A new platform needs no Go.** A platform file says in `learn` how the sites of its system are known by their home page and where they
  are searched, and the learner of `browser` takes it from the engine that uses it. The list it had in its code is gone. See
  [A platform](docs/definitions.md#a-platform). Carts are still code.
- `detect.For(e.Rules())` gives a `Detector` whose `Site` and `Page` say `Readable` for the platforms of that engine, and takes signatures of
  yours, which `detect.ParseSignatures` reads. `detect.Site` and `detect.Page` stay as they were. In `scan`, `Hints.Detector`. In the
  command line, `detect` and `scan` say it for the files of `-rules`, and take `-signatures`.
- New: `Engine.Rules`; `spec.LearnerForPlatforms`, for a learner of yours that wants the platforms; `WithPlatforms` in the one of `browser`.
- **Changed:** with `engine.WithRules`, the learner only knows at sight the platforms of those rules. Rules without the ones that come with the
  engine used to find their shops all the same: to keep that, start from `spec.RuleFiles()`, or give the learner
  `browser.New("", "").WithPlatforms(spec.RuleFiles().Platforms)`. Your own copy of one of them, written before `learn`, needs no change.
- A program that uses `Core` and changes its platforms has to tell its learner: `learner.WithPlatforms(core.Rules().Platforms)`. Without that,
  it knows the ones that come with the engine, as before.
- **Changed:** when a home page has the signs of two platforms and both answer a search, the first in the order of the rules, by name, is the
  one used. Of the ones that come with the engine, Shopify now goes before VTEX; it was the other way around.
- **Changed:** `spec.Platform` and `scan.Hints` have one more field: literals without field names no longer compile.
- **A definition adds to the platform of its site.** A shop whose search is learned can now have `reads` or `procedures` of its own next to
  its `example`, which was refused before. It gets the tools of its platform and the ones of its definition. When both give the same
  read, the definition wins, and only for that read. See [A shop with reads of its own](docs/definitions.md#a-shop-with-reads-of-its-own).
  - Nothing changes for a definition with reads and no `example`: the site has the tools of its reads, and nobody learns it. **To get the
    ones of its platform too, add `example`** to it, with a learner in the engine.
  - While such a shop cannot be learned, `Engine` gives the tools of its definition, and tries to learn it again after ten minutes.
- For a program built on `Core`:
  - **Changed:** `Offers`, `ToolsFor`, `Use`, `Searcher`, `RuleSites`, `CheckRule` and `TryRule`, with a recipe that says how the site searches
    (`Recipe.Search`), now count what its definition reads. Before, `Offers`, `ToolsFor`, `Use` and `Searcher` ignored the definition, and the
    others ignored the recipe. To ask for the definition alone, give the recipe of `Known`, as before.
  - `Known` still gives the recipe of the definition alone. For a site that `Known` knows and whose `CatalogSite.Searches()` is true, give
    the recipe that you keep instead, or the tools of its platform are missing.
  - `CatalogSite.Searches()` can now be true for a site with tools of its own. `Core.Try` tries the ones of its definition only.
- `mapping.Site.Over`, new: a site with the reads of another one where it has none.

## 0.9.2 — 2027-01-02

- Docs: platforms (technology, how a site is read) and toolsets (industry, what an agent can do there) are explained apart, and each has its issue template.
- **Fixed:** learning a site with a browser could miss the call that gives its anonymous session, and end in "the search made no request we
  could read". It happened when the browser told the cookies of that answer before the request itself.

## 0.9.1 — 2026-12-30

- `ucp`, for the program that serves it, all optional:
  - `Options.Currency` is the one of a price filter that comes without `context.currency`. Without it, that filter is still left out with a message.
  - `Options.PageSize`, `Options.MaxPageSize`, and `Options.CategoryHelp` to describe the filter `categories`.
  - `Operation` has `Idempotent`, `Destructive` and `OpenWorld`, the hints of MCP, besides `ReadOnly`. The ones of the catalog now say that they
    reach others. The title of a tool also goes in its `title`.
  - `Found.Notes`: what a `Catalog` wants to tell the agent about an answer.
  - An `*Error` of `Options.Profiles` reaches the agent as it is, and is not kept. Before, any error said `profile_unreachable`.
- **Fixed:** in `ucp`, a `Catalog` that gave the products of a VTEX shop showed the id of the seller, `1`, as its name. `spec.Variant` has
  `SellerName`, new, and `get_product` answers it as `seller_name`: only when somebody else sells inside the shop and the shop says a name.
  `Seller` is still the id. A `Catalog` of yours that put a name in `Seller` has to put it in `SellerName`.

## 0.9.0 — 2026-12-30

- **`ucp`**, new: it serves the shops of an engine to shopping agents over the
  [Universal Commerce Protocol](https://ucp.dev/2026-08-25/specification/overview/), version `2026-08-25`, with REST and MCP. It
  searches products and looks them up, and sells nothing. `ucp.New` takes the shops of the engine, `ucp.NewFor` a catalog of yours, and
  `Options.Capabilities` with `Options.Operations` put your cart or your checkout next to it. See [docs/ucp.md](docs/ucp.md).
- `timbre serve` also serves it, and `-shops` adds shops without a definition.
- `Engine.Learns` tells if an engine can use a shop without a definition. `spec.CatalogSite` has `Country` and `Currency`, as its definition
  says them.
- 34 new sentences, `ucp.*`, in the message files. A language of yours without them says them in the one of the engine or in English.

## 0.8.0 — 2026-12-30

Pages are read in the encoding they come in, and sites are asked in theirs:

- `fetch`: `Response.Body` is in UTF-8 when it is text: Shift_JIS, EUC-KR, GBK, windows-1251 and the other encodings of browsers.
  It believes, as they do, the byte order mark, then the header `Content-Type`, then the page (`<meta>` or its XML declaration).
  When nothing tells, what reads as UTF-8 stays so and the rest is windows-1252. `Response.Raw` and `Response.Received` have
  what arrived, and `Response.Charset` the encoding that the answer declares. `Client.Max` still counts what arrives, so `Body`
  can be longer. `fetch.Text` does the same for an answer that did not come from a `Client`.
- What is not text, and pages in UTF-8 that do not say otherwise, keep their bytes. JSON that is good UTF-8 stays so whatever its
  header says. A byte order mark is taken out: JSON that began with one could not be read.
- **A page in UTF-8 whose header or `<meta>` says it is in another encoding is now read as it says**, as in a browser, where
  people see it wrong too. Before, it was read as UTF-8.
- `browser`: the recipe of a search learns the encoding of the site, in `spec.Step.Charset`: the `accept-charset` of its form, or
  the one that its page declares. Empty is UTF-8, so the recipes you have stay as they are. If your browser service is
  another program, update both: an old one leaves the field out.
- `escape(query, 'shift_jis')` writes words for a site that reads its addresses in another encoding, and `scan` proposes it when
  the page declares one. `escape(query)` is still in UTF-8.

Places are data, and nothing in the engine is of one country:

- **`serves` takes the place of `bogota`** in a definition: the cities the site serves, `["bogota", "cali"]`, or `["everywhere"]`.
  `spec.CatalogSite` has `Serves`, and `ServesCity(key)` answers for one.
- `spec/places` has one file for each country with its main cities, their region and postal code: Argentina, Brazil, Chile, Colombia,
  Germany, Mexico, Peru, Spain and the United States. `spec.PlaceFiles`, `PlacesOf`, `CitiesOf`, `CategoriesOf` and `ParsePlaces` read them.
  `find_stores` and `estimate_delivery` are now offered in the nine without giving `Settings.Cities`.
- `spec.City` has `Region`. `Department()` gives it, and is deprecated: it went by the key alone, so Cartagena in Spain was in Bolívar.
- **`inputs`**, new in a definition: what an input of a tool can be on that site. Its options, its limits, what it takes when nobody
  says, an example and the unit the site counts in. `Engine.Tools` and `Core.ToolsFor`, new, give the tools of a site with them.
- `Settings.DefaultCity`, `Settings.Units` and `Settings.SearchHosts`. Weights and sizes are asked for in kg and cm, or in lb and in, and
  each site gets them in its own unit.
- `estimate_delivery` takes a `postal_code`, which goes before the one of the city. Where the engine has no cities it is offered too,
  with only that.
- The toolsets name no city, no currency and no language. `quote_shipment` offers the cities of the engine or of the site; the city
  of `get_showtimes` is the one the site serves; `quote_car_service` and `get_wholesale_prices` take the only city of the site,
  then `DefaultCity`, and else ask. Inputs are in the language of the site.
- In a toolset: the rule `city`, the `unit` of a number, `site.city`, `site.default_city`, `units`, and `cities` in `tries`. A number with
  no `most` has no limit. In expressions: `convert(x, 'lb', 'kg')`, and `currency(text)` for what a price says.
- `spec.ActionField` has `Unit`, `Min`, `Max` and `Example`, which agents see when there is something to say.
- The JSON Schema shows the usual categories and takes any other: it refused the ones of the settings.
- `timbre`: `-cities`, `-default-city`, `-units`, `-search-hosts` and `-rules`, for your own toolsets and platforms. `detect` takes the
  same flags, so it names itself as you say. `check`, `try` and `serve` say what is wrong with a definition and not only that
  something is.
- Example definitions of made-up sites in Brazil, Colombia, Germany, Japan, Mexico and the United States.
- A test fails if the code or its data names a country, a city or a currency outside the files of each country and each language.

How to move from 0.7:

- **`bogota`**: write `"serves": ["bogota"]` for `"bogota": true`, and take out `"bogota": false`. This version still reads the old
  field, as that; `timbre check` names each file that has it, and `spec.OldFields` tells a program. The next one will refuse it. In
  Go, `Definition.Bogota` and `CatalogSite.Bogota` are gone: use `Serves`. The JSON of a `CatalogSite` has `serves`, a list, and no
  `bogota`. Programs that share stored definitions have to move all to this version before any of them writes `serves`: 0.7
  refuses it.
  Only `spec.ParseDefinition` and `spec.Decode` read the old field: `json.Unmarshal` leaves it out without a word, so change the
  rows of a database that you read that way.
- **`rubbings`** of `find_offices` and `prepare_appointment` is `services`, a list. In a definition, rename the field `rubbings` of
  `places`; one text is taken as a list of one.
- **`family_funds`** is a category of Colombia only. With another country, add it to `Settings.Categories`. `Country: "CO"` has it as before.
- **`spec.Cities` and `spec.CityByKey` are gone.** Use `spec.CitiesOf("CO")` and `Settings.City`.
- `quote_shipment` has no value of its own for a parcel: it was 80,000, between 5,000 and 50,000,000. Without one, `value` is 0 for the
  reads. Say yours in `inputs`: `"value": {"least": 5000, "most": 50000000, "default": "80000"}`. The weight has no limit of 50 either.
- `get_wholesale_prices` and `quote_car_service` no longer bring something to try: write it in `tries`. For the city they took
  without one, write `"serves": ["bogota"]`, or `DefaultCity: "bogota"` in the settings.
- The `city` of `estimate_delivery` is not required when there are cities, because a postal code can take its place.
- `spec.City` and `spec.CatalogSite` written without the names of their fields need the new ones.
- An engine for the United States asks for pounds and inches. For kilos, `Units: spec.Metric`.
- Your own copies of the toolsets work as they did.

What the engine says is data, in any language and per engine:

- An engine speaks the language of its `Settings`: the titles and descriptions of its tools, their messages, what is wrong with an
  input, the errors, carts and deliveries, the drafts of `scan`, and what `mcp`, `openapi` and `poppy` say of themselves. Spanish,
  English and Portuguese come in `spec/messages`. `Settings.Messages` adds others: one JSON file each, with the plural forms of
  its language. See [What the engine says](docs/messages.md).
- `spec.WithLanguage(ctx, "pt")` asks for one call in another language. `Engine.Voice` and `Settings.Voice` say things and explain errors.
- A toolset can have any languages, not only `es` and `en`: `texts` in the toolset, `language`, `count` for plurals, and `description` and
  `inputs` for agents in the `texts` of a tool. `shop` has texts too.
- `Settings.Functions` and `Settings.ProductPages` are of one engine.
- The learner of `browser` takes the settings of the engine that uses it. The browser service is told the country, the language and the
  name of who asks, in the headers `Engine-Country`, `Engine-Language` and `Engine-Agent`: `browser.Learner.Asked(r)` reads them.
- New, with the settings of an engine in place of the defaults: `Tools.CheckOwnRequest`, `Tools.CheckTries`, `Core.SiteToolsFor`,
  `Settings.Tools`, `Settings.ReadForm`, `openapi.DocumentFor`, `poppy.MCPFor` and `poppy.OpenAPIFor`.
- Two errors of `fetch` were in Spanish.

How to move, for what the engine says:

- **With a `Language` that is not `en`, tools and messages are no longer in English.** Programs that compare those texts must compare
  names and codes. To keep English for agents, ask with `spec.WithLanguage(ctx, "en")`, or put it in the context of the request
  before the handler of `mcp` or `openapi`.
- **Errors come as copies when they are explained.** Change `err == spec.ErrNotFound` to `errors.Is(err, spec.ErrNotFound)`. What you wrote in the
  `Message` of a `spec.Err…` stays. The errors of `CheckInput` and the rest of `spec` are in English until `Voice.Explain`.
- **`spec.Words` and `spec.InputWords` are gone.** Put those sentences in a message file: `input.required`, `error.validation`,
  `input.too_long`, `input.date` and the others that begin with `input.`; the domain of the example is `example.site`.
- **`browser.ProductPages` is gone**: it is `Settings.ProductPages`. It takes bare domains and paths that begin with `/`.
- **`scan.Note` is gone**: it is the message `scan.note`.
- A `say` that is one plain word, such as `"say": "closed"`, is now the name of a sentence of the toolset. Write it as
  `{'closed'}` to say it as it is.
- `ToolResult.Lines` and the `Texts` of a tool also have `pt`, and any language you add. Do not suppose that they are two.
- `browser.New(…)` without `With` no longer works with the defaults inside an engine: it takes the settings of the engine.
- `openapi.Handler` and `mcp.Handler` answer in the language of the engine.
- The defaults in `spec.Country`, `spec.Language`, `spec.AgentProfile` and `spec.CatalogCategories` still work: each engine reads them once, when it
  is made.
- Deprecated, and still there: `mapping.Register`, `mapping.Compile`, `mapping.CompileBody`, `mapping.CheckOwnRequest`, `mapping.CheckTries`,
  `mapping.CompileTools`, `spec.UseToolsets`, `spec.Toolsets`, `spec.SiteTools`, `spec.ToolsOf`, `Platform.ReadsAt`, `FoundAction.Details` and
  `openapi.Document`. Each one says what to use.

## 0.7.0 — 2026-12-30

Every price has a currency, and every site its own way of writing numbers:

- A definition takes `country`, `currency` and `channel`, all optional. The first two say how the site writes its prices, which
  until now were read as in the country of the engine: a German engine read `1,234.56` of a site of the United States as 1.23.
  `channel` is the sales channel of a VTEX shop, which was always 1. `spec.Recipe` has the same three, for a shop without a
  definition. `mapping.Tools.Site` takes them from the facts `country` and `currency`, and the tools find `site.currency`.
- `amount` finds the figure and takes a sign, a code or a common word before or after it: `US$ 5`, `Rs. 1,234`, `1.234,50 TL`,
  `1,980円`. The country only decides when a figure can be read in two ways.
- `minor(amount, currency)`, new, for systems that count in minor units: 1980 yens are 1980 and 1500 fils are 1.5. Shopify shops
  use it: their prices in yens came divided by 100, and the ones in dinars multiplied by 10. `currency()`, also new, is the one of the
  site.
- `cinema`, `shipments`, `trips`, `wholesale` and `workshops` say the currency of the site and not always COP, and keep its
  cents: 12.99 was 13.
- `spec.Product`, `spec.ShopCart` and `shop.Line` have `Currency`, and the answer of `make_cart_link` has `currency`. It is empty when
  the shop does not tell. A cart no longer totals 3.3000000000000003.
- `browser`: a price needs no `$` to be read from a page: `12,99 €`, `1,980円`, `5.00 USD`. `1.500` is one and a half in the
  currencies with three decimals, and every space and apostrophe separates thousands. Results say the currency when the shop
  writes it next to the price or inside its offer.
- Hours are read as `19h30`, `19.30` or `19:30 Uhr` too, and written as in the country of the engine.
- Requests for data also say `Accept-Language`, and so do the ones that fill a cart. `spec.Settings.AcceptLanguage` gives it.
- `Core` has its own `Find`, `CartLink` and `Cart`, which know what the definition of the shop says.

How to move from 0.6:

- **`plain` keeps the decimals of the currency.** In a country that uses cents, `plain(12.99)` is `12.99` and not `13`. For a whole
  number, use `plain(round(x))`. Where nobody writes cents, as with `Country: "CO"` or `"JP"`, it stays as it was. `plain(x, 'EUR')`
  rounds as euros.
- **`hour`, `utchour` and `ampm` write `19:30` where people do**, as in Germany, Brazil or Japan. With AM and PM stay, among others,
  the United States, Mexico and Colombia. `mapping.Hour` always writes AM and PM.
- `amount` no longer drops the mark that the country does not use: in Colombia or Germany `12.50` was 1250 and is 12.5. `7.000` and
  `7,000` read as before. A number that is already one stays as it is.
- Your own copy of `shopify.json` still divides by 100 and gives no currency: use `minor` and add the field `currency`, as in the file of the
  engine. Your own copies of the other files work as they did; change `'COP'` to `site.currency` if they serve more than one
  country.
- Give `spec.Product` its `Currency` if your program fills one for a cart. Structs written without the names of their fields need the
  new ones.

Texts work in any script, not only in Latin letters:

- `mentions`, `mentionsAll`, `mentionsWhole`, `singular` and `slug` ignored every letter outside `a-z`: looking for 大阪 or
  Москва gave every row. They now know the words of all scripts. In the ones without spaces between words (Chinese, Japanese,
  Thai, Lao, Khmer, Burmese), and in Korean, a word can be anywhere in the text. In scripts other than the Latin one, a short
  word decides when nothing else is asked.
- `spec.Fold` keeps the marks that make another letter (が, й, the vowels of Hindi and Thai) and still leaves out accents and the
  vowels of Arabic and Hebrew. It writes `ł` as `l`, `ß` as `ss`, `ø` as `o`, `æ` as `ae`, `ı` as `i`, wide characters as the usual ones
  and the digits of any script as 0-9, and leaves out what is not seen, like a soft hyphen. **If you keep folded texts, fold
  them again**: the ones in Spanish or English do not change, unless they have one of those characters.
- `spec.Cut`, new, `spec.Truncate` and `cut` no longer leave a letter without its marks, or half an emoji.
- `browser`: the words to try come from labels in any script, results are told to be about a word without cutting its letters
  in half, and a title in a script that needs no spaces is a title. Labels and titles are measured in characters, not in
  bytes. `ProductPages` takes names and slugs with any letters, escaped.
- `scan`: the name of a column keeps its letters in any script, and an address like `/c/カップ` gives its last part as a category.
- The toolsets `cinema` and `procedures` search with a name of two characters when it is not in Latin letters.

The words that the engine recognizes in a page are data, one file per language ([docs/words.md](docs/words.md)):

- Spanish, English, Portuguese, German, French, Italian and some Japanese, all used at once. `spec.WordFiles`, `spec.ParseWords` and
  `spec.NewVocabulary` add, change or take away a language, and `Settings.Vocabulary` gives them to one engine.
- **Forms.** Personal data, consent and payment were only seen in Spanish and English, and not all of it: `CPF`, `Kreditkarte`,
  `Codice fiscale`, `マイナンバー` and `Social Security Number` could be filled by an agent. More fields are now left to the person,
  and boxes to receive advertising count as consent.
- A form that answers with a problem in one of those languages is no longer reported as sent.
- `browser`: search boxes are found by their name in every language, the words to try are the ones of the engine or of the
  page, and products are read from JSON with names such as `bezeichnung` and `preis`. Any ISO currency or language can end
  the name of a field, and a price takes the currency of its name: `price_eur_double`.
- `scan`: names of fields and categories in every language. `scan.Hints`, `scan.ParseHints` and `scan.DefaultHints` let a program
  bring its own.

What changes for a program that uses the engine:

- `singular` follows the `Language` of the engine, which is `en` if you do not say. For the rule it had, set `Language: "es"`.
- `spec.SensitiveField`, `spec.TrapField` and `spec.ConsentField` are a `*spec.Matcher`, not a `*regexp.Regexp`: they only have
  `MatchString`. They are deprecated: use `Sensitive`, `Trap` and `Consent` of `Settings.Vocabulary`.
- `spec.CategoryWords` has the words of all the languages, not only the Spanish ones, and changing it no longer changes what
  `scan` proposes. It is deprecated: use `Vocabulary.CategoryWords`, which takes the languages you want.
- `spec.ReadForm`, `browser.News`, `browser.Complains` and `mapping.Lines` use the words that come with the engine. With your own, use
  `Vocabulary.ReadForm`, `Page.News`, `Page.Complains` and `Tools.Lines`.

## 0.6.0 — 2026-12-30

Each engine has its own settings, so two of them can serve different countries in one program (#3, #4, #12):

- `engine.WithSettings` takes a `spec.Settings`: country, language, time zone, user agent, UCP profile, categories and
  cities. `Engine.Settings` gives them back with their defaults. `shop.Shop.Settings` is where a `Core` takes them.
- `engine.Core`: `SiteTools` and `Toolsets` are the ones of that Core. Making or changing an engine no longer touches those of
  another one, nor `spec.SiteTools`.
- `browser`: `Learner.Settings`, `Learner.With` and `Engine.With`. The browser now asks sites for the language of the
  settings, which it did not do before, and a price for each country (`price_mx`) is the one of the engine's.
- `fetch`: `Client.UserAgent`, so two clients can name themselves apart.
- `mapping`: `CompileToolsFor`, `Tools.Compile` and `Tools.CompileBody` work with the settings of an engine. `money` and
  `amount` write and read numbers as its country does, with its currency sign, and cents when there are some. `money` takes
  the currency as a second value: `money(12.5, 'USD')` is `USD 12,50` in Colombia.
- `spec`: `CitiesOf`, `ToolsOf`, `Settings.City` and `Platform.ReadsWith`.
- `timbre serve`, `scan`, `check` and `try` take `-country`, `-language`, `-timezone`, `-agent`, `-ucp-profile` and `-categories`.

How to move from 0.5:

- **The time zone is UTC unless you say it. It was UTC−5, and nothing warns you.** For the days and hours of Colombia, give
  `Zone: time.FixedZone("COT", -5*3600)`. The variable `mapping.Zone` is gone: use `Settings.Zone`.
- **`spec.SiteTools` and `spec.Toolsets` no longer follow the last engine.** Read `core.SiteTools()` and `core.Toolsets()`, or
  call `spec.UseToolsets(core.Toolsets())` after `NewCore` and after each `Load`.
- `spec.Country`, `spec.Language`, `spec.AgentProfile`, `spec.CatalogCategories` and `fetch.UserAgent` still work, but only as
  what an engine or a client copies when it is made. Set them before, or better, use `Settings`.
- `find_stores` and `estimate_delivery` need cities. Only `Country: "CO"` brings some: give the ones of another country in
  `Settings.Cities`. Before, every engine offered the ones of Colombia.
- Without a country, `money(82000)` is `$ 82,000` and not `$ 82.000`, and `amount` reads `7,000` and not `7.000` as seven
  thousand. With `Country: "CO"` they stay as they were.
- A country or a language that does not exist, or a user agent with more than one line, gives an error in `engine.New`.
- `mapping.Compile` and `mapping.CompileBody` use the default settings: in the `Extend` of a `Definition`, use the ones of
  `Tools`.

Also:

- Tiendanube / Nuvemshop shops are read without a definition: `search_site` and `get_product` (#8). A search is one
  request to the search page of the shop.
- `spec`: `Recipe.Platform` names the platform of a site when the address of its search is too common to tell. A platform
  file can leave `matches` empty.
- `scan`, a new package, and `timbre scan ADDRESS`: from one page, says which rows of data it publishes and where each field
  is, and writes a draft of the definition that reads them, with what it guessed. The draft passes `timbre check` and is
  tried on that same page. Nothing puts it to use: a person reviews it. See [docs/scanning.md](docs/scanning.md).
  It works with the settings and the toolsets of an engine, and takes the flags of `check` and `try`.
- `Engine.Toolsets` gives the toolsets of an engine, as `Core.Toolsets` does.
- `mapping`: new page formats for a definition: `state` (JSON left in a variable), `jsonld`, `microdata` and `tables`.
  `script` also takes `script[attribute]` as its key, for a script that has no id.
- `mapping`: `Sources` lists the ways to read the data a page carries, and `ReadPage` reads one.
- A toolset for any list or table, `records`, with the tool `find_records`.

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
