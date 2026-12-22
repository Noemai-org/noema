# benchmark/hostility_proxy/internal/plan

Date: 2026-12-06 · Status: built Go package with tests; part of the hostility proxy

## What this is for
Reads a fault plan and decides, call by call, which fault the proxy applies. It refuses a plan it cannot apply exactly (an unknown effect, a target and operation with no route, a match key the route cannot supply, a missing fixture) so nothing is silently skipped. Faults not meant for the proxy are counted as ignored.

## Tasks and requirements
- ENV-09 – Hostility proxy – Done per tasks.csv (REQ-ENV-005, REQ-ENV-004, REQ-ENV-006).
- REQ-ENV-004, REQ-ENV-005; PERD §37.1.

## What is done
`plan.go`: `Plan`, `Fault`, `ClockBlock`, `Advance`, `Env`, `Compiled`, `Parse`, `Engine` (`NewEngine`, `Load`), `Effect`, `Decision`. Tests read the contract fixtures and check the effect lists against `fault-plan.v2.json`.

## What is not done
Nothing recorded as missing.

## Blockers and constraints
- Contracts `fault-plan.v1.json` and `fault-plan.v2.json` are the source; changes follow AGENT-15.
- A seeded draw gives the same decisions for the same plan and seed (REQ-ENV-004).
- Go standard library only (AGENT-14); no `any` shortcuts in domain code (AGENTS section 7). Internal package: importable only inside this module.

## What it needs
The rest of the proxy module; no external service.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| contracts | Fault-plan schemas | [contracts/schemas](../../../../contracts/schemas) |
| internal/routes | Plan checks targets and operations against the route table | [README](../routes/README.md) |
| internal/proxy | Calls the engine on every request | [README](../proxy/README.md) |
| internal (index) | Parent index | [README](../README.md) |
| CI | Build and test workflow | [hostility-proxy.yml](../../../../.github/workflows/hostility-proxy.yml) |

## How to run its tests
`make env-proxy-test` (Makefile), or `cd benchmark/hostility_proxy && go test -race ./internal/plan/...`.

## Sources and gaps
Read: `plan.go` package comment and exported names, the test file name, the proxy README. Not recorded: a test count or coverage figure.
