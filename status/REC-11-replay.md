# Status · REC-11 · replay of past decisions against a pinned or a candidate policy (Core Engineer 2)

Updated 2026-12-02. All data is SYNTHETIC. State: library and tests in review (slice 1). C1 reviews (A825).

# Session 2026-12-02 22:00 WAT · REC-11

## Session summary
- What changed (https://github.com/Noemai-org/noema/pull/1154): new package `services/core/record/replay` (single-decision replay, set replay against a candidate that is loaded in memory, a Report) and one additive export in `trust/intake` (`CombinePolicies`, the stage's own combining function).
- Why: A830 (REC-11 library and tests, no command-line polish, due Mon 7 Dec); OD-P-154 (read-only, candidate never published, a report and never a Decision Record).
- Risks, and how they are contained: see the PR body. The library has no write port; an import allowlist test fails if a writer is imported.
- Tests added (INV-21, INV-03, INV-12, INV-16, REQ-AUD-005): `replay_test.go`, `set_test.go`, `stage_test.go`, `readonly_test.go`; `trust/intake/policy_combine_export_test.go`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none; readings in the PR body.

## Pre-work for the next agent
- Exact next step: a production `Source` over `decision_record` and the Record (it needs the intent version, node and the authorized capability set of each decision, which the Record does not hold today), and production `Admissions` and `FactSource` (both have none; `status/TRU-adapters-policies-clocks.md`).
- Open questions (owner): whether the capability set of T11 is to be recorded with each decision (Architect, C1).
- Files to read first: `services/core/record/replay/README.md`, `trust/intakeadapters/policies.go`, `trust/intake/policy_combine.go`.
- Do not touch: `trust/intake/steps_t10_t12.go` (the stage's own logic; replay reads it, never copies it).

## Inputs for REC-15 (A839, 3 Dec 2026)
- REC-11 stays at the policy stage for the POC (A839, in DEC-2026-12-03-architect-rulings-a835-a842, docs#270). Replay covers the policy stage only: it does not re-derive steps T1 to T10 and T12 to T15.
- REC-15's incident bundle states "replay covers the policy stage only" (A839, second bullet). REC-15 is EL's task; this file is the input from REC-11.
- The capability set (T11) is added to the Trust decision payload by C1 only if time remains after EXE-13; otherwise it goes in the debt register (A839, first bullet). Until then a decision's capability set is not in the Record, so the library cannot replay it.

# Session 2026-12-05 21:10 WAT · REC-11 (order on noema#1154)

## Session summary
- What changed (PR links): noema#1154. (1) A policy stage that cannot be evaluated is UNKNOWN whatever the Record says (it was NOT_REPLAYABLE unless the record said UNKNOWN): a failed baseline is never SAME and never "not replayable". NOT_REPLAYABLE is only for a decision with no policy stage by design. (2) `Report` gains `Replayed` and `Failed` (SR's replay count); `Replayed + Failed + NotReplayable` equals the rows. (3) A recorded query that names another snapshot than the decision's (or none) is refused with `ErrInput` (Codex 4811894194).
- Why: the Architect's order on noema#1154 ("a failed baseline is UNKNOWN; post the replay count (replayed, failed) that SR asked for") and Codex's P2s. Codex 4776428327 (candidate against pinned stage) was fixed at the earlier green `f6500fb0` (`changed` compares the stages; `TestALoosenedCandidateReportsChanged`) and is answered, not changed again.
- Risks, and how they are contained: the old test that expected NOT_REPLAYABLE for a failed evaluation of a recorded ALLOW changed its expected result because the order changes the behaviour (it became `TestAPolicyThatCannotBeEvaluatedIsUnknownWhateverTheRecordSaid`; not deleted, not weakened). The order names the baseline; the same rule applies to a candidate's failed evaluation, which is the safer reading.
- Tests added (REQ-REC-011, INV-12, INV-16, INV-07, INV-21): `TestAPolicyThatCannotBeEvaluatedIsUnknownWhateverTheRecordSaid`, `TestAQueryOfAnotherSnapshotThanTheRecordedOneIsRefused`, `TestAFailedBaselineIsUnknownAndTheReportCountsReplayedAndFailed`.
- Regression cases added: the three above. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the real `Source` adapter fills `Recorded.SnapshotID` and each query's `SnapshotID` from the same Record row; a mismatch is `ErrInput`.
- Do not touch: `changed` (Codex 4776428327 relies on it).

