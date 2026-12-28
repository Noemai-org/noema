# benchmark/hostility_proxy/internal/config

Date: 2026-12-06 · Status: built Go package with tests; part of the hostility proxy

## What this is for
Reads the proxy's settings from environment variables and files. Secrets are read from files named by `*_FILE` variables, never from a value in the environment. It refuses to load unless the profile is a bench, ci or test profile.

## Tasks and requirements
- ENV-09 – Hostility proxy – Done per tasks.csv (REQ-ENV-005, REQ-ENV-004, REQ-ENV-006).
- REQ-ENV-005; PERD §65.1.

## What is done
`config.go`: `Config`, `Load(getenv, readFile)`, `Upstreams` (one `HOSTILITY_PROXY_UPSTREAM_<NAME>` per upstream the route table names), `OSEnv`, `OSReadFile`. Variables seen in the code: `HOSTILITY_PROXY_PROFILE`, `_DATA_LISTEN`, `_CONTROL_LISTEN`, `_CONTROL_BIND_VIA`, `_CONTROL_PORT`, `_ROUTES_FILE`, `_FIXTURES_DIR`, `_NUMBER_KEY_FILE`, `_BENCH_TOKEN_FILE`. `config_test.go`.

## What is not done
Nothing recorded as missing.

## Blockers and constraints
- Profile guard: the proxy never starts outside bench, ci or test (PERD §65.1).
- No secret in an environment value (AGENTS section 10, AGENT-13).
- Go standard library only (AGENT-14); no `any` shortcuts in domain code (AGENTS section 7). Internal package: importable only inside this module.

## What it needs
The rest of the proxy module; no external service.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| deploy/compose | Sets the variables and mounts the secret files | [hostility-proxy.yml](../../../../deploy/compose/services/hostility-proxy.yml) |
| cmd/hostility-proxy | Calls `Load` at start | [README](../../cmd/hostility-proxy/README.md) |
| internal (index) | Parent index | [README](../README.md) |
| CI | Build and test workflow | [hostility-proxy.yml](../../../../.github/workflows/hostility-proxy.yml) |

## How to run its tests
`make env-proxy-test` (Makefile), or `cd benchmark/hostility_proxy && go test -race ./internal/config/...`.

## Sources and gaps
Read: `config.go` package comment and exported names, the test file name, the proxy README. Not recorded: a test count or coverage figure.
