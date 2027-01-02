<p align="center">
  <a href="extending.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

# Extender el motor

## Un sitio nuevo

Escribe una [definición](definitions.es.md) y agrégala:

```go
err := e.AddJSON(raw)          // o e.Add(spec.Definition{...})
```

`e.Check(d)` dice si está bien escrita sin visitar el sitio. `e.Try(ctx, d)` lee el sitio real y dice cuántas filas
obtuvo cada herramienta.

## Una plataforma nueva (tecnología)

La necesitas cuando muchos sitios están hechos con el mismo sistema y el motor aún no lo lee; no la necesitas para un solo sitio,
que lleva una [definición](definitions.es.md), ni para un sector nuevo, que lleva un
[archivo de herramientas](#un-archivo-de-herramientas-nuevo-industria).

Parte de las reglas que trae el motor y suma la tuya:

```go
rules := spec.RuleFiles()

p, err := spec.ParsePlatform(raw)         // tu JSON
rules.Platforms = append(rules.Platforms, p)

e, err := engine.New(engine.WithRules(rules))
```

Los archivos de [`spec/platforms`](../spec/platforms) son los mejores ejemplos, y [Una plataforma](definitions.es.md#una-plataforma)
dice qué va en uno. Para que `detect` nombre el sistema, escribe su firma como las de
[`detect/signatures.json`](../detect/signatures.json), con el nombre del archivo de plataforma como `id` (un `-` en el `id` es un `_`
en el nombre), y dale las dos cosas a un `Detector`:

```go
mine, err := detect.ParseSignatures(raw)          // tu JSON: una lista
found, err := detect.For(e.Rules(), mine...).Site(ctx, fetch.New(), "some-shop.com")   // Readable, según las plataformas de e
```

Cada resultado dice dos cosas. `Supported`: el motor tiene un archivo de plataforma para el sistema. `Readable`: este sitio es una
tienda que ese archivo lee, porque su página tiene una de las `signs` de su `learn`, las mismas que mira el aprendiz. Un sitio hecho
con Wix que no vende nada es lo primero y no lo segundo. Con un archivo sin `signs`, todo sitio de su sistema se puede leer.

`detect.Site` y `detect.Page` solo conocen los archivos de plataforma que trae el motor. Desde la línea de comandos:
`timbre detect -rules ./mias -signatures signatures.json some-shop.com`, y `timbre scan` recibe los mismos dos; deja las firmas fuera de
la carpeta de `-rules`. Para enviarnos una plataforma, agrega su archivo a `spec/platforms` y su firma a `signatures.json`.

- **Qué herramientas da.** Un archivo de plataforma responde lecturas, y un sitio recibe cada herramienta cuyas lecturas
  responde. Los que trae el motor solo responden lecturas de `shop`. El tuyo puede responder las de otro archivo de herramientas:
  el motor acepta cualquiera que alcance para una herramienta.
- **La entrada para agentes va primero.** Algunos sistemas le dan a cada tienda una pública que habla MCP por HTTP y no pide clave:
  escribe su `tools/call` como el `body` de una lectura, como hacen `shopify.json` y `jumpseller.json`. Una consulta con `body` recibe
  JSON o un flujo de eventos, y `root` es la última respuesta JSON-RPC del flujo. Las páginas pueden ir después como
  [`fallback`](definitions.es.md), para las tiendas donde está cerrada o no existe.
- **Cómo llega un sitio a ella.** Por la [receta](#tiendas-sin-definición) de un sitio sin definición, o de uno cuya definición tiene
  `example`: la dirección de su búsqueda tiene un trozo de `matches`, o la receta nombra la plataforma. El aprendiz de `browser` escribe esa receta para las
  plataformas del motor que lo usa, según lo que dice `learn` en cada archivo: las señas (`signs`) en una página de inicio y las
  direcciones que la buscan (`search`). Mira [Una plataforma](definitions.es.md#una-plataforma). Sin `learn`, solo llegan los sitios
  cuya búsqueda puede aprender como la de cualquier otro.
- **Qué sigue siendo código.** Los carritos, y las sedes y los envíos de VTEX, son Go en el paquete [`shop`](../shop), solo para VTEX,
  Shopify y WooCommerce: cada una llena un carrito a su manera. Una plataforma nueva recibe las herramientas cuyas lecturas responde, y
  ningún carrito. El aprendiz solo aprende búsquedas, así que una plataforma cuyos sitios no tienen necesita un aprendiz tuyo. Y una
  respuesta que las [expresiones](definitions.es.md) no pueden leer necesita una [función](#una-función-nueva).
- **Una definición le suma.** Un sitio tiene las herramientas de su plataforma y las de su [definición](definitions.es.md#una-tienda-con-lecturas-propias).
  Cuando las dos dan la misma lectura, se usa la de la definición, y la plataforma da las demás. Una definición con lecturas y sin
  `example` es el sitio completo: nadie lo aprende, así que no se usa ningún archivo de plataforma.

## Un archivo de herramientas nuevo (industria)

Lo necesitas cuando ningún archivo tiene las herramientas de un sector; no lo necesitas para otro sitio de un sector que ya lo
tiene, que lleva una [definición](definitions.es.md), ni para un sistema nuevo, que lleva un
[archivo de plataforma](#una-plataforma-nueva-tecnología).

```go
rules := spec.RuleFiles()

mine, err := spec.ParseToolset(raw)       // tu JSON
rules.Toolsets = append(rules.Toolsets, mine)

e, err := engine.New(engine.WithRules(rules))
```

Después, cada sitio de ese sector necesita su propia definición, salvo que un archivo de plataforma responda las lecturas de esas
herramientas. Los archivos de [`spec/toolsets`](../spec/toolsets) son los mejores ejemplos:
[`trips.json`](../spec/toolsets/trips.json) es un sector completo en un solo archivo.
[Un archivo de herramientas](definitions.es.md#un-archivo-de-herramientas) dice qué va en uno.

## Un idioma nuevo

Las palabras que el motor busca en las páginas de otros, como el nombre que un formulario le da a una tarjeta, están en un
archivo por idioma. Suma el tuyo a los que trae:

```go
mine, err := spec.ParseWords(raw)
words, err := spec.NewVocabulary(append(spec.WordFiles(), mine)...)
e, err := engine.New(engine.WithSettings(spec.Settings{Language: "nl", Vocabulary: words}))
```

[Palabras de cada idioma](words.es.md) dice qué va en el archivo.

Lo que dice el motor, como las descripciones de sus herramientas y qué está mal en un dato, está en otro archivo por idioma.
Habla español, inglés y portugués:

```go
said, err := spec.ParseMessages(raw)
messages, err := spec.NewMessages(append(spec.MessageFiles(), said)...)
e, err := engine.New(engine.WithSettings(spec.Settings{Language: "nl", Vocabulary: words, Messages: messages}))
```

[Lo que dice el motor](messages.es.md) tiene el formato, y cómo una llamada pide otro idioma.

## Un país nuevo

Lo que el motor sabe de un país, además de cómo escribe los números y las horas, es un archivo de
[`spec/places`](../spec/places): sus ciudades principales, las unidades que usa su gente y las categorías de sitio que solo
tiene él. Escribe el tuyo igual y dáselo a tu motor, o envíanoslo:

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

`code` es lo que las tiendas reciben como código postal, y `region` el estado, la provincia o el departamento como la gente lo
escribe en una dirección. `units` es `metric` si falta, o `imperial`. `spec.PlacesOf("MX")` da el archivo de un país que trae el
motor, para sumarle. En la línea de comandos: `timbre serve -cities nz.json`.

## Una función nueva

Las definiciones llaman funciones en sus expresiones. Cada motor puede tener algunas propias:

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

Una función debe ser pura: recibe valores y devuelve uno. No debe usar la red, el disco ni el reloj, porque las
definiciones son datos que pueden venir de gente que no conoces.

## Tu propio cliente HTTP

```go
e, err := engine.New(engine.WithSender(mine))   // implementa shop.Sender
```

El que viene, `fetch.New()`, rechaza direcciones privadas y no sigue proxies. Si lo reemplazas, conserva esas
garantías y entrega el `Body` en UTF-8: `fetch.Text(contentType, raw)` lee la codificación de una respuesta. `Request.Max` dice
cuántos bytes puede necesitar una respuesta cuando una definición declara `max_mib`. Un `fetch.Client` con un `Max` propio se queda con ese. En las pruebas, un `Sender` que responde desde un mapa las mantiene fuera de la red: mira
[`engine_test.go`](../engine_test.go).

## Tiendas sin definición

```go
e, err := engine.New(engine.WithLearner(browser.New("", "")))
res, err := e.Use(ctx, "alguna-tienda.com", "search_site", map[string]string{"query": "café"})
```

El aprendiz reconoce las plataformas del motor por lo que dicen sus archivos en `learn` y, si no, prueba con un formulario de
búsqueda sencillo. Lo que aprende es una `spec.Recipe` —un dato, revisado para que no salga del sitio— que el motor
guarda en memoria.

Cuando el archivo de la plataforma no encuentra nada en una tienda, porque su tema es otro o porque un servicio externo llena los
resultados, o cuando el archivo no lee ninguna búsqueda, el aprendiz sigue: un formulario de búsqueda y después el servicio de navegador,
si le diste uno. Lo que aprende es la búsqueda de la tienda, y el archivo conserva las demás lecturas, como productos y categorías. Si no
aprende nada, una tienda que se reconoce solo por su página tiene lo que lee el archivo, y una que se reconoce por la dirección de su
búsqueda (`matches`) no se aprende.

Si tu programa guarda recetas:

- Una receta así tiene `platform` y `platform_at`, el host que lee el archivo, y su `search` es la aprendida. Guarda los dos campos:
  sin `platform_at`, se vuelve a usar la búsqueda del archivo.
- Las que ya tienes funcionan como antes, también cuando llega un archivo para su sistema: nada las vuelve a aprender. Llama a `Learn`
  otra vez solo si quieres las demás lecturas del archivo para esa tienda.
- Una con `platform`, sin `platform_at` y cuyas búsquedas nunca encuentran nada se guardó antes de que se probara el archivo, o cuando no
  se pudo aprender nada más. Llama a `Learn` otra vez para ella.
- `Learn` puede tardar más en las tiendas de una plataforma: unas búsquedas, y el navegador cuando no encuentran nada.

## Campos tuyos en una definición

`spec.ParseDefinition` rechaza los campos que no conoce. Si tu programa guarda más cosas de un sitio, incluye el tipo en
uno tuyo y léelo con `spec.Decode`, que es igual de estricto:

```go
type Definition struct {
	spec.Definition
	Owner string `json:"owner"`
}

var d Definition
err := spec.Decode(raw, spec.MaxDefinition, &d)
```

Cuando esos campos llevan expresiones o peticiones, `Tools.Compile`, `Tools.CompileBody`, `Tools.CheckOwnRequest` y
`mapping.NamesSecret` los revisan con las reglas del motor.

## Lo que un sitio tiene para una persona

El motor lee lo que es público y no inicia sesión en ninguna parte. Un programa que tenga el permiso de una persona
puede agregar lo que un sitio lee, y lo que cambia, para ella:

```go
site, err := tools.Site("a.example", facts, d.Reads)
site, err = tools.Own(site, reads, does)          // compilado y revisado; todavía no cambia nada
names := tools.OwnOffers(site)                    // las herramientas que solo funcionan adentro
res, err := tools.Run(ctx, w, site.Inside(), names[0], input, time.Now())
```

`w` es tu `mapping.World`. Las peticiones que agregó `Own` le llegan con `Request.Own` activo, y a ti te toca enviarlas
con la sesión de esa persona, una sola vez. El del motor las rechaza.

Las reglas del intérprete se mantienen: una herramienta solo cambia algo después de un `confirm` que la persona
respondió, cada cambio necesita otro que lo deshaga, y lo que se hizo se devuelve cuando un paso posterior falla.

## Definiciones que dicen más, en el mismo motor

`Engine` recibe una `spec.Definition` y nada más. `Core` es la base sobre la que está hecho: carga cualquier
`engine.Definition`, así que tus propios campos se revisan, se preparan y se cambian junto con el resto.

```go
type definition struct{ Definition }                    // el tipo de arriba, con su spec.Definition adentro

func (d definition) Reading() spec.Definition { return d.Definition.Definition }
func (d definition) Check() error             { return nil }  // los campos que el motor no conoce
func (d definition) Extend(t *mapping.Tools, s *mapping.Site) (*mapping.Site, any, error) {
	if s == nil {                                       // la definición solo lista el sitio
		return nil, nil, nil
	}
	s, err := t.Own(s, d.Private, d.Changes)
	return s, prepared, err                             // lo que quieras guardar junto al sitio
}

core, err := engine.NewCore(shop.Shop{Fetch: fetch.New()}, rules)
err = core.Load(rules, []engine.Definition{definition{d}})
```

`core.Loaded("a.example")` da el sitio, las herramientas con las que se preparó, tu definición y lo que guardó `Extend`,
todo de la misma versión. Corre sus herramientas propias con un `World` que envuelva a `core.World()`:

```go
x, ok := core.Loaded("a.example")
res, err := x.Tools.Run(ctx, signedIn{core.World(), session}, x.Site.Inside(), tool, input, core.Now())
```

`core.World()` lee páginas públicas y rechaza todo lo demás, así que solo tu `World` puede usar la sesión. `Core.Use` y
`Core.Offers` nunca llegan a lo que agregó `Own`.

`Load` reemplaza las reglas y todas las definiciones a la vez, mientras el motor trabaja. Cuando un sitio viene dos veces
queda la última, salvo que no pase la revisión: pon primero las que te dan confianza. `Core` también revisa y prueba un
cambio de las reglas antes de usarlo: `CheckRule`, `TryRule`, `RuleSites` y `Rules`. `engine.Searcher` le pregunta a una
tienda con el archivo de su plataforma y, si no hay, usa tu `Learner`.

`core.Offers`, `core.ToolsFor` y `core.Use` juntan lo que dicen la receta y la definición de un sitio cuando la receta tiene su búsqueda. La
de `core.Known` no la tiene, y da solo las herramientas de la definición. Así que, para un sitio cuyo `CatalogSite.Searches()` es
verdadero, dales la receta que guardas, y la de `core.Known` cuando no tienes ninguna. `core.Offers` deja fuera la búsqueda: esa es para `engine.Searcher`.

Cada `Core` tiene su propia lista de herramientas: `core.SiteTools()` y `core.Toolsets()`. `spec.SiteTools` y
`spec.Toolsets` son una lista, ya obsoleta, para todo el programa que ningún motor lee ni cambia. Si el tuyo las lee, ponlas al día después
de `NewCore` y de cada `Load`: `spec.UseToolsets(core.Toolsets())`.

## Carritos a tu manera

`shop.Shop` llena un carrito y ahí se detiene. Para hacer más, inclúyelo en un tipo tuyo y parte de lo que ya sabe:

```go
switch shop.PlatformOf(recipe) {                       // VTEX, Shopify, WooCommerce o ""
case shop.VTEX:
	found, missing, err := s.Find(ctx, recipe, list)     // cada shop.Line trae el ID y el Seller que pide un carrito
	name, _, _ := shop.At(recipe)
	host := shop.Host{Fetch: s.Fetch, Name: name}        // le pregunta a ese servidor y rechaza la respuesta de otro
	res, err := host.Send(ctx, request, jar)
default:
	res, err := s.CartLink(ctx, recipe, list)            // una sola dirección que abre el carrito
}
```

`shop.Plain`, `shop.Money` y `shop.Link` limpian lo que responde una tienda igual que el resto del paquete.

## Una página tuya en el navegador

`Learner.Open` abre una página en un navegador que no guarda nada, y te la entrega:

```go
l := browser.Learner{Fetch: browser.Fetcher(), Proxy: browser.NewProxy()}
err := l.Open(ctx, chromium, "https://a.example/", func(p *browser.Page) error {
	if err := p.Refused(); err != nil {              // el sitio dijo que no: déjalo en paz
		return err
	}
	p.Follow()                                       // desde aquí, observa lo que envía la página
	pressed, err := p.Press("Continue")              // o chromedp, sobre p.Tab()
	left, waiting, status := p.Sent()                // en qué terminó
	return err
})
```

`browser.LinesScript`, `browser.News` y `browser.Complains` dicen qué muestra ahora una página que antes no mostraba, y si
suena a problema. La página pasa por el mismo proxy que todo lo demás, así que no puede llegar a direcciones privadas.

Si el navegador corre en un servicio aparte, `Engine.Ask` le da un trabajo en una ruta tuya. Un error que sea
`browser.ErrStarted` pudo ocurrir después de hacer el trabajo: no repitas lo que cambia algo.

`Learner.Search` le pregunta a un sitio lo que dice una receta, sin navegador ni motor.

## Ajustes

Quién pregunta y desde dónde. Cada motor tiene los suyos, fijos desde que se crea, así que dos motores de un mismo programa
pueden atender países distintos:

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

| Campo | Qué es | Si falta |
|---|---|---|
| `Country` | Dos letras. Lo que se les dice a las tiendas, cómo escriben `money` y `hour`, y cómo se leen los precios de un sitio cuya definición no dice su `country` | `spec.Country`: `US` |
| `Language` | Sin el país: `es`. El idioma que se les pide a los sitios, y el que habla el motor | `spec.Language`: `en` |
| `Zone` | Dónde empieza y termina un día: `today`, `day` y `hour` | UTC |
| `UserAgent` | Cómo te identificas ante los sitios | el nombre del cliente HTTP: `fetch.UserAgent` |
| `AgentProfile` | Dirección de tu perfil UCP. Las tiendas Shopify lo piden | `spec.AgentProfile`: vacío |
| `Categories` | Las que puede tener una definición | `spec.CategoriesOf` del país: `spec.CatalogCategories` y las que solo tiene él |
| `Cities` | Las que ofrece una herramienta donde necesita una. Si no hay ninguna, no se ofrece `find_stores`, `estimate_delivery` pide un código postal y las demás aceptan cualquier texto | `spec.CitiesOf` del país |
| `DefaultCity` | La clave de la ciudad que toma una herramienta cuando nadie la dice y el sitio no atiende solo una | vacío: la herramienta pregunta |
| `Units` | `spec.Metric` o `spec.Imperial`: en qué escribe la gente los pesos y las medidas | las del país, métricas si su archivo no dice otra cosa |
| `SearchHosts` | Las empresas que manejan el buscador de otros sitios, a las que una receta puede preguntar. Suma las tuyas a `spec.SearchHosts` | `spec.SearchHosts` |
| `Vocabulary` | Las [palabras de cada idioma](words.es.md) que reconoce en una página | `spec.DefaultVocabulary()`: todas las que trae el motor |
| `Messages` | [Lo que dice el motor](messages.es.md) en cada idioma | `spec.DefaultMessages()`: español, inglés y portugués |
| `Functions` | [Funciones tuyas](#una-función-nueva) para las expresiones | ninguna |
| `ProductPages` | Dónde se abre un producto, por dominio, para tiendas cuya búsqueda solo da su nombre corto y su id: `/product/{pid}/{slug}` | ninguna |

Un motor copia las variables de la tercera columna una sola vez, cuando se crea: cambiarlas después no lo cambia. Si tu programa las
usa, ponlas antes, por ejemplo en un `init`. `e.Settings()` da los que
tiene. Un `Core` los recibe en sus tiendas: `engine.NewCore(shop.Shop{Fetch: web, Settings: who}, rules)`.

Un aprendiz visita los sitios por su cuenta. El del paquete `browser` toma los ajustes del motor que lo usa, salvo que le hayas dado
otros con `With`; uno tuyo los recibe si tiene el método `For` de `spec.LearnerFor`. Del mismo modo toma las plataformas
del motor, salvo que le hayas dado otras con `WithPlatforms`; uno tuyo las recibe con el método `ForPlatforms` de
`spec.LearnerForPlatforms`. Si usas un `Core`, dáselas tú, y otra vez cuando cambien sus reglas:
`learner.WithPlatforms(core.Rules().Platforms)`. El servicio de navegador es otro programa: cada
petición le dice el país, el idioma y el nombre de quien pregunta, y allá `browser.Learner{…}.Asked(r)` trabaja con ellos.

Una tienda sin definición puede decir dónde está en su receta: `spec.Recipe` tiene `Country`, `Currency` y `Channel`. Los de su
definición van primero.

Lo que una expresión tuya dice de días o de montos también depende del motor: compílala con `Tools.Compile` y
`Tools.CompileBody`. Las funciones `mapping.Compile` y `mapping.CompileBody`, obsoletas, usan los ajustes por defecto.

El [esquema](../schemas/definition.schema.json) muestra las categorías usuales y acepta cualquier otra: `timbre check -categories`
dice si la tuya está.

Una cosa todavía se puede poner para todo el programa: el `Message` de cada `spec.Err…`. Un motor deja como está lo que escribas ahí, en
todos los idiomas. Para decirlo en varios, usa `Messages`.
