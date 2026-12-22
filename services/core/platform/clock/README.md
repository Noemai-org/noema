# services/core/platform/clock

Date: 2026-12-06 · Status: built (system and manual clocks)

## What this is for

All time in the core comes through a `Clock` so that runs can be replayed and tests can control time (INV-21). `clock.System` reads the wall clock in UTC; `clock.Manual` is a simulated clock a test can advance. Almost every package that needs "now" takes a `Clock`: `cmd/core`, `trust/intake`, `record/chain`, `edge/session` and others. The lint forbids `time.Now` outside this package.

## Tasks and requirements

- PLT-07 – Clock interface with wall and simulated sources – Done (tasks.csv)
- DATA-02 – Money and time representation tests – Backlog (tasks.csv; `clock_property_test.go` cites it, so the code is ahead of the plan)
- PLT-01 – skeleton – Done
- PERD: REQ-ENV-003, REQ-DATA-002. SoT: INV-21.

## What is done

`clock.go`: `Clock` interface, `System` (UTC), `Manual` with `NewManual` and `Advance`. `clock_property_test.go`: every instant is UTC and the manual clock never runs backwards.

## What is not done

No timezone handling or per-tenant zone here. Scheduled or simulated-speed sources beyond `Manual` are not present.

## Blockers and constraints

May import only the standard library. Must never be bypassed (no `time.Now` or `time.Since` elsewhere). Label every simulated clock SYNTHETIC (AGENTS section 10).

## What it needs

Nothing outstanding.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `platform/ids` | takes a clock for the ULID time | [ids](../ids/) |
| `cmd/core` | injects `clock.System{}` | [cmd/core](../../cmd/core/) |
| `record/chain`, `trust`, `edge`, `orchestrator` | callers | [record](../../record/) |
| Lint | forbids clock reads elsewhere | [tools/lint](../../../../tools/lint/) |
| CI | `core` and `arch-lint` workflows | [core.yml](../../../../.github/workflows/core.yml), [arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |

## How to run its tests

`cd services/core && go test ./platform/clock/...`.

## Sources and gaps

Read: `doc.go`, `clock.go`, test names, old README. The old README and `doc.go` call this an "empty boundary package"; the code is built. The `doc.go` comment itself is stale and is not edited here (README-only task).
