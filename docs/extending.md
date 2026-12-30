<p align="center">
  <b>🇺🇸 English</b> · <a href="extending.es.md">🇨🇴 Español</a>
</p>

# Extending the engine

## A new site

Write a [definition](definitions.md) and add it:

```go
err := e.AddJSON(raw)          // or e.Add(spec.Definition{...})
```

`e.Check(d)` tells whether it is well written without visiting the site. `e.Try(ctx, d)` reads the real site and
tells how many rows each tool got.

## A new toolset or platform

Start from the ones that come with the engine and add yours:

```go
rules := spec.RuleFiles()

mine, err := spec.ParseToolset(raw)       // your JSON
rules.Toolsets = append(rules.Toolsets, mine)

p, err := spec.ParsePlatform(raw)
rules.Platforms = append(rules.Platforms, p)

e, err := engine.New(engine.WithRules(rules))
```

The files in [`spec/toolsets`](../spec/toolsets) and [`spec/platforms`](../spec/platforms) are the best examples.
[`trips.json`](../spec/toolsets/trips.json) is a whole trade in one file.

## A new function

Definitions call functions in their expressions. Add your own before making the engine:

```go
mapping.Register("initials", 1, 1, func(in []any) (any, error) {
	var out string
	for _, w := range strings.Fields(mapping.Text(in[0])) {
		out += strings.ToUpper(w[:1])
	}
	return out, nil
})
```

A function must be pure: values in, one value out. It must not reach the network, the disk or the clock, because
definitions are data that may come from people you do not know.

## Your own HTTP client

```go
e, err := engine.New(engine.WithSender(mine))   // implements shop.Sender
```

The default, `fetch.New()`, refuses private addresses and does not follow proxies. If you replace it, keep those
guarantees. In tests, a `Sender` that answers from a map keeps them off the network: see
[`engine_test.go`](../engine_test.go).

## Shops without a definition

```go
e, err := engine.New(engine.WithLearner(browser.New("", "")))
res, err := e.Use(ctx, "some-shop.com", "search_site", map[string]string{"query": "coffee"})
```

The learner recognises the shop platforms by their own addresses and falls back to a plain search form. What it
learns is a `spec.Recipe` — data, checked to stay on the site — kept in memory by the engine.

## Fields of your own in a definition

`spec.ParseDefinition` refuses the fields it does not know. If your program keeps more about a site, embed the type and
read it with `spec.Decode`, which is just as strict:

```go
type Definition struct {
	spec.Definition
	Owner string `json:"owner"`
}

var d Definition
err := spec.Decode(raw, spec.MaxDefinition, &d)
```

When those fields hold expressions or requests, `mapping.Compile`, `mapping.CompileBody`, `mapping.CheckOwnRequest` and
`mapping.NamesSecret` check them with the rules of the engine.

## What a site has for one person

The engine reads what is public and signs in nowhere. A program that has the permission of a person can add what a site
reads, and what it changes, for them:

```go
site, err := tools.Site("a.example", facts, d.Reads)
site, err = tools.Own(site, reads, does)          // compiled and checked; nothing changes yet
names := tools.OwnOffers(site)                    // the tools that only work inside
res, err := tools.Run(ctx, w, site.Inside(), names[0], input, time.Now())
```

`w` is your `mapping.World`. The requests that `Own` added reach it with `Request.Own` set, and it is up to you to send
them with the session of that person, once. The one of the engine refuses them.

The rules of the interpreter stay: a tool changes something only after a `confirm` that the person answered, every
change needs another one that undoes it, and what was done is taken back when a later step fails.

## Carts of your own

`shop.Shop` fills a cart and stops there. To do more, wrap it and start from what it already knows:

```go
switch shop.PlatformOf(recipe) {                       // VTEX, Shopify, WooCommerce or ""
case shop.VTEX:
	found, missing, err := s.Find(ctx, recipe, list)     // each shop.Line has the ID and the Seller a cart needs
	name, _, _ := shop.At(recipe)
	host := shop.Host{Fetch: s.Fetch, Name: name}        // asks that host and refuses the answer of another
	res, err := host.Send(ctx, request, jar)
default:
	res, err := s.CartLink(ctx, recipe, list)            // one address that opens the cart
}
```

`shop.Plain`, `shop.Money` and `shop.Link` clean what a shop answers the way the rest of the package does.

## A page of your own in the browser

`Learner.Open` opens a page in a browser that keeps nothing, and hands it over:

```go
l := browser.Learner{Fetch: browser.Fetcher(), Proxy: browser.NewProxy()}
err := l.Open(ctx, chromium, "https://a.example/", func(p *browser.Page) error {
	if err := p.Refused(); err != nil {              // the site said no: leave it alone
		return err
	}
	p.Follow()                                       // from here on, watch what the page sends
	pressed, err := p.Press("Continue")              // or chromedp, on p.Tab()
	left, waiting, status := p.Sent()                // what came of it
	return err
})
```

`browser.LinesScript`, `browser.News` and `browser.Complains` tell what a page says now that it did not say before, and
whether it sounds like a problem. The page passes through the same proxy as everything else, so it cannot reach private
addresses.

If the browser runs in a service apart, `Engine.Ask` gives it a job of a path of yours. A failure that is
`browser.ErrStarted` may have happened after the job was done: do not repeat what changes something.

`Learner.Search` asks a site what a recipe says, without a browser or an engine.

## Settings

| Variable | What it is | Default |
|---|---|---|
| `fetch.UserAgent` | How you name yourself to sites | `timbreai-engine/0.1 (+repo)` |
| `spec.AgentProfile` | Address of your UCP profile. Shopify shops ask for it | empty |
| `spec.Country`, `spec.Language` | What shops are told about who asks | `US`, `en` |
| `browser.ProductPages` | Where a product opens, for shops whose search only gives its short name and id | empty |
| `mapping.Zone` | Time zone of dates shown to people | UTC−5 |
| `spec.Words` | The sentences about an input that is wrong | English |
| `Message` of each `spec.Err…` | What a person reads when something fails. The `Code` never changes | English |

Set them before `engine.New`.
