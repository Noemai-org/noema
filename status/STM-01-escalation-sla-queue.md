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
