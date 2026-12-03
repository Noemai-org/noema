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
