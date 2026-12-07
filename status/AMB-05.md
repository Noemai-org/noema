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

## Session 2026-11-29 · C1 · AMB-05 · the Temporal timer and the Postgres read (stacked on C2's lapse rule, noema#1091)

### Session summary
- What changed: `lapse.Config.NextDue` (the time of the next lapse, agreeing with `Next` at its boundary); `workflows.ClarificationLapse`, the minimal timer (read the next lapse from Postgres, sleep with Temporal's own timer, apply it through a write activity that re-reads Postgres, go round again; ends NOT_WAITING, EXPIRED or REARM after `MaxRounds`); the two activities (`ReadLapseDue` a read, `ApplyLapse` a write, one attempt, both in the retry table); `orchestrator/lapse/pgread`: the facts of an investigation (state from its row as the orchestrator login, times from the Record as the record_read login), `NextLapse` (the `workflows.LapseReader`), and `Waiting` (the restart reconciliation read).
- Why: AMB-05's expiry by "a minimal Temporal timer ... with Postgres as the authority", on C2's pure rule. The Architect's A790 ruling (the 72 hours start at the last activity) is the reading `lapse` already takes.
- Risks: nothing starts the workflow or registers it with a worker yet, and nothing implements `LapseApplier` (below); a pack that never writes CLARIFICATION_REQUESTED leaves `OptionsIssued` zero, and `NextLapse` then fails closed (`ErrFacts`) instead of guessing. The workflow holds no state: a restart re-arms from `Waiting`.
- Tests added (REQ-AMB-006, US-11; INV-12, INV-30, AGENT-16): 4 in `lapse/due_test.go`, 8 in `workflows/lapse_test.go` (Temporal test environment, simulated clock, no wait), 8 in `pgread/pgread_test.go` (real PostgreSQL). Red at `87d5fe5f6`. Hand mutants: 6 run, 6 killed (one survivor was a dead guard and was removed).
- Debt entries: none. Conflicts raised: none.

### Not built, named (the plan row's "Done when" is still not met)
1. **`LapseApplier`** (the write): it must re-read Postgres and, if the lapse is still due at its own clock, append `CLARIFICATION_EXPIRED` (no state change) or move the investigation through the store's `AppendChange` (`AWAITING_CLARIFICATION` to `DORMANT`, `DORMANT` to `EXPIRED`) as `core-workflows`. Whether `CLARIFICATION_EXPIRED` is Trust's (`core-trust`, as the CLARIFY decision is, A786) or the orchestrator's is not ruled: the safer reading is that the orchestrator records the lapse of a timer it owns, but the Architect decides.
2. **Who writes `CLARIFICATION_REQUESTED` and `CLARIFICATION_ANSWERED`** (the times the read depends on): the CLARIFY decision writer (A786, another PR) and the SLOT handler (A786).
3. **The durations**: `lapse.New(optionsTTL, dormantAfter, expireAfter)` takes them from the pack or the tenant; the pack member is not defined (a pack-schema decision, the same kind as RES-03's advice map).
4. **The worker start site and the reconciliation caller**: EL's (A788). `Waiting` is the read; the caller starts one `ClarificationLapse` per id with a workflow id derived from tenant and investigation, so two starts are one.
5. **The resume** (re-authentication, re-reading all evidence, the candidate set version, `INVESTIGATION_RESUMED`) is not built here.

## Pre-work for the next agent
- Exact next step: the `LapseApplier` over the store's `AppendChange` and the Record appender, once the Architect rules the emitter of `CLARIFICATION_EXPIRED`.
- Files to read first: `workflows/lapse.go`, `orchestrator/lapse/pgread/pgread.go`, `orchestrator/lapse/due.go`.
- Do not touch: `orchestrator/table.go`.

## Session 2026-11-29 · C2 · AMB-05 · A798 and A790
- **A790 ruled** the open decision above: the 72 hours start at the last activity (what this slice does). No change.
- **A798 ruled** "#1091: zero options issued must not error. C2 fixes it so dormancy can evaluate `LastActivity`." Done, red first (red `04a6f6272`, assertions; CI red not observed: queue): a waiting investigation with a zero `OptionsIssued` has no options to expire, and `Next` still evaluates dormancy from `LastActivity`. A zero `LastActivity`, a `LastActivity` after now and an `OptionsIssued` after now stay `ErrFacts`.
- **One existing assertion changed, by the ruling (disclosed):** `TestFactsThatCannotBeJudgedAreAnErrorAndNeverALapse` listed "a waiting one, no issue" as an error; A798 reverses it, so that case is removed from the list and three new tests cover it (dormancy from the last activity, no `ExpireOptions` whatever the expired flag says, and the activity checks that remain).
- Hand mutants on the change: 3 run, 3 killed (zero issue expires; zero issue errors; no last-activity check).
- C1's timer (#1099) is stacked on this branch: it reads `Investigation` as before; a zero `OptionsIssued` is now accepted.

## Session 2026-12-01 · C1 · AMB-05 · A806: NextDue and the merge of #1091 (noema#1099)
- **A806 applied.** C2's fix (`42763e39a`, A798) is merged into this branch (commit `acc5437d`, a merge with no code conflict; the only conflict was this file, both sections kept). Codex's P2 on `lapse/due.go` is fixed: `NextDue` no longer rejects a zero `OptionsIssued`. A zero `OptionsIssued` means no options are open (as in `Next`, A798), so a waiting investigation's next lapse is dormancy from its last activity, and `NextDue` agrees with `Next` at the boundary. A zero `LastActivity` is still `ErrFacts` (INV-16).
- **One existing assertion changed by the ruling (disclosed, not weakened):** `TestFactsThatCannotBeJudgedHaveNoDueTime` listed "waiting with no options" as an error; A806 and A798 reverse that, so the case is removed and two new tests cover it (`TestAWaitingInvestigationWithNoOptionsOpenIsDueDormantFromItsLastActivity` with the agreement with `Next`, `TestAWaitingInvestigationWithNoOptionsOpenAndNoLastActivityIsStillAnErrorOfFacts`).
- **Directive reading:** "open options with a zero `OptionsIssued`" has no distinct case: with the expired flag false and no issue time there are no open options, and `Next` (A798) answers dormancy for it, so `NextDue` does the same.
- Red `cc53bac9` (own commit, after the merge). Hand mutants: 3 run, 3 killed (zero issue errors again; zero issue schedules an options expiry; no last-activity check).
- The durations (options expiry, dormancy, expiry) are taken from `lapse.New(...)`; the pack's required trust-limits members (A803 item 1) are added by their own PR; this PR holds no number.
- A code push: a fresh SR READY is needed.

# Session 2026-12-01 21:30 WAT · AMB-05 (A803 item 1, A808: the Config reads the pack's three times)

## Session summary
- What changed (PR link: #1099): `lapse.FromLimits(Limits)` builds the `Config` from the pack's three clarification times (`ClarificationOptionsExpiryMS`, `ClarificationDormancyMS`, `ClarificationExpiryMS` of `platform/trustlimits.Limits`, merged by #1127), through a consumer-side interface, so `lapse` imports no pack code and holds no number (AGENT-16). An accessor that cannot answer is an error and no Config; the ordering and positivity of `New` still apply. #1091 has merged and this PR's base is `main`.
- Tests added (REQ-AMB-006; INV-16): `from_limits_test.go` (five tests). Hand mutants: 4 run (options and dormancy swapped, seconds for milliseconds, the dormancy error ignored, and the first accessor error): all killed; the third survived the first test and is killed by `TestEachAccessorThatCannotAnswerAloneGivesNoConfig`.
- Risks: none new. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the composition that starts the timer (the applier and start site, a named follow-up) calls `FromLimits(trustlimits.Limits)` for the tenant's pack.
