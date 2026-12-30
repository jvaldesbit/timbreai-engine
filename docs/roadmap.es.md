<p align="center">
  <a href="roadmap.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

# Hoja de ruta

## Hacia dónde va

**Cualquier sitio web, de cualquier industria, en cualquier país, que cualquier agente de IA pueda usar.**

El motor debe poder mirar un sitio que nunca ha visto, decir con qué está hecho y darle a un agente herramientas para
usarlo. Un sitio hecho con un sistema conocido no necesita ningún trabajo. Un sector que el motor ya conoce necesita
un archivo pequeño por sitio. Un sector nuevo necesita un archivo, y ningún cambio en el motor.

Para eso tienen que crecer tres cosas, y cada una crece como dato, no como código:

| Crece | Cómo | Un aporte es |
|---|---|---|
| **Plataformas**: los sistemas con que se hacen los sitios | Una firma para reconocerla, un archivo de plataforma para leerla | Dos archivos JSON |
| **Industrias**: lo que un tipo de sitio deja hacer | Un archivo de herramientas por sector | Un archivo JSON |
| **Países**: idioma, moneda, direcciones, hora | Ajustes por motor, nada fijo en el código | Configuración |

El motor se mantiene agnóstico. Una prueba falla si el intérprete nombra un sector o un sitio.

## Plataformas

El motor reconoce un sistema con `detect`, y lo lee cuando tiene su archivo de plataforma.

| Sistema | Reconocido | Leído sin definición |
|---|---|---|
| Shopify | ✅ | ✅ por su entrada UCP |
| VTEX | ✅ | ✅ |
| WooCommerce | ✅ | ✅ |
| Tiendanube / Nuvemshop | ✅ | ✅ por su mapa del sitio |
| Adobe Commerce (Magento) | ✅ | siguiente |
| PrestaShop | ✅ | siguiente |
| Jumpseller | ✅ | planeado |
| BigCommerce | ✅ | planeado |
| Salesforce Commerce Cloud | ✅ | planeado |
| SAP Commerce | ✅ | planeado |
| Mercado Shops, Ecwid, OpenCart, Shopware, Odoo | ✅ | planeado |
| Wix, Squarespace, Webflow | ✅ | planeado |
| VTEX FastStore y otras tiendas «headless» | todavía no | planeado |

«Siguiente» son las que más tiendas tienen en América Latina y Europa, después de las cuatro que ya se leen.

## Industrias

| Sector | Herramientas | Estado |
|---|---|---|
| Tiendas | `shop` | ✅ |
| Envíos | `shipments` | ✅ |
| Cines | `cinema` | ✅ |
| Entidades públicas y trámites | `procedures` | ✅ |
| Viajes | `trips` | ✅ |
| Sedes y oficinas | `places` | ✅ |
| Talleres de carros | `workshops` | ✅ |
| Precios mayoristas | `wholesale` | ✅ |
| Farmacias | disponibilidad por sede, farmacias de turno | planeado |
| Supermercados | precio por tienda, horarios de entrega | planeado |
| Planes móviles y chips (SIM) | planes, cobertura, precios | planeado |
| Hoteles y alojamiento | disponibilidad y precio por fecha | planeado |
| Restaurantes | menú, horarios, reservas | planeado |
| Citas de salud | especialidades, turnos libres | planeado |
| Eventos y boletas | fechas, lugares, precios | planeado |
| Bancos y seguros | tasas y productos públicos | planeado |
| Otros buscadores | empleo, vivienda, carros | planeado |

Las farmacias y los supermercados hoy son tiendas: `shop` ya busca en ellos. Lo planeado es lo que los hace
distintos, como las existencias por sede.

## Países

El motor se separó de un producto que atiende a Colombia. Para servir en todo el mundo necesita:

- [ ] Ajustes por motor y no variables de paquete: país, idioma, zona horaria, identidad del agente
- [ ] Categorías y ciudades como configuración, no como listas fijas
- [ ] Precios con su moneda, y números escritos como los escribe cada país
- [ ] Direcciones y teléfonos por país
- [ ] Las palabras que prueba el aprendiz de tiendas, en más idiomas que el español
- [ ] Definiciones de ejemplo y pruebas con sitios de al menos cinco países

## Escanear un sitio que nadie describió

- [x] Decir con qué está hecho un sitio (`detect`, 0.3)
- [x] Aprender el buscador de una tienda de una plataforma conocida
- [ ] Encontrar solo los datos públicos de una página: JSON incrustado, datos estructurados, tablas
- [ ] Proponer la definición de un sitio, para que una persona la revise
- [ ] Notar cuándo un sitio cambió y decir qué se rompió

## Protocolos

- [x] MCP (0.1)
- [x] Documento de descubrimiento Poppy (0.2)
- [x] OpenAPI, HTTP simple (0.3)
- [ ] Servidor UCP para agentes de compras: buscar y consultar el catálogo
- [ ] `llms.txt` y tarjetas de agente, donde ayuden a que un agente encuentre el motor

## Límites conocidos hoy

- **Categorías fijas.** La `category` de una definición debe ser una de `spec.CatalogCategories`.
- **Ajustes globales.** `fetch.UserAgent`, `spec.AgentProfile`, `spec.Country`, `spec.Language` y `mapping.Zone` son
  variables de paquete, y las herramientas en uso se comparten entre todos los motores de un proceso.
- **El paquete `browser`** espera un servicio de navegador aparte para todo lo que vaya más allá de las formas
  rápidas de aprender una tienda. Ese servicio aún no está publicado.
- **Reconocer no es leer.** `detect` nombra más de veinte sistemas; el motor lee cuatro.
- **Tiendanube se busca por las direcciones de sus productos.** Su `robots.txt` cierra el buscador de la tienda, así que
  el motor busca las palabras en el mapa del sitio y abre máximo 8 productos. No encuentra un producto cuya dirección no
  diga la palabra, ni lee una tienda cuyo mapa pase de 2 MB (unos 2.500 productos). Faltan las categorías y el carrito.
- **Solo lectura, por diseño.** El motor no inicia sesión, no compra y no reserva. Eso no está en esta hoja de ruta.

## Cómo ayudar

Elige una fila que diga «siguiente» o «planeado» y abre un issue. Una plataforma o un sector es JSON:
mira [Extender el motor](extending.es.md).
