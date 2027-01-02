<p align="center">
  <a href="words.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

# Palabras de cada idioma

Para leer la página de otro, el motor tiene que reconocer algunas palabras: la casilla donde va el número de una tarjeta, el
botón que paga, el buscador, la columna de los precios. Esas palabras no están en el código. Están en
[`spec/words`](../spec/words), un archivo JSON por idioma.

Se usan todas a la vez, sin importar el idioma del motor: un motor en español sabe que `Kreditkarte` no se llena. El idioma
del motor solo decide lo que necesita uno: las palabras que prueba en una tienda que no dice qué vende, y cómo `singular`
quita un plural.

Hay archivos de español, inglés, portugués, alemán, francés e italiano, y uno más pequeño de japonés. `und.json` tiene los
nombres que los sitios usan en cualquier idioma, como `q` o `sku`. En un idioma sin archivo, un formulario puede pedir datos
personales sin que el motor lo sepa: agrega sus palabras antes de dejar que un agente envíe formularios allí.

## El archivo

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

Solo `language` es obligatorio. No lleva país: `pt`, `zh-Hant`. Un nombre que no esté en esta tabla es un error.

| Nombre | Qué tiene |
|---|---|
| `form.sensitive` | Datos que un agente nunca llena: documentos de identidad, tarjetas, contraseñas, salud. Si dudas, agrégalo: un campo de más se le deja a la persona, y uno de menos es una fuga |
| `form.consent` | Lo que solo la persona puede aceptar |
| `form.payment` | Lo que dice el botón de un formulario que compra o paga |
| `form.trap` | Cómo se llama un campo puesto para que lo llenen los robots |
| `form.mail` | Un correo electrónico |
| `form.thanks`, `form.problem` | Lo que dice una página cuando recibió el formulario, y cuando no. Si dice las dos cosas, no lo recibió |
| `search.says`, `search.names`, `search.not` | Lo que dice un buscador, el nombre completo de su campo, y lo que dice una casilla para otra cosa |
| `paging.next`, `paging.previous`, `paging.more` | Lo que dice el control que pasa a la página siguiente de una lista, el que vuelve a la anterior y el que agrega más a la lista. Una palabra que también puede empezar otra cosa se escribe completa, como `^weiter$` |
| `shop.try` | Al menos dos cosas que venden muchas tiendas, para una que no dice qué tiene |
| `shop.skip` | Palabras completas de una tienda que no son algo que venda |
| `data.fields` | Nombres completos de cada campo, el mejor primero: `title`, `description`, `price`, `other_price`, `link`, `image`, `currency`, `available`, `brand`, `category`, `place`, `address`, `area`, `hours`, `phone`, `date` |
| `data.not_results` | Nombres de listas que no son lo que alguien buscó |
| `data.has_price`, `data.old_price` | Nombres de lo que tiene un precio adentro, y lo que dice el nombre de un precio que no es el que se paga |
| `menu` | Líneas completas de una página que son solo sus botones |
| `singular.words`, `singular.endings` | Plurales sin regla, y qué cambiar al final de los demás cuando tienen al menos `least` letras. Se usa la terminación más larga que sirva |
| `categories` | Palabras completas que usa la gente para cada categoría de sitio |

## Cómo se encuentra una palabra

- No importan las mayúsculas, las tildes ni los signos entre palabras: escribe `codigo postal` o `código postal`.
- Las palabras de `form`, `search`, `paging`, `data.not_results`, `data.has_price` y `data.old_price` se encuentran **en cualquier parte** del texto, también
  dentro de otra palabra. Un espacio en una punta dice que la palabra empieza o termina ahí: `" pin "` no está en *shipping*.
- `^` al comienzo y `$` al final dicen que el texto empieza o termina ahí.
- Una palabra de varias partes también se encuentra pegada, como la escribe el código: `credit card` está en `creditCard` y en
  `credit_card`.
- De un nombre que termina en una moneda o un idioma, como `price_eur` o `name_de`, escribe solo `price` y `name`: se entiende
  cualquier código ISO.

## Agregar un idioma, o cambiar uno

Las palabras de un motor están en sus [ajustes](extending.es.md#ajustes):

```go
mine, err := spec.ParseWords(raw)                                   // tu JSON
words, err := spec.NewVocabulary(append(spec.WordFiles(), mine)...) // todas, y las tuyas
who := spec.Settings{Country: "NL", Language: "nl", Vocabulary: words}
e, err := engine.New(engine.WithSettings(who), engine.WithLearner(browser.New("", "").With(who)))
```

- **Agregar palabras** a un idioma que viene con el motor: dos archivos con el mismo `language` se suman.
- **Reemplazar** un idioma, o quitarlo: deja su archivo fuera de la lista que da `spec.WordFiles`.

Un vocabulario no cambia después de creado, así que varios motores pueden compartirlo, y cada motor puede tener el suyo.
Sin uno, el motor usa `spec.DefaultVocabulary()`.

Si falta tu idioma, un pull request con su archivo le sirve a todos. Escribe tú las palabras: no copies la lista de otro
proyecto.
