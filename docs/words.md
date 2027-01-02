<p align="center">
  <b>🇺🇸 English</b> · <a href="words.es.md">🇨🇴 Español</a>
</p>

# Words of each language

To read the page of somebody else, the engine has to recognize some words: the box where a card number goes, the button that
pays, the search box, the column with the prices. Those words are not in the code. They are in [`spec/words`](../spec/words),
one JSON file per language.

All of them are used at once, whatever the language of the engine: an engine set to Spanish knows that `Kreditkarte` is not
to be filled. The language of the engine only decides what depends on having one: the words it tries in a shop that says
nothing of what it sells, and how `singular` takes off a plural.

There are files for Spanish, English, Portuguese, German, French and Italian, and a smaller one for Japanese. `und.json` has
the names that sites use in any language, such as `q` or `sku`. In a language without a file, a form can ask for personal
data and the engine will not know: add its words before you let an agent send forms there.

## The file

```json
{
  "language": "nl",
  "form": {
    "sensitive": ["rijbewijs", "paspoort", " bsn ", "geboortedatum", "creditcard"],
    "consent": ["akkoord", "voorwaarden"],
    "payment": ["betalen", "bestelling plaatsen"],
    "thanks": ["bedankt"],
    "problem": ["ongeldig", " fout "]
  },
  "search": {"says": ["zoek"], "names": ["zoeken"], "not": ["postcode"]},
  "paging": {"next": ["^volgende$", "volgende pagina"], "previous": [" vorige "], "more": ["meer laden", "toon meer"]},
  "shop": {"try": ["zwart", "water", "koffie", "boek"], "skip": ["winkelwagen", "klantenservice"]},
  "data": {"fields": {"title": ["naam", "omschrijving"], "price": ["prijs"]}},
  "menu": ["afdrukken", "delen"],
  "singular": {"words": {"kinderen": "kind"}, "endings": [{"end": "en", "to": "", "least": 5}]},
  "categories": {"pharmacy": ["apotheek", "medicijnen"]}
}
```

Only `language` is required. It has no country: `pt`, `zh-Hant`. A name that is not in this table is an error.

| Name | What it has |
|---|---|
| `form.sensitive` | Data that an agent never fills: identity documents, cards, passwords, health. When in doubt, add it: a field too many is left to the person, and one too few is a leak |
| `form.consent` | What only the person can accept |
| `form.payment` | What the button of a form that buys or pays says |
| `form.trap` | How a field left for robots is called |
| `form.mail` | An email address |
| `form.thanks`, `form.problem` | What a page says when it took the form, and when it did not. If it says both, it did not |
| `search.says`, `search.names`, `search.not` | What a search box says, the whole name of its input, and what a box for something else says |
| `paging.next`, `paging.previous`, `paging.more` | What goes to the next page of a list says, what goes back to the one before, and what adds more to the list. Write a word that can start something else whole, as `^weiter$` |
| `shop.try` | At least two things that many shops sell, for one that says nothing of what it has |
| `shop.skip` | Whole words of a shop that are not something it sells |
| `data.fields` | Whole names of each field, best first: `title`, `description`, `price`, `other_price`, `link`, `image`, `currency`, `available`, `brand`, `category`, `place`, `address`, `area`, `hours`, `phone`, `date` |
| `data.not_results` | Names of lists that are not what somebody looked for |
| `data.has_price`, `data.old_price` | Names of what has a price inside, and what the name of a price says when it is not the one to pay |
| `menu` | Whole lines of a page that are only its buttons |
| `singular.words`, `singular.endings` | Plurals that follow no rule, and what to change at the end of the others when they have at least `least` letters. The longest ending that fits is used |
| `categories` | Whole words that people use for each category of site |

## How a word is found

- Capitals, accents and the marks between words do not matter: write `codigo postal` or `código postal`.
- The words of `form`, `search`, `paging`, `data.not_results`, `data.has_price` and `data.old_price` are found **anywhere** in the text, also inside another word.
  A space at an end means that the word starts or ends there: `" pin "` is not in *shipping*.
- `^` at the start and `$` at the end mean that the text starts or ends there.
- A word of several parts is also found glued, as code writes it: `credit card` is in `creditCard` and `credit_card`.
- In a name with a currency or a language at the end, such as `price_eur` or `name_de`, write only `price` and `name`: any ISO
  code is understood.

## Add a language, or change one

The words of an engine are in its [settings](extending.md#settings):

```go
mine, err := spec.ParseWords(raw)                                   // your JSON
words, err := spec.NewVocabulary(append(spec.WordFiles(), mine)...) // all of them, and yours
who := spec.Settings{Country: "NL", Language: "nl", Vocabulary: words}
e, err := engine.New(engine.WithSettings(who), engine.WithLearner(browser.New("", "").With(who)))
```

- **Add words** to a language that comes with the engine: two files with the same `language` are added up.
- **Replace** a language, or take it away: leave its file out of the list that `spec.WordFiles` gives.

A vocabulary does not change once made, so several engines can share it, and each engine can have its own.
Without one, an engine uses `spec.DefaultVocabulary()`.

If your language is not here, a pull request with its file helps everybody. Write the words yourself: do not copy the list of
another project.
