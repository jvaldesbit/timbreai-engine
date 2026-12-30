<p align="center">
  <a href="SECURITY.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

# Seguridad

## Reportar un problema

Reporta las vulnerabilidades en privado, con los
[avisos de seguridad de GitHub](https://github.com/jvaldesbit/timbreai-engine/security/advisories/new), no en un issue
público. Cuenta qué encontraste, cómo se reproduce y qué le permite hacer a alguien. Respondemos tan pronto como
podamos.

## De qué se defiende el motor

El motor lee páginas que controlan desconocidos, con definiciones que también pueden venir de desconocidos.

| Riesgo | Qué se hace |
|---|---|
| Una definición o una página manda consultas a una dirección interna | `fetch` rechaza direcciones privadas y locales, revisa la dirección a la que de verdad se conecta y no sigue proxies |
| Un valor de un sitio cambia a dónde va una consulta | Los valores se escapan en las direcciones, y una consulta no sale del sitio de su definición |
| Una definición ejecuta código o lee secretos | Las definiciones son datos. Las expresiones no pueden usar la red, el disco, el entorno ni el reloj |
| Un sitio responde algo enorme | Las respuestas se cortan en un límite de tamaño |
| Una página le dice al modelo qué hacer | El motor no puede evitarlo: **tú** debes darle las respuestas a tu modelo como información no confiable |

## Lo que te toca a ti

- Trata todo lo que devuelve una herramienta como texto no confiable.
- Si desconocidos eligen qué sitios se leen, pon tus propios límites de uso.
- Si reemplazas el cliente HTTP con `engine.WithSender`, conserva las garantías de arriba.
- Pon `UserAgent` en los ajustes del motor para que un sitio sepa quién pregunta.
