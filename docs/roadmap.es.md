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
| **Plataformas**: los sistemas con que se hacen los sitios | Una firma para nombrarla, un archivo de plataforma para reconocer sus sitios y leerlos | Dos archivos JSON. Un carrito todavía es [código](extending.es.md#una-plataforma-nueva-tecnología) |
| **Industrias**: lo que un tipo de sitio deja hacer | Un archivo de herramientas por sector | Un archivo JSON |
| **Países**: idioma, moneda, direcciones, hora | Un archivo por país y ajustes por motor, nada fijo en el código | Un archivo JSON |

El motor se mantiene agnóstico. Una prueba falla si el intérprete nombra un sector o un sitio, y otra si algo
fuera de los datos de cada país y de cada idioma nombra un país, una ciudad o una moneda.

## Dos preguntas, dos archivos

Hay dos cosas fáciles de confundir, porque a las dos se les dice «soportar» un sitio:

- **¿Cómo se lee este sitio?** Eso es tecnología, y la respuesta es una **plataforma**: Shopify, VTEX, WooCommerce, Tiendanube.
  Un archivo de [`spec/platforms`](../spec/platforms) lee todas las tiendas hechas con ese sistema.
- **¿Qué puede hacer un agente aquí?** Eso es una industria, y la respuesta es un **archivo de herramientas**: tiendas, cines,
  envíos, trámites. Un archivo de [`spec/toolsets`](../spec/toolsets) dice qué piden y qué responden las herramientas de ese
  sector, sea cual sea el sitio.

Se combinan. Una farmacia en VTEX es la plataforma `vtex` con las herramientas `shop`:

| Qué es (herramientas) | En una plataforma con archivo | Con su propia definición | Escaneado con `timbre scan` |
|---|---|---|---|
| Tienda, farmacia o supermercado (`shop`) | ✅ nada que escribir | ✅ | un borrador para `shop` |
| Sedes y oficinas (`places`) | aún sin archivo de plataforma | ✅ | un borrador para `places` |
| Cine (`cinema`) | aún sin archivo de plataforma | ✅ | solo como lista: un borrador para `records` |

Un sitio puede tener las dos cosas: una tienda en una plataforma con archivo suma sus sedes con
[una definición](definitions.es.md#una-tienda-con-lecturas-propias), y tiene las herramientas de ambas.

Un borrador es una definición que una persona todavía tiene que revisar. Hoy los quince archivos de plataforma sirven a las
herramientas `shop` y a ninguna otra.

¿Cuál necesito?

- **Un sitio en un sistema que el motor lee:** nada. El motor solo necesita [un aprendiz](extending.es.md#tiendas-sin-definición).
- **Un sitio en uno de esos sistemas, con algo que su plataforma no da:** [una definición](definitions.es.md#una-tienda-con-lecturas-propias) solo con eso.
- **Otro sitio de un sector que ya conoce:** [una definición](definitions.es.md), un archivo pequeño para ese sitio.
- **Un sistema que aún no lee:** [un archivo de plataforma](extending.es.md#una-plataforma-nueva-tecnología).
- **Un sector que aún no conoce:** [un archivo de herramientas](extending.es.md#un-archivo-de-herramientas-nuevo-industria), y una definición por sitio.

Los países y los protocolos son otras dos preguntas, aparte de estas: dónde está la gente, y cómo llega un agente al motor.

## Plataformas

La tecnología: cómo se lee un sitio. El motor reconoce un sistema con `detect`, y lo lee cuando tiene su archivo de plataforma.

| Sistema | Reconocido | Leído sin definición |
|---|---|---|
| Shopify | ✅ | ✅ por su entrada UCP |
| VTEX | ✅ | ✅ |
| WooCommerce | ✅ | ✅ |
| Tiendanube / Nuvemshop | ✅ | ✅ |
| Adobe Commerce (Magento) | ✅ | ✅ por su GraphQL |
| PrestaShop | ✅ | ✅ desde la versión 1.7; una combinación a la vez |
| Jumpseller | ✅ | ✅ por su entrada MCP pública; sin ella, búsqueda y productos por sus páginas, en los temas que los marcan como los oficiales |
| BigCommerce | ✅ | ✅ productos con sus opciones, en sus temas Stencil; también la búsqueda, donde la tienda deja entrar visitas automáticas |
| OpenCart | ✅ | ✅ búsqueda y productos, en el tema por defecto de las versiones 2.3 a 4.1 y en los que los marcan como él. Cada tienda escribe su propio texto para lo que no tiene en existencia: donde no dice ni sí ni no, como `2-3 Days`, `available` viene vacío |
| Shopware | ✅ | ✅ versión 6, en las tiendas que conservan su propia vitrina; una variante a la vez |
| Wix Stores | ✅ | ✅ productos con sus opciones, en un dominio propio; búsqueda solo donde el sitio tiene la app Wix Site Search en `/search`, y a menudo solo sus tres primeros productos. Sus páginas se leen hasta los 8 MiB, porque su servidor escribe en ellas los datos de toda la página |
| Odoo | ✅ | ✅ búsqueda y productos, en las versiones 16 a 19; todas las variantes en la 19, y la que se muestra en las demás, cuyas páginas no dicen si hay: su `available` viene vacío |
| Salesforce Commerce Cloud | ✅ | planeado |
| SAP Commerce | ✅ | planeado |
| Mercado Shops | ✅ | planeado |
| Ecwid | ✅ | ✅ sus Instant Sites, en `company.site` o en un dominio propio: productos con sus opciones, precio y existencias, las categorías que el sitio muestra primero, y los primeros productos de cada una. Sin búsqueda por palabras: su `robots.txt` la cierra a los programas. Una tienda que los scripts dibujan dentro de otro sitio se reconoce y no se lee |
| Squarespace | ✅ | ✅ productos con sus variantes, y los productos de una página de tienda, por su dirección, en los temas que los marcan como las versiones 7.0 (Brine) y 7.1. Sin búsqueda por palabras: su `robots.txt` la cierra a los programas |
| Webflow Ecommerce | ✅ | ✅ productos con sus opciones y el precio de su variante predeterminada, los productos de cualquier página que los liste, y las categorías que enlaza la portada. Los precios de las otras variantes no están en la página. Sin búsqueda por palabras: donde el sitio la tiene, no da precios |
| VTEX FastStore | ✅ como VTEX | ✅ como VTEX, en las tiendas cuyo propio dominio responde su catálogo; los productos también por los enlaces de sus páginas, que terminan en el id de una variante, menos los traducidos |
| Tiendas «headless» de otros sistemas | a lo sumo por su framework, como Next.js | no: [qué funciona hoy](#tiendas-headless) |

### Tiendas headless

En una tienda «headless» la vitrina es una aplicación aparte, y el sistema que hay detrás puede ser cualquiera. No hay un archivo para todas, porque
nada en sus direcciones ni en sus datos es común. Lo que el motor puede hacer hoy:

- **Cuando la vitrina deja pasar la API pública de su sistema**, y su portada tiene una señal de ese sistema, el archivo de plataforma la lee
  como a cualquier otra tienda. FastStore es ese caso. Su `/api/graphql` no se usa: solo acepta consultas registradas cuando se
  construye cada tienda, por un hash que cambia con ellas.
- **Sin definición**, el aprendiz puede encontrar la búsqueda, por un formulario o mirando la página en un navegador, y leer sus resultados
  de esa llamada, o del JSON-LD, el `__NEXT_DATA__` o los enlaces de la página. Entonces solo hay `search_site`.
- **Con una definición**, `jsonld` lee los productos que una página describe para los buscadores, y `script` con la clave `__NEXT_DATA__`
  o `state` los datos que trae para sus propios scripts. [`timbre scan`](scanning.es.md) escribe el primer borrador, y
  [`timbre scan -browser`](scanning.es.md#un-borrador-desde-un-navegador) encuentra las llamadas de datos que la página hace a su propio dominio.

Lo que no puede: saber qué sistema hay detrás de una vitrina que no lo dice, llamar a una API en otro dominio o que pida una clave, ni llenar un carrito
ahí. El JSON-LD suele traer un solo precio y no todas las variantes, y lo que hay en `__NEXT_DATA__` cambia cuando la tienda cambia su aplicación.

## Industrias

Lo que un agente puede hacer en un sitio, sin importar con qué esté hecho.

| Sector | Herramientas | Estado |
|---|---|---|
| Tiendas | `shop` | ✅ |
| Envíos | `shipments` | ✅ |
| Cines | `cinema` | ✅ |
| Entidades públicas y trámites | `procedures` | ✅ |
| Viajes | `trips` | ✅ |
| Hoteles y alojamiento | `hotels` | ✅ |
| Sedes y oficinas | `places` | ✅ |
| Talleres de carros | `workshops` | ✅ |
| Precios mayoristas | `wholesale` | ✅ |
| Cualquier lista o tabla, sin importar el tema | `records` | ✅ |
| Planes móviles y chips (SIM) | `mobile`; los teléfonos son `shop` | ✅ planes y precios; cobertura de un lugar, planeado |
| Restaurantes | `restaurants`, con `places` para las sedes y los horarios | ✅ |
| Citas de salud | `health`: solo lo que es público, y nada de un paciente | ✅ |
| Eventos y boletas | `events` | ✅ |
| Bancos y seguros | `finance`: solo lo que está publicado, sin consejos y sin nada de una persona | ✅ |
| Empleo, vivienda y vehículos | `jobs`, `homes`, `vehicles`: no se postulan a nada ni contactan a nadie | ✅ |

**Las farmacias y los supermercados no faltan.** Son tiendas, y `shop` ya les sirve como a cualquier otra tienda.
Lo planeado es solo lo que los hace distintos:

| Sector | Funciona hoy con | Planeado además |
|---|---|---|
| Farmacias | ✅ `shop`, y `pharmacy` para existencias por sede y farmacias de turno | nada más por ahora |
| Supermercados | ✅ `shop`, `grocery` para el precio en una tienda o una zona y los horarios de entrega y de recogida, y `check_branch_stock` de `pharmacy` para existencias por tienda | nada más por ahora |

## Países

El motor se separó de un producto que atiende a Colombia. Para servir en todo el mundo necesita:

- [x] Ajustes por motor y no variables de paquete: país, idioma, zona horaria, identidad del agente
- [x] Categorías y ciudades como configuración, no como listas fijas
- [x] Precios con su moneda, y números y horas leídos y escritos como en cada país
- [x] Buscar, comparar y escribir direcciones con textos en cualquier escritura
- [ ] Teléfonos y direcciones completas por país, además de la ciudad, la región y el código postal
- [x] Las palabras que el motor reconoce en una página, y las que prueba el aprendiz de tiendas, [como datos de cada idioma](words.es.md)
- [x] Lo que dice el motor, en cada motor y en cualquier idioma, [como datos](messages.es.md)
- [ ] Palabras de más idiomas que español, inglés, portugués, alemán, francés, italiano y algo de japonés
- [x] Ciudades, unidades y categorías de un país [como datos](extending.es.md#un-país-nuevo), y lo que cada sitio dice de las suyas
- [x] Definiciones de ejemplo y pruebas con sitios de al menos cinco países

## Escanear un sitio que nadie describió

- [x] Decir con qué está hecho un sitio (`detect`, 0.3)
- [x] Aprender el buscador de una tienda de una plataforma conocida
- [x] Encontrar solo los datos públicos de una página: JSON incrustado, datos estructurados, tablas ([`scan`](scanning.es.md))
- [x] Proponer la definición de un sitio, para que una persona la revise
- [ ] Leer lo que una página pide después de cargar, en un navegador, y proponer una definición a partir de esas llamadas ([#68](https://github.com/jvaldesbit/timbreai-engine/issues/68))
- [ ] Notar cuándo un sitio cambió y decir qué se rompió

## Protocolos

- [x] MCP (0.1)
- [x] Documento de descubrimiento Poppy (0.2)
- [x] OpenAPI, HTTP simple (0.3)
- [x] [Servidor UCP](ucp.es.md) para agentes de compras: buscar y consultar el catálogo, por REST y MCP
- [ ] En UCP, las opciones de un producto una por una, recorrer una categoría sin palabras y versiones anteriores del protocolo
- [ ] `llms.txt` y tarjetas de agente, donde ayuden a que un agente encuentre el motor

## Límites conocidos hoy

- **Ciudades de nueve países.** [`spec/places`](../spec/places) tiene las principales de Alemania, Argentina, Brasil, Chile,
  Colombia, España, Estados Unidos, México y Perú. En otro país, da las tuyas en `Settings.Cities`. Sin ellas, una transportadora
  acepta cualquier texto como ciudad, `estimate_delivery` pide el código postal y `find_stores` no se ofrece. En un archivo,
  `note` dice qué códigos no ha revisado nadie.
- **Unidades.** Los pesos y las medidas se piden en las unidades del motor, y cada sitio los recibe en las suyas. Dos son siempre
  las mismas, como dice su nombre: `distance_km` en `find_stores` y el cilindraje de un motor, en cc.
- **Una entrega se pregunta en el país del motor**, no en el de la tienda.
- **Una moneda puede ser una suposición.** VTEX no la dice en sus productos: es la de la definición o la de la receta, y si no,
  la del país del motor, hasta que un carrito le pregunta a la tienda. Las otras plataformas dicen la suya. Un `$` solo en una
  página deja la moneda vacía.
- **El canal de ventas de VTEX va en el carrito y en sus precios.** La búsqueda, los productos y el
  estimado de entrega son los del canal principal.
- **Habla tres idiomas:** español, inglés y portugués. Para otro, [agrega lo que dice](messages.es.md); mientras tanto habla en inglés.
  Las notas de `timbre scan` sobre lo que no pudo leer, y lo que está mal en una definición o una regla, son para quien las
  escribe y siguen en inglés.
- **El paquete `browser`** espera un servicio de navegador aparte para todo lo que vaya más allá de las formas
  rápidas de aprender una tienda. Ese servicio aún no está publicado.
- **Las páginas que no están en UTF-8** se leen, y se buscan, en la codificación que declaran. Una que no declara ninguna y no está
  en UTF-8 se lee como windows-1252, así que no se entiende una en japonés o en ruso que no diga nada. En los enlaces de una
  página en otra codificación, las letras sin escapar después del `?` se toman como UTF-8.
- **Palabras pegadas.** En árabe y hebreo el artículo y algunas preposiciones son parte de la palabra: `قاهرة` no encuentra
  `القاهرة`. Tampoco `Muenchen` encuentra `München`.
- **Siete idiomas.** En una página en otro, el motor no sabe qué campos de un formulario piden datos personales, ni qué botón
  paga. [Agrega sus palabras](words.es.md) antes de dejar que un agente envíe formularios allí.
- **Reconocer no es leer.** `detect` nombra más de veinte sistemas; el motor lee quince, y las que tú [agregues](extending.es.md#una-plataforma-nueva-tecnología). De esos, `detect` dice también si la página muestra una tienda que se lee.
- **Los carritos son código.** Los de VTEX, Shopify y WooCommerce, y las sedes y los envíos de VTEX, son Go. Una plataforma agregada como
  datos tiene búsqueda, productos y lo demás que lea su archivo, sin carrito.
- **Tiendanube solo tiene búsqueda y productos.** Faltan las categorías y el carrito, una búsqueda da la primera página de
  resultados, y de una tienda que vende en varios países solo se lee el principal.
  Un tema que no marque sus productos como los demás parece una búsqueda sin resultados.
- **Solo lectura, por diseño.** El motor no inicia sesión, no compra y no reserva. Eso no está en esta hoja de ruta.

## Cómo ayudar

Elige una fila que diga «siguiente» o «planeado» y abre un issue. Una plataforma o un sector es JSON:
mira [Extender el motor](extending.es.md).
