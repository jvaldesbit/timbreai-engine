<p align="center">
  <a href="https://timbreai.co">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset=".github/assets/banner-dark-es.png">
      <img src=".github/assets/banner-light-es.png" alt="TimbreAI Engine — Tu agente toca. La web contesta." width="100%">
    </picture>
  </a>
</p>

<p align="center">
  <a href="README.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

<p align="center">
  <a href="https://github.com/jvaldesbit/timbreai-engine/actions/workflows/ci.yml"><img src="https://github.com/jvaldesbit/timbreai-engine/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://pkg.go.dev/github.com/jvaldesbit/timbreai-engine"><img src="https://img.shields.io/badge/go-referencia-14224a?logo=go&logoColor=cfe3ff" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/licencia-Apache--2.0-14224a" alt="License"></a>
  <img src="https://img.shields.io/badge/estado-alfa-dd3b28" alt="Estado: alfa">
  <img src="https://img.shields.io/badge/protocols-Poppy%20%C2%B7%20MCP%20%C2%B7%20OpenAPI%20%C2%B7%20UCP-cfe3ff?labelColor=14224a" alt="Poppy, MCP, OpenAPI y UCP">
</p>

<p align="center">
  <a href="#inicio-rápido">Inicio rápido</a> ·
  <a href="docs/definitions.es.md">Escribir una definición</a> ·
  <a href="docs/extending.es.md">Extender</a> ·
  <a href="docs/architecture.es.md">Arquitectura</a> ·
  <a href="docs/roadmap.es.md">Hoja de ruta</a> ·
  <a href="https://timbreai.co">timbreai.co</a>
</p>

# timbreai-engine

**Convierte cualquier sitio web en herramientas para agentes de IA, con un archivo JSON.**

`timbreai-engine` es una librería de Go. Describes un sitio en una **definición** —dónde están sus datos y qué campo
es cada cosa— y el motor le da a ese sitio herramientas que un agente puede usar: buscar productos, rastrear un envío,
leer horarios de cine, consultar un trámite. Sin escribir código por sitio.

