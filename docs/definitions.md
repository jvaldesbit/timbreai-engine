<p align="center">
  <b>🇺🇸 English</b> · <a href="definitions.es.md">🇨🇴 Español</a>
</p>

# Writing definitions

A **definition** is everything the engine knows about one site, as data. The engine interprets it and never runs
anything written in it.

Three pieces work together:

| Piece | Where | What it says |
|---|---|---|
| **Toolset** | [`spec/toolsets/{kind}.json`](../spec/toolsets) | What tools ask, which steps they follow, what they return and which reads they need |
| **Definition** | yours, one per site | How that site is read: addresses, and which of its fields is each piece of data |
| **Engine** | `mapping` | The steps and the functions |

A site is offered only the tools whose reads it can answer: if it defines `seats`, it gets `get_free_seats`.

## Fields

| Field | What it is |
|---|---|
| `site`, `name`, `category` | Bare domain (no `www`), name, and one of the categories of the engine, which are `spec.CatalogCategories` and the ones that only its country has, unless its [settings](extending.md#settings) say others. Required |
| `address`, `also` | Host that opens, when it is not the bare domain; other domains people type for this site |
| `country`, `currency` | The country whose way of writing numbers the site follows (`US`), and the currency of its prices (`USD`). Without them, the ones of the engine; with only `country`, the currency of that country |
| `channel` | The sales channel to buy in, for a shop that has several. On VTEX it is `1` without it, and it goes in the cart |
| `serves` | The cities where the site has its places or takes its things, by the keys of the engine: `["bogota", "cali"]`. `["everywhere"]` for its whole country. Without it, nobody knows |
| `inputs` | What the inputs of its tools can be on this site. See [Inputs](#inputs) |
| `hidden` | `true` keeps it out of lists without removing it |
| `example` | A search that gives results. Required for a shop without reads. With `reads` or `procedures`, it says that the site is also a shop whose search is learned: see [A shop with reads of its own](#a-shop-with-reads-of-its-own). Leave it out of any other site with them |
| `sells`, `general` | Words for what it sells; `true` when it sells a bit of everything |
| `color`, `logo` | `#dc0000`; a path to its icon |
| `home` | The site's `https` address. Goes with `procedures` or `reads` |
| `procedures` | Things a person does on official pages: `name`, `summary`, `url`, and when needed `source` (a page to read instead) and `booking` (where to get an appointment) |
| `note`, `prices`, `near` | What an agent should know; a page with prices shown as an image; whether showtimes carry the address of the place |
| `reads` | The mapping: how this site answers each read the toolsets ask for |
| `tries` | Inputs to try each tool with, when the ones the tool brings do not work here. Accepts `{expression}` with `today` |

**A shop** only needs `site`, `name`, `category` and `example`. **A public office** needs `home` and `procedures`,
which is the short way of writing the reads `procedures`, `procedure_page` and `bookings`.

### A shop with reads of its own

A shop on a [platform](#a-platform) that the engine reads needs no `reads`. Write only what the platform does not give, such as
its branches, and keep `example`:

```json
{
  "site": "shop.example",
  "name": "Shop",
  "category": "home",
  "example": "lamp",
  "home": "https://shop.example/",
  "reads": {
    "places": [{
      "request": { "url": "https://shop.example/branches.json" },
      "each": ["root.branches as b"],
      "fields": { "name": "b.name", "address": "b.street" }
    }]
  }
}
```

It has the tools of the shop and `find_offices`.

- **The definition goes first, read by read.** When both give the same read, such as `product`, the one of the definition takes the
  place of the whole read of the platform: their requests and their fields are not mixed. The reads that it does not name are the ones of the platform.
- With `found`, the definition also says how the site searches, and what was learned is not used for that.
- Carts, stores and deliveries are of the platform. On Shopify and VTEX a cart is filled with what `get_product` reads, so a `product` of
  yours needs the ids of the variants of the shop, and on VTEX the `seller` of each one.
- **It needs a learner**, as any shop without reads: see [Shops without a definition](extending.md#shops-without-a-definition). `timbre serve`
  only has one with `-shops`. Without a learner, or while the shop cannot be learned, the site has the tools of its definition alone.
- Without `example`, nobody learns the site, and it has only the tools of its reads.
- `timbre check` and `timbre try` look at the reads of the definition alone: they must be enough for one tool, and `inputs` and `tries` are for its tools.

## Reads

Each read has from 1 to 4 requests; their rows are added together. Which fields a read has, and which are required,
is set by its toolset.

| Key | What it does |
|---|---|
| `when` | The request is only made when this holds |
| `request` | `url` and, for a POST, `body`. The answer is called `root`. Without it, the rows come from what the tool was given, such as the link of a tracking page |
| `request.format` | `json` by default; `script`, `state` and `next` take data embedded in the page, and `key` says which; `jsonld` and `microdata` take what the page describes with schema.org; `tables` takes its tables; `html` with `marks` takes what each CSS selector picks; `lines` takes the text of the page, line by line |
| `request.max_mib` | For a page that can have more than 2 MiB, which is what the engine reads of any answer: how many, from 3 to 8. Only with a `format` that reads a page; an answer with data keeps 2 MiB. Reading a page takes about eleven times its size in memory, so declare it only where it is needed |
| `request.header` | In a request of `also` with a body: a header whose value the site prints in a page of the same read, for any visitor. See [A header that the page gives](#a-header-that-the-page-gives) |
| `request.watch` | For pages that only show their data in a browser: the page is opened as any visitor and its requests are listened to. Needs `engine.WithWatcher` |
| `absent` | `true` when a missing page means "there is none", such as a route a carrier does not cover |
| `fallback` | `true` for another way to the rows of the read before it: it is only asked when that one fails or its rows lack what they need. No rows is an answer. A site that answers 429 is not asked again |
| `also` | Up to 3 more requests, each with a name (`as`); `optional` if it may fail |
| `let` | Named values worked out once |
| `each` | The lists to open, from the outside in: `root.data as t`, `t.items as x`. `x_at` is the position |
| `where` | Conditions a row must meet |
| `detail` | One more request for each row, up to 40 |
| `fields` | Field → expression |

### Data inside a page

| `format` | `key` | `root` |
|---|---|---|
| `script` | The `id` of the `<script>`, or an attribute it has when it has no id: `script[data-list]` | Its JSON |
| `state` | The variable a script fills: `__STATE__` for `window.__STATE__ = {…}`, `App.data` for `App.data = {…}` | Its JSON. Only plain JSON, or `JSON.parse("…")` |
| `next` | The name of a list in what a Next.js page pushes | That list |
| `jsonld` | | Each thing the page describes, one by one, also the ones inside a graph or a list. `x['@type']` is always a list of short names: `'Event' in x['@type']` |
| `microdata` | | The same, from `itemscope` and `itemprop` |
| `tables` | | Each table: `title`, `columns` and `rows`. A row has `of` (its cells by column: `y.of['City']`), `cells` and `links`, by position |

[`timbre scan`](scanning.md) tells which of these a page has.

### A header that the page gives

The public API of some storefronts asks for an identifier of the shop, which its pages can print. A request can carry it without
the file knowing it:

```json
"request": { "url": "https://shop.example/product/{product}", "format": "html", "marks": ["name = h1"] },
"also": [{
  "as": "api",
  "optional": true,
  "request": {
    "url": "https://shop.example/store-api/product",
    "header": { "name": "sw-access-key", "from": "root", "like": "SWSC[A-Z0-9_-]{22}" },
    "body": { "limit": 100 }
  }
}]
```

- **Only a value that the site publishes to every visitor.** A key that a person was given, in an email, a panel or an account, is not for this,
  and there is nowhere to write one.
- **`name`** is one of a closed list, `spec.PageHeader`, which has only `sw-access-key` today. `Authorization`, `Cookie`, `Host`, the ones of
  a proxy and the ones of a session are never in it. To add one, show where its system says that it identifies the site and is no secret.
- **`from`** is the page that prints it: `root`, or an earlier one of `also`. It is a plain page with a `format` that reads pages: not data, nor one with
  a `body` or `watch`. No expression works the value out, so it cannot come from what the person wrote or from a setting.
- **`like`** is a regular expression for the whole value, which begins with 3 fixed letters or more. The value has 8 to 200 letters, digits, `-` and `_`.
- **Without exactly one value, the request is not made**: when the page prints none, when it prints two different ones, or when the person wrote it. It is then
  a request that failed: with `optional` the rows come from the page, and without it from the `fallback`.
- **It goes to the host of that page and to no other.** The addresses must have the same host, and a redirect is not followed.
- The expressions do not get the value under any name, a field that has it is left out of the answer, and no error or log has it. What the API answers is kept apart for each value.

### When the page does not say whether there is any

`available`, of a product in a list or of each one of the `variants`, is `true`, `false` or `nil`. Leave it `nil` when the page does not say
it: `x.stock == nil ? nil : x.stock > 0`. The tools then give `null` and say that it is not known, and a cart takes it only when nothing else is in stock.

### Stock by branch and pharmacies on duty

Two reads of the toolset `pharmacy`. [An example](../examples/definitions/boticadelpuerto.example.json) has both.

| Read | It is given | It needs | Its tool |
|---|---|---|---|
| `branch_stock` | `product` (its address), `variant` (an id of `get_product`, or empty) and `city` | `branch` | `check_branch_stock`, for any shop with branches |
| `duty_shifts` | `city` and `day` | `name` and `day` | `find_pharmacies_on_duty` |

- **`city`** is the name as the person wrote it, or the usual one of the site: a text, without `.value` or `.label`. In both, a row without
  `city` is taken as of the city asked for, so write it when the site answers with several.
- **`branch_stock`** says who has the product in `available` (`true` or `false`) or in `units`. A branch with neither is shown as unconfirmed,
  and when none has them the tool fails.
- **`day`** of a shift is the one it begins on, as `2026-12-31`. The tool reads the day asked for and the one before, and leaves out the rows
  of any other, so a list of the whole month works. When the site answers for one day only, write `"day": "day"`.
- **`opens` and `closes`** are hours as people write them. A `closes` before `opens` is of the next day, the same hour in both is 24 hours, and
  `24:00` is midnight. Without one of them, the pharmacy is shown as on duty that day, without saying that it is open.

### Prices by store and delivery windows

Two reads of the toolset `grocery`, for supermarkets and for any other shop whose prices or deliveries change by store or area.
[An example](../examples/definitions/mercadoarrayan.example.json) has both, on a shop of a platform. For which stores of a city have a
product, write [`branch_stock`](#stock-by-branch-and-pharmacies-on-duty).

| Read | It is given | It needs | Its tool |
|---|---|---|---|
| `store_prices` | `product` (its address), `variant` (an id of `get_product`, or empty), `store` and `area` | nothing by name, but a price, `available` or `units` in some row | `check_store_price` |
| `delivery_windows` | `area`, `store`, `way` (`delivery`, `pickup` or empty for both) and `day` | `way`, and one of `day`, `days` and `from` | `get_delivery_windows` |

- **`store`** is the `id` that the read `places` gives to the store the person named, or its name there when it has no `id`. Without `places`, it is
  what the person wrote. It is empty when they gave only an area.
- **`area`** is a postal code, a neighborhood or a city, as the person wrote it: a text, without `.value` or `.label`. Without it and without a
  store, it is the usual city of the site. It is empty when they gave only a store. Nobody is asked for a full address.
- **A row without `store`, `store_id` or `area`** is taken as of the one asked for. When the site answers with several, write them: the tool leaves
  out the others. When its request already takes the area, leave `area` out of the row, or a postal code would not match a name.
- **`price`**, `list_price`, `cost` and `minimum` (the smallest order) are numbers, such as `amount(x.price)`, in `currency` or in the currency of the
  site. `per` is what the price is for, when it is not one unit: `kg`.
- **`cost`** is `0` only when the site says that it is free. Without it, the tool says that the site does not give it.
- **`day`** is the date of a window, as `2026-12-31`. The read gets the day asked for, or today; rows of any other day, or already past, are left out. For a
  schedule that is the same every week, write `days` instead, as the site says it: `Monday to Friday`.
- **`available`** is `false` for a window that is full, or for a product that cannot be bought in that store.
### Events and tickets

Three reads of the toolset `events`. [An example](../examples/definitions/entradasdelsur.example.json) has all of them.

| Read | It is given | It needs | Its tool |
|---|---|---|---|
| `event_dates` | `city`, `from`, `until` and `query` | `name` and `day` | `search_events` |
| `event` | `event` (its address) | `name` | `get_event` |
| `event_tickets` | `event`, the `id` and `date_id` of the `event` row, `day` and `clock` | `name` | the sections and prices of `get_event`. Without it, the tool says that the site does not publish them |

- **`cinema` or `events`?** A movie with showtimes is `cinema`, even on a site that sells tickets for everything. What has its own dates at
  a venue is `events`: a concert, a play, a match, a talk. A site with both writes the reads of both, and leaves the movies out of
  `event_dates` with `where`.
- **A row is one date.** In `event_dates` and in `event`, an event given three times is three rows with the same `name`, `url`, `venue` and
  `city`, and the tools put them together. Something open for weeks is one row with `day` and `last_day`.
- **`day` and `clock`** are the ones of the venue: of `2026-12-31T20:00:00-05:00` take `before(x, 'T')` and `cut(after(x, 'T'), 5)`. `day()` and
  `hour()` would give the ones of the engine. In `event`, a row without `day` has no date yet.
- **`city` and `query` can be empty**, and an address takes no empty value: write one request with `"when": "query != ''"` and another with
  `"when": "query == ''"`. The tool looks at the days, the city and the words again, so a list of everything works too. It finds
  words in `name`, `kind`, `venue`, `area` and `about`, where you put who performs. A row without `city` is taken as of the one asked for.
- **Prices.** `price_from` and `price_to` are for one ticket. In `event_tickets`, `price` goes without fees, `fee` is what is added to it and `total`
  is both; with the first two, the tool adds them. What the site says of its fees in words goes in `fees`. A price of 0 is no price: when it is
  free, write `free_entry`.
- **`sold_out`** is `true` or `false`, and nothing when the site does not say. In `event_tickets`, `left` is how many are left.

### Health appointments

Three reads of the toolset `health`, for clinics, laboratories, dentists and directories of professionals.
[An example](../examples/definitions/clinicadelceibo.example.json) has all of them.

| Read | It is given | It needs | Its tool |
|---|---|---|---|
| `care_options` | `specialty`, `city` and `query` | `name` | `search_health_services` |
| `care_service` | `service` (its address) | `name` | `get_health_service` |
| `care_slots` | `service`, the `id` and `venue_id` of the `care_service` row, `from` and `until` | `day` | `get_appointment_slots` |

- **Only what any visitor sees, and nothing of a patient.** No read is given a name, a document, symptoms or an insurance number, and no field is
  for them. When a site asks for any of that before it shows its free times, leave `care_slots` out: the tools say so and give the link to book.
- **A row is one venue.** In `care_options` and in `care_service`, a professional who attends in two venues is two rows with the same `name`, `kind` and
  `url`, each with its `venue`, `price` and `plans`, and the tools put them together.
- **`specialty`, `city` and `query` can be empty**, and an address takes no empty value: write one request with `"when": "specialty != ''"` and another with
  `"when": "specialty == ''"`. The tool looks at the three again, so a list of everything works too. It finds `specialty` in `name`, `kind`,
  `about` and `specialties`, and `query` also in `venue`, `area` and `languages`. When the site already filters by specialty and its rows do not
  say it, write `"specialties": "specialty"`. A row without `city` is taken as of the one asked for.
- **`in_person` and `video`** are `true` or `false`, and nothing when the site does not say. `specialties`, `languages`, `plans`, `preparation` and
  `documents` are a text or a list of texts, as the site writes them. `plans` are the insurers or plans it accepts, and `documents` the ones to bring.
- **`price`** is a number, such as `amount(x.price)`, in the currency of the site, and `price_note` what the site says of it. A price of 0 is no
  price: when it is free, write `free_of_charge`.
- **`venue_id`** is only for a site that shows its free times venue by venue: with more than one, the tool asks for the venue. Without it, one request
  brings the ones of all the venues, and each row says its `venue`.
- **`day` and `clock`** of a free time are the ones of the venue: of `2026-12-31T08:30:00-05:00` take `before(x, 'T')` and `cut(after(x, 'T'), 5)`. A row
  with `free` in `false`, or with 0 in `left`, is taken and does not come. A row without `clock` is a day with room.
- **`booking_url`** is where the person books. Without it, it is the `url` of the row.

### Mobile plans and SIM cards

Two reads of the toolset `mobile`. [An example](../examples/definitions/ondaclara.example.json) has both.

| Read | It is given | It needs | Its tool |
|---|---|---|---|
| `plans` | `kind`, `destination`, `data_gb`, `max_price` and `days` | `name` | `list_mobile_plans` |
| `plan` | `plan`: the `id` that the list gave, or the `url` when it gave no `id` | `name` | `get_mobile_plan` |

- **`mobile` or `shop`?** What is paid for a line or for data is `mobile`: a plan, a pack, an eSIM, a SIM card with its data. Phones, watches and
  other products stay in `shop`, also when they are sold with a plan. A carrier that sells both has both: see
  [A shop with reads of its own](#a-shop-with-reads-of-its-own).
- **`kind`** is `postpaid`, `prepaid` or `travel`, and `esim` is `true` or `false` in any of them. Who asks for `esim` gets every row with
  `esim: true`. A row without a `kind` is listed, and is left out when one is asked for.
- **What is given can be empty**: a text is then `''` and a number `0`. An address takes no empty value, so write one request with
  `"when": "destination != ''"` and another without. The tool filters again, so a list of everything works too.
- **Data.** `data` is what the site says, and `data_gb` the number to compare, in gigabytes, for the whole charge or validity: of 500 MB, `0.5`.
  `unlimited_data` is `true` only when the site says so, and `after_data` what happens when the data, or its full speed, runs out.
- **Price.** `price` is what is paid each time, in `currency` or in the one of the site, and `charged` how often: `once`, `daily`, `weekly`, `monthly`,
  `yearly`, or the words of the site. Only the first five are understood: the last four renew, so the plan lasts any days. `regular_price` and `price_note` tell a promotion. A price of 0 is no price: when it is free, write
  `"free": "true"`. A price in another currency is never compared with the ceiling.
- **`valid_days`** is how long a pack lasts, and `contract_months` the permanence: `0` only when the site says that there is none. `contract` is the same in words.
- **`destinations`** is a list with one name for each place, as the site writes them. A travel plan without it never answers for a place. When the
  request already takes the place and the row does not name it, write `"destinations": "destination"`.
- **Leave out what the site does not say.** The tools tell it as unknown, and a plan that lacks what was asked for comes apart, by its name.
- **`conditions`**, a list, and `fine_print` and `terms_url` are of `plan`. `buy_url` and `port_url`, to bring a number, are addresses of the site or a fixed one; without
  `buy_url` it is `url`.

### Banks and insurance

Three reads of the toolset `finance`, for banks, lenders, fintechs and insurers. [An example](../examples/definitions/bancocaracola.example.json) has all of them.

| Read | It is given | It needs | Its tool |
|---|---|---|---|
| `finance_products` | `kind` and `query` | `name` | `list_financial_products` |
| `finance_product` | `product` (its address) | `name` | `get_financial_product` |
| `loan_examples` | `product`, `amount` and `months` | `payment` | `get_loan_example` |

- **Only what is published to any visitor, without advice and with nothing of a person.** No read is given an income, a document, an age, a health
  condition, a score or an account number. When a page or a simulator asks for any of that, leave it out, and never fill it in with an invented value.
- **A row is one product.** `kind` is `account`, `card`, `loan` (mortgages too), `deposit` (savings too) or `insurance`, and `type` what the site calls it. A row
  without `kind` is listed, and comes apart, by its name, when one is asked for.
- **What is given can be empty**: a text is then `''` and a number `0`. An address takes no empty value, so write one request with `"when": "kind != ''"` and
  another with `"when": "kind == ''"`. The tool filters again, so a list of everything works too. It finds `query` in `name`, `type`, `about` and `coverage`.
- **`rates`** is a list, as `map(p.rates, {{percent: amount(before(.value, '%')), kind: 'effective', per: 'year', text: .value}})`. Each one has what the site says of:
  `percent`, and `percent_to` when it is a range; `kind`, which is `nominal`, `effective` or `apr` (the yearly cost with its fees), or the words of the site; `type`, `fixed` or
  `variable`; `per`, `year`, `month` or `day`; `for`, such as its term or amount; `text`, as the site writes it; `date`, the one it is stated for; and `until`. Write the two dates as `2026-12-31`.
  Without its `date`, a rate takes the `stated_on` of the row. Do not convert a rate, and do not guess its kind or its period: the tool tells that they are not said, and that
  rates of different kinds cannot be compared.
- **`fees`** is a list too, each with `name`, `amount` or `percent`, `currency` when it is another one, `charged` (`once`, `weekly`, `monthly`, `yearly`, `per_use`, or the words of the site)
  and `note`. The price that an insurer publishes goes here, with its name.
- **A 0 is no data**, in rates, fees and amounts. When the site says that there is no fee, write `free: true`, and for a rate without interest `no_interest: true`.
- **`min_amount` and `max_amount`** are numbers, in `currency` or in the one of the site. `terms`, `requirements`, `documents`, `coverage`, `exclusions` and `conditions` are a text or a
  list of texts, as the site writes them, and `deductible` is a text.
- **`url` and `apply_url`.** `url` is the source, and the only way to ask for one product: it cannot have 10 digits in a row, which may be the number of a person. `apply_url` is where the
  person applies or gets a quote; without it, it is `url`. In `finance_product`, a row with the `url` of another product is not taken.
- **`loan_examples`** is only what the site shows: the example that it publishes (`"source": "'published'"`), or the answer of its public simulator (`'simulator'`). Never work out `payment` or `total` in
  an expression. Each row says its own `amount`, `months`, `charged`, `total`, `rates` and `includes`, what the payment has in it. A simulator needs both numbers, so ask it with
  `"when": "amount > 0 && months > 0"`, and give its limits in [`inputs`](#inputs).
- `description`, `conditions`, `fine_print` and `terms_url` are of `finance_product`.

### Jobs, homes and vehicles

Three toolsets for the sites that list things posted by many: `jobs`, `homes` and `vehicles`. Examples: [a job board](../examples/definitions/empleosdelaribera.example.json),
[homes](../examples/definitions/harborhomes.example.json) and [vehicles](../examples/definitions/carrosdoplanalto.example.json).

| Read | It is given | It needs | Its tool |
|---|---|---|---|
| `job_offers` | `query`, `place`, `mode`, `contract`, `min_salary`, `salary_period`, `posted_since`, `sort`, `page` | `title` and `url` | `search_jobs` |
| `job_offer` | `job` (its address) | `title` and `url` | `get_job` |
| `home_listings` | `deal`, `kind`, `place`, `query`, `min_price`, `max_price`, `price_period`, `min_area`, `max_area`, `min_rooms`, `min_bedrooms`, `min_bathrooms`, `seller_kind`, `posted_since`, `sort`, `page` | `title` and `url` | `search_homes` |
| `home_listing` | `home` (its address) | `title` and `url` | `get_home` |
| `vehicle_listings` | `make`, `model`, `kind`, `place`, `query`, `condition`, `min_year`, `max_year`, `min_price`, `max_price`, `max_distance`, `fuel`, `gearbox`, `seller_kind`, `posted_since`, `sort`, `page` | `title` and `url` | `search_vehicles` |
| `vehicle_listing` | `vehicle` (its address) | `title` and `url` | `get_vehicle` |

- **These, `shop` or `records`?** Many people or companies post, and the person applies or contacts: one of these. One seller offers its own
  stock with a price, and maybe a cart: `shop`, also for a dealer. Rows that are none of this, such as a register or a table of rates: `records`. Nights in a place
  to stay are `hotels`.
- **Nobody is named and nothing reaches a person.** There is no field for a phone, an email, a contact name or a plate: a definition with one is refused. Write `seller`
  as the site gives it, and `seller_kind`: the name is only answered for an `agency`, a `developer` or a `dealer`, and else it is taken out of the texts too. In a job,
  `company` is the one that hires; write `"private_employer": "true"` when it is a person. Phones, emails and links inside any text are taken out, and the answer says so.
  A name that is only inside a text cannot be recognized: if the site has it apart, write it in `seller`; if not, think of leaving `description` out.
- **What is given can be empty**: a text is then `''` and a number `0`. An address takes no empty value: write `{either(escape(place), 'all')}`, or one request with
  `"when": "place != ''"` and another with `"when": "place == ''"`. `posted_since` is a date, as `2026-12-31`.
- **The tool filters and sorts again** the page that the site gave. What lacks something that was asked for comes apart, in `may_fit`, with what is missing. It looks for `query`
  in the title, in what other short fields say, and in `about` and `words`, which are not shown: when the site already searches, write `"words": "query"`, or its results would be left out.
- **`page`** begins at 1. When the site gives everything at once, say it in [`inputs`](#inputs): `"page": { "most": 1 }`.
- **Units are the ones of the site.** `area_unit` and `land_area_unit` are `m2`, `ft2`, `ha` or `acre`, and `distance_unit` is `km` or `mi`: write them in every row. The answer shows each
  figure as it is, with its unit; to compare it with what was asked, the tool converts, and says so. When the site does not count in `m2` or `km`, say it in `inputs` too: `"min_area": { "unit": "ft2" }`.
- **Amounts** are numbers, such as `amount(x.price)`, in `currency` or in the one of the site. A 0 is no price; when it is given to who asks, write `"price_on_request": "true"`. `salary_period` and
  `price_period` are `hour`, `day`, `week`, `month` or `year`. A salary of another period, or an amount in another currency, is never compared; a rent, only when it is asked for with `price_period`.
- **Values with a fixed name.** `mode`: `remote`, `hybrid` or `on_site`. `deal`: `sale` or `rent`. `seller_kind`: `private`, `agency` or `developer` in a home, `private` or `dealer` in a vehicle. `condition`:
  `new` or `used`. `gearbox`: `manual` or `automatic`. Anything else is unknown. `kind`, `contract` and `fuel` are the words of the site: give its list in `options`.
- **`posted`** and `closes` are dates, as `2026-12-31`. `available` in `false` leaves a listing out of the search.
- **`apply_url`** of a job and **`contact_url`** of the others are addresses of the site. Without them, it is `url`.

## Inputs

A toolset is for the sites of every country, so it does not know which cities a carrier goes to, how much a parcel can weigh
or what people search for there. The definition says it, by tool and by input:

```json
"inputs": {
  "quote_shipment": {
    "from":   { "options": [{ "value": "ORD", "label": "Chicago" }, { "value": "DEN", "label": "Denver" }] },
    "weight": { "unit": "lb", "most": 150 },
    "value":  { "least": 10, "most": 50000, "default": "100" }
  },
  "find_offices": { "area": { "example": "Lakeview" } }
}
```

| Key | What it does |
|---|---|
| `options` | The only values it takes. People can write the value or the label. For a city, they take the place of the ones of the engine |
| `least`, `most` | The limits of a number |
| `default` | What it takes when nobody says. The input is no longer required |
| `example` | Something that means something there. Agents see it next to the input |
| `unit` | The unit the site counts in: `g`, `kg`, `oz`, `lb`, `cm`, `m`, `in`, `ft`, `km`, `mi`, and for an area `m2`, `ft2`, `ha` or `acre` |

`least`, `most` and `default` are in that unit, and an amount of money in the currency of the site. People write in the units of
the engine, `kg` or `lb`, and the reads always get the number in the one of the site.

**A city** reaches the reads as `from.value` and `from.label`. When it is one of the engine, also as `from.code` (its postal code),
`from.region`, `from.lat` and `from.lng`. With `options` of your own, use its key as the value if you want those.

When a tool needs a city and nobody says one, it takes the only one in `serves`; without that, the `DefaultCity` of the engine,
if the site serves it; without that, it asks. In the steps of a toolset they are `site.city`, only when the site serves one,
and `site.default_city`.

## Writing a value

- **An expression** in the [expr](https://expr-lang.org/docs/language-definition) language: `day(s.starts_at)`,
  `filter(rows, .free)`. A missing value gives empty, not an error.
- **A text with expressions inside**, when it starts with `=`: `=https://site.example/p/{key(m.slug)}`. In an address,
  a missing value means no link, and no value can change where the request goes.
- **The whole path of an address.** A hole fills one piece of an address, so its value has no `/`. The one written right after
  the host, with no `/` between them, takes an address of the site and puts its whole path there, of any depth and with its final
  slash if it has one: `https://site.example{product}`. It leaves out the query of that address. An address of another host or of
  a subdomain, the home page, or a path with `..` counts as a missing value.
- The engine's own functions are in [`mapping/functions.go`](../mapping/functions.go): texts (`texts`, `slug`,
  `before`, `after`, `mentions`, `singular`, `escape`), dates and hours (`day`, `hour`, `msday`, `nearday`), safety
  filters (`key`, `uuid`, `positive`, `phone`), pages (`cells`, `foundAll`) and numbers (`num`, `amount`, `plain`, `minor`, `currency`, `money`).
  What people read follows the zone and the country of the engine: `day`, `hour`, `ampm` (`7:30 PM` or `19:30`) and `money`.
  `money(x.price, x.currency)` writes the code of a currency that is not the one of that country.
  What the site writes follows its own country and currency. See [Prices](#prices).
  Add yours with [`Settings.Functions`](extending.md#a-new-function).
- **Sites that are not in UTF-8.** Their pages arrive already read, whatever their encoding. When their address takes the words in
  that encoding, say it in `escape`: `https://site.example/find?q={escape(query, 'shift_jis')}`. `timbre scan` writes it so when
  the page declares one. Without it, words go in UTF-8.
- **Texts in any script.** `fold` writes a text as people search it: lower case, without accents, `ł` as `l`, `ß` as `ss`,
  the digits of any script as 0-9. It keeps the marks that make another letter: `が` is not `か`. `slug` keeps the letters of
  every script (`大阪 店舗` is `大阪-店舗`), and `key` still takes only `a-z`, `0-9` and `-`. `mentions` looks for words that start like
  the ones asked for. In Chinese, Japanese, Korean, Thai, Lao, Khmer and Burmese it takes them anywhere in the text, so it
  can find a word inside a longer one. In a pattern, `\w` and `\b` only know Latin letters: write `\p{L}`.

### Prices

A site that is not written as in the country of the engine says so: `"country": "US"`, or `"currency": "USD"`, or both.

| Function | What it gives |
|---|---|
| `amount('1.234,50 €')` | The number: `1234.5`. It takes a sign, a code or a common word before or after (`US$ 5`, `Rs. 1,234`, `1,980円`), and nothing for a text that says something else. The country of the site only decides when the figure can be read in two ways, like `1.500` |
| `plain(x.price)`, `plain(x.price, x.currency)` | The price as a text without marks, with the decimals of its currency: `12.99` in euros, `46000` in Colombian pesos, `1.125` in Kuwaiti dinars |
| `minor(x.cents, x.currency)` | The amount of a system that counts in the minor unit of ISO 4217: `1299` euro cents are `12.99`, and `1980` yens are `1980` |
| `currency()` | The code of the currency of the site, for a field that nothing on the page says. In the steps of a toolset it is `site.currency` |
| `currency('R$ 44,90')` | The code that a price says, by its sign or its letters: `BRL`. Nothing for a plain `$` |
| `convert(x.pounds, 'lb', 'kg')` | An amount in another unit |

Hours are read as people write them in many places, in `clock`, in `ampm` and in what people ask for: `7:30 PM`, `19:30`,
`19h30`, `19.30`, `19:30 Uhr`.

## A toolset

- `reads`: the fields of each read, which are required (`need`), which identifies a row (`unique`) and what it is
  given (`given`).
- `guide`: what an agent should know before using these tools.
- `rank`: the order of its tools on a site that has several kinds; lowest first.
- `blocks`: steps that several tools share.
- `tools`: `name`, `title`, `description`, `input`, `output` and `ways`. The first way the site can meet is used.

| Step | What it does |
|---|---|
| `{"as": "x", "read": "movies", "with": {…}}` | Reads the site |
| `{"as": "x", "let": "…"}` | Works something out: filter, pick, group, add |
| `{"ask": "date", "when": "…", "say": "…"}` | Stops and asks the agent for that input |
| `{"use": "movie"}` | Follows the steps of a block |

`return` builds the answer, `message` is what the agent should know, and `tries` says which inputs a check uses. What
the person asked for is called `asked`. `"like": "other"` copies the steps of another tool in the same file.

`texts` holds the words of each language, as many as you want: the ones of a tool, and in the toolset the sentences that `say` calls
by their name. See [What the engine says](messages.md#the-texts-of-a-toolset). `show` says which lines a user interface draws with the answer
(`each`, `title`, `detail`, `side`, `href`), so a page can show any tool without knowing it.

`rules` say how an input is written: `date`, `clock`, `number`, `names`, `option` or `city`. A `city` offers the ones of the engine or
of the site, and takes any text where there are none. A `number` with a `unit` is asked for in the units of the engine;
`units.weight.asked` and `units.weight.site` tell both. Write descriptions that are true in every country, and leave examples and
limits to the definitions. In `tries`, `cities` are the ones of the engine.

**A new trade** is one toolset and one definition per site, with no Go.

## A platform

[`spec/platforms/{shopify,tiendanube,vtex,woocommerce}.json`](../spec/platforms) says how every shop built on the same system is
read. A shop needs no reads of its own, and [can add some](#a-shop-with-reads-of-its-own): it is recognised by the address that answers its search (`matches`), and the
reads write `https://HOST/…` where the site goes.

Shopify shops are read through their official entrance for agents (UCP, `/api/ucp/mcp`), which asks who is calling:
publish your own UCP profile and put its address in the `AgentProfile` of the [settings](extending.md#settings). The package `ucp` [serves one](ucp.md#which-shops).

When the address of the search is too common to tell, as `/search/` is, `matches` stays empty and the recipe names the
platform (`"platform": "tiendanube"`). The learner writes it when the page of the shop says what it is built with.

`learn` is how the learner knows a site with no definition, or with one that has an `example`:

```json
"matches": ["/finder/v1/search"],
"learn": {
  "signs": ["finder.boot("],
  "search": ["https://HOST/finder/v1/search?text={query}"]
}
```

- `signs` are pieces of the home page, whatever their capitals, of at least 4 letters. One is enough, so choose what only that system
  writes.
- `search` are the addresses that answer a search, the best first, with `{query}` where the words go.
- An address that has a piece of `matches` is tried with a few words first, and has to give results about them that the learner can
  read on its own. One that has none is not tried: the sign is enough, the recipe names the platform and the file reads the answers.
- When that last kind of file has no `found` read, it writes one address too. Nobody asks it, and its sites have no `search_site`.

Without `learn` no site is known at sight. A file with the name of one that comes with the engine takes the `learn` of that one, unless
it has its own; `"learn": {}` is none. `detect` goes by the same `signs` to say that a site is readable.

## What is refused

Addresses outside the site, without `https` or with a port; keys, and headers other than [the one that a page gives](#a-header-that-the-page-gives); functions, names or fields that do not
exist; and a value from the site that tries to change the address of a request.

## Checking your work

Associate the [definition JSON Schema](../schemas/definition.schema.json) with
your file in your editor to get completion and structural checks. Use
`timbre check` to validate expressions, allowed hosts and toolset rules.

```sh
timbre scan  https://my-site.example/list   # write a first draft from a page, to review
timbre check my-site.json    # well written?
timbre try   my-site.json    # reads the real site and says what answered
```
