<p align="center">
  <a href="scanning.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

# Escanear una página que nadie describió

`timbre scan` abre una página, una sola vez, y dice qué datos publica. Después escribe un borrador de la
[definición](definitions.es.md) que los lee.

```sh
timbre scan https://www.algun-sitio.example/sedes              # qué hay, y el borrador
timbre scan -o borrador.json https://www.algun-sitio.example/sedes  # escribe el borrador en un archivo nuevo
timbre scan -use 2 https://www.algun-sitio.example/sedes       # el borrador lee las segundas filas de la lista
timbre scan -json https://www.algun-sitio.example/sedes        # todo como JSON
timbre scan -browser https://www.algun-sitio.example/sedes     # lo que la página pide cuando ya está abierta, en un navegador
```

**Un borrador es para que lo revise una persona.** Pasa `timbre check` y lee la página de la que salió, pero que cada campo
signifique lo que dice su nombre es una suposición. El motor nunca lo pone en uso, y `-o` nunca reemplaza un archivo.

Recibe las mismas opciones que `check` y `try` (`-country`, `-language`, `-categories`…): la página se pide como lo haría ese
motor, y el borrador se escribe para él. Las categorías son las de ese motor. Un precio como `1.250` se toma como mayor que
mil, salvo que la moneda del país tenga tres decimales.

