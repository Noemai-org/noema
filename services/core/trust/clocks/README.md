# services/core/trust/clocks

Date: 2026-12-06 · Status: built: clock evaluation and priority routing

## What this is for

Many decisions depend on a deadline, for example how long a request has been open. This package takes a clock definition from the pack and a start time, and says whether the clock is not started, running, at risk or breached. It also maps a breached clock to a priority and an owner queue. The Trust intake (step T12) and the Record writer call it.

## Tasks and requirements

- TRU-06 – Clocks and SLA evaluation: transaction time, complaint time, configured SLA (SYNTHETIC), elapsed ... – tasks.csv says In progress (blocked: true)
- PERD REQs in code: REQ-TRU-006, REQ-ENV-003, REQ-OPS-003. PERD §23.5 (routing) is cited in `routing.go`.
- Rulings cited as interim in source comments: A632, A640, A644.

## What is done

- `Evaluate(clock, anchor, now, atRisk)` returns the status of one clock (`clocks.go`); an unstarted clock is NOT_STARTED, never assumed.
- `Prioritise` maps a status to a priority and an owner queue from a pack lookup, and `Evaluation.EventPayload` gives the clock for the Record event, without the routing: it stays in the pack and is never recorded (A1862, A1887) (`routing.go`).
- Tests: `clocks_test.go`, `routing_test.go`.
- Used by `trust/intake` (T12), `trust/intakeadapters`, `trust/recorder` and `cmd/core`.

## What is not done

- `trust/intake` calls `clocks.Evaluate` and `clocks.Prioritise` at T12 (`steps_t10_t12.go`, `sla_evaluations.go`). `trust/recorder` writes one `SLA_EVALUATED` for each evaluated clock, with the decision (`sla_decision.go`, `sla_event.go`).
- Pack data for the at-risk fraction and the routes: the `trust/intakeadapters` source says the pack had none when it was written; whether that is still true is not recorded here.

## Blockers and constraints

- No wall clock: time comes from the caller (INV-21, `platform/clock`).
- Thresholds and routes are pack data, never literals here (REQ-OPS-003, AGENT-16). Trust import rules and the protected path apply.

## What it needs

- Pack clock definitions and the at-risk fraction as data.
- The blocker of TRU-06 (tasks.csv: In progress, blocked true; not named).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust/intake | calls Evaluate at T12 | [services/core/trust/intake/README.md](../intake/README.md) |
| trust/intakeadapters | supplies the Clocks port | [services/core/trust/intakeadapters/README.md](../intakeadapters/README.md) |
| trust/recorder | records the SLA event | [services/core/trust/recorder/README.md](../recorder/README.md) |
| platform/clock | the only time source | [services/core/platform/clock/README.md](../../platform/clock/README.md) |
| packs | clock data | [packs](../../../../packs) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |

## How to run its tests

From `services/core/`: `go test -race ./trust/clocks/` (the command in the earlier `trust/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). No database needed.

## Sources and gaps

- Read: `doc.go`, `clocks.go`, `routing.go`, test names, importers.
- The priority a case already has is not read by T12: no port and no evidence mapping gives it. Within one decision the priority is never lowered from clock to clock.
