# Session 2026-12-07 13:45 WAT · STM-01 (A918: the escalation queue follows the decision's SLA phase)

## Session summary
- What changed (PR links): `slaQueues` in `cmd/core/compose_escalationqueue.go`, an `orchestrator.EscalationQueues` over a phase reader and the pack's priority routing. The queue is the owner queue the routing gives the SLA phase that trust/clocks computed at the escalating decision and the decision recorded. The phase goes through `clocks.Prioritise`, so a phase the routing does not list, a phase that is not one of the four, and a queue not of the pack's shape refuse (A660); an entry that names no queue refuses. Every refusal is `orchestrator.ErrEscalationNoQueue`, so nothing is started. The branch is stacked on noema#1218 (the port and its caller).
- Why: A918. A891 gave the escalation request its queue; A918 says which phase picks it.
- Risks, and how they are contained: nothing composes the source yet (`WithEscalationQueues` is not called in `cmd/core`), so it is inert. The phase reader is a port with no production implementation, so no escalation can start until that reader exists, which is fail closed.
- Tests added (REQ, INV, US or EC IDs): REQ-TRU-006, REQ-TRU-010, INV-12, INV-16, A660: `TestTheEscalationQueueIsTheOwnerQueueOfTheDecisionsSLAPhase` (the four phases; the tenant and decision read are the session's and the escalation's), `TestAnEscalationQueueIsRefusedUnlessTheRoutingGivesOne` (eleven refusals). Red `f8c26133` (does not compile). Five hand mutants killed.
- Regression cases added: the above.
- Debt entries: none.
- Conflicts raised: none. Open point (Architect): A918 says the phase "is recorded in the decision". `decision-record.v3` has no member for it, and nothing writes one. Until a ruling names where (a decision-record member, or a fact stored with the decision in migration 0058), the reader has no source.

## Pre-work for the next agent
- Exact next step: the production `slaPhaseReader`, once the Architect names where the decision records the phase; then `Runner.WithEscalationQueues` in the composition.
- Open questions (owner): where the decision records the SLA phase (Architect).
- Files to read first: `services/core/cmd/core/compose_escalationqueue.go`, `services/core/trust/clocks/routing.go`.
- Do not touch: `services/core/trust/clocks/**`, `services/core/platform/priorityrouting/**`.

# Session 2026-12-07 18:10 WAT · STM-01 (A1009: the production reader of the SLA phase)

## Session summary
- What changed (PR links): noema#1386. `storeSLAPhase` (`cmd/core/compose_slaphase.go`) is the production `slaPhaseReader`: it reads `decision_plan_inputs.sla_phase` (migration 0058, noema#1331, which A1009 gives the column) of the tenant's decision, as that tenant's own login, from the tenant's pool; it validates the phase is one of trust/clocks' four. It computes nothing from the clock.
- Why: A1009 stores the SLA phase in the plan-inputs row; this is the reader the queue port needs (A918).
- Risks, and how they are contained: this branch does not hold migration 0058 (it is on #1331's chain), so the statement is checked here against a fake row and pinned by its text; the real-database run is where the chains meet. The pins reader (noema#1395) reads the same column into the plan inputs; it is a second reader of one column, not a second source of the value. The pool's login must be one that may read the row (Trust's or Execution's): the composition slice chooses.
- Tests added (REQ, INV, US or EC IDs): REQ-TRU-006, REQ-TRU-010, REQ-DATA-001, INV-12, INV-16: `TestTheSLAPhaseIsReadFromTheDecisionsPlanInputsRowAsTheTenantsOwnLogin`, `TestASLAPhaseThatCannotBeTrustedIsAnErrorAndNeverAPhase` (13 cases), `TestTheEscalationQueueIsLookedUpFromThePhaseTheDecisionsRowHolds`.
- Regression cases added: five hand mutants run, four killed (no phase validation, no deadline check, a statement without the tenant, a read failure swallowed); one equivalent (an empty tenant is also refused by the pool lookup).
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the composition slice builds `slaQueues{Phases: storeSLAPhase{pools}, Routing: the pack's}` and `WithEscalationQueues`.
- Open questions (owner): which login's pool reads the row (Architect, the composition slice).
- Files to read first: `services/core/cmd/core/compose_slaphase.go`.
- Do not touch: the contract of `orchestrator.EscalationQueues`.
