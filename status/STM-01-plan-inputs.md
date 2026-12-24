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

# Session 2026-12-07 18:10 WAT · STM-01 (A1009, A1012 on the A917 slice)

## Session summary
- What changed (PR links): noema#1331. A1009: migration 0058 (unmerged, edited in place) stores the SLA phase in the row: `sla_phase`, NOT NULL, one of trust/clocks' four phases. The escalation's disposition is an ESCALATE decision (the queue port is asked for that decision, `orchestrator/escalation.go`), so the row now exists for an ALLOW and for an ESCALATE decision; an ESCALATE row holds the phase and no plan (empty capabilities, policy params and facts), an ALLOW row still needs a capability, and any other outcome is refused. A1012: a test that the planner is asked for all the stored capabilities in their stored order, with `[other, grant's]` and the grant at step 1.
- Why: A918 looks the escalation's queue up from the SLA phase recorded at the decision; the decision-record has no member for it.
- Risks, and how they are contained: the table now holds rows for a second outcome; the plan source refuses any decision whose outcome is not ALLOW (unchanged), and the trigger refuses an ESCALATE row with a plan. Open point for the Architect: A917 spoke of "one row per ALLOW decision"; this reads A1009 as extending it to the ESCALATE disposition, since an ALLOW decision is never the one an escalation is opened for.
- Tests added (REQ, INV, US or EC IDs): REQ-TRU-006, REQ-TRU-010, REQ-STM-001: `TestTheRowHoldsTheDecisionsSLAPhaseAndOnlyOneOfTheFour`, `TestAnEscalateDecisionsRowHoldsItsPhaseAndNoPlan`; REQ-STM-001: `TestThePlannerIsAskedForAllTheStoredCapabilitiesInTheirOrderAndTheGrantIsAtStepOne`.
- Regression cases added: six hand mutants of the migration killed (no phase check, an ESCALATE row with a plan or with facts, any outcome, an ALLOW with no capability, a fifth phase); two of the planner request (the grant's capability only, the list reversed).
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the pins reader (noema#1395) and the queue port (noema#1386) read `sla_phase`.
- Open questions (owner): the ESCALATE row (Architect).
- Files to read first: `services/core/migrations/0058_decision_plan_inputs.sql`.
- Do not touch: merged migrations.

# Session 2026-12-08 09:00 WAT · STM-01 (Codex review of a605cd0e on noema#1331)

## Session summary
- What changed (PR links): noema#1331, this file only. Codex's NOT READY at `a605cd0e` is answered below; no code is changed, because the P1 needs a ruling and the two P2s are either already enforced or depend on the unbuilt writer.
- Why: AGENT-02 (no ID covers persisting a continuation's evidence packet), AGENT-20.
- Risks, and how they are contained: a continuation whose graph reads an `evidence_packet` param is refused by the plan source (`ErrNotPlannable`), never planned with an empty packet. Fail closed.
- Tests added (REQ, INV, US or EC IDs): none in this push. Confirmed by running: `TestThePlannerIsAskedForAllTheStoredCapabilitiesInTheirOrderAndTheGrantIsAtStepOne` ran and passed, no `t.Skip` (the synthetic pack registers a second allowed capability).
- Regression cases added: none.
- Debt entries: none yet. The same-transaction guarantee (P2 3) must be named in the writer slice's card.
- Conflicts raised: none.

### Codex findings and the answer
- **P1, continuation evidence packet:** open, needs the Architect. Smallest safe default proposed: a nullable `evidence_packet` column on `decision_plan_inputs`, `^sha256:[0-9a-f]{64}$`, written by the same writer from the continuation's own packet (A694) and passed to the planner in `PlanContext`; a first evaluation stores none. Evidence that would invalidate it: a ruling that continuation decisions carry their packet through another record. Until ruled, the path is refused, not guessed.
- **P2, policy params outside the stored capabilities:** the database already refuses them (`TestThePlanInputsMustBelongToOneAllowDecisionAndHaveTheShapeThePlannerTakes`, case "policy params of a capability not listed"). The rule for the writer: it filters the winning PERMIT parameters to the stored capability list inside the decision transaction. No writer exists yet; the rule goes on its card.
- **P2, same-transaction persistence:** not enforceable from this PR; the table cannot know that a decision lacks a row. Writer slice: insert the decision and its row in one transaction, with a test that kills a writer which commits one without the other. A deferred constraint trigger on `decision` is an option for the Architect to rule on.

## Pre-work for the next agent
- Exact next step: the Architect rules on the P1; then add the column in 0058 (unmerged, edited in place) red first, and pass it through `planInputs`.
- Open questions (owner): evidence packet persistence (Architect); same-transaction guarantee, writer-side or constraint (Architect).
- Files to read first: `services/core/migrations/0058_decision_plan_inputs.sql`, `services/core/cmd/core/compose_plansource.go`, `services/core/trust/intake/gates_t13_t15.go`.
- Do not touch: merged migrations.

# Session 2026-12-08 13:10 WAT · STM-01 (A1028 on noema#1331)

## Session summary
- What changed (PR links): noema#1331, migration 0058 (unmerged, edited in place): `policy_params` may name any authorised capability, not only the stored runnable ones (A1028, Codex P2). The table checks that each key is a pack capability ID and each value an object of strings; which capabilities are authorised is the decision's. The old refusal case "policy params of a capability not listed" is removed on that ruling (an existing assertion edited, so SR re-reads at this head), and "policy params keyed by a non-ID" takes its place.
- Why: A1028; the intake can carry the winning PERMIT parameters of an authorised capability that is not runnable at this evaluation, and a writer that must drop them would change what the planner is given (A363).
- Risks, and how they are contained: a key that names no registered capability is now storable. The plan source reads only the grant's capability's params and the graph's `policy_param` params, so an unused key is never read.
- Tests added (REQ, INV, US or EC IDs): REQ-STM-001, REQ-DATA-001: `TestPolicyParamsOfAnyAuthorisedCapabilityAreStored` (red `cc5e36c1`, first failing assertion `decision_plan_inputs_test.go:230`).
- Regression cases added: the same test, and the non-ID refusal; one hand mutant (the key check removed) is killed by `TestThePlanInputsMustBelongToOneAllowDecisionAndHaveTheShapeThePlannerTakes`.
- Debt entries: the continuation evidence packet (P1) is a debt entry in the docs repository until the slice that reads the packet from 0053 lands (A1028).
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the slice that reads the continuation's evidence packet from 0053 (A1028).
- Open questions (owner): none new.
- Files to read first: `services/core/migrations/0058_decision_plan_inputs.sql`, `services/core/migrations/0053_approval_packet.sql`.
- Do not touch: merged migrations.
