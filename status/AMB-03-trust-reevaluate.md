# Session 2026-11-29 · AMB-03 · A786 part 3, A743 (C1, interim, relayed): the Trust re-evaluation adapter

## Session summary
- What changed: `slotanswer.Reevaluator{Evidence, Trust, Role}` implements the handler's `Intake`: after the answer is saved it reads the evidence for the saved version (`orchestrator.Evidence.Read`) and has Trust decide again (`orchestrator.Trust.Decide`), and returns the outcome name. The session is the answer's (tenant, principal, authentication from the authenticated session, INV-12); the role comes from `Role`, so an unknown role is no evaluation (fail closed). Evidence that could not be read is passed to Trust as such (Trust decides what that means). A failed read or decision is an error with no outcome.
- Why: A743 and A786 part 3. #1105's handler had the port and no adapter.
- Risks: the role source is a function the composition gives; how a principal's role is found for a customer session is not ruled here (named below).
- Tests added (REQ-AMB-001, REQ-TRU-001; INV-02, INV-12): `reevaluate_test.go` (four). Regression cases: the red at `c951f182e`. Debt entries: none. Conflicts raised: none.
- Hand mutants (A738), each caught: the evidence read skipped; the role check dropped; the session-validity check dropped; the role hard-coded.

## Pre-work for the next agent
- Exact next step: the composition builds `Reevaluator` with the orchestrator's Evidence and Trust ports and a `Role` source, and `SaveNext` over `intentstore.SaveAnswering` (#1110).
- Open question (Architect or EL): where the session's role comes from for an end-user session (the understanding session has `PrincipalType` but no role).
- Do not touch: `trust/intake`.
