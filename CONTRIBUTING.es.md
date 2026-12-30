<p align="center">
  <a href="CONTRIBUTING.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

# Contribuir

Gracias por ayudar. Toda ayuda cuenta: reportar un error, mejorar una frase de la documentación, escribir las
herramientas de un sector que nadie ha cubierto o arreglar el intérprete.

## Formas de ayudar

| Tienes | Haz esto |
|---|---|
| 5 minutos | Dale una estrella al repo, reporta un error, corrige un texto |
| Una hora | Toma un issue marcado [`good first issue`](https://github.com/jvaldesbit/timbreai-engine/labels/good%20first%20issue) |
| Una tarde | Escribe un archivo de herramientas o de plataforma. Son JSON: no hace falta Go |
| Más | Elige algo de la [hoja de ruta](docs/roadmap.es.md) y abre primero una discusión |

Las preguntas y las ideas van en [Discussions](https://github.com/jvaldesbit/timbreai-engine/discussions). Los errores
y las propuestas concretas van en [Issues](https://github.com/jvaldesbit/timbreai-engine/issues). Puedes escribir en
español o en inglés.

## Preparar el entorno

Necesitas Go 1.26 o posterior.

```sh
git clone https://github.com/TU-USUARIO/timbreai-engine
cd timbreai-engine
make check        # formato, revisión y pruebas: lo mismo que corre el CI
make lint         # análisis estático, como lo corre el CI
```

Las pruebas nunca tocan la red, así que corren en cualquier parte.

## Hacer un cambio

1. **Di qué vas a hacer.** Comenta en el issue, o abre uno. Para algo más grande que un arreglo pequeño, espera a que
   un mantenedor esté de acuerdo con el enfoque antes de escribir código.
2. **Crea una rama** desde `main`: `git switch -c fix-tracking-dates`.
3. **Haz el cambio, con su prueba.** Un arreglo trae una prueba que antes fallaba.
4. **Corre `make check`.**
5. **Abre un pull request.** Di qué cambia y por qué. Los pull requests pequeños se revisan más rápido.

Un mantenedor responde en máximo una semana. Si nadie lo hace, dilo en el pull request: está bien preguntar.

### Qué pasa con tu pull request

- **La primera vez firmas el [CLA](CLA.es.md).** La revisión `cla` del pull request dice cómo: un comentario con una
  frase. Es una sola vez, para todos tus aportes.
- **La primera vez las revisiones esperan a un mantenedor.** GitHub no las corre en el pull request de alguien nuevo
  hasta que un mantenedor lo permite. No tienes que hacer nada.
- **Se fusiona tu pull request**, como un solo commit a tu nombre. No lo cerramos para abrir una copia nuestra. Si
  necesita cambios pequeños, un mantenedor los sugiere o los sube a tu rama, cosa que permites dejando marcado
  «Allow edits by maintainers».
- **Se fusiona cuando** pasan todas las revisiones, un mantenedor lo aprobó y el CLA está firmado.

### Mensajes de commit

Una línea en inglés que diga qué hace el cambio, en imperativo: `Read prices written with a comma`. Agrega un cuerpo
cuando el porqué no sea obvio. No se exigen prefijos.

## Reglas de la casa

- **El código y sus comentarios van en inglés.** La documentación está en inglés y en español: si cambias una, cambia
  la otra, o di en el pull request que necesitas ayuda con la traducción.
- **El motor no conoce sectores.** Si lo que agregas nombra un sector o un sitio, va en un archivo de herramientas o
  en una definición, no en Go. `mapping/agnostic_test.go` lo revisa.
- **Solo lectura.** El motor no inicia sesión, no compra, no reserva y no envía. No se aceptan cambios que lo hagan.
- **Sin evadir bloqueos.** Nada de resolver CAPTCHAs, esconder quién pregunta o ignorar a un sitio que dice que no.
- **Las pruebas no tocan la red.** En `engine_test.go` hay un `Sender` que responde desde un mapa.
- **Los cambios en la API pública** llevan una línea en `CHANGELOG.md`.

## Definiciones de sitios reales

Las definiciones de ejemplo de este repositorio son de sitios inventados, o de sitios que publican una API abierta o
dieron permiso. Si propones una, di en el pull request cuál es el caso y enlaza las condiciones del sitio.

## Reconocimiento

Toda persona a la que se le acepta un pull request aparece en los [colaboradores](README.es.md#colaboradores) del
README y en las notas de la siguiente versión.

## Seguridad

No abras un issue público para una vulnerabilidad. Mira [SECURITY.es.md](SECURITY.es.md).

## Conducta

Al participar aceptas el [Código de conducta](CODE_OF_CONDUCT.md).

## Licencia

Lo que aportas se publica bajo la [Licencia Apache 2.0](LICENSE), la misma del proyecto, y conservas los derechos de
autor de lo que escribes. El [CLA](CLA.es.md) que firmas en tu primer pull request le permite además al mantenedor
ofrecer el proyecto bajo otros términos; no le quita nada a lo que ya está abierto.
