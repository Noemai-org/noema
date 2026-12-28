# services/core/evidence/layer

Date: 2026-12-06 · Status: built and tested; the status function and the item builder of the Evidence Layer

## What this is for

Every fact the core reads gets a status. `AssignStatus` is the one pure function that decides it (KNOWN, STALE, UNAVAILABLE, UNKNOWN or UNAUTHORIZED); absence is never KNOWN. `Builder.Record` assigns the status, hashes the payload, stores the payload and item and appends an `EVIDENCE_READ` event (hash only) in one transaction on the tenant's evidence login. The ports, the injection screen and the reconciler build on it.

## Tasks and requirements

- EVD-01 – Evidence Layer: items, immutable payload rows, FactStatus – Done (tasks.csv)
- EVD-02 – effective freshness (`effectiveLimit` delegates to `freshness.Effective`) – Ready
- PERD REQs: REQ-CTX-001, REQ-CTX-002 (primary), REQ-CTX-004, REQ-CTX-005, REQ-CTX-008. SoT: INV-19, INV-11, INV-23, INV-22. DEBT-04 is a debt entry.

## What is done

- `status.go`: `AssignStatus(Read, Source, now)`, total and deterministic. A value from a corroborating-only source, from authority NONE, or read from the future is UNKNOWN; the rules run most restrictive first. Tests: a table of the PERD section 21.1 rows, 50,000 seeded generated reads, and a Go fuzz target.
- `classify.go`: `ClassifyError` (a source read's error to read class) and `BodyOf`. Since EVD-07 slice 1 both read the generic port's closed failure set (`platform/sourceread`); a connector's error crosses through `sourceread.Carrier`, and this package imports nothing from `adapters`.
- `builder.go`: `Builder.Record`; tables `evidence_item` and `evidence_payload` (migration 0008, insert-only, bound to the login's tenant).
- An item that is no fact and has no event time (a read that failed, timed out or was refused by an open circuit) is effective at its read (CAP-01, 24 Dec 2026). With the zero time it could not be classified, so no UNAVAILABLE snapshot was sealed. A KNOWN item is never given a time.
- Tests include `tables_test.go`, `cleanup_test.go`, `rollback_internal_test.go`.

## What is not done

- INFERRED, AMBIGUOUS and CONTRADICTORY statuses need several items and a reconciliation rule (done in `evidence/reconciler`, not here). AUTHORITATIVE_NEGATIVE is not built: `evidence-item.v1` forbids it.
- `doc.go` still says "empty boundary package" (stale; not edited here).

## Blockers and constraints

- Protected path (CODEOWNERS), Tier 1. Must never write to an enterprise system, decide, or import trust, execution or outcome.
- Decisions D1 to D5 of the EVD-01 card are recorded as reversible.

## What it needs

Pack source descriptors for the `Source` values; a database with the evidence tables.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `evidence/freshness` | supplies the effective limit | [../freshness](../freshness/README.md) |
| `evidence/portread`, `payloadread`, `readseal`, `reconciler` | import this package | [../portread](../portread/README.md) |
| `record/chain` | event append | [../../record/chain](../../record/chain/README.md) |
| Migrations | 0008 tables | [../../migrations](../../migrations/README.md) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./evidence/layer/`; fuzz with `go test -fuzz FuzzAssignStatus ./evidence/layer/`.

## Sources and gaps

Read: old evidence README, `status.go`, `builder.go`, `doc.go`, tasks.csv. Not recorded: slice-by-slice PR numbers beyond those in the old README.
