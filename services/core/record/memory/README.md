# services/core/record/memory

Date: 2026-12-24 · Status: one function, `Record`, the call of the database's write path; operational memory is held in the database, not here

## What this is for

This package is the reserved place in the Go tree for operational memory: append-only observations and regression knowledge, as data only. Memory is never authority: it must not change policy or behaviour, and no model may write it as an instruction. It holds the call of the one write path (`record.go`), used by the bench-only `cmd/memoryrecorder`; there is no read.

## Tasks and requirements

- MEM-01 – Operational memory: typed, append-only observations with provenance and tenant scope – In progress, blocked=true (tasks.csv)
- MEM-02 – Regression pipeline (CI check of the PR link) – Done (its code is in `.github/workflows/regression-link.yml`, not here)
- PERD REQs: REQ-MEM-001, REQ-MEM-002 (cited in `doc.go`). No SoT ID is cited in the code.

## What is done

- `doc.go` declares the boundary and its import rules. `record.go` has `Record`; its test is `cmd/memoryrecorder/main_test.go`, against a real Postgres.
- Outside this folder: migration `0021_memory_observation.sql` and `platform/db/memory_observation_test.go` (per `status/MEM-01.md`: the table is closed to every runtime role, the only write path is a function granted to `orchestrator_rw`).

## What is not done

- No read path. `status/MEM-01.md` (2026-11-07) says "step 2a in review; MEM-01 is not Done". The "done when" (lint and test prove Trust never reads memory; the EC-X15 poisoning case changes no permission) is not recorded as observed.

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

No test command found for this package. The database test is `platform/db/memory_observation_test.go` (`go test ./platform/db`).

## Sources and gaps

Read: `doc.go`, `status/MEM-01.md`, `status/MEM-02.md`, tasks.csv, migrations listing. Not recorded: the current MEM-01 state after 2026-11-07.
