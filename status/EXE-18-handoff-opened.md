# Session 2026-12-24 · EXE-18 (the HANDOFF_OPENED contract, record-event.v4 minor 4.13)

## Audit and overlap
| Item (A1891) | On `main` | Built here |
|---|---|---|
| A Record event type HANDOFF_OPENED | No | The type, last in v4 and v5, and in v6 |
| The next free minor | 4.7 to 4.12 are held by open pull requests | 4.13 |
| Carries the handoff reference, the operator and the time | No | `handoff_ref` in the payload; `actor` and `at` of the event |
| Copied to v5 and v6 (A1828) | No | Both |
| A compatibility matrix first (A1863) | No | `contracts/README.md`, minor 4.13 |

Overlap: the same contract files are changed by noema#1607, #1668, #1677 and #1688, so this is stacked on #1688. noema#1685 (IO, UI-08) reads the reference as `hof_` with 2 to 32 characters; `HandoffRef` is that pattern.

## Session summary
- What changed (PR links): noema#1696.
- Why: IO stacks the console's open route on this contract; a console-only handoff is delivered only when an operator opens it (A1879).
- Risks, and how they are contained: an event that names no person would verify a delivery nobody saw. The chain writer refuses the type for any actor but an operator and any writer but `admin`.
- Tests added (REQ-TRU-010, REQ-AUD-001, REQ-AUD-003, INV-12, AGENT-15): `tools/contracts/test_exe18_record_event_v413.py`, `record/chain/handoff_opened_test.go`, `record/export/handoff_opened_test.go`, `record/reconstruct/payload_handoff_opened_test.go`, 14 fixtures.
- Regression cases added: the fixtures `carries_a_queue`, `carries_a_channel`, `carries_the_operator`. Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants, each run on a green baseline, each compiled, each caught: any actor admitted and any writer admitted (`TestOnlyAnOperatorOpensAHandoff`); the type unknown to the writer (`TestAnOpenedHandoffIsAppendedAsItsOwnEventType`); exported at another step (`TestAnOpenedHandoffIsExportedAtTheVerdictStep`); the served reference not checked for shape, and optional when served (`TestAnOpenedHandoffIsServedWithItsReferenceAndNothingElse`).
- Boundary cases: an operator actor with no name is refused (the writer's own actor check refuses it already, so no second check was added); no reference, another kind of reference and free text are refused or omitted when served; a queue, a channel and a second copy of the operator are refused by the closed object.
- Try to break: another power, a service, an end user, an approver or an auditor cannot write the event. The event alone changes no state; the once-only store and the state change are later pull requests. A replayed opening is the store's to refuse, and is not proved here.
- Local database runs used PostgreSQL 16.16 with the repository's vendored pgsodium; the 17.11 result is CI's.

## Pre-work for the next agent
- Exact next step: the once-only store (HO), then the open route (IO).
- Open questions: none.
- Files to read first: `contracts/README.md` (minor 4.13).
- Do not touch: `record-event.v3.json`.
