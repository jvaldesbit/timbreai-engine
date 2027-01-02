<p align="center">
  <b>🇺🇸 English</b> · <a href="ucp.es.md">🇨🇴 Español</a>
</p>

# Shops for shopping agents (UCP)

The [Universal Commerce Protocol](https://ucp.dev) is how a shopping agent asks any business what it sells. The package `ucp`
serves with it the shops that an engine reads, as one catalog: search products, and look them up. It speaks version
[`2026-08-25`](https://ucp.dev/2026-08-25/specification/overview/), and only that one.

**It sells nothing.** There is no cart, checkout, order, payment or account in it, and its profile says none. Those need the data of
a person, and belong to your program: [add them next to the catalog](#add-your-cart-or-your-checkout).

## Serve it

```go
s, err := ucp.New(e, ucp.Options{Endpoint: "https://acme.com/ucp", Name: "Acme", Version: "1.0.0"})
if err != nil {
	log.Fatal(err)
}
s.Mount(http.DefaultServeMux)
```

| Address | What is there |
|---|---|
| `/.well-known/ucp` | The profile: what can be done, and where |
| `/ucp/catalog/search`, `/ucp/catalog/lookup`, `/ucp/catalog/product` | REST, with `POST` |
| `/ucp/mcp` | MCP, with the tools `search_catalog`, `lookup_catalog` and `get_product` |
| `/ucp/agent.json` | The profile of an agent that understands all of it, to try the server |

The addresses are the public ones. It has to be `https`, but for `127.0.0.1` and `localhost`. Without writing Go:

```sh
timbre serve -dir ./definitions                      # http://127.0.0.1:8080/.well-known/ucp
timbre serve -shops your-shop.com,another-shop.com   # also shops without a definition
```

```sh
curl http://127.0.0.1:8080/ucp/catalog/search -d '{"query": "coffee"}' \
  -H 'UCP-Agent: profile="http://127.0.0.1:8080/ucp/agent.json"'
```

There is a whole program in [`examples/ucp`](../examples/ucp/main.go).

## Which shops

- The definitions with a tool to search. The ones that are only listed, with an `example`, need an engine with a learner.
- The domains in `Options.Shops`, also with a learner: `engine.WithLearner(browser.New("", ""))`.

No other address is ever read, whoever writes it. One search asks 8 shops at most, the ones whose `sells` and name say what is
looked for first. The answer names the others, and an agent asks them with the filter `shops`:

```json
{"query": "coffee", "filters": {"shops": ["your-shop.com"], "price": {"max": 2000}}, "context": {"currency": "EUR"}}
```

Shopify shops answer to who has a UCP profile of its own, and without one their search has no currency, so nothing comes from
them. Once your server is public, its own `/ucp/agent.json` does: put its address in `Settings.AgentProfile`.

What a shop answers to a search is kept for five minutes, so the next page does not ask it again.

## What an answer has

- **Prices are whole numbers in the minor unit of their currency**, as ISO 4217 counts them: `12.99` euros are `1299`, and `1980` yens
  are `1980`. A product without a clear price or currency is left out, and a message says how many.
- **The id** of a product is its address, and the one of a variant is that and `#variant=`. `ucp.ItemID` reads them.
- **Where to buy** is the `url`. `get_product` also gives `metadata.cart_url` when the shop has a link that opens a cart with
  the product in it. Nothing has been bought.
- **A shop that refuses is told**, with `shop_refused`, and is not asked in another way. The answer still has the others.
- The messages are in the language of `context.language`, else the one of `Accept-Language`, else the one of the engine. See
  [what the engine says](messages.md).

A server with your limits, your keys or your logs is a handler of yours before this one.

## Fit it to your shops

All of these are optional, in `ucp.Options`:

| Option | What it does |
|---|---|
| `Currency` | The one of a price filter that comes without `context.currency`: `"EUR"`. Without the option that filter is not used, and a message says so. The engine does not take the one of its country on its own: an amount in the wrong currency hides the right products |
| `PageSize`, `MaxPageSize` | How many products a search gives when the agent does not say, 10, and at most, 50 |
| `CategoryHelp` | What agents read over MCP about the filter `categories`: which ones there are |
| `ShopFilter` | The name of the filter that chooses shops: `shops` |
| `Instructions` | What agents read when they connect over MCP |

## Who asks

In every call an agent says where its profile is. The server reads it, once every ten minutes, and uses only what both have. It goes
only to public `https` addresses, without following redirects, with little time and little size. **A profile does not prove who asks:** anybody can
write the address of another. `Options.Profiles` changes how they are read, for example to accept only the agents you know.
An `*ucp.Error` of yours reaches the agent with its own code, words and `Status`, and is not kept: your reader is asked again in the next call.

## Your own catalog

`ucp.New` asks the shops of the engine. To choose them in another way, to limit each caller or to keep the answers, give
`ucp.NewFor` a `ucp.Catalog` of yours: two methods, `Search` and `Product`. `ucp.FromEngine` gives the usual one, to wrap it. The context is
the one of the request, so what a handler of yours puts in it arrives.

`Found.Silent` is for the shops that did not answer. Anything else that the agent should know goes in `Found.Notes`, such as a category that does
not exist.

## Add your cart or your checkout

A capability goes in `Options.Capabilities`, and what can be done with it in `Options.Operations`. Each operation is written once, and is
served over REST and MCP:

```go
ucp.Options{
	Endpoint: "https://acme.com/ucp",
	Capabilities: map[string]ucp.Capability{
		"dev.ucp.shopping.checkout": {
			Version: ucp.Version,
			Spec:    "https://ucp.dev/2026-08-25/specification/shopping/checkout",
			Schema:  "https://ucp.dev/2026-08-25/schemas/shopping/checkout.json",
		},
	},
	Operations: []ucp.Operation{{
		Capability: "dev.ucp.shopping.checkout",
		Tool:       "create_checkout",
		Method:     "POST", Path: "/checkout-sessions", Status: 201,
		Payload:  "checkout", // the argument of MCP that is the body of REST
		Describe: describeCheckout,
		Do: func(ctx context.Context, c *ucp.Call) (map[string]any, error) {
			var in newCheckout
			if err := c.Read("checkout", &in); err != nil {
				return nil, err
			}
			return shop.Create(ctx, c.Agent, in) // your program
		},
	}},
	PaymentHandlers: handlers,
}
```

The server does the rest: it reads who asks, agrees on the capabilities, writes the `ucp` of the answer and gives each error the form of its
transport. In `Do`:

- An `*ucp.Error` with a `Status` is a request that could not be attended to, such as a limit: `429` and `RetryAfter`.
- One without it is an answer: what was asked for does not exist or cannot be done.
- Any other error is logged and hidden.
- What you put in `ucp` is added to what the server says, such as the `payment_handlers` of a checkout.

Over MCP, an agent can ask the person before it uses a tool. It decides by what the operation says of itself: `ReadOnly`, `Idempotent`,
`Destructive` and `OpenWorld`. The last two are pointers, because without them it thinks the worst. A tool that only adds says so:

```go
no := false
ucp.Operation{Tool: "create_cart", Destructive: &no /* … */}
```

The ones of the catalog say that they only read, and that they reach others.

The profile only says a capability whose name belongs to the domain of its schema, and the server does not start with a private key in `Keys`. With only MCP in
`Options.Transports`, the operations need no `Method` or `Path`. Checking the data of a person, signatures, idempotency and
who may see what is all up to your operations.

## What is covered

| Of the protocol | |
|---|---|
| Profile of the business, with cache and `ETag` | ✅ |
| Transports REST and MCP | ✅ |
| Transports A2A and embedded | No |
| Reading the profile of the agent and agreeing on version and capabilities | ✅ |
| Older versions (`supported_versions`) | No |
| `catalog.search`: words, categories, price, pages, language | ✅ The words are needed: there is no browsing by filters alone |
| `catalog.lookup`: several ids, and one product | ✅ 20 ids at most |
| Options of a product one by one (`options`, `selected`, `preferences`) | No. The engine knows the name of each variant, not its size and color apart. A message says that the selection was not used |
| `context.intent`, country and postal code | They reach a `Catalog` of yours. The one of the engine does not use them |
| Ratings, policies, unit prices, barcodes | No |
| Signing answers, and checking who signs | No. `Options.Keys` puts your public keys in the profile |
| Cart, checkout, orders, identity, payment | No: they are of your program |

The answers are checked in the tests with the [schemas that the protocol publishes](https://github.com/Universal-Commerce-Protocol/ucp/tree/v2026-08-25/source/schemas).

**Availability can be missing.** When a shop does not say whether there is any, the variant comes without `availability`, and in `get_product` and
`lookup_catalog` the message `availability_not_told` says so.

**A currency can be a guess** in a VTEX shop without a definition: it does not say it when it shows a product, and the engine takes the one of
its country. If you serve shops of several countries, write a definition with their `currency`. See the
[known limits](roadmap.md#known-limits-today).
