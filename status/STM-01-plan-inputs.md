# Session 2026-12-06 06:45 WAT · STM-01 (plan inputs, A917)

## Session summary
- What changed (PR links): a slice stacked on noema#1224. Migration 0058 `decision_plan_inputs` (Trust's login inserts and selects in the decision's transaction, Execution's login selects, never changed); `planInputs` carries `Capabilities`, `PolicyParams` and `Facts`; the plan source plans from them, and a decision with no stored capabilities, an empty or repeated one, or one that is not the grant's gives a refusal with the graph unread.
- Why: A917 (the plan source must recompute from stored inputs, and a missing input refuses), A868.
- Risks, and how they are contained: nothing in the core inserts a decision yet, so no row is written by production code; until the writer slice, every decision is refused by the source, which is the fail-closed result. The shape check lives in a CHECK function; four tests pin it.
- Tests added (REQ, INV, US or EC IDs): REQ-STM-001, REQ-DATA-001, INV-03, INV-17: `decision_plan_inputs_test.go` (4 tests), and `TestThePlannerIsGivenTheInputsStoredWithTheDecision`, `TestMissingStoredPlanInputsRefuseTheStepWithoutReadingTheGraph`. Hand mutants of `holdsStoredCapabilities` and the request: all killed except two equivalents (the length check is covered by the grant's capability not being in an empty list; an empty capability beside the grant's is refused downstream by the planner).
- Regression cases added: the cases above.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the writer. Trust's decision write inserts the row in the same transaction as the `decision_record`; the SQL reader of the pins (A917 "SQL pins reader") reads this row with the decision's pins as Execution's login.
- Open questions (owner): none.
- Files to read first: `services/core/migrations/0058_decision_plan_inputs.sql`, `services/core/cmd/core/compose_plansource.go`.
- Do not touch: `decision_record`.
