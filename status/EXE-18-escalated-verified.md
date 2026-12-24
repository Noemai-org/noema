# Session 2026-12-24 · EXE-18 (ESCALATED only once the handoff is verified)

## Audit and overlap
| Item | On `main` | Built here |
|---|---|---|
| No state but ESCALATING reaches ESCALATED (A1882) | No: four other arrows (REJECTED_AT_GATE, AWAITING_CLARIFICATION, BLOCKED_UNKNOWN, EXPLAINING) | They go to ESCALATING; the table and the database refuse any other way |
| ESCALATED only after verified delivery (A1869) | No: every end of an escalation case moved it, a failed one included | The end asks for the proof; without it the investigation stays ESCALATING |
| Console only: an operator's opening, read back (A1879, A1891) | No | The Outcome watch's sweep verifies the opening and moves the investigation |
| An ops alert when a delivery fails or is unknown | No | Not here: the next pull requests |

Overlap: noema#1679 edits `orchestrator/investigations/{lapse,move,store}.go`; this adds a new file there and edits none of those. noema#1603 re-points the vendored PERD extract; this does not touch it. Migration 0093 follows this task's block (A34: the later to merge renumbers).

## Which text governs
PERD v1.42 §28.2 carries the new arrows, but the docs README marks it "Proposed" and v1.23 as the last version in force; until then the rulings govern (A448). So the vendored extract is unchanged, and `test_transitions.py` applies A1882 to it by name. When the extract is re-pointed to a PERD with the change, one test there fails and says to delete that rule.

## Session summary
- What changed: `transitions.yaml`; migration 0093 (`investigation_guard` gains one rule, one read function, one partial index); `investigations/handedoff.go`; `cmd/core/compose_handoff_arrivals.go`; `EndEscalation`; the Outcome watch's sweep.
- Why: "handed off" was said without proof (INV-04).
- Risks, and how they are contained: an investigation that never leaves ESCALATING. That is the ruled behaviour when nothing is proven; a tenant with no handoff setting (0091) stays there until one is set and a fresh decision is made.
- Tests added (REQ-TRU-010, REQ-STM-001, REQ-STM-002, REQ-SEC-004; INV-04, INV-12): `cmd/core/compose_escalation_end_test.go`, `compose_handoff_arrivals_test.go`, `orchestrator/collapse_test.go`, `test_transitions.py`.
- Tests changed because the ruling changed what they state: `TestA1434TheEndOfACase...` (the end alone no longer moves), RCV-04's partial failure (ESCALATED now follows the verified delivery, not the end), two table tests (no exception for BLOCKED_UNKNOWN), and the recovery-states test plants its rows past the new guard. None is weaker: each now asks for more before ESCALATED.
- No setting or limit value was added: the sweep uses the cadence, deadline, page and rollback of A1323.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- 17 hand mutants, 16 caught. The one left alone is equivalent: without its own tenant filter, `correlation_handoff_t` still sees the login's tenant only, because row security is forced on the Record (0018). Six others survived a first round and got sharper tests: a later decision that is no ESCALATE, an ESCALATED row taking a page, a write attempted without proof, the round of a tenant with an exposure driver, the wiring in the whole process, and the list of delivering capabilities.
- Boundary and fault cases: no decision, no setting, an unopened console item, an opened channel item, another correlation's handoff, an earlier verified handoff with a newer unverified one, a step's ESCALATE after the disposition, four rounds at once, an end and a sweep at once, a page full of cases that wait, a tenant with no login, a move made by hand on the orchestrator's own login.
- Local database runs used PostgreSQL 16.16 with the repository's vendored pgsodium; the 17.11 result is CI's.

## Pre-work for the next agent
- Exact next step: the delivery through the tenant's connector, its status for the console, and the ops alert. `handoffDeliverers` in `compose_handoff_arrivals.go` is the one line that names today's escalation case; DELIVER_HANDOFF replaces it.
- Files to read first: `migrations/0092_handoff_verified.sql`, `migrations/0093_escalated_verified.sql`. Do not touch: the stored history.
