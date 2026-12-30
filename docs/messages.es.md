<p align="center">
  <a href="messages.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

# Lo que dice el motor

El motor les habla a los agentes y a las personas: describe sus herramientas, explica qué está mal en un dato, qué salió de una
búsqueda, por qué algo falló. Esas frases no están en el código. Están en [`spec/messages`](../spec/messages), en un archivo
JSON por idioma: español, inglés y portugués. Las palabras que busca en las páginas de otros son otra cosa:
[palabras de cada idioma](words.es.md).

Un motor habla el idioma de sus ajustes, y dos motores de un mismo programa pueden hablar dos:

```go
e, err := engine.New(engine.WithSettings(spec.Settings{Country: "BR", Language: "pt"}))
```

Una llamada puede pedir otro, para una persona que escribe en él. A los sitios se les sigue preguntando en el del motor:

```go
ctx = spec.WithLanguage(ctx, "es")
tools, err := e.Tools(ctx, "a.example")
res, err := e.Use(ctx, "a.example", "track_shipment", input)
```

`mcp` y `openapi` toman el idioma del contexto de la petición. No miran `Accept-Language`: en qué encabezado confiar lo decide tu
programa, en un handler que vaya antes. [`ucp`](ucp.es.md) sí lo mira, porque su protocolo lo dice.

Lo que no tiene texto en el idioma de la llamada se dice en el del motor; si no, en inglés; y si no, en cualquiera que lo tenga.
`zh-Hant` también prueba `zh`, y `pt-BR` prueba `pt`.

Lo que nunca cambia con el idioma: los nombres de las herramientas y de sus datos, el `Code` de un error y los nombres de los días
en los horarios. Los programas los comparan.

## Agregar un idioma

Escribe un archivo con lo que tengas. Lo que le falte sale de los idiomas de arriba:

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

Parte de una copia de [`pt.json`](../spec/messages/pt.json): tiene todas las frases, y los textos de todas las herramientas que trae
el motor. Para cambiar solo algunas frases, da un archivo corto de un idioma que ya está: gana el último, frase por
frase.

`NewMessages` rechaza una clave que el motor no tiene, y un `{nombre}` que su frase no recibe.

### Plurales

Una frase que cuenta algo puede tener un texto por cada forma del plural de su idioma: `zero`, `one`, `two`, `few`, `many` y
`other`, las de [CLDR](https://cldr.unicode.org/index/cldr-spec/plural-rules). `other` siempre hace falta. El número es `{n}`:

```json
{"search.results": {"one": "{n} wynik", "few": "{n} wyniki", "many": "{n} wyników", "other": "{n} wyniku"}}
```

### Las claves

| Empieza por | Qué dice |
|---|---|
| `error.` | Por qué algo falló, según el `Code` del error |
| `input.`, `answer.`, `form.` | Qué está mal en un dato, y cómo escribirlo |
| `tool.confirm` | Qué preguntarle a una persona antes de que algo cambie |
| `search.` | Qué salió de una búsqueda |
| `shop.`, `estimate.` | Carritos, tiendas y entregas |
| `mcp.`, `openapi.`, `poppy.`, `ucp.` | Cómo se describe cada entrada |
| `scan.` | Lo que supuso un [borrador](scanning.es.md) |
| `example.site` | El dominio que se muestra de ejemplo: pon el tuyo |

## Los textos de un archivo de herramientas

Un archivo de herramientas puede traer sus propios idiomas, los que quiera y ninguno en particular. Sus textos van antes que los de los
archivos de mensajes:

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

- `language` es el idioma en que están escritos `title`, `description` e `input` de las herramientas, y `guide`: `en` si falta.
- `say` y `confirm`, en un paso, un mensaje o una regla, reciben el nombre de una frase de `texts.{idioma}.say`: letras
  minúsculas, dígitos y `_`. Cualquier otra cosa es una frase, que se dice igual en todos los idiomas. Una frase puede tener
  `{expresiones}`.
- `count` es una expresión que elige el plural, y que la frase llama `n`.
- Los `texts` de una herramienta: `title`, `text`, `job`, `fields` y `help` son para la gente. Un agente también los lee, salvo que
  haya un `description` o unos `inputs` escritos para él.
- `words` son para lo que escriben la respuesta y `show`: `words.tea`. Todos los idiomas de la herramienta necesitan las mismas.

## En tu propio programa

`Settings.Voice(ctx)`, o `e.Voice(ctx)`, dice cosas en el idioma de una llamada:

```go
v := e.Voice(ctx)
v.Say(spec.Phrase{Key: "search.results", Args: spec.Args{"n": 3}})   // 3 resultados
v.Explain(err)                                                       // el mismo error, en ese idioma
v.Choose([]string{"en", "es"})                                       // cuál de los tuyos mostrar
```

`Engine`, `Core` y `shop.Shop` ya explican los errores que devuelven. Son copias: compáralos con
`errors.Is(err, spec.ErrNotFound)` o por su `Code`, no con `==`. Lo que escribas en el `Message` de un error tuyo, o de los
`spec.Err…` del motor, se queda como lo escribiste en todos los idiomas.
