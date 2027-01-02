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

## A new platform (technology)

You need one when many sites are built with the same system and the engine does not read it yet; you do not need one for a
single site, which takes a [definition](definitions.md), nor for a new trade, which takes a [toolset](#a-new-toolset-industry).

Start from the rules that come with the engine and add yours:

```go
rules := spec.RuleFiles()

p, err := spec.ParsePlatform(raw)         // your JSON
rules.Platforms = append(rules.Platforms, p)

e, err := engine.New(engine.WithRules(rules))
```

The files in [`spec/platforms`](../spec/platforms) are the best examples, and [A platform](definitions.md#a-platform) says what
goes in one. To make `detect` name the system, write its signature as the ones of
[`detect/signatures.json`](../detect/signatures.json), with the name of the platform file as its `id` (a `-` in the `id` is a `_`
in the name), and give both to a `Detector`:

```go
mine, err := detect.ParseSignatures(raw)          // your JSON: a list
found, err := detect.For(e.Rules(), mine...).Site(ctx, fetch.New(), "some-shop.com")   // Readable, by the platforms of e
```

Each match says two things. `Supported`: the engine has a platform file for the system. `Readable`: this site is a shop that the
file reads, because its page has one of the `signs` of its `learn`, the same ones the learner goes by. A site made with Wix that
sells nothing is the first and not the second. Of a file without `signs`, every site of its system is readable.

`detect.Site` and `detect.Page` only know the platform files that come with the engine. From the command line:
`timbre detect -rules ./mine -signatures signatures.json some-shop.com`, and `timbre scan` takes the same two; keep the signatures out of
the folder of `-rules`. To send us a platform, add its file to `spec/platforms` and its signature to `signatures.json`.

- **Which tools it gives.** A platform file answers reads, and a site gets every tool whose reads it answers. The ones that come
  with the engine only answer reads of `shop`. Yours can answer the ones of another toolset: the engine takes any file that is
  enough for one tool.
- **An entrance for agents goes first.** Some systems give every shop a public one that speaks MCP over HTTP and needs no key: write its
  `tools/call` as the `body` of a read, as `shopify.json` and `jumpseller.json` do. A request with a body takes JSON or an event stream,
  and `root` is the last JSON-RPC answer of the stream. The pages can follow as a [`fallback`](definitions.md), for the shops where it is closed or missing.
- **How a site gets to it.** By the [recipe](#shops-without-a-definition) of a site without a definition, or of one whose definition has
  an `example`: its search address has a piece of `matches`, or it names the platform. The learner of `browser` writes that recipe for the platforms of the engine that
  uses it, as `learn` says in each file: the `signs` in a home page and the addresses that `search` it. See
  [A platform](definitions.md#a-platform). Without `learn`, only the sites whose search it can learn like any other get there.
- **What is still code.** The carts, and the stores and deliveries of VTEX, are Go in the package [`shop`](../shop), for VTEX, Shopify
  and WooCommerce only: each one fills a cart in its own way. A new platform gets the tools whose reads it answers, and no cart.
  The learner only learns searches, so a platform whose sites have none needs a learner of yours. And an answer that the
  [expressions](definitions.md) cannot read needs a [function](#a-new-function).
- **A definition adds to it.** A site has the tools of its platform and the ones of its [definition](definitions.md#a-shop-with-reads-of-its-own).
  When both give the same read, the one of the definition is used, and the platform gives the others. A definition with reads and no
  `example` is the whole site: nobody learns it, so no platform file is used.

## A new toolset (industry)

You need one when no toolset has the tools of a trade; you do not need one for another site of a trade that has it, which takes
a [definition](definitions.md), nor for a new system, which takes a [platform file](#a-new-platform-technology).

```go
rules := spec.RuleFiles()

mine, err := spec.ParseToolset(raw)       // your JSON
rules.Toolsets = append(rules.Toolsets, mine)

e, err := engine.New(engine.WithRules(rules))
```

Then each site of that trade needs its own definition, unless a platform file answers the reads of the toolset. The files in
[`spec/toolsets`](../spec/toolsets) are the best examples: [`trips.json`](../spec/toolsets/trips.json) is a whole trade in one
file. [A toolset](definitions.md#a-toolset) says what goes in one.

## A new language

The words the engine looks for in the pages of others, such as what a form calls a card, are in one file per language. Add
yours to the ones it brings:

```go
mine, err := spec.ParseWords(raw)
words, err := spec.NewVocabulary(append(spec.WordFiles(), mine)...)
e, err := engine.New(engine.WithSettings(spec.Settings{Language: "nl", Vocabulary: words}))
```

[Words of each language](words.md) says what goes in the file.

What the engine says, such as the descriptions of its tools and what is wrong with an input, is in another file per language.
It speaks Spanish, English and Portuguese:

```go
said, err := spec.ParseMessages(raw)
messages, err := spec.NewMessages(append(spec.MessageFiles(), said)...)
e, err := engine.New(engine.WithSettings(spec.Settings{Language: "nl", Vocabulary: words, Messages: messages}))
```

[What the engine says](messages.md) has the format, and how one call asks for another language.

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

Definitions call functions in their expressions. Each engine can have some of its own:

```go
e, err := engine.New(engine.WithSettings(spec.Settings{Functions: []spec.Function{{Name: "initials", Least: 1, Most: 1,
	Do: func(in []any) (any, error) {
		var out string
		for _, w := range strings.Fields(mapping.Text(in[0])) {
			r, _ := utf8.DecodeRuneInString(w)
			out += strings.ToUpper(string(r))
		}
		return out, nil
	}}}}))
```

A function must be pure: values in, one value out. It must not reach the network, the disk or the clock, because
definitions are data that may come from people you do not know.

## Your own HTTP client

```go
e, err := engine.New(engine.WithSender(mine))   // implements shop.Sender
```

The default, `fetch.New()`, refuses private addresses and does not follow proxies. If you replace it, keep those
guarantees, and give the `Body` in UTF-8: `fetch.Text(contentType, raw)` reads the encoding of an answer. `Request.Max` says
how many bytes an answer may need when a definition declares `max_mib`. A `fetch.Client` with a `Max` of its own keeps to that one. In tests, a `Sender` that answers from a map keeps them off the network: see
[`engine_test.go`](../engine_test.go).

## Shops without a definition

```go
e, err := engine.New(engine.WithLearner(browser.New("", "")))
res, err := e.Use(ctx, "some-shop.com", "search_site", map[string]string{"query": "coffee"})
```

The learner recognises the platforms of the engine by what their files say in `learn`, and falls back to a plain search form. What it
learns is a `spec.Recipe` — data, checked to stay on the site — kept in memory by the engine.

When the platform file finds nothing in a shop, because its theme is another or an outside service fills the results, or when the file
reads no search, the learner goes on: a search form, and then the browser service if you gave one. What it learns is the search of the
shop, and the file keeps the other reads, such as products and categories. If it learns nothing, a shop that its page alone tells
has what the file reads, and one that the address of its search tells (`matches`) is not learned.

If your program stores recipes:

- Such a recipe has `platform` and `platform_at`, the host that the file reads, and its `search` is the learned one. Keep both fields:
  without `platform_at`, the search of the file is used again.
- The ones you already have work as before, also when a file for their system arrives: nothing learns them again. Call `Learn` again
  only if you want the other reads of the file for that shop.
- One with `platform`, without `platform_at` and whose searches never find anything was stored before the file was tried, or when nothing
  else could be learned. Call `Learn` again for it.
- `Learn` can take longer in the shops of a platform: a few searches, and the browser when they find nothing.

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

When those fields hold expressions or requests, `Tools.Compile`, `Tools.CompileBody`, `Tools.CheckOwnRequest` and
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

`core.Offers`, `core.ToolsFor` and `core.Use` join what the recipe and the definition of a site say when the recipe has its search. The one
of `core.Known` has none, and gives the tools of the definition alone. So for a site whose `CatalogSite.Searches()` is true give them the
recipe you keep, and the one of `core.Known` when you have none. `core.Offers` leaves the search out: that is for `engine.Searcher`.

Each `Core` has its own list of tools: `core.SiteTools()` and `core.Toolsets()`. `spec.SiteTools` and `spec.Toolsets`, deprecated, are a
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
e, err := engine.New(engine.WithSettings(who), engine.WithLearner(browser.New("", "")))
```

| Field | What it is | Without it |
|---|---|---|
| `Country` | Two letters. What shops are told, how `money` and `hour` write, and how the prices of a site are read when its definition does not say its `country` | `spec.Country`: `US` |
| `Language` | Without the country: `es`. What sites are asked for, and what the engine speaks | `spec.Language`: `en` |
| `Zone` | Where a day begins and ends: `today`, `day` and `hour` | UTC |
| `UserAgent` | How you name yourself to sites | the name of the HTTP client: `fetch.UserAgent` |
| `AgentProfile` | Address of your UCP profile. Shopify shops ask for it | `spec.AgentProfile`: empty |
| `Categories` | The ones a definition can have | `spec.CategoriesOf` the country: `spec.CatalogCategories` and the ones that only it has |
| `Cities` | The ones that a tool offers where it needs one. With none, `find_stores` is not offered, `estimate_delivery` asks for a postal code and the others take any text | `spec.CitiesOf` the country |
| `DefaultCity` | The key of the city that a tool takes when nobody says one and the site does not serve only one | empty: the tool asks |
| `Units` | `spec.Metric` or `spec.Imperial`: what people write weights and sizes in | the ones of the country, metric unless its file says other |
| `SearchHosts` | The companies that run the search box of other sites, which a recipe can ask. Add yours to `spec.SearchHosts` | `spec.SearchHosts` |
| `Vocabulary` | The [words of each language](words.md) that it recognizes in a page | `spec.DefaultVocabulary()`: all the ones that come with the engine |
| `Messages` | [What the engine says](messages.md) in each language | `spec.DefaultMessages()`: Spanish, English and Portuguese |
| `Functions` | [Functions of your own](#a-new-function) for the expressions | none |
| `ProductPages` | Where a product opens, by bare domain, for shops whose search only gives its short name and id: `/product/{pid}/{slug}` | none |

An engine copies the variables of the third column once, when it is made: changing them later does not change it. If your program
uses them, set them before, such as in an `init`. `e.Settings()`
gives the ones it has. A `Core` takes them in its shops: `engine.NewCore(shop.Shop{Fetch: web, Settings: who}, rules)`.

A learner visits sites on its own. The one of the `browser` package takes the settings of the engine that uses it, unless you gave it
others with `With`; one of yours gets them if it has the method `For` of `spec.LearnerFor`. In the same way it takes the platforms of
the engine, unless you gave it others with `WithPlatforms`; one of yours gets them with the method `ForPlatforms` of
`spec.LearnerForPlatforms`. If you use a `Core`, give them yourself, again when its rules change:
`learner.WithPlatforms(core.Rules().Platforms)`. The browser service is another program:
each request tells it the country, the language and the name of who asks, and there `browser.Learner{…}.Asked(r)` works with them.

A shop without a definition can say where it is in its recipe: `spec.Recipe` has `Country`, `Currency` and `Channel`. The ones
of its definition go first.

What an expression of yours says about days or amounts depends on the engine too: compile it with `Tools.Compile` and
`Tools.CompileBody`. The functions `mapping.Compile` and `mapping.CompileBody`, deprecated, use the default settings.

The [schema](../schemas/definition.schema.json) shows the usual categories and takes any other: `timbre check -categories` says
whether yours is there.

One thing can still be set for the whole program: the `Message` of each `spec.Err…`. An engine leaves what you write there as it is,
in every language. To say it in several, use `Messages`.
