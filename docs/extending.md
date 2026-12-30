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

## A new language

The words the engine looks for in the pages of others, such as what a form calls a card, are in one file per language. Add
yours to the ones it brings:

```go
mine, err := spec.ParseWords(raw)
words, err := spec.NewVocabulary(append(spec.WordFiles(), mine)...)
e, err := engine.New(engine.WithSettings(spec.Settings{Language: "nl", Vocabulary: words}))
```

[Words of each language](words.md) says what goes in the file.

## A new country

What the engine knows of a country besides how it writes numbers and hours is one file of [`spec/places`](../spec/places): its
main cities, the units its people use and the categories of site that only it has. Write yours the same way and give it to
your engine, or send it to us:

```json
{
  "country": "NZ",
  "cities": [{"key": "nelson", "name": "Nelson", "region": "Nelson", "code": "7010", "lat": -41.2706, "lng": 173.284}]
}
```

```go
p, err := spec.ParsePlaces(raw)
e, err := engine.New(engine.WithSettings(spec.Settings{Country: p.Country, Cities: p.Cities, Units: p.Units}))
```

`code` is what shops take as the postal code, and `region` the state, province or department as people write it in an address.
`units` is `metric` without it, or `imperial`. `spec.PlacesOf("MX")` gives the file of a country that comes with the engine, to
add to it. From the command line: `timbre serve -cities nz.json`.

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
guarantees, and give the `Body` in UTF-8: `fetch.Text(contentType, raw)` reads the encoding of an answer. In tests, a `Sender` that answers from a map keeps them off the network: see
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

## Definitions that say more, in the engine itself

`Engine` takes a `spec.Definition` and nothing else. `Core` is what it is built on: it loads any `engine.Definition`, so
the fields of your own are checked, prepared and changed together with the rest.

```go
type definition struct{ Definition }                    // the type above, with its spec.Definition inside

func (d definition) Reading() spec.Definition { return d.Definition.Definition }
func (d definition) Check() error             { return nil }  // the fields that the engine does not know
func (d definition) Extend(t *mapping.Tools, s *mapping.Site) (*mapping.Site, any, error) {
	if s == nil {                                       // the definition only lists the site
		return nil, nil, nil
	}
	s, err := t.Own(s, d.Private, d.Changes)
	return s, prepared, err                             // anything to keep next to the site
}

core, err := engine.NewCore(shop.Shop{Fetch: fetch.New()}, rules)
err = core.Load(rules, []engine.Definition{definition{d}})
```

`core.Loaded("a.example")` gives the site, the tools it was prepared with, your definition and what `Extend` kept, all of
the same version. Run its own tools with a `World` that wraps `core.World()`:

```go
x, ok := core.Loaded("a.example")
res, err := x.Tools.Run(ctx, signedIn{core.World(), session}, x.Site.Inside(), tool, input, core.Now())
```

`core.World()` reads public pages and refuses everything else, so only your `World` can use the session. `Core.Use` and
`Core.Offers` never reach what `Own` added.

`Load` replaces the rules and all the definitions at once, while the engine works. When a site comes twice the last one
stays, unless it does not pass: put the ones you trust first. `Core` can also check and try a change of the rules before
you use it: `CheckRule`, `TryRule`, `RuleSites` and `Rules`. `engine.Searcher` asks a shop with the file of its platform and
falls back to your `Learner`.

Each `Core` has its own list of tools: `core.SiteTools()` and `core.Toolsets()`. `spec.SiteTools` and `spec.Toolsets` are a
list for the whole program that no engine reads or changes. If yours reads them, keep them up to date after `NewCore` and
after each `Load`:
`spec.UseToolsets(core.Toolsets())`.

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

Who asks and from where. Each engine has its own, fixed when it is made, so two of them in one program can serve different
countries:

```go
zone, err := time.LoadLocation("America/Mexico_City")
who := spec.Settings{
	Country: "MX", Language: "es", Zone: zone,
	UserAgent:  "my-agent/1.0 (+https://example.com/contact)",
	Categories: []string{"groceries", "plants"},
	Cities:     []spec.City{{Key: "puebla", Name: "Puebla", Region: "Puebla", Code: "72000", Lat: 19.0414, Lng: -98.2063}},
}
e, err := engine.New(engine.WithSettings(who), engine.WithLearner(browser.New("", "").With(who)))
```

| Field | What it is | Without it |
|---|---|---|
| `Country` | Two letters. What shops are told, how `money` and `hour` write, and how the prices of a site are read when its definition does not say its `country` | `spec.Country`: `US` |
| `Language` | Without the country: `es`. What sites are asked for | `spec.Language`: `en` |
| `Zone` | Where a day begins and ends: `today`, `day` and `hour` | UTC |
| `UserAgent` | How you name yourself to sites | the name of the HTTP client: `fetch.UserAgent` |
| `AgentProfile` | Address of your UCP profile. Shopify shops ask for it | `spec.AgentProfile`: empty |
| `Categories` | The ones a definition can have | `spec.CategoriesOf` the country: `spec.CatalogCategories` and the ones that only it has |
| `Cities` | The ones that a tool offers where it needs one. With none, `find_stores` is not offered, `estimate_delivery` asks for a postal code and the others take any text | `spec.CitiesOf` the country |
| `DefaultCity` | The key of the city that a tool takes when nobody says one and the site does not serve only one | empty: the tool asks |
| `Units` | `spec.Metric` or `spec.Imperial`: what people write weights and sizes in | the ones of the country, metric unless its file says other |
| `SearchHosts` | The companies that run the search box of other sites, which a recipe can ask. Add yours to `spec.SearchHosts` | `spec.SearchHosts` |
| `Vocabulary` | The [words of each language](words.md) that it recognizes in a page | `spec.DefaultVocabulary()`: all the ones that come with the engine |

An engine copies the variables of the third column when it is made: changing them later does not change it. `e.Settings()`
gives the ones it has. A `Core` takes them in its shops: `engine.NewCore(shop.Shop{Fetch: web, Settings: who}, rules)`.

A learner visits sites on its own, so give it the same settings with `With`. They do not reach the browser service, which is
another program: there, use `browser.Learner{…}.With(who)`.

A shop without a definition can say where it is in its recipe: `spec.Recipe` has `Country`, `Currency` and `Channel`. The ones
of its definition go first.

What an expression of yours says about days or amounts depends on the engine too: compile it with `Tools.Compile` and
`Tools.CompileBody`. The functions `mapping.Compile` and `mapping.CompileBody` use the default settings.

The [schema](../schemas/definition.schema.json) shows the usual categories and takes any other: `timbre check -categories` says
whether yours is there.

These are still of the whole program. Set them before `engine.New`:

| Variable | What it is | Default |
|---|---|---|
| `browser.ProductPages` | Where a product opens, for shops whose search only gives its short name and id | empty |
| `spec.Words` | The sentences about an input that is wrong, and the domain shown as an example | English, `example.com` |
| `Message` of each `spec.Err…` | What a person reads when something fails. The `Code` never changes | English |
| `mapping.Register` | Functions of your own | none |
