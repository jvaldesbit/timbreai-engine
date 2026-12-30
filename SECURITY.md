<p align="center">
  <b>🇺🇸 English</b> · <a href="SECURITY.es.md">🇨🇴 Español</a>
</p>

# Security

## Reporting a problem

Please report vulnerabilities privately through
[GitHub security advisories](https://github.com/jvaldesbit/timbreai-engine/security/advisories/new), not in a public
issue. Say what you found, how to reproduce it and what it lets somebody do. You will get an answer as soon as we can.

## What the engine defends against

The engine reads pages that strangers control, with definitions that may also come from strangers.

| Risk | What is done |
|---|---|
| A definition or a page sends requests to an internal address | `fetch` refuses private, local and link-local addresses, checks the address it actually connects to, and follows no proxy |
| A value from a site changes where a request goes | Values are escaped in addresses, and a request stays on the site of its definition |
| A definition runs code or reads secrets | Definitions are data. Expressions cannot reach the network, the disk, the environment or the clock |
| A site answers with something huge | Answers are cut at a size limit |
| A page tells the model what to do | The engine cannot prevent it: **you** must give answers to your model as untrusted information |

## What is up to you

- Treat everything a tool returns as untrusted text.
- If strangers choose which sites are read, add your own rate limits.
- If you replace the HTTP client with `engine.WithSender`, keep the guarantees above.
- Set `UserAgent` in the settings of the engine so a site can tell who is asking.
