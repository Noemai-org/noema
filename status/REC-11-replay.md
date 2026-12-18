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


# Session 2026-12-18 18:20 WAT · REC-11 (C2, A1477: audit, then the one missing test)

## Audit (A1477 §1) against `done_when`, main `ae9161e2a`

`done_when`: "Library and tests only, no command-line polish (A830): one decision replays to the same outcome from its sealed snapshot and pinned policy, and a set replays against a candidate policy and reports the differences, each with tests; the library writes nothing and publishes nothing".

| `done_when` item | What main already satisfies (noema#1154, merge `91874f61f`) | What was missing |
|---|---|---|
| One decision replays to the same outcome from its sealed snapshot and the pinned policy | `record/replay/replay.go:84` `Replayer.Replay`, `replayOne` (queries run through `intake.Policies`, answers combined by `intake.CombinePolicies`, stage by `stageOf` = T11's own rule, composite version bound by `decide.CompositePolicyVersion`). Tests `replay_test.go:18` (ALLOW under the pinned version), `:27` (a refusal replays to the same outcome and reason), `:36` (several capabilities), `:45` (a different outcome is reported with what differs), `:55` (another policy version is a difference), `:64`, `:79` (no policy stage: NOT_REPLAYABLE), `:95` (cannot be evaluated: UNKNOWN, never SAME), `:116` (a query of another snapshot is refused), `:135` (the tenant is the caller's), `:167` (deterministic) | nothing |
| A set replays against a candidate and reports the differences | `replay.go:229` `ReplaySet`, `candidate.go` `NewCandidatePolicies` (a candidate pack loaded in memory); `Report{Rows, Changed, NotReplayable, Unknown, Replayed, Failed}`. Tests `set_test.go:28`, `:72`, `:88`, `:108`, `:123` (a loosened candidate is reported Changed), `:142`, `:159` | nothing |
| Library writes nothing and publishes nothing | `Source` has no write method; `readonly_test.go:26` `TestThePackageImportsNoWriter` (import allowlist), `set_test.go:55` `TestACandidateIsNeverPublishedAndTheReplayReadsOnly`; `Report` has no signature or ID and is not a Decision Record | nothing |
| "Library and tests only, no command-line polish" | no command exists | nothing |
| A source that answers another decision than the one asked | the guard exists at `replay.go:117-118` (`ErrInput`) | **no test** (hand mutant R11 survived the audit run) |

Not a gap of this card: the production `Source` over `decision_record` and the Record, the capability set of T11 per decision (A839; the pre-work above; Architect and C1). Overlap with #1516: none of `record/replay/**` is in the integ/gw1 diff; cut from `origin/main`, not stacked.

## Session summary
- What changed (PR links): `record/replay/source_answer_test.go` (new, test only) and this section.
- Why: the audit's hand-mutant pass found one guard that no test holds.
- Risks, and how they are contained: test only; no code, contract, threshold or behaviour changes.
- Tests added (INV-12, INV-16, REQ-AUD-007): `TestASourceThatAnswersAnotherDecisionIsRefused` (`Replay` and `ReplaySet`; a set refused with no row).
- Regression cases added: the same test (it holds R11).
- Debt entries: none. Conflicts raised: none.

## Adversarial QA (A1477 §4)
- (a) Hand mutants of `replay.go` (script: scratchpad `mut_rec11.py`): 16 run. Before this PR 15 killed and 1 survived: R11 (the source answering another decision accepted). With this PR 16 of 16 killed. The killed ones: a failed evaluation reads SAME; another tenant's decision accepted; the policy version never compared; a stage change not a change; unknown counted as replayed; a decision given twice accepted; reason codes not compared; a WAIT at now accepted; a PERMIT with no rule continues; another snapshot's query accepted; a clarification replayed; the candidate compares the version; not-replayable not counted; no deadline accepted; a CONFIRM without a PERMIT confirms.
- (b) Boundary and fault cases already in the suite: empty set, duplicates, no deadline, no source, wrong tenant, a failing source, an unevaluable policy, a WAIT in the past, a clarification, no snapshot, no query, a loosened and a tightened candidate. (c) Try-to-break: a record that names another tenant or decision, a query of another snapshot, a candidate that permits what the pinned policy refused. (d) `git diff --stat`: one test file and this status file. (e) gitleaks, (f) CI, (g) trace check: in the PR.

## Not done
- A production `Source` and Admissions/FactSource (A839; outside "library and tests only").

## Pre-work for the next agent
- Exact next step: unchanged from the section above (the production `Source`, once the capability set of T11 is recorded).
- Do not touch: `trust/intake/steps_t10_t12.go`.
