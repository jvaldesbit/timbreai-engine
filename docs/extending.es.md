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

## Un tipo de herramienta o una plataforma nueva

Parte de los que trae el motor y suma los tuyos:

```go
rules := spec.RuleFiles()

mine, err := spec.ParseToolset(raw)       // tu JSON
rules.Toolsets = append(rules.Toolsets, mine)

p, err := spec.ParsePlatform(raw)
rules.Platforms = append(rules.Platforms, p)

e, err := engine.New(engine.WithRules(rules))
```

Los archivos de [`spec/toolsets`](../spec/toolsets) y [`spec/platforms`](../spec/platforms) son los mejores ejemplos.
[`trips.json`](../spec/toolsets/trips.json) es un sector completo en un solo archivo.

## Una función nueva

Las definiciones llaman funciones en sus expresiones. Agrega las tuyas antes de crear el motor:

```go
mapping.Register("initials", 1, 1, func(in []any) (any, error) {
	var out string
	for _, w := range strings.Fields(mapping.Text(in[0])) {
		out += strings.ToUpper(w[:1])
	}
	return out, nil
})
```

Una función debe ser pura: recibe valores y devuelve uno. No debe usar la red, el disco ni el reloj, porque las
definiciones son datos que pueden venir de gente que no conoces.

## Tu propio cliente HTTP

```go
e, err := engine.New(engine.WithSender(mine))   // implementa shop.Sender
```

El que viene, `fetch.New()`, rechaza direcciones privadas y no sigue proxies. Si lo reemplazas, conserva esas
garantías. En las pruebas, un `Sender` que responde desde un mapa las mantiene fuera de la red: mira
[`engine_test.go`](../engine_test.go).

## Tiendas sin definición

```go
e, err := engine.New(engine.WithLearner(browser.New("", "")))
res, err := e.Use(ctx, "alguna-tienda.com", "search_site", map[string]string{"query": "café"})
```

El aprendiz reconoce las plataformas de tiendas por sus propias direcciones y, si no, prueba con un formulario de
búsqueda sencillo. Lo que aprende es una `spec.Recipe` —un dato, revisado para que no salga del sitio— que el motor
guarda en memoria.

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

Cuando esos campos llevan expresiones o peticiones, `mapping.Compile`, `mapping.CompileBody`, `mapping.CheckOwnRequest` y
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

La lista de herramientas, `spec.SiteTools`, es de todo el proceso. Dos motores con reglas distintas en un mismo programa se
la cambiarían el uno al otro.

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

| Variable | Qué es | Por defecto |
|---|---|---|
| `fetch.UserAgent` | Cómo te identificas ante los sitios | `timbreai-engine/0.1 (+repo)` |
| `spec.AgentProfile` | Dirección de tu perfil UCP. Las tiendas Shopify lo piden | vacío |
| `spec.Country`, `spec.Language` | Lo que se les dice a las tiendas sobre quién pregunta | `US`, `en` |
| `browser.ProductPages` | Dónde se abre un producto, para tiendas cuya búsqueda solo da su nombre corto y su id | vacío |
| `mapping.Zone` | Zona horaria de las fechas que ve la gente | UTC−5 |
| `spec.Words` | Las frases sobre un dato mal escrito, y el dominio que se muestra de ejemplo | inglés, `example.com` |
| `Message` de cada `spec.Err…` | Lo que lee una persona cuando algo falla. El `Code` nunca cambia | inglés |

Ponlos antes de `engine.New`.
