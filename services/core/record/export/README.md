# services/core/record/export

Date: 2026-12-06 · Status: built and tested library; no caller in this repository yet

## What this is for

`AuditRecordOf(ctx, db, Session, correlationID)` turns one correlation of one tenant's Record into the neutral `audit_record` of `benchmark-arm-result.v1`: per step the time, step name, actor, evidence ids, input and output digests, decision and outcome, plus a digest of the whole. The Noema arm runner of the benchmark is meant to call it after a case, so the scorer reads only the result and never the Record (INV-22). It is a library function, not an HTTP route (ruling A109).

## Tasks and requirements

- REC-09 – Noema record export (A109) – Done (tasks.csv)
- REC-08 – Authenticated Record writers – Done (the old README notes the export stays "consistent, not authenticated" until it closes)
- EDG-01 – mentioned in a comment only – In progress, blocked=true
- PERD REQs: REQ-AUD-003, REQ-BEN-001, REQ-BEN-009, REQ-SEC-004. SoT: INV-11, INV-12, INV-22.

## What is done

- `AuditRecordOf` reads the tenant's chain in one read-only REPEATABLE READ transaction, checks the first event's tenant equals the session's (`ErrTenantMismatch`), verifies the chain (`ErrIntegrity` on a break) and builds the entries from those same rows.
- One entry per Record event of the case, in chain order, `seq` renumbered from 1. 13 system-level event types are left out (`table.go`, `leftOut`); an unmapped type is `ErrUnmapped`.
- `outputs_digest = sha256(JCS(["noema/record-export/v1", event_id, payload_hash]))` (A115); `inputs_digest` chains to the previous entry. `evidence_ids` are `tc_1`, `tc_2` ... in chain order.
- Digest of the whole: `sha256("noema/audit-export/v1" || 0x00 || JCS(entries))`. No payload text leaves.
- It imports only the standard library, pgx, `platform/crypto` and `record/chain` (a test fails on others). It writes nothing.

## What is not done

- No importer found in the repository (grep of imports): the arm runner does not call it from `services/core`.
- The old README lists a Security Reviewer exposure check as open; the files read do not record that it was done.

## Blockers and constraints

- Protected path `/services/core/record/` (CODEOWNERS), Tier 1. INV-22: nothing from the oracle or held-out set. INV-11, INV-12.
- A route would first need a row in the control-plane matrix (ruling A109, condition 1).

## What it needs

The benchmark arm runner (under `benchmark/`) to call it; the Security Reviewer's exposure check.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/chain` | verified rows | [../chain](../chain/README.md) |
| Benchmark result contract | `benchmark-arm-result.v1` | [../../../../contracts](../../../../contracts/) |
| Benchmark | intended caller | [../../../../benchmark](../../../../benchmark/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./record/export/`. Needs PostgreSQL (`NOEMA_TEST_DATABASE_URL` or binaries).

## Sources and gaps

Read: old README, `doc.go`, `export.go` header, tasks.csv, grep of importers. Not recorded: the PR state (old README said "in review, Draft"; tasks.csv says Done).
