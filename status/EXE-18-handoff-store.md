# Session 2026-12-24 · EXE-18 (the once-only opening of a handoff)

## Audit and overlap
| Item | On `main` | Built here |
|---|---|---|
| A once-only store of openings, in one transaction with HANDOFF_OPENED (A1891, A1906 Q5) | No | Migration 0090 `handoff_opened`, `orchestrator/handoff/openstore` |
| A second opening changes nothing | No | The row is the key; the first opening is returned |
| Another tenant's operator is refused | No | The tenant is the login's; not found, with nothing written |
| Loading, listing or prefetching writes nothing | No list route exists | No read path reaches `openstore`; the database gives the writing functions to the admin login alone |
| A SHADOW handoff is never opened | No | Refused by the store and by the database, when the decision event carries `mode` |

Overlap: migrations 0074, 0080 to 0084 and 0100 to 0109 are held by open pull requests, so this takes 0090. The open route is IO's (noema#1685, `cmd/ops`). Stacked on noema#1696.

## Session summary
- What changed: the migration, the store, its tests and the README.
- Why: a console-only handoff is delivered only when an operator opens it (A1879).
- Risks, and how they are contained: an opening nobody made would move an investigation to ESCALATED. The row must agree with its Record event on handoff, operator and time, for every writer.
- Tests added (REQ-TRU-010, REQ-SEC-004, REQ-AUD-001, INV-12, INV-30, EC-E16): `orchestrator/handoff/openstore/store_test.go`.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants, each caught: SHADOW allowed in the store, and in the database; the tenant comparison dropped; a second opening appends again; no lock; any decision outcome counts as a handoff; a decision Trust did not write counts; the row not bound to its event's time, handoff or operator; the row editable.
- Boundary and fault cases: empty, malformed, wildcard and trailing-line references; a service, an approver and an empty operator; eight openings at once; the Record refuses the event; the caller rolls back; another tenant's login, whichever tenant it names; an event written past the store.
- What this does not prove: no code writes `mode` on the decision event yet, so the SHADOW refusal is proved with a synthetic event only.
- Local database runs used PostgreSQL 16.16 with the repository's vendored pgsodium; the 17.11 result is CI's.

## Pre-work for the next agent
- Exact next step: the tenant's channel setting, then the delivery status and the list read.
- Files to read first: `services/core/orchestrator/handoff/README.md`. Do not touch: `record-event.v3.json`.
