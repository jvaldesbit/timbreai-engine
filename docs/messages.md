<p align="center">
  <b>🇺🇸 English</b> · <a href="messages.es.md">🇨🇴 Español</a>
</p>

# What the engine says

The engine speaks to agents and to people: the descriptions of its tools, what is wrong with an input, what came of a search,
why something failed. Those sentences are not in the code. They are in [`spec/messages`](../spec/messages), one JSON file
per language: Spanish, English and Portuguese. The words that it looks for in the pages of others are another thing:
[words of each language](words.md).

An engine speaks the language of its settings, and two engines of one program can speak two:

```go
e, err := engine.New(engine.WithSettings(spec.Settings{Country: "BR", Language: "pt"}))
```

One call can ask for another, for a person who writes in it. The sites are still asked in the one of the engine:

```go
ctx = spec.WithLanguage(ctx, "es")
tools, err := e.Tools(ctx, "a.example")
res, err := e.Use(ctx, "a.example", "track_shipment", input)
```

The handlers of `mcp` and `openapi` take the language from the context of the request. They do not look at `Accept-Language`:
which header to trust is up to your program, in a handler that goes before. [`ucp`](ucp.md) does look at it, because its protocol
says so.

What has no text in the language of the call is said in the one of the engine; then in English; and then in any that has it.
`zh-Hant` also tries `zh`, and `pt-BR` tries `pt`.

What never changes with the language: the names of the tools and of their inputs, the `Code` of an error, and the names of the
days in opening hours. Programs compare them.

## Add a language

Write one file, with what you have. What it lacks comes from the languages above:

```json
{
  "language": "it",
  "messages": {
    "error.not_found": "Non trovato.",
    "input.required": "Questo campo è obbligatorio.",
    "input.between": "Tra {least} e {most}.",
    "search.results": {"one": "{n} risultato", "other": "{n} risultati"}
  },
  "toolsets": {
    "shipments": {
      "say": {"no_shipment": "Il corriere non ha una spedizione con quel numero."},
      "tools": {
        "track_shipment": {
          "title": "Traccia una spedizione",
          "text": "Dov'è un pacco, dal suo numero.",
          "job": "Traccia un pacco",
          "fields": {"number": "Numero di spedizione"},
          "help": {"number": "Di un pacco che spedisci o aspetti"}
        }
      }
    }
  }
}
```

```go
mine, err := spec.ParseMessages(raw)
all, err := spec.NewMessages(append(spec.MessageFiles(), mine)...)
e, err := engine.New(engine.WithSettings(spec.Settings{Country: "IT", Language: "it", Messages: all}))
```

Start from a copy of [`pt.json`](../spec/messages/pt.json): it has every sentence, and the texts of every tool that comes with
the engine. To change only some sentences, give a short file of a language that is already there: the last one wins,
sentence by sentence.

`NewMessages` refuses a key that the engine does not have, and a `{name}` that its sentence is not given.

### Plurals

A sentence that counts something can have one text for each plural form of its language: `zero`, `one`, `two`, `few`, `many`
and `other`, the ones of [CLDR](https://cldr.unicode.org/index/cldr-spec/plural-rules). `other` is always needed. The number
is `{n}`:

```json
{"search.results": {"one": "{n} wynik", "few": "{n} wyniki", "many": "{n} wyników", "other": "{n} wyniku"}}
```

### The keys

| Begins with | What it says |
|---|---|
| `error.` | Why something failed, by the `Code` of the error |
| `input.`, `answer.`, `form.` | What is wrong with an input, and how to write it |
| `tool.confirm` | What to ask a person before something changes |
| `search.` | What came of a search |
| `shop.`, `estimate.` | Carts, stores and deliveries |
| `mcp.`, `openapi.`, `poppy.`, `ucp.` | How each way in describes itself |
| `scan.` | What a [draft](scanning.md) guessed |
| `example.site` | The domain that is shown as an example: put yours |

## The texts of a toolset

A toolset can bring its own languages, as many as it wants and none in particular. Its own texts go before the ones of
the message files:

```json
{
  "kind": "teas",
  "language": "pl",
  "texts": {
    "pl": {"guide": "…", "say": {"many_teas": {"one": "{n} herbata", "few": "{n} herbaty", "many": "{n} herbat", "other": "{n} herbaty"}}},
    "de": {"say": {"many_teas": {"one": "{n} Tee", "other": "{n} Tees"}}}
  },
  "tools": [{
    "name": "list_teas", "title": "Herbaty", "description": "Jakie są herbaty.",
    "ways": [{"steps": [], "message": [{"say": "many_teas", "count": "len(rows)"}], "return": {}}],
    "texts": {
      "pl": {"title": "Herbaty", "text": "Jakie są.", "job": "Zobacz", "words": {"tea": "herbata"}},
      "de": {"title": "Tees", "text": "Welche es gibt.", "job": "Ansehen", "words": {"tea": "Tee"}}
    }
  }]
}
```

- `language` is the one that `title`, `description` and `input` of the tools are written in, and `guide`: `en` without it.
- `say` and `confirm` in a step, a message or a rule take the name of a sentence in `texts.{language}.say`: small letters,
  digits and `_`. Anything else is a sentence, said the same in every language. A sentence can have `{expressions}`.
- `count` is an expression that chooses the plural, and that the sentence calls `n`.
- The `texts` of a tool: `title`, `text`, `job`, `fields` and `help` are for people. An agent reads them too, unless there is
  a `description` or `inputs` written for it.
- `words` are for what the answer and `show` write: `words.tea`. Every language of the tool needs the same ones.

## In your own program

`Settings.Voice(ctx)`, or `e.Voice(ctx)`, says things in the language of a call:

```go
v := e.Voice(ctx)
v.Say(spec.Phrase{Key: "search.results", Args: spec.Args{"n": 3}})   // 3 resultados
v.Explain(err)                                                       // the same error, in that language
v.Choose([]string{"en", "es"})                                       // which of yours to show
```

An `Engine`, a `Core` and a `shop.Shop` already explain the errors they return. They are copies: compare them with
`errors.Is(err, spec.ErrNotFound)` or by their `Code`, not with `==`. What you write in the `Message` of an error of your own, or
of the `spec.Err…` of the engine, stays as you wrote it in every language.
