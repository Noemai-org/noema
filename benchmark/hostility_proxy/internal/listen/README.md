# benchmark/hostility_proxy/internal/listen

Date: 2026-12-06 · Status: built Go package with tests; part of the hostility proxy

## What this is for
Opens the control listener on one network only. The proxy sits on two networks: the data plane on the partner network and the control API on the bench network. This package binds the control listener to the single local address that shares a subnet with a host known to be on the bench network only. If that address cannot be found or is not unique, nothing is opened and the proxy does not start.

## Tasks and requirements
- ENV-09 – Hostility proxy – Done per tasks.csv (REQ-ENV-005, REQ-ENV-004, REQ-ENV-006).
- REQ-ENV-005; PERD §65.1.

## What is done
`listen.go`: `Via(host, port)` and `Pick(ips, addrs)`. `listen_test.go`.

## What is not done
Nothing recorded as missing.

## Blockers and constraints
- Fail closed: no address, no start. A caller on the partner network must not be able to connect to the control API (PERD §65.1).
- Go standard library only (AGENT-14); no `any` shortcuts in domain code (AGENTS section 7). Internal package: importable only inside this module.

## What it needs
The rest of the proxy module; no external service.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| cmd/hostility-proxy | Opens the listener at start | [README](../../cmd/hostility-proxy/README.md) |
| deploy/compose | Network layout that this relies on | [hostility-proxy.yml](../../../../deploy/compose/services/hostility-proxy.yml) |
| internal (index) | Parent index | [README](../README.md) |
| CI | Build and test workflow | [hostility-proxy.yml](../../../../.github/workflows/hostility-proxy.yml) |

## How to run its tests
`make env-proxy-test` (Makefile), or `cd benchmark/hostility_proxy && go test -race ./internal/listen/...`.

## Sources and gaps
Read: `listen.go` package comment and exported names, the test file name, the proxy README. Not recorded: a test count or coverage figure.
