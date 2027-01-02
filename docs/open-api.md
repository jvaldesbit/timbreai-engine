<p align="center">
  <b>🇺🇸 English</b> · <a href="open-api.es.md">🇨🇴 Español</a>
</p>

# A site with an open API, step by step

The easiest site to describe is one that already answers JSON to anybody, without a key. This is how
[the example of Kestrel Vans](../examples/definitions/kestrelvans.example.json) was written. The site is made up: it sells used vans,
and its API has a list, one record and the dealers.

| Address | Answers |
|---|---|
| `/v1/vans?make=Wren&offset=20&limit=20` | `{"meta": {…}, "vans": [{…}, …]}` |
| `/v1/vans/kv-21` | `{"meta": {…}, "van": {…, "dealer_id": "d-7"}}` |
| `/v1/dealers/d-7` | `{"name": "Kestrel North", "town": "Leeds"}` |

`meta` is `{"currency": "GBP", "distance_unit": "mi"}`, and a price is in pence: `"price_minor": 1251950`.

## 1. Choose the reads

A list of vehicles and the record of one are the reads `vehicle_listings` and `vehicle_listing` of the toolset `vehicles`.
[Writing definitions](definitions.md#jobs-homes-and-vehicles) says what each one is given and needs. With both, the site gets
`search_vehicles` and `get_vehicle`. For a list that no toolset knows there is `records`.

## 2. Read the list

```json
"request": { "url": "https://kestrelvans.example/v1/vans?make={escape(make)}&offset={(page - 1) * 20}&limit=20" },
"each": ["root.vans as v"]
```

- **Format.** `json` is the one a request has when it says nothing. The whole answer is `root`, and `each` says where its rows are.
- **Paging.** The tool always counts pages from 1. Each API has its own words: here `offset` is how many rows go before. For one with
  `page` and `per_page`, write `page={page}&per_page=20`.
- **Filter.** `make` is what the person asked for, and `escape` writes it as one piece of the address. An address takes no empty
  value, so there are two requests: this one, with `"when": "make != ''"`, and another one without `make` for when it is empty.
- The tool applies the other filters, such as `max_price`, to the page that came. So the API only needs the ones it has.

## 3. Take the units and the currency from the site

```json
"distance": "v.mileage",
"distance_unit": "root.meta.distance_unit",
"price": "minor(v.price_minor, root.meta.currency)",
"currency": "root.meta.currency"
```

They come from the answer, so nothing is guessed. `minor` turns pence into pounds, and knows how many decimals each currency has. When
an API says them only in its documentation, write them yourself: `"distance_unit": "'mi'"`, and the `currency` of the definition.
`"max_distance": { "unit": "mi" }` in `inputs` says the unit that the site counts in, and people still write in their own.

## 4. Let one answer lead to the next

```json
"url": "=https://kestrelvans.example/vans/{key(v.id)}"
```

Each row of the list gives the `url` of its page. The agent hands it to `get_vehicle`, and the record takes the `id` out of it again:

```json
"request": { "url": "https://kestrelvans.example/v1/vans/{key(after(pathof(vehicle), '/vans/'))}" },
"absent": true,
"also": [{
  "as": "dealer",
  "optional": true,
  "request": { "url": "https://kestrelvans.example/v1/dealers/{key(root.van.dealer_id)}" }
}]
```

- `also` makes one more request with a value of the first one, and calls the answer `dealer`: `"seller": "dealer.name"`.
- `key` only lets `a-z`, `0-9` and `-` through, so no value can change where a request goes.
- `absent` says that a missing page means that there is no such van, and `optional` that the record is still good without its dealer.

## 5. Check it

```sh
timbre check examples/definitions/kestrelvans.example.json
```

It says `ok`. With the definition of a site that exists, `timbre try my-site.json` then asks the real one. This one is made up, so
[its test](../example_open_api_test.go) answers from a server of its own, and asks the same through the engine, MCP and OpenAPI.

Before you use the API of somebody else, read its terms and how many requests it allows. If it needs a key it is not for a definition,
[which cannot carry one](definitions.md#what-is-refused).
