<p align="center">
  <a href="CONTRIBUTING.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

# Contribuir

Gracias por ayudar. El proyecto es joven: los issues y los pull requests pequeños son la mejor forma de empezar.

## Antes de abrir un pull request

```sh
gofmt -l .          # no imprime nada
go vet ./...
go test ./...
```

- **El código y sus comentarios van en inglés.** La documentación está en inglés y en español: si cambias una,
  cambia la otra.
- **El motor no conoce sectores.** Si lo que agregas nombra un sector o un sitio, va en un archivo de herramientas o
  en una definición, no en Go. `mapping/agnostic_test.go` lo revisa.
- **Solo lectura.** El motor no inicia sesión, no compra, no reserva y no envía. No se aceptan cambios que lo hagan.
- **Sin evadir bloqueos.** Nada de resolver CAPTCHAs, esconder quién pregunta o ignorar a un sitio que dice que no.
- Agrega una prueba de lo que cambias. Las pruebas no deben tocar la red: en `engine_test.go` hay un `Sender` que
  responde desde un mapa.

## Definiciones de sitios reales

Las definiciones de ejemplo de este repositorio son de sitios inventados, o de sitios que publican una API abierta o
dieron permiso. Si propones una, di en el pull request cuál es el caso y enlaza las condiciones del sitio.

## Reportar un problema de seguridad

No abras un issue público. Mira [SECURITY.es.md](SECURITY.es.md).

## Licencia

Al contribuir aceptas que tu trabajo queda bajo la [Licencia Apache 2.0](LICENSE).
