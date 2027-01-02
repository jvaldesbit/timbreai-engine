<p align="center">
  <a href="definitions.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

# Escribir definiciones

Una **definición** es todo lo que el motor sabe de un sitio, como dato. El motor la interpreta y nunca ejecuta nada
escrito en ella.

Tres piezas trabajan juntas:

| Pieza | Dónde | Qué dice |
|---|---|---|
| **Herramientas** | [`spec/toolsets/{tipo}.json`](../spec/toolsets) | Qué piden, qué pasos siguen, qué devuelven y qué lecturas necesitan |
| **Definición** | la tuya, una por sitio | Cómo se lee ese sitio: direcciones, y qué campo suyo es cada dato |
| **Motor** | `mapping` | Los pasos y las funciones |

Un sitio solo ofrece las herramientas cuyas lecturas sabe responder: si define `seats`, recibe `get_free_seats`.

## Campos

| Campo | Qué es |
|---|---|
| `site`, `name`, `category` | Dominio sin `www`, nombre y una de las categorías del motor, que son las de `spec.CatalogCategories` y las que solo tiene su país, salvo que sus [ajustes](extending.es.md#ajustes) digan otras. Obligatorios |
| `address`, `also` | Host que abre, si no es el dominio solo; otros dominios que la gente escribe para este sitio |
| `country`, `currency` | El país cuya forma de escribir números sigue el sitio (`US`) y la moneda de sus precios (`USD`). Si faltan, los del motor; si solo está `country`, la moneda de ese país |
| `channel` | El canal de ventas donde se compra, en una tienda que tiene varios. En VTEX es `1` si falta, y va en el carrito |
| `serves` | Las ciudades donde el sitio tiene sus sedes o lleva sus cosas, con las claves del motor: `["bogota", "cali"]`. `["everywhere"]` para todo su país. Si falta, nadie lo sabe |
| `inputs` | Lo que pueden ser los datos de sus herramientas en este sitio. Mira [Datos de entrada](#datos-de-entrada) |
| `hidden` | `true` lo saca de las listas sin borrarlo |
| `example` | Una búsqueda que sí da resultados. Obligatoria en una tienda sin lecturas. Con `reads` o `procedures`, dice que el sitio es además una tienda cuya búsqueda se aprende: mira [Una tienda con lecturas propias](#una-tienda-con-lecturas-propias). En cualquier otro sitio que los tenga, no va |
| `sells`, `general` | Palabras de lo que vende; `true` si vende de todo |
| `color`, `logo` | `#dc0000`; la ruta de su ícono |
| `home` | Dirección `https` del sitio. Va con `procedures` o con `reads` |
| `procedures` | Trámites en páginas oficiales: `name`, `summary`, `url`, y si hace falta `source` (página que se lee en su lugar) y `booking` (dónde se pide la cita) |
| `note`, `prices`, `near` | Lo que un agente debe saber; una página con precios en imagen; si los horarios llevan la dirección del lugar |
| `reads` | El mapeo: cómo responde este sitio cada lectura que piden las herramientas |
| `tries` | Con qué datos se prueba cada herramienta, si los que trae la herramienta no sirven aquí. Acepta `{expresión}` con `today` |

**Una tienda** solo necesita `site`, `name`, `category` y `example`. **Una entidad pública** necesita `home` y
`procedures`, que es la forma corta de escribir las lecturas `procedures`, `procedure_page` y `bookings`.

### Una tienda con lecturas propias

Una tienda en una [plataforma](#una-plataforma) que el motor lee no necesita `reads`. Escribe solo lo que la plataforma no da, como sus
sedes, y deja `example`:

```json
{
  "site": "shop.example",
  "name": "Shop",
  "category": "home",
  "example": "lamp",
  "home": "https://shop.example/",
  "reads": {
    "places": [{
      "request": { "url": "https://shop.example/branches.json" },
      "each": ["root.branches as b"],
      "fields": { "name": "b.name", "address": "b.street" }
    }]
  }
}
```

Tiene las herramientas de la tienda y `find_offices`.

- **La definición va primero, lectura por lectura.** Cuando las dos dan la misma lectura, como `product`, la de la definición reemplaza la
  lectura completa de la plataforma: no se mezclan sus consultas ni sus campos. Las lecturas que no nombra son las de la plataforma.
- Con `found`, la definición dice también cómo busca el sitio, y para eso no se usa lo aprendido.
- Los carritos, las sedes de `find_stores` y los envíos son de la plataforma. En Shopify y VTEX un carrito se llena con lo que lee
  `get_product`, así que un `product` tuyo necesita los ids de las variantes de la tienda, y en VTEX el `seller` de cada una.
- **Necesita un aprendiz**, como cualquier tienda sin lecturas: mira [Tiendas sin definición](extending.es.md#tiendas-sin-definición).
  `timbre serve` solo tiene uno con `-shops`. Sin aprendiz, o mientras la tienda no se pueda aprender, el sitio tiene solo las herramientas de su definición.
- Sin `example`, nadie aprende el sitio, y tiene solo las herramientas de sus lecturas.
- `timbre check` y `timbre try` miran solo las lecturas de la definición: deben alcanzar para una herramienta, y `inputs` y `tries` son para las suyas.

## Lecturas (`reads`)

Cada lectura tiene de 1 a 4 consultas; sus filas se suman. Qué campos tiene una lectura, y cuáles son obligatorios,
lo fija su archivo de herramientas.

| Clave | Qué hace |
|---|---|
| `when` | La consulta solo se hace si se cumple |
| `request` | `url` y, si es POST, `body`. La respuesta se llama `root`. Sin ella, las filas salen de lo que la herramienta recibió, como el enlace de una página de rastreo |
| `request.format` | `json` si no se dice; `script`, `state` y `next` sacan los datos incrustados en la página, y `key` dice cuáles; `jsonld` y `microdata` sacan lo que la página describe con schema.org; `tables` saca sus tablas; `html` con `marks` toma lo que escoge cada selector CSS; `lines` toma el texto de la página, línea por línea |
| `request.max_mib` | Para una página que puede pasar de 2 MiB, que es lo que el motor lee de cualquier respuesta: cuántos, de 3 a 8. Solo con un `format` que lea una página; una respuesta con datos se queda en 2 MiB. Leer una página ocupa en memoria unas once veces lo que pesa, así que decláralo solo donde haga falta |
| `request.header` | En una consulta de `also` con `body`: un encabezado cuyo valor publica el sitio, para cualquier visitante, en una página de la misma lectura. Ver [Un encabezado que da la página](#un-encabezado-que-da-la-página) |
| `request.watch` | Para páginas que solo muestran sus datos en un navegador: se abre como cualquier visitante y se escuchan sus consultas. Necesita `engine.WithWatcher` |
| `absent` | `true` si una página que no existe significa «no hay», como una ruta que la transportadora no cubre |
| `fallback` | `true` para otra forma de llegar a las filas de la lectura anterior: solo se consulta si esa falla o a sus filas les falta lo necesario. No tener filas es una respuesta. A un sitio que responde 429 no se le vuelve a preguntar |
| `also` | Hasta 3 consultas más, cada una con nombre (`as`); `optional` si puede fallar |
| `let` | Valores con nombre que se calculan una vez |
| `each` | Las listas que se abren, de afuera hacia adentro: `root.data as t`, `t.items as x`. `x_at` es la posición |
| `where` | Condiciones que debe cumplir una fila |
| `detail` | Una consulta más por fila, hasta 40 |
| `fields` | Campo → expresión |

### Datos dentro de una página

| `format` | `key` | `root` |
|---|---|---|
| `script` | El `id` del `<script>`, o un atributo suyo cuando no tiene id: `script[data-list]` | Su JSON |
| `state` | La variable que llena un script: `__STATE__` para `window.__STATE__ = {…}`, `App.data` para `App.data = {…}` | Su JSON. Solo JSON puro, o `JSON.parse("…")` |
| `next` | El nombre de una lista de lo que envía una página de Next.js | Esa lista |
| `jsonld` | | Cada cosa que la página describe, una por una, también las que están dentro de un grafo o una lista. `x['@type']` siempre es una lista de nombres cortos: `'Event' in x['@type']` |
| `microdata` | | Lo mismo, a partir de `itemscope` e `itemprop` |
| `tables` | | Cada tabla: `title`, `columns` y `rows`. Una fila tiene `of` (sus celdas por columna: `y.of['Ciudad']`), `cells` y `links`, por posición |

[`timbre scan`](scanning.es.md) dice cuáles de estos tiene una página.

### Un encabezado que da la página

La API pública de algunas vitrinas pide un identificador de la tienda, que sus páginas pueden traer escrito. Una consulta puede llevarlo sin
que el archivo lo conozca:

```json
"request": { "url": "https://shop.example/product/{product}", "format": "html", "marks": ["name = h1"] },
"also": [{
  "as": "api",
  "optional": true,
  "request": {
    "url": "https://shop.example/store-api/product",
    "header": { "name": "sw-access-key", "from": "root", "like": "SWSC[A-Z0-9_-]{22}" },
    "body": { "limit": 100 }
  }
}]
```

- **Solo un valor que el sitio publica para todo visitante.** Una llave que le dieron a una persona, en un correo, un panel o una cuenta, no es para esto,
  y no hay dónde escribirla.
- **`name`** es uno de una lista cerrada, `spec.PageHeader`, que hoy solo tiene `sw-access-key`. `Authorization`, `Cookie`, `Host`, los de un
  proxy y los de una sesión nunca están en ella. Para agregar uno, muestra dónde dice su sistema que identifica al sitio y que no es un secreto.
- **`from`** es la página que lo trae: `root`, o una anterior de `also`. Es una página simple con un `format` que lee páginas: no datos, ni una con
  `body` o `watch`. Ninguna expresión calcula el valor, así que no puede salir de lo que escribió la persona ni de un ajuste.
- **`like`** es una expresión regular para el valor completo, que empieza con 3 letras fijas o más. El valor tiene de 8 a 200 letras, números, `-` y `_`.
- **Sin un único valor, la consulta no se hace**: cuando la página no trae ninguno, cuando trae dos distintos o cuando lo escribió la persona. Cuenta entonces como
  una consulta que falló: con `optional` las filas salen de la página, y sin él, del `fallback`.
- **Va al servidor de esa página y a ningún otro.** Las dos direcciones deben tener el mismo, y no se sigue una redirección.
- Las expresiones no reciben el valor con ningún nombre, un campo que lo tenga queda fuera de la respuesta, y ningún error ni registro lo trae. Lo que responde la API se guarda aparte para cada valor.

### Cuando la página no dice si hay

`available`, de un producto de una lista o de cada una de las `variants`, es `true`, `false` o `nil`. Déjalo en `nil` cuando la página no lo
dice: `x.stock == nil ? nil : x.stock > 0`. Entonces las herramientas responden `null` y avisan que no se sabe, y un carrito solo lo toma cuando no hay nada más disponible.

### Existencias por sede y farmacias de turno

Dos lecturas del archivo de herramientas `pharmacy`. [Un ejemplo](../examples/definitions/boticadelpuerto.example.json) tiene ambas.

| Lectura | Recibe | Necesita | Su herramienta |
|---|---|---|---|
| `branch_stock` | `product` (su dirección), `variant` (un id de `get_product`, o vacío) y `city` | `branch` | `check_branch_stock`, para cualquier tienda con sedes |
| `duty_shifts` | `city` y `day` | `name` y `day` | `find_pharmacies_on_duty` |

- **`city`** es el nombre como lo escribió la persona, o la ciudad habitual del sitio: un texto, sin `.value` ni `.label`. En ambas, una fila sin
  `city` se toma como de la ciudad pedida, así que escríbela cuando el sitio responde con varias.
- **`branch_stock`** dice quién tiene el producto en `available` (`true` o `false`) o en `units`. Una sede sin ninguno de los dos sale como no
  confirmada, y cuando ninguna los tiene la herramienta falla.
- **`day`** de un turno es el día en que empieza, como `2026-12-31`. La herramienta lee el día pedido y el anterior, y deja fuera las filas de
  cualquier otro, así que sirve una lista de todo el mes. Cuando el sitio responde por un solo día, escribe `"day": "day"`.
- **`opens` y `closes`** son horas como las escribe la gente. Un `closes` anterior a `opens` es del día siguiente, la misma hora en los dos son
  24 horas, y `24:00` es medianoche. Sin alguno de ellos, la farmacia sale de turno ese día, sin decir que está abierta.

### Precios por tienda y horarios de entrega

Dos lecturas del archivo de herramientas `grocery`, para supermercados y para cualquier otra tienda cuyos precios o entregas cambian por tienda o
zona. [Un ejemplo](../examples/definitions/mercadoarrayan.example.json) tiene ambas, en una tienda de una plataforma. Para saber qué tiendas de una
ciudad tienen un producto, escribe [`branch_stock`](#existencias-por-sede-y-farmacias-de-turno).

| Lectura | Recibe | Necesita | Su herramienta |
|---|---|---|---|
| `store_prices` | `product` (su dirección), `variant` (un id de `get_product`, o vacío), `store` y `area` | ningún campo fijo, pero sí un precio, `available` o `units` en alguna fila | `check_store_price` |
| `delivery_windows` | `area`, `store`, `way` (`delivery`, `pickup` o vacío para las dos) y `day` | `way`, y uno de `day`, `days` y `from` | `get_delivery_windows` |

- **`store`** es el `id` que la lectura `places` da a la tienda que nombró la persona, o su nombre ahí cuando no tiene `id`. Sin `places`, es lo que
  escribió la persona. Está vacío cuando solo dio una zona.
- **`area`** es un código postal, un barrio o una ciudad, como lo escribió la persona: un texto, sin `.value` ni `.label`. Sin ella y sin tienda, es la
  ciudad habitual del sitio. Está vacía cuando solo dio una tienda. A nadie se le pide la dirección completa.
- **Una fila sin `store`, `store_id` ni `area`** se toma como de la pedida. Cuando el sitio responde con varias, escríbelos: la herramienta deja fuera
  las demás. Cuando su petición ya recibe la zona, no pongas `area` en la fila, o un código postal no coincidiría con un nombre.
- **`price`**, `list_price`, `cost` y `minimum` (el pedido mínimo) son números, como `amount(x.price)`, en `currency` o en la moneda del sitio. `per` es
  a qué corresponde el precio, cuando no es una unidad: `kg`.
- **`cost`** es `0` solo cuando el sitio dice que es gratis. Sin él, la herramienta avisa que el sitio no lo da.
- **`day`** es la fecha de un horario, como `2026-12-31`. La lectura recibe el día pedido, o el de hoy; las filas de cualquier otro día, o ya pasadas, quedan
  fuera. Para un horario que es igual cada semana, escribe `days` en su lugar, como lo dice el sitio: `Lunes a viernes`.
- **`available`** es `false` en un horario lleno, o en un producto que no se puede comprar en esa tienda.
### Eventos y boletas

Tres lecturas del archivo de herramientas `events`. [Un ejemplo](../examples/definitions/entradasdelsur.example.json) las tiene todas.

| Lectura | Recibe | Necesita | Su herramienta |
|---|---|---|---|
| `event_dates` | `city`, `from`, `until` y `query` | `name` y `day` | `search_events` |
| `event` | `event` (su dirección) | `name` | `get_event` |
| `event_tickets` | `event`, el `id` y el `date_id` de la fila de `event`, `day` y `clock` | `name` | las localidades y los precios de `get_event`. Sin ella, la herramienta dice que el sitio no los publica |

- **¿`cinema` o `events`?** Una película en cartelera es `cinema`, aunque el sitio venda boletas para todo. Lo que tiene fechas propias en
  un lugar es `events`: un concierto, una obra, un partido, una charla. Un sitio con ambos escribe las lecturas de los dos, y deja las
  películas fuera de `event_dates` con `where`.
- **Una fila es una fecha.** En `event_dates` y en `event`, un evento que se presenta tres veces son tres filas con el mismo `name`, `url`, `venue`
  y `city`, y las herramientas las juntan. Algo abierto durante semanas es una fila con `day` y `last_day`.
- **`day` y `clock`** son los del lugar del evento: de `2026-12-31T20:00:00-05:00` toma `before(x, 'T')` y `cut(after(x, 'T'), 5)`. `day()` y
  `hour()` darían los del motor. En `event`, una fila sin `day` todavía no tiene fecha.
- **`city` y `query` pueden venir vacías**, y una dirección no acepta un valor vacío: escribe una petición con `"when": "query != ''"` y otra con
  `"when": "query == ''"`. La herramienta vuelve a mirar los días, la ciudad y las palabras, así que también sirve una lista de todo. Busca
  las palabras en `name`, `kind`, `venue`, `area` y `about`, donde pones quién se presenta. Una fila sin `city` se toma como de la ciudad pedida.
- **Precios.** `price_from` y `price_to` son por una boleta. En `event_tickets`, `price` va sin cargos, `fee` es lo que se le suma y `total` es
  ambos; con los dos primeros, la herramienta los suma. Lo que el sitio dice de sus cargos con palabras va en `fees`. Un precio de 0 es no
  tener precio: cuando es gratis, escribe `free_entry`.
- **`sold_out`** es `true` o `false`, y nada cuando el sitio no lo dice. En `event_tickets`, `left` es cuántas quedan.

### Citas de salud

Tres lecturas del archivo de herramientas `health`, para clínicas, laboratorios, odontólogos y directorios de profesionales.
[Un ejemplo](../examples/definitions/clinicadelceibo.example.json) las tiene todas.

| Lectura | Recibe | Necesita | Su herramienta |
|---|---|---|---|
| `care_options` | `specialty`, `city` y `query` | `name` | `search_health_services` |
| `care_service` | `service` (su dirección) | `name` | `get_health_service` |
| `care_slots` | `service`, el `id` y el `venue_id` de la fila de `care_service`, `from` y `until` | `day` | `get_appointment_slots` |

- **Solo lo que ve cualquier visitante, y nada de un paciente.** Ninguna lectura recibe un nombre, un documento, síntomas ni un número de seguro, y ningún
  campo es para eso. Cuando un sitio pide algo así antes de mostrar sus horas libres, no escribas `care_slots`: las herramientas lo dicen y dan el enlace para pedir la cita.
- **Una fila es una sede.** En `care_options` y en `care_service`, un profesional que atiende en dos sedes son dos filas con el mismo `name`, `kind` y
  `url`, cada una con su `venue`, `price` y `plans`, y las herramientas las juntan.
- **`specialty`, `city` y `query` pueden venir vacías**, y una dirección no acepta un valor vacío: escribe una petición con `"when": "specialty != ''"` y otra con
  `"when": "specialty == ''"`. La herramienta vuelve a mirar las tres, así que también sirve una lista de todo. Busca `specialty` en `name`, `kind`,
  `about` y `specialties`, y `query` también en `venue`, `area` y `languages`. Cuando el sitio ya filtra por especialidad y sus filas no la
  dicen, escribe `"specialties": "specialty"`. Una fila sin `city` se toma como de la ciudad pedida.
- **`in_person` y `video`** son `true` o `false`, y nada cuando el sitio no lo dice. `specialties`, `languages`, `plans`, `preparation` y
  `documents` son un texto o una lista de textos, como los escribe el sitio. `plans` son las aseguradoras o planes que acepta, y `documents` los que hay que llevar.
- **`price`** es un número, como `amount(x.price)`, en la moneda del sitio, y `price_note` lo que el sitio dice de él. Un precio de 0 es no tener
  precio: cuando es gratis, escribe `free_of_charge`.
- **`venue_id`** es solo para un sitio que muestra sus horas libres sede por sede: con más de una, la herramienta pregunta la sede. Sin él, una petición
  trae las de todas las sedes, y cada fila dice su `venue`.
- **`day` y `clock`** de una hora libre son los de la sede: de `2026-12-31T08:30:00-05:00` toma `before(x, 'T')` y `cut(after(x, 'T'), 5)`. Una fila
  con `free` en `false`, o con 0 en `left`, está tomada y no sale. Una fila sin `clock` es un día con cupo.
- **`booking_url`** es donde la persona pide la cita. Sin él, es la `url` de la fila.

### Planes móviles y chips (SIM)

Dos lecturas del archivo de herramientas `mobile`. [Un ejemplo](../examples/definitions/ondaclara.example.json) tiene ambas.

| Lectura | Recibe | Necesita | Su herramienta |
|---|---|---|---|
| `plans` | `kind`, `destination`, `data_gb`, `max_price` y `days` | `name` | `list_mobile_plans` |
| `plan` | `plan`: el `id` que dio la lista, o la `url` cuando no dio `id` | `name` | `get_mobile_plan` |

- **¿`mobile` o `shop`?** Lo que se paga por una línea o por datos es `mobile`: un plan, un paquete, una eSIM, un chip con sus datos. Los teléfonos, relojes y
  otros productos siguen en `shop`, también cuando se venden con un plan. Un operador que vende ambos tiene los dos: mira
  [Una tienda con lecturas propias](#una-tienda-con-lecturas-propias).
- **`kind`** es `postpaid`, `prepaid` o `travel`, y `esim` es `true` o `false` en cualquiera de ellos. Quien pide `esim` recibe todas las filas con
  `esim: true`. Una fila sin `kind` sale en la lista, y queda fuera cuando se pide uno.
- **Lo que recibe puede venir vacío**: un texto es entonces `''` y un número `0`. Una dirección no acepta un valor vacío, así que escribe una petición con
  `"when": "destination != ''"` y otra sin él. La herramienta vuelve a filtrar, así que también sirve una lista de todo.
- **Datos.** `data` es lo que dice el sitio, y `data_gb` el número para comparar, en gigabytes, por todo el cobro o la vigencia: de 500 MB, `0.5`.
  `unlimited_data` es `true` solo cuando el sitio lo dice, y `after_data` lo que pasa cuando se acaban los datos, o su velocidad completa.
- **Precio.** `price` es lo que se paga cada vez, en `currency` o en la moneda del sitio, y `charged` cada cuánto: `once`, `daily`, `weekly`, `monthly`,
  `yearly`, o las palabras del sitio. Solo se entienden los cinco primeros: los cuatro últimos se renuevan, así que el plan dura cualquier cantidad de días. `regular_price` y `price_note` cuentan una promoción. Un precio de 0 es no tener precio: cuando es gratis, escribe
  `"free": "true"`. Un precio en otra moneda nunca se compara con el máximo.
- **`valid_days`** es cuánto dura un paquete, y `contract_months` la permanencia: `0` solo cuando el sitio dice que no hay. `contract` es lo mismo en palabras.
- **`destinations`** es una lista con un nombre por lugar, como los escribe el sitio. Un plan de viaje sin ella nunca responde por un lugar. Cuando la
  petición ya lleva el lugar y la fila no lo nombra, escribe `"destinations": "destination"`.
- **Deja fuera lo que el sitio no dice.** Las herramientas lo cuentan como desconocido, y un plan al que le falta lo que se pidió sale aparte, por su nombre.
- **`conditions`**, una lista, y `fine_print` y `terms_url` son de `plan`. `buy_url` y `port_url`, para traer un número, son direcciones del sitio o una fija; sin
  `buy_url` es la `url`.

### Bancos y seguros

Tres lecturas del archivo de herramientas `finance`, para bancos, prestamistas, fintechs y aseguradoras. [Un ejemplo](../examples/definitions/bancocaracola.example.json) las tiene todas.

| Lectura | Recibe | Necesita | Su herramienta |
|---|---|---|---|
| `finance_products` | `kind` y `query` | `name` | `list_financial_products` |
| `finance_product` | `product` (su dirección) | `name` | `get_financial_product` |
| `loan_examples` | `product`, `amount` y `months` | `payment` | `get_loan_example` |

- **Solo lo que se publica para cualquier visitante, sin consejos y sin nada de una persona.** Ninguna lectura recibe un ingreso, un documento, una edad, una condición de
  salud, un puntaje ni un número de cuenta. Cuando una página o un simulador pide algo así, déjalo fuera, y nunca lo llenes con un valor inventado.
- **Una fila es un producto.** `kind` es `account` (cuenta), `card` (tarjeta), `loan` (préstamo, también hipotecas), `deposit` (depósito, también ahorro) o `insurance` (seguro), y `type` como lo llama
  el sitio. Una fila sin `kind` sale en la lista, y va aparte, por su nombre, cuando se pide uno.
- **Lo que recibe puede venir vacío**: un texto es entonces `''` y un número `0`. Una dirección no acepta un valor vacío, así que escribe una petición con `"when": "kind != ''"` y
  otra con `"when": "kind == ''"`. La herramienta vuelve a filtrar, así que también sirve una lista de todo. Busca `query` en `name`, `type`, `about` y `coverage`.
- **`rates`** es una lista, como `map(p.rates, {{percent: amount(before(.value, '%')), kind: 'effective', per: 'year', text: .value}})`. Cada una tiene lo que el sitio dice de:
  `percent`, y `percent_to` cuando es un rango; `kind`, que es `nominal`, `effective` (efectiva) o `apr` (el costo anual con sus cargos), o las palabras del sitio; `type`, `fixed` (fija) o
  `variable`; `per`, `year`, `month` o `day`; `for`, como su plazo o su monto; `text`, como la escribe el sitio; `date`, la fecha para la que se informa; y `until`. Escribe las dos fechas como `2026-12-31`.
  Sin su `date`, una tasa toma el `stated_on` de la fila. No conviertas una tasa, ni adivines su clase o su periodo: la herramienta cuenta que no se dicen, y que
  las tasas de clases distintas no se pueden comparar.
- **`fees`** también es una lista, cada uno con `name`, `amount` o `percent`, `currency` cuando es otra, `charged` (`once`, `weekly`, `monthly`, `yearly`, `per_use`, o las palabras del sitio)
  y `note`. El precio que publica una aseguradora va aquí, con su nombre.
- **Un 0 es no tener el dato**, en tasas, cargos y montos. Cuando el sitio dice que no hay cargo, escribe `free: true`, y para una tasa sin intereses `no_interest: true`.
- **`min_amount` y `max_amount`** son números, en `currency` o en la moneda del sitio. `terms`, `requirements`, `documents`, `coverage`, `exclusions` y `conditions` son un texto o una
  lista de textos, como los escribe el sitio, y `deductible` es un texto.
- **`url` y `apply_url`.** `url` es la fuente, y la única forma de pedir un producto: no puede tener 10 dígitos seguidos, que pueden ser el número de una persona. `apply_url` es donde la
  persona lo solicita o lo cotiza; sin él, es la `url`. En `finance_product`, una fila con la `url` de otro producto no se toma.
- **`loan_examples`** es solo lo que muestra el sitio: el ejemplo que publica (`"source": "'published'"`), o la respuesta de su simulador público (`'simulator'`). Nunca calcules `payment` ni `total` en
  una expresión. Cada fila dice su propio `amount`, `months`, `charged`, `total`, `rates` e `includes`, lo que lleva la cuota. Un simulador necesita los dos números, así que pregúntale con
  `"when": "amount > 0 && months > 0"`, y da sus límites en [`inputs`](#datos-de-entrada).
- `description`, `conditions`, `fine_print` y `terms_url` son de `finance_product`.

### Empleos, inmuebles y vehículos

Tres archivos de herramientas para los sitios que anuncian cosas publicadas por muchos: `jobs`, `homes` y `vehicles`. Ejemplos: [un sitio de empleo](../examples/definitions/empleosdelaribera.example.json),
[inmuebles](../examples/definitions/harborhomes.example.json) y [vehículos](../examples/definitions/carrosdoplanalto.example.json).

| Lectura | Recibe | Necesita | Su herramienta |
|---|---|---|---|
| `job_offers` | `query`, `place`, `mode`, `contract`, `min_salary`, `salary_period`, `posted_since`, `sort`, `page` | `title` y `url` | `search_jobs` |
| `job_offer` | `job` (su dirección) | `title` y `url` | `get_job` |
| `home_listings` | `deal`, `kind`, `place`, `query`, `min_price`, `max_price`, `price_period`, `min_area`, `max_area`, `min_rooms`, `min_bedrooms`, `min_bathrooms`, `seller_kind`, `posted_since`, `sort`, `page` | `title` y `url` | `search_homes` |
| `home_listing` | `home` (su dirección) | `title` y `url` | `get_home` |
| `vehicle_listings` | `make`, `model`, `kind`, `place`, `query`, `condition`, `min_year`, `max_year`, `min_price`, `max_price`, `max_distance`, `fuel`, `gearbox`, `seller_kind`, `posted_since`, `sort`, `page` | `title` y `url` | `search_vehicles` |
| `vehicle_listing` | `vehicle` (su dirección) | `title` y `url` | `get_vehicle` |

- **¿Estos, `shop` o `records`?** Publican muchas personas o empresas, y la persona se postula o contacta: uno de estos. Un solo vendedor ofrece lo suyo
  con un precio, y quizá un carrito: `shop`, también para un concesionario. Filas que no son nada de esto, como un registro o una tabla de tarifas: `records`. Las noches en un
  alojamiento son `hotels`.
- **No se nombra a nadie ni se llega a ninguna persona.** No hay campo para un teléfono, un correo, el nombre de un contacto ni una placa: una definición que traiga uno se rechaza. Escribe `seller`
  como lo da el sitio, y `seller_kind`: el nombre solo se responde si es `agency`, `developer` o `dealer`, y si no, también se quita de los textos. En un empleo,
  `company` es quien contrata; escribe `"private_employer": "true"` cuando es una persona. Los teléfonos, correos y enlaces dentro de cualquier texto se quitan, y la respuesta lo dice.
  Un nombre que solo está dentro de un texto no se puede reconocer: si el sitio lo tiene aparte, escríbelo en `seller`; si no, piensa en dejar `description` por fuera.
- **Lo que recibe puede venir vacío**: un texto es entonces `''` y un número `0`. Una dirección no acepta un valor vacío: escribe `{either(escape(place), 'all')}`, o una petición con
  `"when": "place != ''"` y otra con `"when": "place == ''"`. `posted_since` es una fecha, como `2026-12-31`.
- **La herramienta filtra y ordena otra vez** la página que dio el sitio. Lo que no dice algo de lo pedido viene aparte, en `may_fit`, con lo que falta. Busca `query`
  en el título, en lo que dicen otros campos cortos, y en `about` y `words`, que no se muestran: cuando el sitio ya busca, escribe `"words": "query"`, o sus resultados quedarían por fuera.
- **`page`** empieza en 1. Cuando el sitio da todo de una vez, dilo en [`inputs`](#datos-de-entrada): `"page": { "most": 1 }`.
- **Las unidades son las del sitio.** `area_unit` y `land_area_unit` son `m2`, `ft2`, `ha` o `acre`, y `distance_unit` es `km` o `mi`: escríbelas en cada fila. La respuesta muestra cada
  cifra como está, con su unidad; para compararla con lo pedido, la herramienta convierte, y lo dice. Cuando el sitio no cuenta en `m2` o `km`, dilo también en `inputs`: `"min_area": { "unit": "ft2" }`.
- **Los montos** son números, como `amount(x.price)`, en `currency` o en la moneda del sitio. Un 0 no es un precio; cuando se da a quien pregunta, escribe `"price_on_request": "true"`. `salary_period` y
  `price_period` son `hour`, `day`, `week`, `month` o `year`. Un salario de otro período, o un monto en otra moneda, nunca se compara; un arriendo, solo cuando se pide con `price_period`.
- **Valores con nombre fijo.** `mode`: `remote`, `hybrid` u `on_site`. `deal`: `sale` o `rent`. `seller_kind`: `private`, `agency` o `developer` en un inmueble, `private` o `dealer` en un vehículo. `condition`:
  `new` o `used`. `gearbox`: `manual` o `automatic`. Cualquier otra cosa es desconocida. `kind`, `contract` y `fuel` son las palabras del sitio: da su lista en `options`.
- **`posted`** y `closes` son fechas, como `2026-12-31`. `available` en `false` deja un anuncio por fuera de la búsqueda.
- **`apply_url`** de un empleo y **`contact_url`** de los otros son direcciones del sitio. Sin ellas, es `url`.

## Datos de entrada

Un archivo de herramientas sirve a los sitios de todos los países, así que no sabe a qué ciudades va una transportadora, cuánto
puede pesar un paquete ni qué busca la gente allá. Lo dice la definición, por herramienta y por dato:

```json
"inputs": {
  "quote_shipment": {
    "from":   { "options": [{ "value": "ORD", "label": "Chicago" }, { "value": "DEN", "label": "Denver" }] },
    "weight": { "unit": "lb", "most": 150 },
    "value":  { "least": 10, "most": 50000, "default": "100" }
  },
  "find_offices": { "area": { "example": "Lakeview" } }
}
```

| Clave | Qué hace |
|---|---|
| `options` | Los únicos valores que acepta. La gente puede escribir el valor o el nombre. En una ciudad, reemplazan a las del motor |
| `least`, `most` | Los límites de un número |
| `default` | Lo que toma si nadie lo dice. El dato deja de ser obligatorio |
| `example` | Algo que tenga sentido allá. Los agentes lo ven junto al dato |
| `unit` | La unidad en que cuenta el sitio: `g`, `kg`, `oz`, `lb`, `cm`, `m`, `in`, `ft`, `km`, `mi`, y para un área `m2`, `ft2`, `ha` o `acre` |

`least`, `most` y `default` van en esa unidad, y un monto en la moneda del sitio. La gente escribe en las unidades del motor, `kg` o
`lb`, y las lecturas siempre reciben el número en la del sitio.

**Una ciudad** les llega a las lecturas como `from.value` y `from.label`. Si es una de las del motor, también como `from.code` (su código
postal), `from.region`, `from.lat` y `from.lng`. Con `options` propias, usa su clave como valor si quieres esos datos.

Cuando una herramienta necesita una ciudad y nadie la dice, toma la única que haya en `serves`; si no, la `DefaultCity` del motor,
si el sitio la atiende; y si no, la pregunta. En los pasos de un archivo de herramientas son `site.city`, solo si el sitio
atiende una, y `site.default_city`.

## Cómo se escribe un valor

- **Una expresión** del lenguaje [expr](https://expr-lang.org/docs/language-definition): `day(s.starts_at)`,
  `filter(rows, .free)`. Un dato que falta da vacío, no un error.
- **Un texto con expresiones adentro**, si empieza por `=`: `=https://site.example/p/{key(m.slug)}`. En una dirección,
  si falta un valor no hay enlace, y ningún valor puede cambiar a dónde va la consulta.
- **La ruta completa de una dirección.** Un hueco llena un solo tramo de la dirección, así que su valor no lleva `/`. El que se
  escribe justo después del dominio, sin `/` en medio, recibe una dirección del sitio y pone ahí su ruta completa, con cualquier
  cantidad de tramos y con la barra final si la tiene: `https://site.example{product}`. Deja por fuera los parámetros de esa
  dirección. Una dirección de otro dominio o de un subdominio, la página de inicio o una ruta con `..` cuentan como un valor que falta.
- Las funciones del motor están en [`mapping/functions.go`](../mapping/functions.go): textos (`texts`, `slug`,
  `before`, `after`, `mentions`, `singular`, `escape`), fechas y horas (`day`, `hour`, `msday`, `nearday`), filtros de
  seguridad (`key`, `uuid`, `positive`, `phone`), páginas (`cells`, `foundAll`) y números (`num`, `amount`, `plain`, `minor`, `currency`, `money`).
  Lo que lee la gente sigue la zona y el país del motor: `day`, `hour`, `ampm` (`7:30 PM` o `19:30`) y `money`.
  `money(x.price, x.currency)` escribe el código de una moneda que no es la de ese país.
  Lo que escribe el sitio sigue su propio país y su moneda. Mira [Precios](#precios).
  Agrega las tuyas con [`Settings.Functions`](extending.es.md#una-función-nueva).
- **Sitios que no están en UTF-8.** Sus páginas llegan ya leídas, sea cual sea su codificación. Si su dirección recibe las
  palabras en ella, dilo en `escape`: `https://site.example/find?q={escape(query, 'shift_jis')}`. `timbre scan` lo escribe así
  cuando la página declara una. Si no lo dices, las palabras van en UTF-8.
- **Textos en cualquier escritura.** `fold` escribe un texto como la gente lo busca: en minúsculas, sin tildes, `ł` como `l`,
  `ß` como `ss`, los dígitos de cualquier escritura como 0-9. Conserva las marcas que hacen otra letra: `が` no es `か`. `slug`
  conserva las letras de toda escritura (`大阪 店舗` es `大阪-店舗`), y `key` sigue aceptando solo `a-z`, `0-9` y `-`. `mentions` busca
  palabras que empiecen como las pedidas. En chino, japonés, coreano, tailandés, lao, jemer y birmano las acepta en cualquier
  parte del texto, así que puede encontrar una palabra dentro de otra más larga. En un patrón, `\w` y `\b` solo conocen
  letras latinas: escribe `\p{L}`.

### Precios

Un sitio que no se escribe como en el país del motor lo dice: `"country": "US"`, `"currency": "USD"`, o los dos.

| Función | Qué da |
|---|---|
| `amount('1.234,50 €')` | El número: `1234.5`. Acepta un signo, un código o una palabra común antes o después (`US$ 5`, `Rs. 1,234`, `1,980円`), y no da nada si el texto dice otra cosa. El país del sitio solo decide cuando la cifra se puede leer de dos formas, como `1.500` |
| `plain(x.price)`, `plain(x.price, x.currency)` | El precio como texto sin marcas, con los decimales de su moneda: `12.99` en euros, `46000` en pesos colombianos, `1.125` en dinares de Kuwait |
| `minor(x.cents, x.currency)` | El monto de un sistema que cuenta en la unidad menor de ISO 4217: `1299` centavos de euro son `12.99`, y `1980` yenes son `1980` |
| `currency()` | El código de la moneda del sitio, para un campo que la página no dice. En los pasos de un conjunto de herramientas es `site.currency` |
| `currency('R$ 44,90')` | El código que dice un precio, por su signo o sus letras: `BRL`. Nada si solo hay un `$` |
| `convert(x.libras, 'lb', 'kg')` | Una cantidad en otra unidad |

Las horas se leen como la gente las escribe en muchos lugares, en `clock`, en `ampm` y en lo que piden las personas:
`7:30 PM`, `19:30`, `19h30`, `19.30`, `19:30 Uhr`.

## Un archivo de herramientas

- `reads`: los campos de cada lectura, cuáles son obligatorios (`need`), cuál identifica una fila (`unique`) y qué
  recibe (`given`).
- `guide`: lo que un agente debe saber antes de usar estas herramientas.
- `rank`: orden de sus herramientas en un sitio que tiene de varios tipos; primero el menor.
- `blocks`: pasos que comparten varias herramientas.
- `tools`: `name`, `title`, `description`, `input`, `output` y `ways`. Se usa la primera forma (`way`) que el sitio
  puede cumplir.

| Paso | Qué hace |
|---|---|
| `{"as": "x", "read": "movies", "with": {…}}` | Lee el sitio |
| `{"as": "x", "let": "…"}` | Calcula: filtra, elige, agrupa, suma |
| `{"ask": "date", "when": "…", "say": "…"}` | Se detiene y le pregunta al agente por ese dato |
| `{"use": "movie"}` | Sigue los pasos de un bloque |

`return` arma la respuesta, `message` es lo que el agente debe saber y `tries` dice con qué datos se prueba. Lo que la
persona pidió se llama `asked`. `"like": "otra"` copia los pasos de otra herramienta del mismo archivo.

`texts` tiene las palabras de cada idioma, en los que quieras: las de una herramienta y, en el archivo, las frases que `say` llama por
su nombre. Mira [Lo que dice el motor](messages.es.md#los-textos-de-un-archivo-de-herramientas). `show` dice qué líneas dibuja una interfaz con la respuesta
(`each`, `title`, `detail`, `side`, `href`), así una página puede mostrar cualquier herramienta sin conocerla.

`rules` dice cómo se escribe un dato: `date`, `clock`, `number`, `names`, `option` o `city`. Uno `city` ofrece las ciudades del motor o las
del sitio, y acepta cualquier texto donde no hay ninguna. Un `number` con `unit` se pide en las unidades del motor;
`units.weight.asked` y `units.weight.site` dicen las dos. Escribe descripciones que sean ciertas en todos los países, y deja los
ejemplos y los límites a las definiciones. En `tries`, `cities` son las del motor.

**Un sector nuevo** es un archivo de herramientas y una definición por sitio, sin Go.

## Una plataforma

[`spec/platforms/{shopify,tiendanube,vtex,woocommerce}.json`](../spec/platforms) dice cómo se leen todas las tiendas hechas con
el mismo sistema. Una tienda no necesita lecturas propias, y [puede sumar algunas](#una-tienda-con-lecturas-propias): se reconoce por la dirección con la que responde su
búsqueda (`matches`), y las lecturas escriben `https://HOST/…` donde va el sitio.

Las tiendas Shopify se leen por su entrada oficial para agentes (UCP, `/api/ucp/mcp`), que pregunta quién llama:
publica tu propio perfil UCP y pon su dirección en `AgentProfile`, en los [ajustes](extending.es.md#ajustes). El paquete `ucp` [sirve uno](ucp.es.md#qué-tiendas).

Cuando la dirección de la búsqueda es demasiado común para reconocerla, como `/search/`, `matches` queda vacío y la receta
nombra la plataforma (`"platform": "tiendanube"`). La escribe quien aprende la tienda, cuando su página dice con qué está
hecha.

`learn` es como el aprendiz conoce un sitio sin definición, o con una que tiene `example`:

```json
"matches": ["/finder/v1/search"],
"learn": {
  "signs": ["finder.boot("],
  "search": ["https://HOST/finder/v1/search?text={query}"]
}
```

- `signs` son trozos de la página de inicio, sin importar las mayúsculas, de al menos 4 letras. Con uno basta, así que elige lo que solo
  ese sistema escribe.
- `search` son las direcciones que responden una búsqueda, la mejor primero, con `{query}` donde van las palabras.
- Una dirección que tiene un trozo de `matches` se prueba antes con unas palabras, y tiene que dar resultados sobre ellas que el
  aprendiz pueda leer por su cuenta. Una que no lo tiene no se prueba: basta la seña, la receta nombra la plataforma y el archivo lee las
  respuestas.
- Cuando un archivo de esos últimos no tiene la lectura `found`, también escribe una dirección. Nadie la consulta, y sus sitios no
  tienen `search_site`.

Sin `learn` ningún sitio se conoce a simple vista. Un archivo con el nombre de uno que trae el motor toma el `learn` de ese, salvo que
tenga el suyo; `"learn": {}` es ninguno. `detect` mira las mismas `signs` para decir que un sitio se puede leer.

## Lo que se rechaza

Direcciones fuera del sitio, sin `https` o con puerto; llaves, y encabezados que no sean [el que da la página](#un-encabezado-que-da-la-página); funciones, nombres o campos que no
existen; y un valor del sitio que intente cambiar la dirección de una consulta.

## Revisar tu trabajo

Asocia el [esquema JSON de definiciones](../schemas/definition.schema.json) con
tu archivo en el editor para obtener autocompletado y comprobar la estructura.
Usa `timbre check` para validar expresiones, dominios permitidos y reglas del conjunto de herramientas.

```sh
timbre scan  https://mi-sitio.example/lista   # escribe un primer borrador a partir de una página, para revisar
timbre check mi-sitio.json    # ¿está bien escrita?
timbre try   mi-sitio.json    # lee el sitio real y dice qué respondió
```
