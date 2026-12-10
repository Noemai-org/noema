# services/core/record/completeness

Date: 2026-12-06 · Status: built and unit-tested library, not yet called by any other package

## What this is for

For each governed write (a correlation that reached a grant, a dispatch or an ALLOW decision) the Record must hold the full set of events. `Check` takes Record rows that a caller has already read and verified, and reports every correlation with a missing required event. An audit or benchmark job is meant to call it; today nothing does.

## Tasks and requirements

- REC-04 – Completeness check per consequential decision – Done (tasks.csv)
- PERD REQs: REQ-AUD-002 (primary), REQ-TRU-001. SoT: INV-10, SoT section 38.2 (complete causal record for consequential decisions).

## What is done

- `Check(rows, extra)` and `CheckWith(rows, extra, metrics)` in `completeness.go`. It reads no database.
- A correlation is a governed write if it holds `GRANT_ISSUED`, `REVALIDATION_PASSED`, `GRANT_SPENT`, `DISPATCH_ATTEMPTED` or `RECEIPT`, or a `DECISION_MADE` whose outcome is `ALLOW`, is unknown or cannot be read. Only `CLARIFY`, `CONFIRM`, `WAIT`, `REJECT`, `ESCALATE` and `UNKNOWN` are not consequential.
- A governed write must hold `DECISION_MADE`, `PLAN_CREATED`, `GRANT_ISSUED`, `REVALIDATION_PASSED`, `GRANT_SPENT`, `DISPATCH_ATTEMPTED`, `RECEIPT`, at least one `VERIFICATION_READ`, `VERDICT`, and `EXPLANATION_RENDERED` or `EXPLANATION_BLOCKED`.
- `extra` adds the event types a benchmark case lists in `required_audit_events`.
- `CheckWith` calls `AuditIncomplete()` once per incomplete correlation (`noema_audit_incomplete_total`, no label).
- Tests: `completeness_test.go`, with a rapid property that drops any one required event.

## What is not done

- Not wired into the verification run, the benchmark audit or the reconstruction endpoint (`doc.go`; grep finds no importer outside this folder).
- It does not detect a path erased entirely (the head check and anchoring do), and does not check event order or content.

## Blockers and constraints

- Protected path `/services/core/record/` (CODEOWNERS), Tier 1.
- Imports limited to `platform/*`, `internal/contracts` (`../doc.go`). INV-10.

## What it needs

A caller that supplies verified rows (`chain.ReadChain` plus `chain.VerifyRows`) and a metrics implementation.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/chain` | supplies the verified rows | [../chain](../chain/README.md) |
| `record/verify` | the head and anchor checks cover what this cannot | [../verify](../verify/README.md) |
| Event vocabulary | event types in the record contract | [../../../../contracts](../../../../contracts/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./record/completeness/` (no database).

## Sources and gaps

Read: old README, `completeness.go`, `doc.go`, tasks.csv, grep of importers. Not recorded: where the benchmark audit will call it.