También dice con qué está hecha la página, y si eso se puede leer sin una definición: con tus plataformas en `-rules` y tus
[firmas](extending.es.md#una-plataforma-nueva-tecnología) en `-signatures`, también para ellas. Una página hecha con un sistema que el motor lee, y que no muestra una tienda, se
distingue. Las señas son las de una página de inicio, así que otra página de la misma tienda puede no mostrarlas.

## Qué encuentra

| En la página | Se lee con `format` |
|---|---|
| Cosas descritas en JSON-LD o microdatos | `jsonld`, `microdata` |
| JSON en un `<script type="application/json">`, como los datos con los que arranca un framework | `script` |
| JSON guardado en una variable: `window.NOMBRE = {…}` | `state` |
| Listas que envía una página de Next.js | `next` |
| Tablas | `tables` |
| Una dirección que responde JSON | `json` |

De cada grupo de filas dice cuántas hay, cómo abrirlas (`each`, `where`) y, de cada campo, la expresión que lo lee, qué
clase de valor es, cuántas filas lo tienen y un ejemplo.

Sin `-browser` no abre un navegador. Nunca usa un modelo de lenguaje: la misma página siempre da la misma respuesta.

## Cómo escribe el borrador

1. Compara los nombres de los campos con los de [`scan/hints.json`](../scan/hints.json), que dicen cómo suelen llamarse los
   campos de cada lectura de un conjunto de herramientas, y con las [palabras de cada idioma](words.es.md). Una lista con nombres y precios se vuelve las lecturas de una
   tienda; una con nombres y direcciones, las de `places`.
2. Cuando nada más particular encaja, usa `records`, un conjunto de herramientas para cualquier lista o tabla: un título, un
   enlace y los demás campos por su nombre.
3. En la dirección, toma como lo que cambia las palabras de una búsqueda (`?q=…`) o la última parte de la ruta.
4. Revisa el borrador con las reglas del motor y usa sus herramientas sobre la página que ya tiene. Un borrador que no pasa,
   o que no lee nada, no se entrega.

## Qué revisar

El escaneo dice qué supuso. Mira por lo menos:

- **Qué significa cada campo.** `price` puede ser el precio antes de un descuento, o venir en centavos.
- **La categoría y el nombre** del sitio, y la nota (`note`), que les dice a los agentes que nadie ha revisado el borrador
  hasta que la cambies.
- **La dirección.** Que las demás páginas estén en `/lista/{category}` se supone a partir de una sola. Usa `timbre try` y
  prueba con otras.
- **Lo que falta.** Solo tiene las filas de esa página, no las de la siguiente.
- **Las condiciones del sitio** y su `robots.txt`. El escaneo se identifica y se detiene cuando el sitio se niega, pero no
  lee `robots.txt` por ti.

## Qué no ve

- Los datos que una página solo muestra cuando corren sus scripts. Usa [`-browser`](#un-borrador-desde-un-navegador), o
  `request.watch` en la definición.
- Las listas escritas solo con HTML, como las de tarjetas. Léelas con `html` y `marks`.
- El JSON empacado por un framework, donde cada valor es la posición de otro. El escaneo avisa cuando lo encuentra.
- Una página sin filas: una sola cosa se lee únicamente cuando los datos estructurados dicen qué es.
- Páginas de más de 2 MB, que piden iniciar sesión o que rechazan visitas automáticas.

## Un borrador desde un navegador

`timbre scan -browser DIRECCIÓN` abre la página en el Chrome o el Chromium de tu máquina, o en el de `BROWSER_PATH`, y la usa
[como lo haría un visitante](#lo-que-pide-una-página), durante dos minutos como mucho. El borrador hace las llamadas que traen lo que se ve. Se
prueba con las respuestas que recibió la página, sin volver a preguntarle al sitio. `-o`, `-use` y `-json` funcionan igual, y también es solo
para que lo revise una persona. Cuando el sitio dice que no, no hay borrador: déjalo en paz.

Lo que cambia una llamada se vuelve una entrada cuando [está confirmado](#lo-que-pide-una-página):

| En la página | En el borrador |
|---|---|
| Las palabras de una búsqueda | `query` de `search_site` o de `browse_records` |
| Una página, o cuántas filas van antes | `page` de `browse_records`, desde 1 |
| Una lista para escoger | `choice` de `browse_records`, o `category` de `browse_category`, con sus opciones |
| Una fecha | `date` de `browse_records`, como `2026-12-31`, escrita como lo hace el sitio |

`browse_records` es para cualquier lista que el propio sitio busca, filtra y pagina. Acompaña a las herramientas de una tienda o de
`places` cuando ellas no tienen una entrada para algo que cambia las filas. Una entrada que el sitio no recibe no da filas, en vez de dar
las que no son. Lo que la página solo envía después de usarla va en una segunda petición, con `when`.

**Qué revisar**, además de [lo otro](#qué-revisar). Las suposiciones nombran:

- Lo que nadie confirmó, una segunda lista para escoger y aquello para lo que la herramienta no tiene una entrada: se quedan como los tenía la página.
- Lo que cambió sin una razón. Se deja por fuera.
- Dónde empieza la página siguiente, cuando solo lo dice la respuesta anterior. Se deja por fuera: solo está la primera página.
- Lo que puede ser una llave o un token de esa visita. Se deja por fuera, y su valor nunca se dice.
- Los encabezados de la página que no son los normales de un navegador, por su nombre. Una definición no envía ninguno, salvo [uno que traiga la página](definitions.es.md#un-encabezado-que-da-la-página).

Usa `timbre try`: dice si el sitio responde sin lo que se dejó por fuera.

No escribe un borrador de una llamada a otro sitio, que es para `request.watch`; de una que envía un formulario, o una lista en vez de un objeto de
JSON; ni de una respuesta que no es JSON puro, salvo que sea una página con datos de los que [encuentra un escaneo](#qué-encuentra).

## Lo que pide una página

Esto es lo que hace `-browser`, con el paquete `browser`:

| | Qué hace |
|---|---|
| `Learner.Record` | Abre una página y entrega las llamadas con las que pide datos: dirección, método, lo que envía y cómo empieza la respuesta. No repite ninguna |
| `Recording.Judge` | Dice cuáles de esas llamadas traen los datos que ve un visitante, y por qué cada una de las demás no |
| `Learner.Explore` | Las dos cosas, y luego usa la página para encontrar qué cambia las llamadas que traen datos |

```go
l := browser.Learner{Proxy: browser.NewProxy()}
x, err := l.Explore(ctx, "/usr/bin/google-chrome", "https://www.algun-sitio.example/sedes")
for _, d := range x.Data {
	fmt.Println(d.Order, d.Path, d.Parameters)
}
```

**Qué llamadas traen datos.** Una llamada se queda cuando la página muestra lo que dice su respuesta: varios de sus registros,
cada uno por un valor que los demás no tienen, o la mayoría de los textos de un solo registro. La dirección sola nunca descarta una
llamada; cuando se parece a la de un rastreador, la que se queda lo dice en `Doubts`. Las demás tienen un motivo (`Reason`) y, en `Why`,
la evidencia: `failed`, `refused`, `held`, `moved`, `format`, `unread`, `empty`, `frame`, `tracking`, `session`, `settings`, `around` (solo
la muestran los menús), `shell` (la página sin sus datos) o `unseen`.

**Qué las cambia.** Pasa a la página siguiente, escoge en máximo dos listas, cambia una fecha y busca palabras de los registros,
y compara cada llamada con la anterior. Hace como mucho diez cosas, con una pausa después de cada una. Un parámetro queda confirmado
(`Confirmed`) cuando dos valores trajeron registros distintos. Si no, `Note` dice qué falta: es una suposición.

No hace ninguna llamada propia. Mientras prueba, detiene lo que podría ser algo distinto de una lectura: solo sale `GET`, y un
`POST` que ya trajo datos o que lleva las palabras de la búsqueda al mismo sitio. Cuando una llamada de datos responde 401, 403 o 429 se
detiene de inmediato, con `ErrRefused` y lo que encontró hasta ahí.

No ve:

- Una página siguiente que solo se reconoce por una palabra de un idioma sin archivo en [`spec/words`](words.es.md). Busca `rel="next"`,
  el número de la página y las palabras de todos los idiomas que tiene, como *Siguiente* o *Weiter*, y baja hasta el final de la página.
- Las listas para escoger que no son un `select` ni botones de opción, y los calendarios que no son un `input` de fechas.
- Los valores que la página escribe distinto que su respuesta: `2027-01-02` como *2 de enero*.

De las cookies y de los encabezados que podrían llevar un secreto, una grabación no guarda ningún valor, pero una dirección o una
respuesta pueden traer un token de esa visita: no la publiques.

## Desde Go

```go
p, err := scan.Site(ctx, scan.Client(e.Settings()), "https://www.algun-sitio.example/sedes")
for _, r := range p.Found {
	fmt.Println(r.Count, r.Type, r.Fields)
}

draft, err := p.Propose(e)              // el borrador es para e, un *engine.Engine, que solo lo revisa
draft, err = p.Propose(e, p.Found[1])   // con las filas que escojas
fmt.Println(draft.Guesses)
```

`scan.Explored` recibe lo que entrega `Learner.Explore`, y su página propone igual. `scan.Read` lo hace con una página que ya tienes. Los nombres de un campo en un idioma más van
en el [vocabulario](words.es.md) del motor que propone el borrador. Para un conjunto de herramientas nuevo, toma
`scan.DefaultHints()` o escribe el tuyo, léelo con `scan.ParseHints`, y usa sus `Site` y `Read` en vez de los del paquete.
