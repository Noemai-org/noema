# Session 2026-11-29 · AMB-03 · A795 item 3 (C1, interim, relayed): intentstore.SaveAnswering

## Session summary
- What changed: `intentstore.Store.SaveAnswering(ctx, actor, a, Answered{ClarificationID})` appends CLARIFICATION_ANSWERED, then INTENT_ADMITTED, and stores the row in one transaction, the answer's event first. `Save` is unchanged in behaviour (it calls the same private `save` with no answer). The event carries the clarification id alone (object ref and the one payload key `clarification_id`), never what the person said (AGENT-13); its actor is the session principal, its emitter the orchestrator's `core-workflows`. A clarification id that is not `clr_` plus 2 to 32 letters or digits (common.v1 ClarificationId) is refused before anything is written.
- Why: A795 item 3, A563/A743. The SLOT handler of #1105 saves v(N+1) after an answer; the answer's event and the version must stand or fall together (PERD 32.4: the Record first).
- Risks: none for existing callers. The handler of #1105 still calls its own `SaveNext` port; an adapter over `SaveAnswering` is the next step.
- Tests added (REQ-AMB-004, REQ-AUD-001; INV-12): `store_answering_test.go` (four, on real PostgreSQL). Regression cases: the red at `104329fcc`. Debt entries: none. Conflicts raised: none.
- Hand mutants (A738), each caught by one test: the answer append dropped; the clarification-id check dropped; extra text in the payload.

## Pre-work for the next agent
- Exact next step: the adapter that gives #1105's `SaveNext` port a `SaveAnswering` over the orchestrator's store.
- Do not touch: the migrations (no change was needed: the orchestrator login may already write this event type).
