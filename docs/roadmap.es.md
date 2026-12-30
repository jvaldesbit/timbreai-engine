<p align="center">
  <a href="roadmap.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

# Hoja de ruta

El motor se separó de un producto que atiende a Colombia, y algo de eso todavía se nota. Esta lista dice lo que no
está hecho, para que nadie se entere por las malas.

## Límites conocidos en la 0.1

- **Las categorías son fijas.** La `category` de una definición debe ser una de `spec.CatalogCategories`.
- **Algunos archivos de herramientas suponen Colombia**: la lista de ciudades de unos campos, la zona horaria por
  defecto (`mapping.Zone`) y palabras en español que prueba el aprendiz de tiendas.
- **Ajustes globales.** `fetch.UserAgent`, `spec.AgentProfile`, `spec.Country`, `spec.Language` y `mapping.Zone` son
  variables de paquete, y las herramientas en uso se comparten entre todos los motores de un proceso.
- **El paquete `browser`** espera un servicio de navegador aparte para todo lo que vaya más allá de las formas rápidas
  de aprender una tienda. Ese servicio aún no está publicado.
- **Sin servidor UCP.** Se sirven Poppy y MCP; UCP solo se habla con las tiendas Shopify.

## Lo que sigue

- [ ] Categorías y ciudades como configuración
- [ ] Ajustes por motor en lugar de variables de paquete
- [ ] Publicar el servicio de navegador
- [x] Documento Poppy (0.2)
- [ ] Manejador de UCP
- [ ] Explorar un sitio que nadie describió y proponer acciones
- [ ] Más definiciones de ejemplo, de sitios con API abierta
- [ ] JSON Schema para definiciones, herramientas y plataformas
