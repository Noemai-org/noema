# Session 2026-12-05 22:20 WAT · STM-01 plan source slice (A868, A891)

## Session summary
- What changed: `cmd/core/compose_plansource.go` adds `planSource`, the production shape of `ledger.PlanSource` (E5). There is no plan store (A868): the source reads the decision's pins from Postgres, plans the pack's graph again through the same `trustport.PlannerAdapter` Trust used, and refuses unless the plan, its step, its capability and its params hash to what the grant names.
- Why: A868 and A891 (first in the wiring merge order).
- Risks, and how they are contained: the source returns no step on any difference (fail closed). Its three ports (the pins reader, the graph reader, the step facts) are nil until the composition wires them, and it says so (`ledger.ErrBinderNotWired`). The step facts (adapter, timeout, conditional, key fields) come from a port that the dispatcher slice fills over the CON-11 descriptor (#1182); nothing here invents them.
- Tests added: REQ-STM-001, REQ-EXE-001, REQ-PLN-002; INV-03, INV-17, INV-18. Regression cases: the red-first cases of `compose_plansource_test.go`. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the SQL reader of `planInputs` over the tenant's Execution login (decision_record json: outcome, intent_id, intent_hash, policy_version, pack_version, correlation_id; admitted_intent: version and intent_node by tenant, intent_id and intent_hash), and the Execution-side `plangraphs` adapter; both belong to the composition slice after this one.
- Open questions (Architect): (1) a first evaluation's plan is built for the list of runnable capabilities (A511), and that list is not in the decision record; the source plans the grant's one capability, so a multi-capability plan's hash differs and is refused. (2) A continuation step's params need run-time facts, a winning PERMIT rule's params or an evidence packet (the escalate graph); none is in Postgres from the decision alone, so the planner refuses them and the case-create grant (A534) cannot pass this source until a ruling says where those inputs are read.
- Files to read first: `cmd/core/compose_plansource.go`, `orchestrator/portadapters/trust/planner.go`, `execution/controller/controller.go` (`bound`).
- Do not touch: `execution/` and `trust/` (the source reads, it changes no rule there).

# Session 2026-12-06 06:30 WAT · STM-01 (plan source)

## Session summary
- What changed (PR links): noema#1224, A956: the plan source refuses a grant whose correlation id is empty, as well as one that differs from the decision's.
- Why: A956; before this a grant that left its correlation empty was trusted to agree.
- Risks, and how they are contained: every grant the controller builds carries its correlation, so no valid grant is refused; a test pins the three empty cases.
- Tests added (REQ, INV, US or EC IDs): REQ-STM-001, INV-03, INV-17: three cases in `TestTheDecisionsPinsMustBeTheGrantsAndTheOutcomeAnAllow`.
- Regression cases added: the same cases.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: A917, migration 0058: the first evaluation's runnable capabilities and the continuation steps' inputs are written in the decision transaction (Trust's login) and read by Execution's login; the source recomputes from them. It is a stacked slice on this branch.
- Open questions (owner): none.
- Files to read first: `services/core/cmd/core/compose_plansource.go`.
- Do not touch: the grant and plan contracts.

# Session 2026-12-08 02:10 WAT · STM-01 (plan source: Codex P1 on `compose_plansource_test.go`)

## Session summary
- What changed (PR noema#1224): the three subtests of `TestAnUnreadableInputStopsTheStepAndAMissingPartIsNamed` that made a reader fail by setting `err` on a fake port (the inputs, the graph and the step facts), and the one that returned `ErrPlanGraphInvalid` from the fake graph port, are removed; the `err` fields of `plsInputs`, `plsGraphs` and `plsFacts` go with them. The test that stays is renamed `TestAMissingPartIsNamedAndStopsTheStep` (a nil port is `ErrBinderNotWired`). A new case, `TestAGraphTheRealPlannerCannotPlanIsARefusal`, covers the graph refusal with data: a graph that names a capability the pack does not register, which the real planner refuses.
- Why: Codex's P1 on `34af8164` (AGENTS.md section 8, AGENT-12: no mocked failure modes). The same reading was applied on noema#1219 by A731 (`status/STM-06.md`): the case is removed, not kept.
- Risks, and how they are contained: coverage is lost, said plainly. A reader that fails when it is asked (inputs, graph, step facts) has no honest test in this PR: the code returns the reader's error unchanged and does not turn it into a refusal, and nothing here proves it. It has to be covered by a real reader fault (a closed or timed-out pool on the real SQL reader, in the style of `wire_investigations_timeout_test.go`) in the PR that builds the reader (noema#1395 builds the pins reader; it has no real-database test yet, a known gap in its body). No production code changed.
- Tests added (REQ-STM-001, INV-03, INV-17): `TestAGraphTheRealPlannerCannotPlanIsARefusal`. Tests removed: four subtests, named above.
- Regression cases added: the new case.
- Debt entries: none filed. The missing real-reader fault test is carried to noema#1395 (owner C1).
- Conflicts raised: none. Codex's other finding (the plan uses only the grant's capability, so a multi-capability first plan is refused) is A917's stored inputs, built in the stacked noema#1331; SR's note 2 already records it as a safe refusal.

## Pre-work for the next agent
- Exact next step: a real-database fault test for the SQL reader of noema#1395 (the read fails, the step stops with that error and is not a refusal).
- Open questions (owner): whether Codex accepts the removal as the answer to the P1 (Codex, SR).
- Files to read first: `services/core/cmd/core/compose_plansource_test.go`.
- Do not touch: the plan source's production code in this PR.
