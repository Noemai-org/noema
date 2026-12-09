# benchmark/hostility_proxy/internal/clock

Date: 2026-12-06 · Status: built Go package with tests; part of the hostility proxy

## What this is for
The only time source inside the proxy. It is either the host clock or a simulated clock that a fault plan starts and the benchmark runner advances, so stale-read and late-event faults are reproducible. Every clock is SYNTHETIC (REQ-ENV-006).

## Tasks and requirements
- ENV-09 – Hostility proxy – Done per tasks.csv (REQ-ENV-005, REQ-ENV-004, REQ-ENV-006).
- REQ-ENV-003 (simulated time), REQ-ENV-006.

## What is done
`clock.go`: a `Clock` interface, `System`, `Simulated` (`NewSimulated`, `Now`, `Advance`) and `ParseDuration`. `clock_test.go`.

## What is not done
Nothing recorded as missing.

## Blockers and constraints
- All time in the proxy goes through this package; no direct `time.Now` elsewhere is the intent (AGENTS section 7: time only through the clock interface).
- Go standard library only (AGENT-14); no `any` shortcuts in domain code (AGENTS section 7). Internal package: importable only inside this module.

## What it needs
The rest of the proxy module; no external service.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| internal/plan, internal/proxy | Plan starts the clock; proxy reads it for `STALE_READ` and `LATE_EVENT` | [proxy](../proxy/README.md) |
| internal (index) | Parent index | [README](../README.md) |
| CI | Build and test workflow | [hostility-proxy.yml](../../../../.github/workflows/hostility-proxy.yml) |

## How to run its tests
`make env-proxy-test` (Makefile), or `cd benchmark/hostility_proxy && go test -race ./internal/clock/...`.

## Sources and gaps
Read: `clock.go` package comment and exported names, the test file name, the proxy README. Not recorded: a test count or coverage figure.
