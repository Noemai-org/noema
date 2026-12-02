# Session 2026-11-29 · TRU-02 · A795, A786 (C1, interim, relayed): the Recorder port passes a CLARIFY's facts to the Writer

## Session summary
- What changed: `intake.RecordRequest` gains `Clarification *intake.NewClarification` (slot, candidate set id and version, expiry, round); the Recorder's adapter (`orchestrator/portadapters/trust`) maps it to `recorder.NewClarification` and refuses, before any transaction opens, a CLARIFY with none and any other outcome with one (`ErrRecordRequest`). Stacked on #1101 (the Writer that writes the CLARIFY).
- Why: A795 and A786: the Writer of #1101 needs the facts and nothing handed them to it.
- Risks: nothing in `trust/intake` builds the facts yet (named below), so a CLARIFY recorded by the intake today is refused by the adapter as ErrRecordRequest, which the intake reports as UNKNOWN (fail closed). It was refused by the Writer before.
- Tests added (REQ-AMB-004, REQ-TRU-001; INV-03, EC-E16): `recorder_clarify_test.go` (two). Regression cases: the red at `725f34716`. Debt entries: none. Conflicts raised: none.
- Hand mutants (A738), each caught: the mapping dropped; the shape check dropped; only the missing-facts side of the check; the round hard-coded (the first test then used round 2 and a candidate set version of 3 so this one is caught too).

## Not built (named, with the ruling each needs)
- The intake's T7 does not build the facts. It lacks, in its ports: the slot name (the intent's unresolved slot), the candidate set id and version (`Candidates.ScopedCandidates` returns neither), the round (a count of the slot's earlier rounds from the Record or the investigation), and the expiry: no pack or trust-limits member gives the life of a question (OD: AMB-05 needs the same value). A pack-schema decision (additive member) and a ruling on where the candidate set id and the round come from are needed. Until then: the intake's CLARIFY is not recordable.
- The early CLARIFY (no basis yet) depends on the migration widening the early-key CHECK to ESCALATE, REJECT and CLARIFY and the reason MISSING_SLOT (A795 items 1 and 2), which another PR does.

## Pre-work for the next agent
- Exact next step: after the pack-schema ruling, extend `intake.TargetCandidates` (slot, candidate set id and version) and the limits (question life), count rounds, and have T7 set `RecordRequest.Clarification`.
- Do not touch: `trust/recorder` (#1101).
