# Governance

How decisions are made here. It is short on purpose, and it will grow with the project.

## Roles

- **Users** use the engine and report what they find.
- **Contributors** have had a pull request merged.
- **Maintainers** review, merge and release. They are listed in [`.github/CODEOWNERS`](.github/CODEOWNERS).

## Decisions

Most decisions happen in the pull request or the issue, by agreement between whoever is taking part. When there is no
agreement, the maintainers decide and write down why.

Changes that break the public API, change the license or change the rules in
[CONTRIBUTING.md](CONTRIBUTING.md#rules-of-the-house) are proposed in a discussion and stay open for at least a week.

## Becoming a maintainer

Contributors who keep sending good work and reviewing other people's are invited by the current maintainers. There is
no number to reach: it is about trust.

## Releases

Versions follow [Semantic Versioning](https://semver.org). A maintainer tags `vX.Y.Z` on `main`, and the release
workflow builds the `timbre` binaries and writes the notes.

## The project and TimbreAI

The engine started inside [TimbreAI](https://timbreai.co), which maintains it and uses it in its service. The engine
is and stays under the Apache License 2.0. TimbreAI's service — its catalog of sites, the accounts of people and its
hosted tools — is a separate product and is not part of this repository.
