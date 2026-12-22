# Session 2026-12-02 22:45 WAT · STM-01 (A827: the orchestrator Escalation port)

## Session summary
- What changed (PR #1149): `orchestrator.Escalation` (set with `Runner.WithEscalation`; not a `Ports` field, because every `Ports` field is a /readyz component in `cmd/core`, and this one is optional until EL wires it), `EscalationRequest` and `ErrEscalationNotOwn`. A run that takes the ESCALATE arrow (the read runner and the write runner) calls `Start` after the move to ESCALATING is on the Record, and only when the Trust result's decision id is a plain id and names the run's own intent (`Decision.IntentRef` equals the run's intent ref, no default). Anything else returns `ErrEscalationNotOwn`, starts nothing and leaves the recorded ESCALATING. No other outcome starts one. A run with no port ends as before.
- Why: A827. The workflow id derives from the decision id in the adapter EL wires in `cmd/core`; the port passes `DispositionDecisionID` and nothing derived from the correlation, so one decision starts one workflow and a new disposition starts its own.
- Tests (REQ-TRU-010, REQ-RCV-003; INV-12): `escalation_test.go` (four tests). Hand mutants: 5 run, 4 killed (another intent accepted, no decision id check, keyed by the investigation, a start for a non-ESCALATE) and 1 equivalent (dropping the explicit "no intent named" test: the run's intent ref is never empty, so the equality check still refuses).
- Not done: `cmd/core` wiring and the workflow id of `EscalationStarter` (EL, A827).

## Pre-work for the next agent
- Exact next step: EL implements `orchestrator.Escalation` over `EscalationStarter`, with `escalationWorkflowID` from the decision id, and sets `Ports.Escalation` in `cmd/core`.

## CI note (2 Dec, 23:30 WAT)
- The first green failed `TestEveryComponentFieldHasAReadinessName` in `cmd/core`: a `Ports` field must have a /readyz name, and `cmd/core` is EL's. The port is now set with `Runner.WithEscalation` (the write runner embeds the runner), so `Ports` and `cmd/core` are unchanged. The tests build the runner through the setter; no assertion changed.
