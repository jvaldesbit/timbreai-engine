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
```

**Un borrador es para que lo revise una persona.** Pasa `timbre check` y lee la página de la que salió, pero que cada campo
signifique lo que dice su nombre es una suposición. El motor nunca lo pone en uso, y `-o` nunca reemplaza un archivo.

Recibe las mismas opciones que `check` y `try` (`-country`, `-language`, `-categories`…): la página se pide como lo haría ese
motor, y el borrador se escribe para él. Las categorías son las de ese motor. Un precio como `1.250` se toma como mayor que
mil, salvo que la moneda del país tenga tres decimales.

También dice con qué está hecha la página, y si eso se puede leer sin una definición: con tus plataformas en `-rules` y tus
[firmas](extending.es.md#una-plataforma-nueva-tecnología) en `-signatures`, también para ellas.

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

No usa navegador ni modelo de lenguaje: la misma página siempre da la misma respuesta.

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

- Los datos que una página solo muestra cuando corren sus scripts. Si la página los pide a una dirección, escanea esa
  dirección, o usa `request.watch` en la definición.
- Las listas escritas solo con HTML, como las de tarjetas. Léelas con `html` y `marks`.
- El JSON empacado por un framework, donde cada valor es la posición de otro. El escaneo avisa cuando lo encuentra.
- Una página sin filas: una sola cosa se lee únicamente cuando los datos estructurados dicen qué es.
- Páginas de más de 2 MB, que piden iniciar sesión o que rechazan visitas automáticas.

`timbre scan` todavía no abre un navegador. Para un programa, `Learner.Record`, del paquete `browser`, abre una página en uno
y entrega las llamadas con las que pide datos: dirección, método, lo que envía y cómo empieza la respuesta. No repite ninguna ni
inicia sesión. De las cookies y de los encabezados que podrían llevar un secreto no guarda ningún valor, pero una dirección o
una respuesta pueden traer un token de esa visita: no publiques una grabación.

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

`scan.Read` hace lo mismo con una página que ya tienes. Los nombres de un campo en un idioma más van
en el [vocabulario](words.es.md) del motor que propone el borrador. Para un conjunto de herramientas nuevo, toma
`scan.DefaultHints()` o escribe el tuyo, léelo con `scan.ParseHints`, y usa sus `Site` y `Read` en vez de los del paquete.
