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

## Settings

| Variable | What it is | Default |
|---|---|---|
| `fetch.UserAgent` | How you name yourself to sites | `timbreai-engine/0.1 (+repo)` |
| `spec.AgentProfile` | Address of your UCP profile. Shopify shops ask for it | empty |
| `spec.Country`, `spec.Language` | What shops are told about who asks | `US`, `en` |
| `mapping.Zone` | Time zone of dates shown to people | UTC−5 |

Set them before `engine.New`.
