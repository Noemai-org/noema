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

# Session 2026-12-13 · STM-01 escalation wiring (A1255, items 1 and 2), in noema#1511 (UND-15)

## Session summary
- Open question CLOSED by A1255 item 1: the SLA phase of a new escalation case is the phase Trust's T12 computes (never a constant). Built in `cmd/core/compose_escalation.go` (`escalationQueues`): the scope reader gives the correlation's admitted intent node and newest sealed snapshot; the Clocks input of the Trust service (the code of T12) gives the clocks that apply and their anchors; `trust/clocks.Evaluate` at the service clock gives each phase; the most severe phase is the case's; the queue is that phase's `owner_queue` in the pack's priority routing (`platform/priorityrouting`, bytes from the verified pack). No clock, a phase with no entry, or any failed read is an error and no queue. The decision record does not carry the phase, so the same T12 clock code runs over the sealed snapshot (the A1255 fallback).
- `Escalation` adapter (`escalationStart`): asks Trust for the action decision on the create capability that follows the disposition (A503; `RouteDecider.DecideStep`, `RouteSessionHandoff.DecideStep`) and starts `EscalateCase` with that grant; the workflow id derives from the disposition decision id (`escalate_<tenant>_<decision>`), and an already started workflow is not an error. Both ports are given to the runner in `buildSurfaceRunner` (`WithEscalation`, `WithEscalationQueues`) through `Components.Escalation` / `EscalationQueues`; the real starter is plugged in after the worker's Temporal connection exists (`lateEscalation`).
- Workflow (`EscalateInput.RecordEvidence`, set by the starter): create -> VerifyRead -> read back -> evidence grant (Trust, evidence packet = the sealed snapshot's hash) -> write -> VerifyRead -> route grant -> write -> VerifyRead. An unknown outcome is never retried: it is verified by its key (Outcome's verifier, with the A1254 B1 settle wait); only ACHIEVED goes on, any other verdict or an unreadable verification stops the case with a reason. The case without `RecordEvidence` is the earlier create-and-route case (kept for the existing e2e tests; debt below).
- Tests (Temporal test environment): `workflows/escalate_evidence_test.go`; Trust step decision: `routedecider_step_test.go`; adapters: `cmd/core/compose_escalation_test.go`.
- Assertions changed: `cmd/core/worker_start_test.go` (workflow id now from the disposition decision id; input carries `RecordEvidence`), `cmd/core/wire_readiness_test.go` (the two new Components ports are not components /readyz names).
- Not done / disclosed: the tests above were written with the code, so no red run was seen for them (AGENT-11); the DB-backed pieces (scope reader SQL) are proven only by CI; the earlier create-and-route case without evidence stays until the e2e tests move to the evidence case (debt for the next agent).

## Pre-work for the next agent
- Exact next step: read the G1 run's escalation cases (TMO): classification EXECUTION_OUTCOME_UNKNOWN, three writes, VERIFICATION_READ and VERDICT per write; move `execution/e2e` to `RecordEvidence` and retire the old case.
- Files to read first: `cmd/core/compose_escalation.go`, `workflows/escalate.go`.
- Do not touch: thresholds, TTLs, the priority routing member (pack data, AGENT-16).

# Session 2026-12-13 (later) · A1256, T10 for an escalation continuation, in noema#1511

- Built (`trust/intake/steps_t10_t12.go`, `disposedUnderA1256`): a continuation passes T10's escalate branch only when (1) its capability is in the pack's escalation plan (`Service.Escalation`, now set from the pack's escalation graph in `cmd/core`); (2) the disposition it names is read from the Record as the tenant (`trustpg.Dispositions.Recorded`, new `intake.Dispositions` port) and is an ESCALATE of the same intent and correlation; (3) T10's current reason is among the reasons that disposition recorded (no snapshot comparison); (4) the target is not frozen and the classification is not a contradiction. The first evaluation, a different reason, a missing or other-intent or other-correlation or non-ESCALATE disposition, a capability outside the plan, a frozen target and a missing port all still escalate; an unreadable Record fails the step closed. T11 to T15 apply to the step as before.
- Red first: `trust/intake/a1256_t10_test.go` (the matching case and the unreadable Record failed before the change; the others held before and after).
- The "note on the Decision Record" of A1256: the step's decision already records `disposition_decision_id` (A503, now set because `Service.Escalation` is wired), which names the disposition. I added no new Record field (that needs a contract change, AGENT-15); say if you want one.
- Also fixed: `Service.Escalation` had no production caller, so a step never recorded its disposition.
- Hand mutants on the earlier escalation tests (not red first): dropping the ACHIEVED check fails `TestAWriteWhoseVerdictIsNotAchievedStopsTheCaseWithItsReason` and `TestAVerificationThatCannotBeReadStopsTheCase`; starting without a queue fails three `orchestrator` tests; removing the empty-queue refusal in the cmd/core start was NOT caught, so `TestNothingIsStartedWithoutAQueue` was added (it fails under that mutant). Trust's outcome and reason codes are logged when the start fails.
