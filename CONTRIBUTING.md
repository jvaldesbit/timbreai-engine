<p align="center">
  <b>🇺🇸 English</b> · <a href="CONTRIBUTING.es.md">🇨🇴 Español</a>
</p>

# Contributing

Thank you for helping. This project is young: issues and small pull requests are the best way to start.

## Before you open a pull request

```sh
gofmt -l .          # prints nothing
go vet ./...
go test ./...
```

- **Code and comments are in English.** Docs are in English and Spanish: when you change one, change the other.
- **Keep the engine agnostic.** If what you add names a trade or a site, it belongs in a toolset or a definition, not
  in Go. `mapping/agnostic_test.go` checks this.
- **Read only.** The engine does not sign in, buy, book or send. Changes that make it do so will not be merged.
- **No getting around blocks.** No CAPTCHA solving, no hiding who is asking, no ignoring a site that says no.
- Add a test for what you change. Tests must not touch the network: see `engine_test.go` for a `Sender` that answers
  from a map.

## Definitions of real sites

Example definitions in this repository are for made-up sites, or for sites that publish an open API or gave
permission. If you propose one, say in the pull request which it is and link to the site's terms.

## Reporting a security problem

Do not open a public issue. See [SECURITY.md](SECURITY.md).

## License

By contributing you agree that your work is licensed under the [Apache License 2.0](LICENSE).
