<p align="center">
  <a href="open-api.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

# Un sitio con una API abierta, paso a paso

El sitio más fácil de describir es uno que ya responde JSON a cualquiera, sin una clave. Así se escribió
[el ejemplo de Kestrel Vans](../examples/definitions/kestrelvans.example.json). El sitio es inventado: vende furgonetas usadas,
y su API tiene una lista, un registro y los concesionarios.

| Dirección | Responde |
|---|---|
| `/v1/vans?make=Wren&offset=20&limit=20` | `{"meta": {…}, "vans": [{…}, …]}` |
| `/v1/vans/kv-21` | `{"meta": {…}, "van": {…, "dealer_id": "d-7"}}` |
| `/v1/dealers/d-7` | `{"name": "Kestrel North", "town": "Leeds"}` |

`meta` es `{"currency": "GBP", "distance_unit": "mi"}`, y un precio viene en peniques: `"price_minor": 1251950`.

## 1. Elige las lecturas

Una lista de vehículos y el registro de uno son las lecturas `vehicle_listings` y `vehicle_listing` del archivo de herramientas `vehicles`.
[Escribir definiciones](definitions.es.md#empleos-inmuebles-y-vehículos) dice qué recibe y qué necesita cada una. Con ambas, el sitio tiene
`search_vehicles` y `get_vehicle`. Para una lista que ningún archivo de herramientas conoce está `records`.

## 2. Lee la lista

```json
"request": { "url": "https://kestrelvans.example/v1/vans?make={escape(make)}&offset={(page - 1) * 20}&limit=20" },
"each": ["root.vans as v"]
```

- **Formato.** `json` es el que tiene una petición cuando no dice nada. Toda la respuesta es `root`, y `each` dice dónde están sus filas.
- **Páginas.** La herramienta siempre cuenta las páginas desde 1. Cada API tiene sus propias palabras: aquí `offset` es cuántas filas van antes. Para una con
  `page` y `per_page`, escribe `page={page}&per_page=20`.
- **Filtro.** `make` es lo que pidió la persona, y `escape` lo escribe como un solo tramo de la dirección. Una dirección no acepta un valor
  vacío, así que hay dos peticiones: esta, con `"when": "make != ''"`, y otra sin `make` para cuando viene vacío.
- La herramienta aplica los demás filtros, como `max_price`, a la página que llegó. Así que la API solo necesita los que tenga.

## 3. Toma las unidades y la moneda del sitio

```json
"distance": "v.mileage",
"distance_unit": "root.meta.distance_unit",
"price": "minor(v.price_minor, root.meta.currency)",
"currency": "root.meta.currency"
```

Vienen en la respuesta, así que no se adivina nada. `minor` convierte los peniques en libras, y sabe cuántos decimales tiene cada moneda. Cuando
una API solo las dice en su documentación, escríbelas tú: `"distance_unit": "'mi'"`, y el `currency` de la definición.
`"max_distance": { "unit": "mi" }` en `inputs` dice la unidad en que cuenta el sitio, y la gente sigue escribiendo en la suya.

## 4. Deja que una respuesta lleve a la siguiente

```json
"url": "=https://kestrelvans.example/vans/{key(v.id)}"
```

Cada fila de la lista da la `url` de su página. El agente se la pasa a `get_vehicle`, y el registro vuelve a sacar de ella el `id`:

```json
"request": { "url": "https://kestrelvans.example/v1/vans/{key(after(pathof(vehicle), '/vans/'))}" },
"absent": true,
"also": [{
  "as": "dealer",
  "optional": true,
  "request": { "url": "https://kestrelvans.example/v1/dealers/{key(root.van.dealer_id)}" }
}]
```

- `also` hace una petición más con un valor de la primera, y llama `dealer` a la respuesta: `"seller": "dealer.name"`.
- `key` solo deja pasar `a-z`, `0-9` y `-`, así que ningún valor puede cambiar a dónde va una petición.
- `absent` dice que una página que no existe significa que no hay tal furgoneta, y `optional` que el registro sirve aunque falte su concesionario.

## 5. Revísalo

```sh
timbre check examples/definitions/kestrelvans.example.json
```

Dice `ok`. Con la definición de un sitio que existe, `timbre try mi-sitio.json` le pregunta después al de verdad. Este es inventado, así que
[su prueba](../example_open_api_test.go) responde desde un servidor propio, y pregunta lo mismo por el motor, MCP y OpenAPI.

Antes de usar la API de alguien más, lee sus términos y cuántas peticiones permite. Si necesita una clave no es para una definición,
[que no puede llevarla](definitions.es.md#lo-que-se-rechaza).
