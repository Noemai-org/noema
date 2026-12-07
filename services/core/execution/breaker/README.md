# services/core/execution/breaker

Date: 2026-12-06 · Status: built (slice 1): per-capability circuit breaker and rate limit

## What this is for

This package protects a target system from Noema. For each capability it can open a circuit when too many recent calls failed, refuse every call while open, allow one probe after a cooldown, and limit calls per principal per hour. The numbers come from the capability descriptor and pack data; none is a default in code.

## Tasks and requirements

- CAP-01 – Per-capability limits, timeouts and circuit breakers from descriptor data – tasks.csv says In progress (blocked: true)
- CAP-03 – Legacy-API protection: honour Retry-After, jittered exponential backoff on reads, per-target ... – tasks.csv says Backlog (blocked: true)
- PERD REQ: REQ-CAP-003. SoT: ASI08, SoT §43.8, INV-07.

## What is done

- `ParamsOf(descriptor.limits)` reads timeout, rate per principal per hour and the circuit parameters; `error_rate` is a plain decimal, no float.
- `New(clock, params, policy, onChange)` builds a circuit (CLOSED, OPEN, HALF_OPEN); `Allow` refuses with `*OpenError` while open; `NewRateLimiter(...).Allow(principal)`.
- Tests: `breaker_test.go`, `probe_storm_test.go` (a rapid property: no call is allowed while open and before the cooldown).

## What is not done

- Not wired from non-test code: the only importer is `execution/limits`, which itself has no importer.
- Per-tenant keying, recording `CIRCUIT_STATE_CHANGED`, and the controller wiring (an open circuit gives UNAVAILABLE evidence), as in the earlier README; not re-verified beyond the import grep.
- tasks.csv: CAP-01 In progress (blocked true); CAP-03 (Retry-After, backoff) Backlog.

## Blockers and constraints

- The import rules in `execution/doc.go`: Execution may import `platform/*`, `internal/contracts`, `adapters` and `evidence`; it must never import `trust` or `outcome` internals, a model or provider client, or an adapter for a prohibited capability (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- `MinSamples` and `Cooldown` have no default: a threshold is a policy decision (AGENT-16, REQ-AGT-005).
- Time only through the clock interface; no float.

## What it needs

- Pack numbers for `MinSamples`, `Cooldown` and the window; a wiring task into the controller.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| execution/limits | loads the policy that feeds it | [services/core/execution/limits/README.md](../limits/README.md) |
| execution/registry | holds descriptors with the limits | [services/core/execution/registry/README.md](../registry/README.md) |
| execution/controller | intended caller | [services/core/execution/controller/README.md](../controller/README.md) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test -race ./execution/breaker/` (the command in the earlier `execution/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). No database; a simulated clock.

## Sources and gaps

- Read: earlier README, `doc.go`, function list, importer grep, tasks.csv.
- Not recorded: whether the controller wiring is planned under CAP-01 or another task.
