<p align="center">
  <b>🇺🇸 English</b> · <a href="CONTRIBUTING.es.md">🇨🇴 Español</a>
</p>

# Contributing

Thank you for helping. Every kind of help counts: reporting a bug, improving a sentence in the docs, writing a toolset
for a trade nobody covered, or fixing the interpreter.

## Ways to help

| You have | Do this |
|---|---|
| 5 minutes | Star the repo, report a bug, fix a typo |
| An hour | Take an issue labeled [`good first issue`](https://github.com/jvaldesbit/timbreai-engine/labels/good%20first%20issue) |
| An afternoon | Write a toolset or a platform file. They are JSON: no Go needed |
| More | Pick something from the [roadmap](docs/roadmap.md) and open a discussion first |

Questions and ideas go in [Discussions](https://github.com/jvaldesbit/timbreai-engine/discussions). Bugs and concrete
proposals go in [Issues](https://github.com/jvaldesbit/timbreai-engine/issues).

## Set up

You need Go 1.26 or later.

```sh
git clone https://github.com/YOUR-USER/timbreai-engine
cd timbreai-engine
make check        # format, vet and tests: what CI runs
make lint         # static analysis, as CI runs it
```

Tests never touch the network, so they run anywhere.

## Making a change

1. **Say what you will do.** Comment on the issue, or open one. For anything bigger than a small fix, wait for a
   maintainer to agree on the approach before writing code.
2. **Branch** from `main`: `git switch -c fix-tracking-dates`.
3. **Change it, with a test.** A bug fix comes with a test that failed before.
4. **Run `make check`.**
5. **Open a pull request.** Say what changes and why. Small pull requests get reviewed faster.

A maintainer answers within a week. If nobody does, mention it in the pull request: it is fine to ask.

### What happens to your pull request

- **The first time, you sign the [CLA](CLA.md).** The `cla` check of the pull request says how: one comment with a
  sentence. It is once, for all your contributions.
- **The checks wait for a maintainer the first time.** GitHub does not run them on a newcomer's pull request until a
  maintainer allows it. You do not have to do anything.
- **Your pull request is the one that gets merged**, as one commit with your name on it. We do not close it to open
  a copy of our own. If it needs small changes, a maintainer suggests them or pushes them to your branch, which you
  allow by leaving "Allow edits by maintainers" checked.
- **It is merged when** every check passes, a maintainer approved it and the CLA is signed.

### Commit messages

One line that says what the change does, in the imperative: `Read prices written with a comma`. Add a body when the
why is not obvious. No prefixes are required.

## Rules of the house

- **Code and comments are in English.** Docs are in English and Spanish: when you change one, change the other, or
  say in the pull request that you need help with the translation.
- **Keep the engine agnostic.** If what you add names a trade or a site, it belongs in a toolset or a definition, not
  in Go. `mapping/agnostic_test.go` checks this.
- **Read only.** The engine does not sign in, buy, book or send. Changes that make it do so will not be merged.
- **No getting around blocks.** No CAPTCHA solving, no hiding who is asking, no ignoring a site that says no.
- **Tests do not touch the network.** See `engine_test.go` for a `Sender` that answers from a map.
- **Public API changes** need a line in `CHANGELOG.md`.

## Definitions of real sites

Example definitions in this repository are for made-up sites, or for sites that publish an open API or gave
permission. If you propose one, say in the pull request which it is and link to the site's terms.

## Recognition

Everyone who gets a pull request merged appears in the [contributors](README.md#contributors) of the README and in
the notes of the next release.

## Security

Do not open a public issue for a vulnerability. See [SECURITY.md](SECURITY.md).

## Conduct

By taking part you agree to the [Code of Conduct](CODE_OF_CONDUCT.md).

## License

What you contribute is published under the [Apache License 2.0](LICENSE), the same as the project, and you keep the
copyright of what you write. The [CLA](CLA.md) you sign on your first pull request also lets the maintainer offer the
project under other terms; it takes nothing away from what is already open.
