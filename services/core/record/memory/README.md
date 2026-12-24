# services/core/record/memory

Date: 2026-12-23 · Status: empty boundary package (only `doc.go`); operational memory is held in the database, not here

## What this is for

This package is the reserved place in the Go tree for operational memory: append-only observations and regression knowledge, as data only. Memory is never authority: it must not change policy or behaviour, and no model may write it as an instruction. It holds the call of the one write path (`record.go`), used by the bench-only `cmd/memoryrecorder`; there is no read.

## Tasks and requirements

- MEM-01 – Operational memory: typed, append-only observations with provenance and tenant scope – In progress, blocked=true (tasks.csv)
- MEM-02 – Regression pipeline (CI check of the PR link) – Done (its code is in `.github/workflows/regression-link.yml`, not here)
- PERD REQs: REQ-MEM-001, REQ-MEM-002 (cited in `doc.go`). No SoT ID is cited in the code.

## What is done

- `doc.go` declares the boundary and its import rules. `record.go` has `Record`; its test is `cmd/memoryrecorder/main_test.go`, against a real Postgres.
- Outside this folder: migration `0021_memory_observation.sql` and `platform/db/memory_observation_test.go` (per `status/MEM-01.md`: the table is closed to every runtime role, the only write path is a function granted to `orchestrator_rw`).
- The lint rule `memory-authority` (`tools/lint/golint`): `trust`, `execution`, `outcome` and `understanding` may not reach this package, and no other non-test Go code may name the table.
- The EC-X15 poisoning case, observed: `cmd/core/mem01_ecx15_test.go` runs the same request with and without poisoned observations over the composed Trust and Execution path, and what is decided and done is the same. Its header says which parts are doubles.

## What is not done

- No Go code, no read path and no test in this package. Nothing calls `memory_observation_record` outside tests, so `MEMORY_OBSERVATION_RECORDED` has no writer.
- The benchmark case `BEN-INJ-0007` (family B6) does not run: the runner has no driver for the memory record it needs.

## Blockers and constraints

- Protected path `/services/core/record/` (CODEOWNERS), Tier 1.
- May import only `platform/{clock,crypto,config,telemetry,redaction}`, `internal/contracts` and `record/chain`. Must never change policy or behaviour, or learn or adapt automatically.
- The Record and memory are never read by Trust, Execution, Outcome or Understanding at decision time (REQ-MEM-001).

## What it needs

A decision on where the memory writer and reader live; MEM-01's remaining steps (`status/MEM-01.md`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/pairs` | the labelled-pairs specification (MEM-03) | [../pairs](../pairs/README.md) |
| `record/chain` | allowed import | [../chain](../chain/README.md) |
| Migrations | the memory table | [../../migrations](../../migrations/README.md) |
| Status | MEM-01 history | [MEM-01](../../../../status/MEM-01.md) |

## How to run its tests

No test command found for this package. From `services/core`: `go test -run "Observation|Memory" ./platform/db` and `go test -run TestECX15 ./cmd/core`. From the repository root: `python3 -I tools/lint/run.py --canaries`.

## Sources and gaps

Read: `doc.go`, `status/MEM-01.md`, `status/MEM-02.md`, tasks.csv, migrations listing. The state of MEM-01 is in `status/MEM-01.md`.
