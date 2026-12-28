# services/core/record/admission

Date: 2026-12-06 · Status: built and tested; used by `cmd/core` to answer "was this event really appended for this tenant?"

## What this is for

The orchestrator needs to confirm that a Record event it is told about exists in the tenant's chain and to learn a few facts about it. `Reader.Lookup(ctx, tenantID, eventID)` finds one event through the tenant's own `record_read` login, verifies the chain first, and returns `Found`: event type, tenant, principal, correlation, the payload's `request_id`, and whether an `INPUT_RECEIVED` was spoken (`Spoken`: its recorded channel is anything but `text`, so a missing channel is not taken for typed input; AMB-04, REQ-AMB-007). It decides nothing; the orchestrator compares those facts with the session and turn.

## Tasks and requirements

- STM-01 – Investigation projection (A161, A169 are the rulings that name this reader) – Done (tasks.csv)
- PERD REQs in code: REQ-AUD-001. SoT: INV-12 (identity comes only from the session), INV-30. DEBT-04 (database binds the tenant) is a debt entry.
- REQ-SEC-004 and REQ-STM-001 are cited in the old README; the code cites only REQ-AUD-001.

## What is done

- `admission.go`: one read-only REPEATABLE READ transaction, `chain.VerifyRows` before any row is trusted, `ErrNotFound` for both an absent ID and another tenant's event.
- `cmd/core` builds `orchestrator/portadapters/admissions.Port{Reader: &admission.Reader{DBs: records}}` (`cmd/core/compose.go`, `recorder.go`), so the adapter the old README called "not here" exists.
- Tests in `admission_test.go` (signed events need the signing extension, which the CI database has).

## What is not done

- A keyed read: the whole chain is read on every lookup, the same debt as the input gateway's index. The old README says a keyed read function is a migration (owner C2/EL); no such migration is recorded.

## Blockers and constraints

- Protected path `/services/core/record/` (CODEOWNERS), Tier 1. INV-12, INV-30.
- Imports limited to `platform/*`, `internal/contracts` and `record/chain`.

## What it needs

A per-tenant `record_read` pool (set by `NOEMA_RECORD_READ_DSN_DIR`, see `cmd/core/recordpools.go`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/chain` | `ReadChain`, `VerifyRows` | [../chain](../chain/README.md) |
| `record/reconstruct` | supplies the `TenantDBs` type | [../reconstruct](../reconstruct/README.md) |
| Orchestrator admissions adapter | caller | [../../orchestrator/portadapters/admissions](../../orchestrator/portadapters/admissions/) |
| `cmd/core` | composition root | [../../cmd/core](../../cmd/core/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./record/admission/`. Needs PostgreSQL.

## Sources and gaps

Read: old README, `admission.go`, `cmd/core/compose.go`, tasks.csv. Not recorded: whether the keyed-read migration is planned.
