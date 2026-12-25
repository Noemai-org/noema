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

- Wired (24 Dec 2026, CAP-01): `cmd/core` builds one circuit for each tenant and capability from the served packs, for the four write capabilities (`execution/controller`) and for the evidence reads. An open circuit voids a write's grant before it is dispatched, with the reason `CIRCUIT_OPEN` (record-event minor 4.14; `WRITES_DISABLED` stays for the switch, and for a capability with no circuit), and gives UNAVAILABLE evidence on a read. Each change of state is a `CIRCUIT_STATE_CHANGED` event.
- **The state lives in one process, in memory.** Two core processes each have their own circuits: one can refuse while the other still calls, so a target that is down is called up to `MinSamples` times by each. A restart starts every circuit CLOSED with an empty window, even when it was OPEN a moment before. The Record keeps the changes; nothing reads them back into a circuit. To see the state of a running fleet, read each process's latest `CIRCUIT_STATE_CHANGED` event, not one of them.
- When a served pack lacks its limits, that side runs with no circuit and the core says so once at start-up: `no circuit guards some or all calls`, with `side` (writes or reads) and `part` (served_pack, descriptor_limits or execution_limits_file).
- What counts (25 Dec 2026): a call that met its own timeout counts against the target; a call the caller cancelled is given back and counts neither way, so a user who hangs up cannot open the tenant's circuit; a call that panicked is given back, so a probe that panicked leaves the probe slot free. Example: a probe is in flight, the caller closes the page, and the next call is the new probe.
- Not guarded: the case reads, the read of a target's version and the reads of held nodes.
- CAP-03 (Retry-After, backoff) is another task.

## Blockers and constraints

- The import rules in `execution/doc.go`: Execution may import `platform/*`, `internal/contracts`, `adapters` and `evidence`; it must never import `trust` or `outcome` internals, a model or provider client, or an adapter for a prohibited capability (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- `MinSamples` and `Cooldown` have no default: a threshold is a policy decision (AGENT-16, REQ-AGT-005).
- Time only through the clock interface; no float.

## What it needs

- Nothing in code. The numbers are the packs' (`MinSamples`, `Cooldown` and the window are the Architect's: AGENT-16).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| execution/limits | loads the policy that feeds it | [services/core/execution/limits/README.md](../limits/README.md) |
| execution/registry | holds descriptors with the limits | [services/core/execution/registry/README.md](../registry/README.md) |
| execution/controller | caller on the write side | [services/core/execution/controller/README.md](../controller/README.md) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test -race ./execution/breaker/` (the command in the earlier `execution/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). No database; a simulated clock.

## Sources and gaps

- Read: earlier README, `doc.go`, function list, importer grep, tasks.csv.
