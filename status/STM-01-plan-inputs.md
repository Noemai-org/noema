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

# Session 2026-12-07 14:45 WAT · STM-01 (CI fix on the A917 slice)

## Session summary
- What changed (PR links): noema#1331. Migration 0058 (unmerged, edited in place): the composite foreign key to `decision_record` and its generated `decision_outcome` column are replaced by the `decision_plan_inputs_requires_allow` trigger (the rule of 0012 and 0028); `decision_plan_inputs_shape_ok` is revoked from PUBLIC and granted to `trust_rw`, which evaluates the CHECK.
- Why: CI at head `f810a19e` failed three existing tests: `TestTheDecisionRecordIsInsertOnlyAndOnlyTrustWritesIt` (a foreign key into `decision_record` makes `TRUNCATE decision_record` fail with 0A000 before its no-truncate trigger), `TestNoNonTriggerFunctionInPublicIsExecutableByPublic` and `TestEvidenceVerifyHoldsExactlyTheGrantsD9Names` (the shape function was executable by PUBLIC).
- Risks, and how they are contained: the trigger reads `decision_record` as the inserting role under row security, as 0028 does; its search_path pins pg_temp last.
- Tests added (REQ, INV, US or EC IDs): none new; the three failing tests above are the red, seen in CI. `TestThePlanInputsMustBelongToOneAllowDecisionAndHaveTheShapeThePlannerTakes` already covers a non-ALLOW, a missing and another tenant's decision.
- Regression cases added: none.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: read CI at the new head.
- Open questions (owner): none.
- Files to read first: `services/core/migrations/0058_decision_plan_inputs.sql`.
- Do not touch: the merged migrations.

## Addendum 2026-12-07 15:20 WAT (second CI fix, noema#1331)
- CI at `62effc48` failed two more tests the first fix exposed: `TestOnlyTrustWritesThePlanInputsAndOnlyForItsOwnTenant` (the trigger ran before the row-security check and refused another tenant's row as a missing decision, 23000, not 42501) and `TestEveryPathThatTouchesTheDecisionTablesHasBeenReviewed` (the new trigger function was not on the reviewed list).
- Fix: the trigger first refuses a row whose tenant is not `decision_login_tenant()` with `insufficient_privilege`; the trigger function is added to `reviewedPaths` with its reason (SECURITY INVOKER, search_path pinned, tenant check first). No assertion is edited; `gofmt` realigned the map.
