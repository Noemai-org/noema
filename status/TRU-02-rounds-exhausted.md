# Session 2026-12-02 12:00 WAT · TRU-02 (A814 item 2: a slot asked the most times is escalated, not refused)

## Session summary
- What changed: when the slot of a CLARIFY has been asked about the most times it may be (`ceilings.MaxClarificationRounds`, read from the Record), the intake reaches an ESCALATE with the core reason `ROUNDS_EXHAUSTED` before the round check and records it like every early ESCALATE (null basis, keyed by the turn). `decide.Decision.Escalated` turns a CLARIFY into that ESCALATE (same intent version and authority, no question); any other outcome is refused. A failure to record it is UNKNOWN, never an ESCALATE nobody recorded (EC-E16). The `ErrClarifyRounds` check in `clarificationFacts` stays as a second guard.
- Why: A814 item 2. PERD 18 says "maximum 2 rounds per slot reached: ESCALATE (handoff)"; it names no reason code, so `ROUNDS_EXHAUSTED` (the contracts PR this one is stacked on) is the code.
- Tests (REQ-AMB-004; INV-16; EC-E16): `TestA814ASlotAskedTheMostTimesIsEscalatedWithRoundsExhaustedAndRecorded`, `TestA814AnEscalateThatTheRecorderRefusesIsUnknownAndUnrecorded`, `escalated_test.go` (two). One existing expectation changed by the ruling: a slot asked the most times was "UNKNOWN and unrecorded" and is now the recorded ESCALATE. Hand mutants: 3 run, 3 killed.
- Risks, debt, conflicts: none new.

## Pre-work for the next agent
- Exact next step: none here. The handoff the ESCALATE names is the pack's routing of the reason (the pack may route `ROUNDS_EXHAUSTED`).
