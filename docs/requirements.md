Status: active

# Requirements

## Dashboard guard

The dashboard guard checks every request the companion's dashboard server receives. `<port>` is the port the dashboard listens on. The guard compares `Host` and `Origin` values exactly and case-sensitively. An `Origin` of `null` is not an allowed value.

## Scenarios

| ID | Example | Given | When (actor and command) | Then (outcome, or "none") |
| --- | --- | --- | --- | --- |
| GUARD-1 | The one when a rebound domain reads the API | the dashboard listens on `<port>` | a client sends `GET /api/providers` with `Host: attacker.example:<port>` | HTTP 403, and the handler does not run |
| GUARD-2 | The one when a web page rewrites a provider's base URL | `openrouter` has the base URL `https://openrouter.ai/api/v1` | a page sends `POST /api/providers/openrouter` with `Host: 127.0.0.1:<port>`, `Origin: https://attacker.example`, `Content-Type: text/plain` and the body `{"base_url":"https://attacker.example/v1"}` | HTTP 403, and `openrouter` keeps `https://openrouter.ai/api/v1` |
| GUARD-3 | The one when an external mod writes without an `Origin` | `openrouter` has the base URL `https://openrouter.ai/api/v1` | a script sends the GUARD-2 request with no `Origin` | none: the request is served as before the guard |
| GUARD-4 | The one when a sandboxed page writes with a `null` origin | `openrouter` has the base URL `https://openrouter.ai/api/v1` | a page sends the GUARD-2 request with `Origin: null` | HTTP 403, and `openrouter` keeps `https://openrouter.ai/api/v1` |
| GUARD-5 | The one when a foreign page reads | the dashboard listens on `<port>` | a page sends `GET /api/providers` with `Host: 127.0.0.1:<port>` and `Origin: https://attacker.example` | none: the request is served as before the guard |

## Requirements

- A request whose `Host` is not `localhost:<port>` or `127.0.0.1:<port>` gets HTTP 403 and changes nothing, whatever its method. Check: the tests named for `GUARD-1`.
- A request whose method is not `GET`, `HEAD` or `OPTIONS` and whose `Origin` is present and is not `http://localhost:<port>`, `http://127.0.0.1:<port>` or `http://localhost` gets HTTP 403 and changes nothing. Check: the tests named for `GUARD-2`, `GUARD-4` and `GUARD-5`, and the probe's guard check.
- A request without an `Origin` whose `Host` is allowed is served as before the guard. Check: the tests named for `GUARD-3`, and the probe's guard check.
