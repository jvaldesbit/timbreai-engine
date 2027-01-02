<p align="center">
  <a href="architecture.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

# Arquitectura

El motor tiene tres clases de datos y un intérprete.

```
 definición (una por sitio)     herramientas (una por sector)   plataforma (una por sistema de tiendas)
        │ cómo se lee el sitio          │ qué hacen las herramientas    │ cómo se leen todas sus tiendas
        └──────────────┬────────────────┴───────────────┬───────────────┘
                       ▼                                ▼
                 mapping: compila expresiones, sigue los pasos, lee las filas
                       │
                       ▼
                 fetch: HTTP protegido      browser: opcional, para páginas que lo necesitan
```

Una plataforma y un archivo de herramientas responden preguntas distintas: cómo se lee un sitio, que es tecnología, y qué puede
hacer un agente allí, que es una industria. Mira [Dos preguntas, dos archivos](roadmap.es.md#dos-preguntas-dos-archivos).

## Paquetes

| Paquete | Qué es |
|---|---|
| `engine` (raíz) | `Engine`: agregar definiciones, listar las herramientas de un sitio, usar una. `Core`: la base sobre la que está hecho, para programas cuyas definiciones dicen más o cuyas reglas cambian mientras corren |
| `spec` | Los tipos: `Definition`, `Toolset`, `Platform`, `Rules`, `ToolResult`, errores. También los archivos de herramientas y plataformas que trae el motor |
| `mapping` | El intérprete: expresiones, funciones, formatos de página, pasos |
| `fetch` | El cliente HTTP: solo direcciones públicas, límites de tamaño, sin proxy |
| `shop` | Lo que las plataformas de tiendas necesitan en código: carritos, sedes, envío |
| `browser` | Descubre cómo busca una tienda; abre páginas que solo muestran datos en un navegador |
| `detect` | Dice con qué está hecho un sitio, con firmas guardadas como datos |
| `scan` | Dice qué datos publica una página y escribe un borrador de su definición, para que una persona lo revise |
| `openapi` | Las mismas acciones por HTTP simple, con su documento OpenAPI |
| `poppy` | El documento de descubrimiento que los agentes personales buscan en `/.well-known/poppy.json` |
| `ucp` | Las tiendas como un solo catálogo para agentes de compras, por el [Universal Commerce Protocol](ucp.es.md): buscar y consultar. Un programa agrega su carrito o su compra |
| `mcp` | `http.Handler` que sirve un motor por el Model Context Protocol |
| `cmd/timbre` | Un programa pequeño: `check`, `try`, `serve`, `detect`, `scan` |

## Cómo recibe un sitio sus herramientas

1. Un archivo de herramientas declara **lecturas**: formas con nombre, como `tracking` con los campos `status`,
   `place`, `date`.
2. Una definición dice cómo responde su sitio algunas de esas lecturas, y un archivo de plataforma cómo las responden todos los sitios
   de un sistema. Una tienda puede tener los dos: entonces la definición va primero, lectura por lectura, y la plataforma da las demás.
3. Cada herramienta tiene una o más **formas** (`ways`), y cada forma necesita algunas lecturas. A un sitio se le
   ofrece una herramienta cuando puede responder todas las lecturas de al menos una forma.

Así, una definición nunca nombra una herramienta, y un archivo de herramientas nunca nombra un sitio.
`mapping/agnostic_test.go` falla si el intérprete nombra un sector.

## Cómo corre una herramienta

`Engine.Use` encuentra el sitio, elige la primera forma que el sitio puede cumplir y sigue sus pasos: leer el sitio,
calcular algo, detenerse y pedirle al agente un dato que falta, responder. Las lecturas se guardan unos minutos, para
que muchos agentes preguntando lo mismo no se vuelvan muchas visitas.

## Lo que a propósito no está aquí

Iniciar sesión en sitios, guardar credenciales, hacer pedidos, una base de datos, un programador de tareas y un
catálogo de sitios. El motor es una librería: no guarda nada y no corre nada por su cuenta. Eso le corresponde al
programa que lo usa.
