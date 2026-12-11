# Session 2026-12-05 21:10 WAT · STM-01 escalation slice (A891, DEBT-66)

## Session summary
- What changed (PR noema#1218): `EscalationRequest` gains `Queue` (the A891 "new version"); a new port `EscalationQueues` (`QueueFor(ctx, session, decisionID)`) and `Runner.WithEscalationQueues`; `startEscalation` asks the port after the move to ESCALATING is on the Record and starts nothing without a queue of the pack's shape; red `09e93198`, green after it. Eight tests cover DEBT-66: an ESCALATE through RunWrite and through ResumeWrite.
- Why: A891 (the queue is the pack's, from its priority routing); DEBT-66 (the write path of #1149 was untested).
- Risks, and how they are contained: with no queue port wired, nothing starts (fail closed); cmd/core must wire `WithEscalationQueues` before the escalation is on (EL). The queue port's implementation over the pack's priority routing is NOT built here: the routing is keyed by SLA phase and no document says which phase a new escalation case has (open question below).
- Tests added: REQ-TRU-010, REQ-RCV-003, REQ-STM-001; INV-12, INV-30, AGENT-08. Debt: DEBT-66 named (see the PR body). Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: a `trustpack` adapter that implements `EscalationQueues` over `platform/priorityrouting`, once the Architect names the SLA phase of a new escalation case (OPEN).
- Open questions (Architect): which SLA phase a new escalation case starts in (`priority_routing.v1` is keyed by the pack's SLA phases).
- Files to read first: `orchestrator/escalation.go`, `orchestrator/escalation_write_test.go`, `platform/priorityrouting/priorityrouting.go`.
- Do not touch: `cmd/core` (EL).
