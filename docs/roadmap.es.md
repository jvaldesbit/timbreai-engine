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
| Tiendanube / Nuvemshop | ✅ | ✅ |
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
| Cualquier lista o tabla, sin importar el tema | `records` | ✅ |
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

- [x] Ajustes por motor y no variables de paquete: país, idioma, zona horaria, identidad del agente
- [x] Categorías y ciudades como configuración, no como listas fijas
- [x] Precios con su moneda, y números y horas leídos y escritos como en cada país
- [x] Buscar, comparar y escribir direcciones con textos en cualquier escritura
- [ ] Direcciones y teléfonos por país
- [x] Las palabras que el motor reconoce en una página, y las que prueba el aprendiz de tiendas, [como datos de cada idioma](words.es.md)
- [ ] Palabras de más idiomas que español, inglés, portugués, alemán, francés, italiano y algo de japonés
- [ ] Definiciones de ejemplo y pruebas con sitios de al menos cinco países

## Escanear un sitio que nadie describió

- [x] Decir con qué está hecho un sitio (`detect`, 0.3)
- [x] Aprender el buscador de una tienda de una plataforma conocida
- [x] Encontrar solo los datos públicos de una página: JSON incrustado, datos estructurados, tablas ([`scan`](scanning.es.md))
- [x] Proponer la definición de un sitio, para que una persona la revise
- [ ] Notar cuándo un sitio cambió y decir qué se rompió

## Protocolos

- [x] MCP (0.1)
- [x] Documento de descubrimiento Poppy (0.2)
- [x] OpenAPI, HTTP simple (0.3)
- [ ] Servidor UCP para agentes de compras: buscar y consultar el catálogo
- [ ] `llms.txt` y tarjetas de agente, donde ayuden a que un agente encuentre el motor

## Límites conocidos hoy

- **Algunas herramientas hablan de Colombia.** `cinema`, `shipments`, `trips`, `wholesale` y `workshops` nombran sus
  ciudades en los textos o en las opciones. Para otro país, pasa las tuyas con `engine.WithRules`.
- **Una moneda puede ser una suposición.** VTEX no la dice en sus productos: es la de la definición o la de la receta, y si no,
  la del país del motor, hasta que un carrito le pregunta a la tienda. Las otras plataformas dicen la suya. Un `$` solo en una
  página deja la moneda vacía.
- **El canal de ventas de VTEX va en el carrito y en sus precios.** La búsqueda, los productos y el
  estimado de entrega son los del canal principal.
- **Ciudades solo de Colombia.** En otro país, `find_stores` y `estimate_delivery` necesitan las de `Settings.Cities`. El
  campo `bogota` de una definición también viene de ahí.
- **Todavía de todo el programa:** `spec.Words`, los mensajes de los errores, `browser.ProductPages` y las funciones de
  `mapping.Register`.
- **El paquete `browser`** espera un servicio de navegador aparte para todo lo que vaya más allá de las formas
  rápidas de aprender una tienda. Ese servicio aún no está publicado.
- **Las páginas que no están en UTF-8** se leen, y se buscan, en la codificación que declaran. Una que no declara ninguna y no está
  en UTF-8 se lee como windows-1252, así que no se entiende una en japonés o en ruso que no diga nada. En los enlaces de una
  página en otra codificación, las letras sin escapar después del `?` se toman como UTF-8.
- **Palabras pegadas.** En árabe y hebreo el artículo y algunas preposiciones son parte de la palabra: `قاهرة` no encuentra
  `القاهرة`. Tampoco `Muenchen` encuentra `München`.
- **Siete idiomas.** En una página en otro, el motor no sabe qué campos de un formulario piden datos personales, ni qué botón
  paga. [Agrega sus palabras](words.es.md) antes de dejar que un agente envíe formularios allí.
- **Reconocer no es leer.** `detect` nombra más de veinte sistemas; el motor lee cuatro.
- **Tiendanube solo tiene búsqueda y productos.** Faltan las categorías y el carrito, una búsqueda da la primera página de
  resultados, y de una tienda que vende en varios países solo se lee el principal.
  Un tema que no marque sus productos como los demás parece una búsqueda sin resultados.
- **Solo lectura, por diseño.** El motor no inicia sesión, no compra y no reserva. Eso no está en esta hoja de ruta.

## Cómo ayudar

Elige una fila que diga «siguiente» o «planeado» y abre un issue. Una plataforma o un sector es JSON:
mira [Extender el motor](extending.es.md).
