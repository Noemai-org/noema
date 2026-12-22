# benchmark/hostility_proxy/internal/proxy

Date: 2026-12-06 · Status: built Go package with tests; part of the hostility proxy

## What this is for
The core of the hostility proxy: the data-plane handler and the control API. It forwards what the route table lists, rewrites test numbers, injects the faults a PROXY plan names, keeps a trace and a per-route request log, and never marks a response, so the system under test cannot tell an injected fault from a real one.

## Tasks and requirements
- ENV-09 – Hostility proxy – Done per tasks.csv (REQ-ENV-005, REQ-ENV-004, REQ-ENV-006).
- REQ-ENV-002, REQ-ENV-004, REQ-ENV-005; EC-T09, EC-E16; EVD-05 (recorded read-hostility families).

## What is done
`proxy.go` (`Server`, `New`, options, stats), `control.go` (control API: fault plan, clock, reset, numbers map, trace, requests), `state.go`, `effects.go` (the fault effects), `requestlog.go` (per-route request log, first 10000 entries kept), `fixtures.go` (impossible-state fixtures). Tests: `fault_test.go`, `control_test.go`, `corrupt_test.go`, `numbers_test.go`, `request_log_test.go` and `requestlog_*_test.go`, `record_test.go`, `record_standin_test.go`, `record_read_hostility_test.go`, `standin_routes_test.go`, `partner_probe_test.go`, `ten06_test.go`, `at_test.go`, `request_generation_test.go`, `rig_test.go`.

## What is not done
Nothing recorded as missing beyond the module-level gaps in the proxy README.

## Blockers and constraints
- A fault must never mark a response (`TestFaultedResponsesCarryNoMarker`).
- `standin_routes_test.go` reads `synthetic/standin/README.md` and fails if the stand-in's route table and the proxy's drift apart; keep them in step.
- Control API: bench credential only.
- Go standard library only (AGENT-14); no `any` shortcuts in domain code (AGENTS section 7). Internal package: importable only inside this module.

## What it needs
The rest of the proxy module; no external service.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| internal/plan, routes, numbers, jsonx, clock | Used by every request | [internal index](../README.md) |
| synthetic/standin | Its README is read by a drift test | [README](../../../../synthetic/standin/README.md) |
| benchmark/oracle_client | Reads the request log | [README](../../../oracle_client/README.md) |
| internal (index) | Parent index | [README](../README.md) |
| CI | Build and test workflow | [hostility-proxy.yml](../../../../.github/workflows/hostility-proxy.yml) |

## How to run its tests
`make env-proxy-test` (Makefile), or `cd benchmark/hostility_proxy && go test -race ./internal/proxy/...`.

## Sources and gaps
Read: `proxy.go` package comment and exported names, the test file name, the proxy README. Not recorded: a test count or coverage figure.
