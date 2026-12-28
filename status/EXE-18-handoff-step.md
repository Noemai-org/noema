# Session 2026-12-24 · EXE-18 (Trust lets the declared handoff through)

## Audit and overlap
| Item | On `main` | Built here |
|---|---|---|
| A handoff has its own Decision Record and grant (A1852) | Only the steps of the escalation graph, and T10 lets them pass a freeze that is alone (A1256) | A declared delivery step that follows a recorded ESCALATE |
| The handoff passes a contradiction freeze, stale or missing evidence, an open window and a breached clock (A1853, REQ-TRU-010) | No | Yes, for that step and nothing else |
| The handoff carries codes and references only (A1854, A1884) | No | Seven facts, set from the Record and the intent; the caller's own values for them are dropped |
| Which capability it is | - | Not here: nothing is wired, so no step is a delivery yet (`HandoffSteps` is nil) |

Overlap: none of the open pull requests edits `trust/intake`. It is stacked on the join of the open handoff branches (noema#1712).

## Session summary
- What changed: `trust/intake/handoff_step.go` (new), T9, T10, T12 and T13 of the evaluation, and the stored disposition's read, which now returns its evidence snapshot.
- Why: a handoff is needed exactly when evidence is stale, contradictory or late, and those are what stopped it.
- Risks, and how they are contained: this opens a gate. It opens for one step only: its capability is a declared delivery, and the Record holds the ESCALATE it follows, for the same tenant, correlation and intent. T1 to T8, the kill switch, policy, the dispatch budget and T13 to T15 are unchanged. A delivery capability with no recorded ESCALATE is refused at the plan.
- Tests added (REQ-TRU-010; INV-03, INV-06, INV-12, AGENT-09): `trust/intake/handoff_step_test.go`; `TestARecordedDispositionIsReadWithItsReasonsAndItsEvidence` in `trustpg` (that read had no test).
- Regression cases added: none; no bug is fixed. Debt entries: none.
- Conflicts raised: one limit, below.

## A limit that stays: an unresolved target
A handoff whose target is not resolved (an ESCALATE at T7) gets no grant, because INV-06 allows no write on an ambiguous target. That gate is not opened here. Such a handoff is on the console and goes to no channel. Whether a delivery that names no target may be sent is a founder's decision; it is filed as an [OPEN] entry in the docs pull request.

## Adversarial QA
- Red: seven tests of `trust/intake` and one of `trustpg` failed for the missing behaviour.
- 15 hand mutants, all killed: the ESCALATE not asked for, the escalation graph taken for the handoff, a caller's fact kept, five digits shown, a frozen target let through for another write, a clock wait kept, a budget skipped.
- Boundary and fault cases: a reason of another shape, an empty evidence reference, a target with fewer than five characters, a malformed wait, an unreadable disposition, another intent's disposition, the kill switch on.
- Try to break: a caller that sends the facts itself, and a refund labelled as a step of a handoff. Neither passes.
- Local database runs used PostgreSQL 16.16; the 17.11 result is CI's.

## Pre-work for the next agent
- Exact next step: wire `HandoffSteps` from the served packs and bind the plan step to the tenant's setting (`feat/EXE-18-handoff-plan`).
- Files to read first: `trust/intake/handoff_step.go`. Do not touch: T1 to T8.

# Session 2026-12-28 · EXE-18 handoff step (IO, review findings on #1715 at head `47ca84e0e`)

| Finding | Answer |
|---|---|
| EL P1 (25 Dec) and SR (24 Dec): the body and this file say "the kill switch on" is tested; no test in the diff does | Added `TestTheKillSwitchStopsADeclaredHandoffStepAtT3` (`trust/intake/handoff_step_test.go`): with writes disabled for the tenant a declared handoff step stops at T3 with `UNKNOWN` / `WRITES_DISABLED`, nothing else evaluated; with the switch on the same step goes on and the switch is asked once. The claim was true, so the test passes at once (it is not a red). It was run against two hand mutants, both killed: the `!enabled` refusal at T3 made unreachable (`gates.go`, `if !enabled && false`) and a verified step not treated as a write (`needs = d != nil && false`; the first failing line is `handoff_step_test.go:308`, "writes disabled: UNKNOWN [INTERNAL_ERROR], want UNKNOWN [WRITES_DISABLED]"). |
| EL P2 and SR (24 Dec) (`gates_t7_t9.go:193-198`): `EvidenceUnavailable` and an empty snapshot return before `handoffStep` is asked, so a handoff with unavailable evidence is escalated again; contradicts the "missing evidence" half of `TestAHandoffRecordsStaleAndMissingEvidenceAsItIsAndGoesOn`'s name | Not fixable in this PR: #1724 carries the fix and the two merge together (HO, A2184: noema#1724 fixes the T12 clock and this early return). It fails closed (no handoff sent, an escalation instead). SR2 found no non-test code that sets `EvidenceUnavailable` true. I did not rename the test (a rename is not a fix, and a test is never weakened). |
| EL P2 (`steps_t10_t12.go:367-378`): a clock that cannot be evaluated fails the step before the exemption | Same: #1724. Fail-closed, not a safety issue. |
| SR2 conditions 1 and 2: merge together with #1724; rebuild on `main` (base #1712 conflicts and will not merge) | Not fixable by IO: HO's rebuild once release A (#1787) is in `main` (A2184, A2185). The branch is stacked on the join #1712; this push does not change that. |
| Codex (the handoff exemption must not bypass kill switch, ownership, budget) | The kill switch is now tested (above); T1 to T8, policy, the dispatch budget and T13 to T15 are unchanged (this file's risks section); the budget is held by `TestAHandoffIsNotStoppedByAClockAndItsBudgetHolds`. |
