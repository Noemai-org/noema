# STM-05 · the investigation row carries the verified session

State: green held locally for the Engineering Lead (noema#836, draft). Tier 1 migration: independent migration read owed.

# Session 2026-11-20 · STM-05

## Session summary
- What changed (PR links): noema#836. Migration `0036_investigation_session.sql` adds `principal_role` and `authn_ref` (nullable, form CHECKs, both-or-neither CHECK, BEFORE INSERT presence trigger). `investigations.Store.Start` takes the verified session's role and authn reference as its caller passes them and writes both; `Store.SessionOf` reads them for recovery (noema#789); `ErrNoRecordedSession` for a legacy row.
- Why: A441 (interim, relayed, not yet committed; recorded in docs#212): recovery builds its session from the stored row (noema#789).
- Risks, and how they are contained: legacy rows hold NULL, are not invented, still move, and fail closed on read. `Start` has a new argument; its only callers are tests (the route that calls it is not on main yet). `orchestrator.Session` has no AuthnRef on main (noema#789 adds it): `Start` takes it as its own argument and can read `sess.AuthnRef` after that merges.
- Tests added (REQ, INV, US or EC IDs): `orchestrator/investigations/session_columns_test.go` (REQ-STM-001, REQ-SEC-004, REQ-RCV-001; INV-12, INV-30); the four raw INSERT helpers elsewhere now name the columns.
- Regression cases added: none (new behaviour).
- Debt entries: none. The `migrations/README.md` as-built line for 0036 is not written (outside the lane's files); the next PR that touches that README adds it.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after noema#789 merges, make `Start` read `sess.AuthnRef` and drop the argument; wire the route that calls `Start` with the verified Principal's AuthnRef and Role; recovery calls `SessionOf`.
- Open questions (Engineering Lead): the independent migration read; whether the as-built line for 0036 goes in this PR.
- Files to read first: `services/core/migrations/0036_investigation_session.sql`, `services/core/orchestrator/investigations/store.go`.
- Do not touch: `orchestrator/ports.go` (noema#789), merged migrations.

# Session 2026-12-23 · STM-05 · G2

## Session summary
- What changed (PR links): tests only, no PR opened by this session. `services/core/orchestrator/recovery/voided_test.go`.
- Why: the row says a voided grant ends NEEDS_PERSON (A526), and no test drove a real void.
- Risks, and how they are contained: test code only.
- Tests added (REQ, INV, US or EC IDs): REQ-RCV-001, REQ-STM-001, INV-03, INV-17, AGENT-08.
  - `TestRecoverAVoidedNeverSpentGrantAtPlannedNeedsAPerson`: the Executor voids the grant, the process dies before its next move is recorded, and the row stays PLANNED. Two recovery passes each end NEEDS_PERSON, with no execute, no verify, no question to Trust and no move.
  - `TestRecoverAfterAVoidInEvaluatingNeverExecutes`: the same void with its move recorded. Nothing is executed or verified, and a new ALLOW ends NEEDS_PERSON.
- Regression cases added: none; no defect was found. The tests passed at once, so no red commit exists; the mutants below stand in for it.
- Debt entries: none.
- Conflicts raised: one, for the Architect (below). No code was changed for it.

## CONFLICT DETECTED
The row's done_when says "recovery never asks Trust for a decision" and "a stored role is used only to resume work already decided and never satisfies Trust's authority step for a decision made afresh". A1434 says the recovery pass "picks up RECOVERING and EVALUATING and re-reads the verdict by its key, then asks Trust fresh. It never dispatches." The code follows A1434: `ResumeWrite` (`services/core/orchestrator/runwrite.go`) asks Trust with the session built from the stored row. The import guard (`no_trust_test.go`) still passes, because the call is in the orchestrator package. Safer reading meanwhile: only a handoff or a hold is taken on such a resume, and nothing is dispatched. The full block goes in the PR.

## Audit
| done_when item | what `main` satisfied | what this adds | what is missing |
|---|---|---|---|
| The crash points never re-spend or re-dispatch; UNKNOWN and COMPENSATED stop; an unspent grant is never spent | `recover_test.go` | nothing | nothing known |
| A voided grant ends NEEDS_PERSON | by reading only | both tests | nothing known |
| Recovery never asks Trust | the import guard | nothing | the conflict |
| A stored role never satisfies the authority step of a fresh decision | not proved | nothing | the conflict |
| Session columns, counts, settings | `session_columns_test.go`, `recover_test.go` | nothing | nothing known |

Overlap: one new test file and this file. No non-test code is touched.

## QA
- Hand mutants, each restored after the run: (M1) the unspent check in `recover.go` is removed; (M2) it reports RESUMED: both fail the first test. (M3) the hold-only rule in `runwrite.go` is removed: the second test fails.
- Replayed: two passes. Crash: after the void, before the next move is recorded.
- Wrong tenant, wrong identity, concurrent passes: `recover_test.go` holds them; not repeated. Empty and huge input: not applicable.
- Try to break: the recovery process holds an executor that would work, so only the check stops it.

## Pre-work for the next agent
- Exact next step: the Architect's answer to the conflict; then either the row's text changes, or the stored-role clause gets its own proof.
- Open questions (Architect): which of the two readings stands.
- Files to read first: `services/core/orchestrator/recovery/recover.go`, `services/core/orchestrator/runwrite.go`.
- Do not touch: `runwrite.go`, before the ruling.

# Session 2026-12-24 · STM-05 · G2

Ruling A1953 decides the conflict of 23 December: on recovery Trust may be asked again through one port, only a handoff or a hold may follow, and nothing is dispatched. The row's new wording is in the docs change request CR-2026-12-24-a1947. The word "escalation" below is the Trust outcome ESCALATE; what follows it is a handoff.

## Session summary
- What changed (PR links): noema#1653. The recovery pass now calls `WriteRunner.RecoverWrite` (`orchestrator/recoverwrite.go`) and no longer `ResumeWrite`. The structural test changed what it forbids. A behaviour test covers each answer Trust can give.
- Why: the rule held only for a run that stopped in RECOVERING or EVALUATING. From PLANNED (spent), EXECUTING or AWAITING_VERIFICATION with a verdict of not achieved, a new ALLOW moved the investigation to PLANNED and asked the Executor to spend (only the refusing Executor stopped it), and an ALLOW of a read, a CONFIRM, a CLARIFY or a REJECT closed or parked an investigation whose write was not proved.
- Risks, and how they are contained: `ResumeWrite` is unchanged for its other callers. The new path can only stop more often: anything but ESCALATE, WAIT and UNKNOWN ends NEEDS_PERSON.
- Tests added (REQ, INV, US or EC IDs): REQ-RCV-001, REQ-STM-001, REQ-STM-002, INV-01, INV-03, INV-07, INV-15, AGENT-08.
  - `TestRecoverTakesOnlyAHandoffOrAHoldFromEachAnswerOfTrust`: ten answers (the seven outcomes, an ALLOW of a read, an answer outside the contract, no answer) from each of the five states a pass takes up.
  - `TestRecoverWriteOfAnUnspentGrantIsRefusedByTheRunnerItself`.
  - `TestRecoveryCannotReachADispatchAGrantIssueOrAConnector` and `TestTheReachCheckFindsEachPlantedWayToAWrite` (eleven planted ways back to a write).
- Regression cases added: the behaviour test is the regression case of the defect above.
- Debt entries: none.
- Conflicts raised: none new.

## The structural test, old and new
| | Old: `TestRecoveryImportsNoTrustPackage` (`no_trust_test.go`) | New: `TestRecoveryCannotReachADispatchAGrantIssueOrAConnector` (`no_dispatch_test.go`) |
|---|---|---|
| Says | recovery must never call Trust | Trust is asked through one port; a dispatch, a grant issue and a connector cannot be reached |
| Source files | there is at least one, and each can be read and parsed | the same |
| Direct imports | no path holds `/trust/`, ends in `/trust` or holds `portadapters/trust` | the same assertion, word for word |
| Imports behind imports | not checked | no core package under `trust`, `execution`, `adapters`, `workflows`, `outcome`, `orchestrator/portadapters` or `cmd`, and no workflow engine, at any depth |
| Names used | not checked | only listed names of the orchestrator; no runner, Executor, write port or Trust port; no call named as a spend, a dispatch, an issue or a decision |
| Ports declared | not checked | exactly three, with one method each; Trust is behind `Resumer.RecoverWrite` only |
| The Executor of the package | not checked here | it refuses everything |

## Audit
| done_when item (as A1953 rewords it) | what `main` satisfied | what this adds | what is missing |
|---|---|---|---|
| Never re-spends or re-dispatches at the two crash points; an unspent grant is never spent | `recover_test.go` | the runner refuses it too | nothing known |
| Trust through one port; only a handoff or a hold; nothing dispatched | only from RECOVERING and EVALUATING | every state, every answer | nothing known |
| Structural test | the import guard | the table above | nothing known |
| A voided grant ends in a handoff or NEEDS_PERSON | by reading | `voided_test.go`: NEEDS_PERSON at PLANNED; in EVALUATING a handoff if Trust says ESCALATE | nothing known |
| ESCALATED only after a verified handoff | recovery ends in ESCALATING | asserted | the state rule and its operator alert are EXE-18's |
| A stored role never satisfies the authority step of a fresh decision | not proved | the stored role reaches Trust, but no ALLOW made on it has an effect | Trust may still record that ALLOW and issue a grant that expires unspent |
| The pass's counts reach a person | a log line | nothing | NEEDS_PERSON raises no operator alert |

Overlap: `orchestrator/runwrite.go` is also changed by EXE-18 (one comment line, another function). No other open branch of this wave changes `orchestrator/recovery`.

## QA
- Red first, seen locally on assertions: `trust_answers_test.go:108: recovery asked the Executor to spend 1 times, want 0`.
- Hand mutants, each restored: the hold rule not set for a recovery; the unspent check in the runner off; `RecoverWrite` falling back to `ResumeWrite`; CONFIRM allowed as a hold: each fails a named test above. A second method on the `Resumer` port does not compile, and the port check names it.
- Wrong tenant, wrong identity, replayed and concurrent passes: `recover_test.go`, still passing. Crash at each step: the five states are the crash points. Clock jump: the pass reads no clock.
- Try to break: Trust says ALLOW with a real new grant; Trust is unavailable (FAILED, tried again by the next pass); Trust gives a word outside the contract (NEEDS_PERSON).

## Pre-work for the next agent
- Exact next step: review; the row's wording follows the change request.
- Open questions (Architect): whether a NEEDS_PERSON count of the startup pass also raises the operator alert.
- Files to read first: `services/core/orchestrator/recoverwrite.go`, `services/core/orchestrator/recovery/no_dispatch_test.go`.
- Do not touch: `ResumeWrite`'s behaviour for its other callers.

# Session 2026-12-25 · STM-05 · G2 (rows at rest hid a recoverable one)

## Session summary
- What changed (PR links): branch `fix/STM-05-recovery-pages`, stacked on noema#1653. A recovery pass reads the whole list of idle investigations, a page at a time, and no longer only its oldest page (`orchestrator/recovery/recover.go`, `portadapters/recoverypg/reader.go`).
- Why: REQ-STM-001, REQ-RCV-003. An investigation that rests with a person is not moved by a pass, so it stays the oldest for good. As many of them as the batch hid every later one from every start, also one whose write was sent and never verified (INV-07). Found by the hostile reader of 25 December.
- Risks, and how they are contained: the batch keeps its value and is still the most a pass resumes (`TestAPassResumesNoMoreThanTheBatch`; `TestRecoverBatchIsBounded` is unchanged). No setting and no number is new: a tenant's pass reads on for the time of a batch of runs, which is its share of the bound the startup pass already has (`passBound`). Nothing is dispatched (`TestRecoveryCannotReachADispatchAGrantIssueOrAConnector` is unchanged and passes).
- Tests added (REQ, INV, US or EC IDs): REQ-STM-001, REQ-RCV-003, REQ-SEC-004, INV-07, INV-12, INV-16, AGENT-16: `orchestrator/recovery/pages_test.go` (8), `portadapters/recoverypg/pages_test.go` (2, real SQL on PostgreSQL), `cmd/core/compose_surfaces_recovery_test.go` (1).
- Regression cases added: `TestRowsThatRestWithAPersonDoNotHideARecoverableOne`, `TestAPassOverTheRealListFindsTheRunBehindThoseThatRestWithAPerson`.
- Debt entries: none.
- Conflicts raised: none.

## Audit
| What the finding asks | the base (noema#1653) and `main` | what this adds | what is missing |
|---|---|---|---|
| Every idle row is looked at | the oldest `NOEMA_RECOVERY_BATCH_SIZE` rows, once at each start | pages to the end of the list | a list too long for the pass's time is not finished; the next start begins again at its oldest row |
| The order and the place in the real SQL | `ORDER BY updated_at, investigation_id LIMIT` | the place is compared on both, at the database's own precision | nothing known |
| An operator can see that rows were left | nothing | `unfinished` in the startup log line | no alert, as for `needs_person` |

Overlap: noema#1653 changes `recover.go`, `world_test.go` and the README of `orchestrator/recovery`, so this is stacked on it. noema#1659 touches neither file. No other open branch changes `reader.go`.

## QA
- Red first, on assertions, seen locally: `95e5572e7` (`3 at rest: ... want the dispatched write looked at`; `limit 1: read [inv_A05 inv_A05 ...]`) and `07076d567`.
- Hand mutants: 16, each killed by a named test; one of them (reading on from a reader that gives more than the limit) is caught by `TestRecoverBatchIsBounded` in 2 of 8 runs only, because its reader gives the rows in no fixed order. Two survived at first (the time of one run in place of a batch of runs; the batch filled by the last row of the list) and a test was added for each.
- Boundary and fault cases: no row at rest, one less than a page, a page, more, two pages, one more; rows of one instant split between pages; rows a microsecond apart; a page that cannot be read; a source that does not answer; a stop; a reader that does not read on; another tenant's older row.
- Try to break: a tenant with a long list of rows at rest cannot use up the others' time (`TestATenantThatUsesUpItsTimeLeavesTheOthersTheirs`). A row that moves while the pass runs gets a new time and leaves the list of idle rows, so the reading ends.

## Limits
- The first page has no time of its own, as before: a run in it that hangs takes the time of the whole startup pass.
- A row at rest is looked at again by each start, which reads its Record; that cost grows with their number.

## Pre-work for the next agent
- Exact next step: review; merge after noema#1653.
- Open questions: none new.
- Files to read first: `services/core/orchestrator/recovery/recover.go`, `pages_test.go`.
- Do not touch: `TestRecoverBatchIsBounded`.
