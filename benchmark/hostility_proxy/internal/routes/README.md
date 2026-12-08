# benchmark/hostility_proxy/internal/routes

Date: 2026-12-06 · Status: built Go package with tests; part of the hostility proxy

## What this is for
The proxy's allowlist. Only a request that matches a route is forwarded, and only to the upstream that route names, so the proxy can never be an open relay. A route also names the logical service and operation a fault plan addresses it by, and which request attributes a fault may match on.

## Tasks and requirements
- ENV-09 – Hostility proxy – Done per tasks.csv (REQ-ENV-005, REQ-ENV-004, REQ-ENV-006).
- REQ-ENV-001, REQ-ENV-005.

## What is done
`routes.go`: `Table` (`Parse`, `Match`, `Lookup`, `UpstreamNames`), `Route` (`Extract`), `Page`, `EventFeed`. The tables are data in `../../config/routes.json` and `routes.standin.json`.

## What is not done
The sample table is SYNTHETIC and follows no real partner interface; it is to be replaced when the partner OpenAPI is frozen (REQ-ENV-001).

## Blockers and constraints
- Anything not in the table, and every HEAD, is a 404 that never reaches an upstream.
- The stand-in table has no principal attribute on purpose (the proxy holds no principal key).
- Go standard library only (AGENT-14); no `any` shortcuts in domain code (AGENTS section 7). Internal package: importable only inside this module.

## What it needs
The rest of the proxy module; no external service.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| config (data) | The route tables | [routes.json](../../config/routes.json) |
| internal/plan | Validates plans against the table | [README](../plan/README.md) |
| internal (index) | Parent index | [README](../README.md) |
| CI | Build and test workflow | [hostility-proxy.yml](../../../../.github/workflows/hostility-proxy.yml) |

## How to run its tests
`make env-proxy-test` (Makefile), or `cd benchmark/hostility_proxy && go test -race ./internal/routes/...`.

## Sources and gaps
Read: `routes.go` package comment and exported names, the test file name, the proxy README. Not recorded: a test count or coverage figure.
