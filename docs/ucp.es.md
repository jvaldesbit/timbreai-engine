<p align="center">
  <a href="ucp.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

# Tiendas para agentes de compras (UCP)

El [Universal Commerce Protocol](https://ucp.dev) es como un agente de compras le pregunta a cualquier negocio qué vende. El paquete
`ucp` sirve con él las tiendas que lee un motor, como un solo catálogo: buscar productos y consultarlos. Habla la versión
[`2026-08-25`](https://ucp.dev/2026-08-25/specification/overview/), y solo esa.

**No vende nada.** No tiene carrito, compra, pedidos, pagos ni cuentas, y su perfil no anuncia ninguno. Eso necesita los datos de una
persona y es de tu programa: [agrégalo al lado del catálogo](#agrega-tu-carrito-o-tu-compra).

## Servirlo

```go
s, err := ucp.New(e, ucp.Options{Endpoint: "https://acme.com/ucp", Name: "Acme", Version: "1.0.0"})
if err != nil {
	log.Fatal(err)
}
s.Mount(http.DefaultServeMux)
```

| Dirección | Qué hay |
|---|---|
| `/.well-known/ucp` | El perfil: qué se puede hacer, y dónde |
| `/ucp/catalog/search`, `/ucp/catalog/lookup`, `/ucp/catalog/product` | REST, con `POST` |
| `/ucp/mcp` | MCP, con las herramientas `search_catalog`, `lookup_catalog` y `get_product` |
| `/ucp/agent.json` | El perfil de un agente que lo entiende todo, para probar el servidor |

Las direcciones son las públicas. Tiene que ser `https`, salvo en `127.0.0.1` y `localhost`. Sin escribir Go:

```sh
timbre serve -dir ./definitions                      # http://127.0.0.1:8080/.well-known/ucp
timbre serve -shops tu-tienda.com,otra-tienda.com    # también tiendas sin definición
```

```sh
curl http://127.0.0.1:8080/ucp/catalog/search -d '{"query": "café"}' \
  -H 'UCP-Agent: profile="http://127.0.0.1:8080/ucp/agent.json"'
```

Hay un programa completo en [`examples/ucp`](../examples/ucp/main.go).

## Qué tiendas

- Las definiciones con una herramienta para buscar. Las que solo están en la lista, con un `example`, necesitan un motor que aprenda.
- Los dominios de `Options.Shops`, también con un motor que aprenda: `engine.WithLearner(browser.New("", ""))`.

Nunca se lee otra dirección, la escriba quien la escriba. Una búsqueda pregunta a 8 tiendas como mucho, primero a las que en su `sells` y su
nombre dicen lo que se busca. La respuesta nombra las otras, y el agente les pregunta con el filtro `shops`:

```json
{"query": "café", "filters": {"shops": ["tu-tienda.com"], "price": {"max": 2000}}, "context": {"currency": "EUR"}}
```

Las tiendas Shopify le responden a quien tiene su propio perfil UCP, y sin él su búsqueda no trae moneda, así que no sale nada de
ellas. Cuando tu servidor sea público, sirve su propio `/ucp/agent.json`: pon su dirección en `Settings.AgentProfile`.

Lo que una tienda responde a una búsqueda se guarda cinco minutos, para no volver a preguntarle por la página siguiente.

## Qué trae una respuesta

- **Los precios son números enteros en la unidad menor de su moneda**, como los cuenta ISO 4217: `12.99` euros son `1299`, y `1980`
  yenes son `1980`. Un producto sin precio o moneda claros queda por fuera, y un mensaje dice cuántos.
- **El id** de un producto es su dirección, y el de una variante es esa más `#variant=`. `ucp.ItemID` los lee.
- **Dónde comprar** es la `url`. `get_product` también da `metadata.cart_url` cuando la tienda tiene un enlace que abre un carrito
  con el producto adentro. No se ha comprado nada.
- **Si una tienda se niega, se dice**, con `shop_refused`, y no se le pregunta de otra manera. La respuesta trae igual las demás.
- Los mensajes van en el idioma de `context.language`; si no, en el de `Accept-Language`; y si no, en el del motor. Mira
  [lo que dice el motor](messages.es.md).

Para tener tus límites, tus claves o tus registros, pon un handler tuyo antes de este.

## Ajústalo a tus tiendas

Todo esto es opcional, en `ucp.Options`:

| Opción | Qué hace |
|---|---|
| `Currency` | La de un filtro de precio que llega sin `context.currency`: `"EUR"`. Sin la opción ese filtro no se usa, y un mensaje lo dice. El motor no toma por su cuenta la de su país: un monto en la moneda equivocada esconde los productos correctos |
| `PageSize`, `MaxPageSize` | Cuántos productos da una búsqueda cuando el agente no lo dice, 10, y como mucho, 50 |
| `CategoryHelp` | Lo que los agentes leen por MCP sobre el filtro `categories`: cuáles hay |
| `ShopFilter` | El nombre del filtro que escoge tiendas: `shops` |
| `Instructions` | Lo que los agentes leen al conectarse por MCP |

## Quién pregunta

En cada llamada, un agente dice dónde está su perfil. El servidor lo lee, una vez cada diez minutos, y usa solo lo que tienen los dos. Va solo a
direcciones `https` públicas, sin seguir redirecciones, con poco tiempo y poco tamaño. **Un perfil no prueba quién pregunta:** cualquiera
puede escribir la dirección de otro. `Options.Profiles` cambia cómo se leen, por ejemplo para aceptar solo a los agentes que conoces.
Un `*ucp.Error` tuyo le llega al agente con su propio código, sus palabras y su `Status`, y no se guarda: a tu lector se le pregunta otra vez en
la siguiente llamada.

## Tu propio catálogo

`ucp.New` les pregunta a las tiendas del motor. Para escogerlas de otra manera, limitar a cada quien o guardar las respuestas, dale a
`ucp.NewFor` un `ucp.Catalog` tuyo: dos métodos, `Search` y `Product`. `ucp.FromEngine` da el de siempre, para envolverlo. El
contexto es el de la petición, así que llega lo que ponga en él un handler tuyo.

`Found.Silent` es para las tiendas que no respondieron. Cualquier otra cosa que el agente deba saber va en `Found.Notes`, como una categoría que
no existe.

## Agrega tu carrito o tu compra

Una capacidad va en `Options.Capabilities`, y lo que se puede hacer con ella en `Options.Operations`. Cada operación se escribe una vez y se
sirve por REST y por MCP:

```go
ucp.Options{
	Endpoint: "https://acme.com/ucp",
	Capabilities: map[string]ucp.Capability{
		"dev.ucp.shopping.checkout": {
			Version: ucp.Version,
			Spec:    "https://ucp.dev/2026-08-25/specification/shopping/checkout",
			Schema:  "https://ucp.dev/2026-08-25/schemas/shopping/checkout.json",
		},
	},
	Operations: []ucp.Operation{{
		Capability: "dev.ucp.shopping.checkout",
		Tool:       "create_checkout",
		Method:     "POST", Path: "/checkout-sessions", Status: 201,
		Payload:  "checkout", // el argumento de MCP que en REST es el cuerpo
		Describe: describeCheckout,
		Do: func(ctx context.Context, c *ucp.Call) (map[string]any, error) {
			var in newCheckout
			if err := c.Read("checkout", &in); err != nil {
				return nil, err
			}
			return shop.Create(ctx, c.Agent, in) // tu programa
		},
	}},
	PaymentHandlers: handlers,
}
```

El servidor hace el resto: lee quién pregunta, acuerda las capacidades, escribe el `ucp` de la respuesta y le da a cada error la forma de su
transporte. En `Do`:

- Un `*ucp.Error` con `Status` es una petición que no se pudo atender, como un límite: `429` y `RetryAfter`.
- Uno sin él es una respuesta: lo que se pidió no existe o no se puede hacer.
- Cualquier otro error se registra y se oculta.
- Lo que pongas en `ucp` se suma a lo que dice el servidor, como los `payment_handlers` de una compra.

Por MCP, un agente puede preguntarle a la persona antes de usar una herramienta. Lo decide por lo que la operación dice de sí misma: `ReadOnly`,
`Idempotent`, `Destructive` y `OpenWorld`. Las dos últimas son punteros, porque sin ellas piensa lo peor. Una herramienta que solo agrega lo dice:

```go
no := false
ucp.Operation{Tool: "create_cart", Destructive: &no /* … */}
```

Las del catálogo dicen que solo leen, y que llegan a otros.

El perfil solo anuncia una capacidad si su nombre es del dominio de su esquema, y el servidor no arranca con una clave privada en `Keys`. Con
solo MCP en `Options.Transports`, las operaciones no necesitan `Method` ni `Path`. Revisar los datos de una persona, las firmas, la
idempotencia y quién puede ver qué les toca a tus operaciones.

## Qué cubre

| Del protocolo | |
|---|---|
| Perfil del negocio, con caché y `ETag` | ✅ |
| Transportes REST y MCP | ✅ |
| Transportes A2A e incrustado | No |
| Leer el perfil del agente y acordar versión y capacidades | ✅ |
| Versiones anteriores (`supported_versions`) | No |
| `catalog.search`: palabras, categorías, precio, páginas, idioma | ✅ Las palabras hacen falta: no se puede recorrer solo con filtros |
| `catalog.lookup`: varios ids, y un producto | ✅ 20 ids como mucho |
| Opciones de un producto una por una (`options`, `selected`, `preferences`) | No. El motor sabe el nombre de cada variante, no su talla y su color aparte. Un mensaje dice que no se usó la selección |
| `context.intent`, país y código postal | Le llegan a un `Catalog` tuyo. El del motor no los usa |
| Calificaciones, políticas, precios por unidad, códigos de barras | No |
| Firmar respuestas, y comprobar quién firma | No. `Options.Keys` pone tus claves públicas en el perfil |
| Carrito, compra, pedidos, identidad, pago | No: son de tu programa |

Las respuestas se revisan en las pruebas con los [esquemas que publica el protocolo](https://github.com/Universal-Commerce-Protocol/ucp/tree/v2026-08-25/source/schemas).

**Puede faltar la disponibilidad.** Cuando una tienda no dice si hay, la variante viene sin `availability`, y en `get_product` y
`lookup_catalog` lo avisa el mensaje `availability_not_told`.

**Una moneda puede ser una suposición** en una tienda VTEX sin definición: no la dice cuando muestra un producto, y el motor toma la de
su país. Si sirves tiendas de varios países, escribe una definición con su `currency`. Mira los
[límites conocidos](roadmap.es.md#límites-conocidos-hoy).