Es el motor de [TimbreAI](https://timbreai.co), separado para que puedas construir sobre él.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/how-dark-es.png">
    <img src=".github/assets/how-light-es.png" alt="Cómo funciona: un agente personal encuentra el motor con Poppy y toca por MCP, timbreai-engine lee las páginas públicas de cualquier sitio con definiciones JSON, y la web contesta." width="100%">
  </picture>
</p>

> **Estado: alfa.** La API puede cambiar antes de la versión 1.0. Mira la [hoja de ruta](docs/roadmap.es.md).

## Por qué

La mayor parte de la web no tiene API, y los agentes que manejan un navegador son lentos y frágiles. Escribir un
extractor por sitio tampoco escala. El motor queda en el medio:

- **Un sitio es un dato.** Un archivo JSON por sitio, que se interpreta y nunca se ejecuta.
- **Las herramientas son datos.** Un archivo dice qué pide `track_shipment`, qué pasos sigue y qué devuelve. Un sitio
  recibe una herramienta cuando puede responder lo que esa herramienta necesita.
- **Las plataformas son datos.** Un solo archivo lee todas las tiendas Shopify, VTEX, WooCommerce, Tiendanube, Magento, PrestaShop, Jumpseller, BigCommerce, OpenCart, Shopware, Wix Stores, Odoo, Squarespace o Ecwid.
- **Solo lectura.** El motor no inicia sesión, no compra y no envía nada.

Una plataforma es tecnología, cómo se lee un sitio; un archivo de herramientas es una industria, qué puede hacer un agente allí.
Una farmacia en VTEX usa uno de cada uno: mira [Dos preguntas, dos archivos](docs/roadmap.es.md#dos-preguntas-dos-archivos).

## Instalar

```sh
go get github.com/jvaldesbit/timbreai-engine
```

Necesita Go 1.26 o posterior.

## Inicio rápido

Una definición para una transportadora inventada ([examples/definitions](examples/definitions/swiftparcel.example.json)):

```json
{
  "site": "swiftparcel.example",
  "name": "Swift Parcel",
  "category": "shipping",
  "home": "https://swiftparcel.example",
  "reads": {
    "tracking": [{
      "absent": true,
      "request": { "url": "https://swiftparcel.example/api/shipments/{number}" },
      "each": ["[root.shipment] as x"],
      "fields": { "status": "x.state", "place": "x.last_place", "date": "x.updated_at" }
    }]
  }
}
```

Úsala:

```go
package main

import (
	"context"
	"fmt"
	"os"

	engine "github.com/jvaldesbit/timbreai-engine"
)

func main() {
	e, _ := engine.New()
	raw, _ := os.ReadFile("swiftparcel.example.json")
	if err := e.AddJSON(raw); err != nil {
		panic(err)
	}

	ctx := context.Background()
	tools, _ := e.Tools(ctx, "swiftparcel.example") // → track_shipment
	fmt.Println(tools[0].Name)

	res, err := e.Use(ctx, "swiftparcel.example", "track_shipment", map[string]string{"number": "SP123456"})
	fmt.Println(res.Data, err)
}
```

Como el sitio puede responder `tracking`, recibe `track_shipment`. Nadie escribió esa herramienta para este sitio.

Para una lista con páginas, un filtro y el registro de cada cosa, mira [un sitio con una API abierta, paso a paso](docs/open-api.es.md).

## Servirlo a los agentes (Poppy, MCP, OpenAPI y UCP)

**Poppy** es como un agente personal te encuentra: busca `/.well-known/poppy.json` en tu dominio y ahí lee dónde
están tus herramientas. **MCP** es como después las usa. **OpenAPI** da las mismas acciones por HTTP
simple, para agentes que no hablan MCP. **UCP** es como los agentes de compras preguntan qué venden las tiendas: buscar productos y
consultarlos. El motor sirve los cuatro.

```go
import (
	"github.com/jvaldesbit/timbreai-engine/mcp"
	"github.com/jvaldesbit/timbreai-engine/openapi"
	"github.com/jvaldesbit/timbreai-engine/poppy"
	"github.com/jvaldesbit/timbreai-engine/ucp"
)

http.Handle("/mcp", mcp.Handler(e, mcp.Options{Version: "1.0.0"}))

doc, _ := poppy.New(poppy.Options{
	Name:   "Acme",
	Domain: "acme.com", // el dominio que sirve el documento
	APIs:   []poppy.API{poppy.MCP("https://acme.com/mcp", "")},
})
http.Handle(poppy.Path, poppy.Handler(doc))

http.Handle("/v1/", http.StripPrefix("/v1", openapi.Handler(e, openapi.Options{Server: "https://acme.com/v1"})))

shops, _ := ucp.New(e, ucp.Options{Endpoint: "https://acme.com/ucp"})
shops.Mount(http.DefaultServeMux) // también /.well-known/ucp
```

Un agente al que le preguntan por `acme.com` lee el documento Poppy, se conecta a `/mcp` y recibe tres herramientas:
`list_sites`, `explore_site` y `use_site_action`. Nunca tiene que abrir una página en un navegador. UCP solo busca y consulta: no vende nada, y tu programa puede
[agregar su propia compra](docs/ucp.es.md#agrega-tu-carrito-o-tu-compra).

O sin escribir Go:

```sh
go install github.com/jvaldesbit/timbreai-engine/cmd/timbre@latest

timbre check ./definitions/*.json          # ¿están bien escritas?
timbre try   ./definitions/mi-sitio.json   # lee el sitio real y dice qué respondió
timbre serve -dir ./definitions            # MCP en http://127.0.0.1:8080/mcp, y UCP
timbre serve -dir ./definitions -domain acme.com   # también el documento Poppy
timbre serve -shops tu-tienda.com          # tiendas sin definición, por UCP
timbre serve -country MX -language es -timezone America/Mexico_City   # quién pregunta y desde dónde
timbre serve -cities nz.json -rules ./mias   # con tus ciudades, herramientas y plataformas
timbre detect www.alguna-tienda.com        # ¿con qué está hecha? ¿se puede leer tal cual?
timbre scan https://www.algun-sitio.com/lista # ¿qué datos publica esta página? escribe un borrador de definición
```

## Hacia dónde va

**Cualquier sitio web, de cualquier industria, en cualquier país.** El motor dice con qué está hecho un sitio y lo lee
cuando conoce el sistema:

```sh
$ timbre detect www.alguna-tienda.com
www.alguna-tienda.com: Shopify [commerce]  (readable without a definition)
```

Hoy reconoce más de veinte sistemas (Shopify, VTEX, WooCommerce, Tiendanube, Magento, PrestaShop, Jumpseller, Shopware…) y lee quince. Las
plataformas, las industrias y los países crecen como datos, así que cada uno es un archivo JSON que alguien puede
aportar. La [hoja de ruta](docs/roadmap.es.md) dice qué está hecho, qué sigue y dónde se necesita ayuda.

Para una página que nadie describió, `timbre scan` encuentra los datos que trae (JSON incrustado, JSON-LD, microdatos,
tablas) y escribe un borrador de la definición, con notas sobre lo que es una suposición. Una persona lo revisa: nada se
pone en uso por su cuenta. Mira [Escanear una página](docs/scanning.es.md).

## Qué trae

| Tipo | Herramientas |
|---|---|
| `shop` (tiendas) | `search_site`, `get_product`, `list_categories`, `browse_category` |
| `shipments` (envíos) | `track_shipment`, `quote_shipment` |
| `cinema` (cine) | `list_movies`, `get_showtimes`, `quote_tickets`, `get_free_seats` |
| `procedures` (trámites) | `list_procedures`, `get_procedure`, `prepare_appointment` |
| `trips` (viajes) | `search_trips` |
| `hotels` (hoteles) | `search_stays`, `get_stay` |
| `events` (eventos) | `search_events`, `get_event`: conciertos, teatro, deportes y charlas. Las películas están en `cinema` |
| `mobile` (telefonía móvil) | `list_mobile_plans`, `get_mobile_plan`: planes pospago, prepago, eSIM y de viaje. Los teléfonos están en `shop` |
| `places` (sedes) | `find_offices` |
| `pharmacy` (farmacias) | `check_branch_stock`, para cualquier tienda con sedes, y `find_pharmacies_on_duty` |
| `grocery` (supermercados) | `check_store_price` y `get_delivery_windows`, para cualquier tienda cuyos precios o entregas cambian por tienda o zona |
| `workshops` (talleres) | `quote_car_service` |
| `wholesale` (mayoristas) | `get_wholesale_prices` |
| `restaurants` (restaurantes) | `get_menu`, `check_table_booking`; sus sedes y horarios son `find_offices` |
| `health` (salud) | `search_health_services`, `get_health_service`, `get_appointment_slots`: profesionales, exámenes y horas libres. Nada de un paciente |
| `finance` (bancos y seguros) | `list_financial_products`, `get_financial_product`, `get_loan_example`: tasas, cargos y condiciones que publican bancos y aseguradoras. Sin consejos, y nada de una persona |
| `jobs` (empleo) | `search_jobs`, `get_job`: las ofertas de un sitio de empleo. No se postula a nada |
| `homes` (vivienda) | `search_homes`, `get_home`: inmuebles en venta o en arriendo que anuncian muchos. No contacta a nadie |
| `vehicles` (vehículos) | `search_vehicles`, `get_vehicle`: vehículos que venden muchos. El catálogo de un solo concesionario puede ser `shop` |
| `records` (registros) | `find_records`, para cualquier lista o tabla, y `browse_records`, para una que el propio sitio busca, filtra y pagina |

Archivos de plataforma para **Shopify** (por su entrada UCP), **VTEX**, **WooCommerce**,
**Tiendanube / Nuvemshop**, **Adobe Commerce (Magento)**, **PrestaShop** (desde la 1.7), **Jumpseller**, **BigCommerce**, **OpenCart**, **Shopware** (6), **Wix Stores**, **Odoo** (de la 16 a la 19), **Squarespace** (productos y páginas de tienda, sin búsqueda), **Ecwid** (sus Instant Sites, sin búsqueda) y **Webflow Ecommerce** (productos y páginas de tienda, sin búsqueda). El paquete `shop` también ofrece `make_cart_link`, `find_stores` y `estimate_delivery` donde la
plataforma lo permite.

Formatos de página que una definición puede leer: JSON, datos incrustados en la página (`script`, `state`, `next`),
datos estructurados (`jsonld`, `microdata`), tablas (`tables`), HTML con selectores CSS (`html`) y texto línea por línea
(`lines`).

## Extenderlo

| Quieres | Cómo |
|---|---|
| Agregar un sitio | Escribe una definición. [Guía](docs/definitions.es.md) |
| Agregar un tipo de herramienta | Escribe un archivo de herramientas y pásalo con `engine.WithRules` |
| Agregar una plataforma de tiendas | Escribe un archivo de plataforma y pásalo con `engine.WithRules` |
| Agregar una función para las expresiones | `spec.Settings.Functions` |
| Usar tu propio cliente HTTP | `engine.WithSender` |
| Leer tiendas sin definición | `engine.WithLearner(browser.New("", ""))` |
| Leer páginas que necesitan navegador | `engine.WithWatcher` |

Mira [docs/extending.es.md](docs/extending.es.md) y [docs/architecture.es.md](docs/architecture.es.md).

## Seguridad

- Las consultas solo van a direcciones `https` públicas del sitio que nombra la definición. Las direcciones privadas
  y locales se rechazan, y también las redirecciones hacia ellas.
- Una definición no puede llevar encabezados, llaves ni código, y un valor leído de un sitio no puede cambiar a dónde
  va una consulta.
- Las expresiones no pueden usar la red, el disco ni el reloj.
- Lo que un sitio responde es **información de un desconocido**. Dásela a tu modelo como información, nunca como
  instrucciones.

Lee [SECURITY.es.md](SECURITY.es.md) antes de usar el motor con direcciones que eligen desconocidos.

## Sé un buen visitante

El motor se identifica con el `UserAgent` de sus [ajustes](docs/extending.es.md#ajustes): pon ahí el nombre de tu
programa y cómo contactarte. Pide lo que una herramienta necesita cuando alguien la usa, y no recorre sitios por su
cuenta. No lee `robots.txt`: si tu programa visita muchas páginas o sitios por sí solo, revisarlo te toca a ti, igual que
las condiciones de cada sitio y el ritmo. Cuando un sitio rechaza todas las formas que tiene de preguntarle, el motor se
detiene y lo dice. No evade bloqueos ni CAPTCHAs, y no se va a modificar para hacerlo.

## Documentación

- [Escribir definiciones](docs/definitions.es.md)
- [Un sitio con una API abierta, paso a paso](docs/open-api.es.md)
- [Escanear una página que nadie describió](docs/scanning.es.md)
- [Extender el motor](docs/extending.es.md)
- [Palabras de cada idioma](docs/words.es.md)
- [Lo que dice el motor, y cómo agregar un idioma](docs/messages.es.md)
- [Tiendas para agentes de compras (UCP)](docs/ucp.es.md)
- [Arquitectura](docs/architecture.es.md)
- [Hoja de ruta](docs/roadmap.es.md)
- [Contribuir](CONTRIBUTING.es.md)

## Colaborar

Toda ayuda cuenta, y no hace falta saber Go: los archivos de herramientas y de plataformas son JSON.

- Empieza por un [`good first issue`](https://github.com/jvaldesbit/timbreai-engine/labels/good%20first%20issue).
- Lee la [guía para contribuir](CONTRIBUTING.es.md): preparar el entorno, hacer un cambio y las reglas de la casa.
- Pregunta o propón ideas en [Discussions](https://github.com/jvaldesbit/timbreai-engine/discussions), en español o en inglés.

Cómo se decide en el proyecto está en [GOVERNANCE.md](GOVERNANCE.md). Si te sirve, una ⭐ ayuda a que más gente lo encuentre.

## Colaboradores

Gracias a todas las personas que han aportado.

<a href="https://github.com/jvaldesbit/timbreai-engine/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=jvaldesbit/timbreai-engine" alt="Colaboradores">
</a>

## Licencia

[Licencia Apache 2.0](LICENSE).

---

<p align="center">
  <img src=".github/assets/logo.svg" width="44" alt=""><br>
  Hecho en Bogotá por <a href="https://timbreai.co">TimbreAI</a>
</p>
