# AMB-05 · clarification timeout, abandonment and resume

Updated 2026-11-28. All data is SYNTHETIC. Plan owner: C1+AG; built by C2 on the Architect's order A777 to A783, "Start G2" (relayed; committed in docs as `DEC-2026-11-28-architect-rulings-a777-a783`, which names no detail of AMB-05, so the plan row and PERD REQ-AMB-006 are the specification). C1 is told in the PR.

## Task card
- Task: AMB-05 · REQ-AMB-006 (US-11, POC-FR-13; EC-T06, EC-C03) · SoT: INV-30, AGENT-16 · Needs: AMB-02 (the clarification request contract).
- Done when (plan): US-11 passes: every evidence item used has `read_at` after the resume. **Not met by this PR.**
- Allowlist: `services/core/orchestrator/lapse/` (new package), this file.
- Acceptance criteria for this slice: the rule of which lapse is due (options expiry, dormancy, expiry), exact at the boundaries, only in the two states it is about, with no default durations.

## State
- **Built:** `orchestrator/lapse` (see its README). The three actions are arrows of the real transition table (`AWAITING_CLARIFICATION` to `DORMANT`, `DORMANT` to `EXPIRED`) and `CLARIFICATION_EXPIRED` is not a state change; the tests read the table.
- **Safer reading taken (AGENT-20):** REQ-AMB-006 says "72 h pass without resume" and "Resume within 72 h"; the transition table says "72 hours without a resume" from `DORMANT`. The plan does not say whether the 72 hours start at the last activity or at dormancy. This slice counts from the last activity (the earlier expiry). **Decision needed (Architect):** from last activity (this slice) or from the moment of dormancy (30 minutes later). Changing it is one line and one test.
- **Not built, and why:**
  1. The Temporal timer and the Postgres read: the generalised timer is OUT-03's (week 3) and the plan says "a minimal Temporal timer"; it needs the Temporal worker and the store's last-activity and options-issued columns. Does the investigation store hold `LastActivity` and the issue time of the options? Not checked here: the options' issue time lives with the clarification (AMB-02/AMB-03, noema#1084).
  2. The durations as pack or tenant configuration: the pack member is not defined (a pack-schema decision, the same kind as in RES-03).
  3. The resume: re-authentication, principal equality, re-reading all evidence, incrementing the candidate set version, `INVESTIGATION_RESUMED` (INP-01 slices 2 to 6, noema#1075 to #1077, cover the open investigation and the event; the re-read and candidate version are not built), and "resume after EXPIRED starts a new investigation linked to the old one".
  4. `INVESTIGATION_STATE_CHANGED` for the two state changes (the existing recorder, noema `cmd/core/recorder.go`, `AppendChange`).

## Session 2026-11-28 · C2 · AMB-05

### Session summary
- What changed (PR links): the pure lapse rule (this PR).
- Why: the plan row starts with the timing rule; the timer and the store are built on it.
- Risks, and how they are contained: nothing calls the package yet; it cannot change behaviour. Facts that cannot be judged are an error (INV-16), never "nothing due".
- Tests added (REQ-AMB-006, INV-30, AGENT-16): 11 in `lapse_test.go`, boundary tests at the exact duration (a clock value is passed in, no real wait). Red at `2caf93979` (assertions; CI red not observed: queue). Hand mutants: 12 run, 1 survived (options clock from the last activity) and was killed by an added test; 12 of 12 killed after.
- Regression cases added: none beyond the tests. Debt entries: none. Conflicts raised: none (the 72-hour reading above is an open decision).

## Pre-work for the next agent
- Exact next step: the Architect rules the 72-hour start; C1 or EL builds the Temporal timer and the Postgres read over `lapse.Config.Next`, then the resume re-reads.
- Files to read first: `services/core/orchestrator/lapse/`, `orchestrator/transitions.yaml` (lines 19 to 21, 55 to 56).
- Do not touch: `orchestrator/table.go`.
