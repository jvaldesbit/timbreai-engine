<p align="center">
  <a href="extending.md">🇺🇸 English</a> · <b>🇨🇴 Español</b>
</p>

# Extender el motor

## Un sitio nuevo

Escribe una [definición](definitions.es.md) y agrégala:

```go
err := e.AddJSON(raw)          // o e.Add(spec.Definition{...})
```

`e.Check(d)` dice si está bien escrita sin visitar el sitio. `e.Try(ctx, d)` lee el sitio real y dice cuántas filas
obtuvo cada herramienta.

## Un tipo de herramienta o una plataforma nueva

Parte de los que trae el motor y suma los tuyos:

```go
rules := spec.RuleFiles()

mine, err := spec.ParseToolset(raw)       // tu JSON
rules.Toolsets = append(rules.Toolsets, mine)

p, err := spec.ParsePlatform(raw)
rules.Platforms = append(rules.Platforms, p)

e, err := engine.New(engine.WithRules(rules))
```

Los archivos de [`spec/toolsets`](../spec/toolsets) y [`spec/platforms`](../spec/platforms) son los mejores ejemplos.
[`trips.json`](../spec/toolsets/trips.json) es un sector completo en un solo archivo.

## Una función nueva

Las definiciones llaman funciones en sus expresiones. Agrega las tuyas antes de crear el motor:

```go
mapping.Register("initials", 1, 1, func(in []any) (any, error) {
	var out string
	for _, w := range strings.Fields(mapping.Text(in[0])) {
		out += strings.ToUpper(w[:1])
	}
	return out, nil
})
```

Una función debe ser pura: recibe valores y devuelve uno. No debe usar la red, el disco ni el reloj, porque las
definiciones son datos que pueden venir de gente que no conoces.

## Tu propio cliente HTTP

```go
e, err := engine.New(engine.WithSender(mine))   // implementa shop.Sender
```

El que viene, `fetch.New()`, rechaza direcciones privadas y no sigue proxies. Si lo reemplazas, conserva esas
garantías. En las pruebas, un `Sender` que responde desde un mapa las mantiene fuera de la red: mira
[`engine_test.go`](../engine_test.go).

## Tiendas sin definición

```go
e, err := engine.New(engine.WithLearner(browser.New("", "")))
res, err := e.Use(ctx, "alguna-tienda.com", "search_site", map[string]string{"query": "café"})
```

El aprendiz reconoce las plataformas de tiendas por sus propias direcciones y, si no, prueba con un formulario de
búsqueda sencillo. Lo que aprende es una `spec.Recipe` —un dato, revisado para que no salga del sitio— que el motor
guarda en memoria.

## Ajustes

| Variable | Qué es | Por defecto |
|---|---|---|
| `fetch.UserAgent` | Cómo te identificas ante los sitios | `timbreai-engine/0.1 (+repo)` |
| `spec.AgentProfile` | Dirección de tu perfil UCP. Las tiendas Shopify lo piden | vacío |
| `spec.Country`, `spec.Language` | Lo que se les dice a las tiendas sobre quién pregunta | `US`, `en` |
| `mapping.Zone` | Zona horaria de las fechas que ve la gente | UTC−5 |

Ponlos antes de `engine.New`.
