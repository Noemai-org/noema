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
