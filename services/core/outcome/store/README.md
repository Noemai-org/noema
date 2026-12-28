# services/core/outcome/store

Date: 2026-12-06 · Status: built: Postgres adapter as the outcome_rw role

## What this is for

This is Outcome's door to the database. It loads the receipt a verification starts from and writes a verdict, its recovery request, its watch and their Record events in one transaction, through one database function. Outcome has no other write path, and its login is mapped to one tenant.

## Tasks and requirements

- OUT-01 – Outcome Verifier: settle window – tasks.csv says Done
- SEC-08 – Tenant isolation: cross-tenant reads, writes, grants and Record queries all refused – tasks.csv says In progress (blocked: true)
- REC-08 – Authenticated Record writers: each power signs each event (Ed25519, JCS, including the previous hash) – tasks.csv says Done
- EXE-08 – W4: database-side verification of receipts with the approved extension – tasks.csv says In progress (blocked: true)
- OUT-03 – Temporal workflows: outcome watch (schedule, time limit), confirmation expiry, recovery, callback ... – tasks.csv says Backlog
- LANE-5: cited in the code; no row in tasks.csv.
- PERD REQs in `doc.go`: REQ-VER-001, REQ-VER-003, REQ-VER-004, REQ-AUD-001, REQ-SEC-004.

## What is done

- The remedy's post-remedy watch (`remedy_watch.go`; OUT-06 slice 3 round 3, A1132, A1147). `Store.Watcher` and `FindingStore.Watcher` (an `outcome/postremedy.Writer` on the same pool and appender) open the watch with `Writer.OpenIn` in the SAME transaction: `RecordVerdict` after the VERDICT event (and the recovery and watch events), only when the verdict is ACHIEVED and `Write.RemedyWatch` is set (never for UNKNOWN, NOT_ACHIEVED or PENDING_EXTERNAL, whatever the Write says); `FindingStore.Record` after the finding and its slot finding, only for a FOUND finding that carries `Write.Watch` (set by `effectfinding.Writer` only when that read makes the verdict ACHIEVED: the remedy reaching ACHIEVED late, A985). A watch that cannot open fails the transaction: no verdict, no finding, no event. A store asked for a watch with no `Watcher` stores nothing. The composition supplies, per remedy: the decision, slot key and epoch, grant, `opens_at`, the window (pack data) and the first read of the original (`verifier.RemedyWatch`, `verifier.OriginalRead`); none has a default.
- `FindingStore.Find` and `FindingStore.Record` (`finding.go`; OUT-06 slice 2, A1091): `Record` is one transaction on Outcome's own login that appends the `VERIFICATION_READ` (4.2, `core-outcome`) first and then calls `effect_slot_record_effect_finding` with the event as its read reference; if either fails, both are rolled back, and a duplicate of the finding id is `effectfinding.ErrAlreadyRecorded`. `Find` reads the tenant's chain as its `record_read` login, verifies it and answers from the event. Tests: `finding_test.go`.
- `Store.LoadReceipt`, `FindVerdict`, `RecordVerdict` (`store.go`); `VerdictsByCorrelation` (`verdicts.go`, A1181: the tenant's verdicts of one correlation, oldest first, read-only); `Reader.Load` builds the request facts (`reader.go`).
- The database function `outcome_record_verdict` is the only write path (`doc.go`); a login not mapped to a tenant stores nothing (`boundary_test.go`, `tenant_binding_test.go`).
- The operator alert (RCV-02; PERD 30.2, A1964): a verdict of UNKNOWN, or one whose reason is POSTCONDITION_UNVERIFIED, writes one `OPS_ALERT_RAISED` event in the verdict's transaction, after RECOVERY_REQUESTED. It names the verdict (`object_ref`) and has no payload, so no contract changes. If it cannot be written, nothing is (EC-E16). Any other verdict raises none (`ops_alert_test.go`). Who receives it, and how, is not built (OD-P-71, DEBT-02).
- Migration 0048 reads the intent epoch for the verification (A798, `migration_test.go`).
- Tests: `ops_alert_test.go`, `remedy_watch_test.go`, `flow_test.go`, `cleanup_test.go`, `main_test.go`, `world_test.go`, `reader_test.go`.

## What is not done

- The watch of a PENDING_EXTERNAL verdict is stored as a row only; durable watches are OUT-03 (Backlog).
- `cmd/core` does not build either `Watcher` and nothing supplies `RemedyWatch` yet.

## Blockers and constraints

- The import rules in `outcome/doc.go`: Outcome may import `platform/*`, `internal/contracts` and `evidence` for its own reads; it must never import `trust` or `execution` internals, a model or provider client (INV-01, SoT §51). The verifier must not import anything under `trust/` or `evidence/` (the verifier-independence lint, INV-04). The CI check is `arch-lint.yml`.
- Must never import trust, execution or evidence, write a table directly, or hold a credential other than `outcome_rw`'s (`doc.go`).
- Migrations are forward-only and never edited after merge.

## What it needs

- A reachable PostgreSQL for the tests; per-login secrets (SEC-15, Backlog).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| outcome/verifier | its `Store` port | [services/core/outcome/verifier/README.md](../verifier/README.md) |
| outcome/request | its Reader's output | [services/core/outcome/request/README.md](../request/README.md) |
| record/chain | appends Record events | [services/core/record/chain/README.md](../../record/chain/README.md) |
| migrations | `outcome_record_verdict` and tables | [services/core/migrations](../../migrations) |
| cmd/core | builds the store | [services/core/cmd/core](../../cmd/core) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## How to run its tests

From `services/core/`: `go test ./outcome/store/` (the command in the earlier `outcome/README.md`, which runs against a real PostgreSQL through `internal/testpg`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). Tests that need PostgreSQL build a throwaway database through `internal/testpg`; they need a reachable PostgreSQL server. 

## Stored receipt alarm (OBS-06, A1790(a); interim, relayed; migration 0102)

`Store.RaiseStoredReceiptInvalid` appends ONE SECURITY_EVENT SIGNATURE_INVALID (written by `core-outcome`, object the receipt, payload `cause`, `receipt_id`, `attempt`) for a stored receipt that failed re-verification, once per receipt: it inserts a row in `outcome_receipt_refusal` (primary key tenant and receipt, insert-only, row security forced, `outcome_rw` alone) and appends the event in one transaction. A second or a concurrent call finds the row and appends nothing; a failed append rolls the row back, so a retry writes the event. Tests: `receipt_refusal_test.go`, `receipt_refusal_real_test.go`.

## Sources and gaps

- Read: `doc.go`, function list, test list, importers.
- Not recorded: the exact tables the function writes (see migrations).
