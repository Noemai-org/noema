# Session 2026-12-23 · AMB-02 · G2

All data in the tests is SYNTHETIC.

## Session summary

- What changed: the composed Trust now records the CLARIFY it returns. `cmd/core/compose_clarifications.go` (new) builds the clarification history per tenant over the Record logins and sets it on the Trust service. No pull request yet: branch `feat/AMB-02-record-question`.
- Why: the history, the Writer's part and the intake's part were on `main`, but nothing set `intake.Service.Clarifications` in the process. A question was returned with no decision ID, no `clr_` ID and no event, so its rounds could not be counted.
- A defect found on the way: setting the field alone would have turned every candidate-set question into UNKNOWN. Since A1290 the ranking is recorded in the decision's own transaction, so at the time the question is built the Record does not hold the set, and no read gave the set an id. Now the composition names the set, and the intake takes the next version for a set the decision itself records (`ClarificationFacts.NextSetVersion`). A set recorded earlier is still looked up as before.
- A second defect: no production adapter gave the intent its required slots in the pack's order (`AdmittedIntent.SlotOrder`, A803 item 4), so Trust could not name the slot a question is about and the answer was UNKNOWN. The stored-intent adapter now gives it. My own composed test had hidden this, because its stored intent is a double that sets the order.
- A fact that cannot be got is now named in the process log as `CLARIFY_FACTS` (a fixed word and the error's class, never a value). Before, it ended in UNKNOWN with no cause.
- Risks, and how they are contained: a mistake here can only make more answers UNKNOWN, never a question or a write nobody recorded. The lifetime of a question is read from the verified pack limits; no number is in the code.
- Tests added: `cmd/core/compose_clarifications_test.go`, `compose_clarifications_sets_test.go`, `trust/intake/clarify_nextset_test.go`, `orchestrator/portadapters/trust/clarify_nextset_test.go`, `TestAMB02TheRequiredSlotsComeInThePacksDeclarationOrder` in `intents_test.go` (REQ-AMB-004, REQ-AMB-006, US-02, INV-12, INV-16, INV-21, EC-E16).
- Regression cases added: the candidate-set question over the real Writer (`TestAMB02AComposedClarifyIsRecordedItsRoundsAreCountedAndTheThirdEscalates`).
- Debt entries: none. Conflicts raised: none.

## Audit

| done_when | What `main` already satisfies | What this adds | What is missing |
|---|---|---|---|
| US-02 passes | `trust/decide/clarify.go` builds the question; `trust/intake/clarify_record.go` builds its facts; the Writer records it | the question is recorded in the composed core, round 1, round 2, then ESCALATE `ROUNDS_EXHAUSTED` | the customer does not see the question: the event-stream producer is another task, and the answer is AMB-03 |
| EC-A01 to EC-A04 pass | `trust/decide` label rules and tests | the stored labels of the real pack are checked for names and digit runs | nothing in this card |
| labels match the allowed-field regex; at most 4 digits in a row | `trust/decide/clarify.go`, `orchestrator/portadapters/trust` labeller | the same check on the recorded question | nothing in this card |
| history from the fixture loader if R3 is late | not needed: the real read is on `main` | nothing | nothing |

Pack wording that does not exist yet, and is not written here: the `en-NG` templates have `fin.clarify.when` only. The pack's own question keys `fin.clarify.options`, `fin.clarify.by_time`, `fin.clarify.by_recipient`, `fin.clarify.by_account` and `fin.clarify.by_amount` have no text. The question is recorded with its key and its options. A surface that cannot find the text must fail closed.

## Overlap

`cmd/core/compose.go` is changed by one call (4 lines), in its own last commit. Open pull requests that touch the same file: #1637, #1630, #1629, #1625, #1621, #1610, #1548 and the BEN-39 stack (#1588 to #1597). None touches `clarify_record.go`, `ports_clarify.go` or `clarify_history.go`.

## Checks

- Red seen locally: `compose_clarifications_test.go:225: round 1: CLARIFY, decision "", stopped by  (<nil>); want a recorded CLARIFY`.
- Second red: `intents_test.go:94: slot order [], want the pack's: zeta_slot, first_resource`.
- Neutrality guard: no new finding.
- Hand mutants: 17 run, 17 killed. Four of them first survived (the set id of a resolved reference, a set id the read gave, and the pack set's router twice); `compose_clarifications_sets_test.go` was added for them.
- Empty: no pack, no limits, no Record login, an empty pack set. All answer UNKNOWN and record nothing.
- Replayed: the same turn sent again returns the stored decision; three events stay three.
- Concurrent (replaced on 2026-12-24 by migration 0085, last section): two turns on one intent can read the same count, because the count is read before the transaction (A803). Both questions are then recorded as the same round. The next one counts both and escalates, so no question goes unrecorded and none is asked beyond the ceiling later; neither set is the current one for the answer (AMB-03 compares with the Record).
- Crash at each step: the ranking, the decision and the question are one transaction of the Writer (its own tests on `main`); before it nothing is written.
- Wrong tenant: a tenant with no Record login or no pack set of its own is refused. Wrong identity: not applicable here, the candidates are read for the session's principal as before.
- Every package that uses the intake was run once whole: all passed (16 packages).
- Clock skew: the expiry is the evaluation's one clock reading plus the pack's lifetime.

## Known limits

- A turn sent again after its own second question counts that question, reaches `ROUNDS_EXHAUSTED` and conflicts with the stored CLARIFY, so the answer is UNKNOWN. Nothing wrong is recorded.
- An intent whose required slots are all resolved and that still carries an ambiguity flag has no slot to ask about, so it is UNKNOWN. That rule was there before.
- Replaced on 2026-12-24 (A1972, last section): with pack sets, each question lives as long as its intent's pack says.

## Pre-work for the next agent

- Exact next step: AMB-03, the answer to a recorded question (branch `feat/AMB-03-answer-binding`, stacked on this one).
- Open questions (owner): the missing pack wording above (pack owner).
- Files to read first: `cmd/core/compose_clarifications.go`, `trust/intake/clarify_record.go`.
- Do not touch: the strict `SetVersion` and its tests (A1290).

# Session 2026-12-24 · AMB-02 · G2

Rulings built: A1972 (lifetime and local formats). Conditions of the second reviewer on noema#1666 cleared: differing lifetimes, and two turns at once.

## Session summary
- What changed: `cmd/core/compose_clarifications.go` (a question lives as long as the pack that declares its intent says; the shortest of the tenant's packs when no pack is known for the intent), `cmd/core/compose_label_format.go` and `labeller` (times and amounts in the pack's zone, layout and grouping), migration `0085_one_question_per_round.sql` and `recorder.ErrRoundAsked`.
- Why: a tenant with two packs of different lifetimes got no question at all; a bare UTC instant or `20,000.00` could not be shown on the card; two turns at once recorded round 1 twice.
- Risks, and how they are contained: a pack without `tenant_zone`, a locale format or units now stops the start instead of making labels nobody may show. The migration fails on a database that already holds two questions of one round.
- Tests added: `TestAMB02TheLifetimeOfAQuestionIsItsIntentsPacksAndTheShortestWhenTheIntentIsUnknown`, `TestAMB02TwoTurnsAtOnceRecordOneQuestionOfARound` (real PostgreSQL), `TestTheSameRoundOfASlotIsAskedOnceInAConversation`, `TestARoundOfASlotHasItsNamedUniqueIndex`, `TestTimesAndAmountsAreWrittenInThePacksLocalFormat` (REQ-AMB-004, REQ-AMB-006; INV-14, INV-16, INV-21; AGENT-13).
- Tests changed: `TestAMB02TheLifetimeOfAQuestionIsTheOneAllPacksOfTheTenantStateOrNone` is replaced, because A1972 replaces its rule; three label expectations are now the local form.
- Conflicts raised: none. Debt entries: none.

## Audit
| Item | Before | Now | Missing |
|---|---|---|---|
| US-02, EC-A01 to EC-A04 | the question was recorded | it is recorded for tenants whose packs differ, once per round | the wording of five question keys (report to the pack owner) |
| labels: allowed fields, at most 4 digits in a row | held | held, and a time and a whole amount also pass the card's stricter rule | an amount with a minor part of three major digits or more (`20,000.50`) is still refused by `overlay-card.v1`, so that question is withheld |

Overlap: `cmd/core/compose_candidates.go` is changed by four lines; `trust/recorder/recorder.go` by nine lines.

## Pre-work for the next agent
- Exact next step: the answer (AMB-03) is stacked on this branch.
- Open questions (owner): should `overlay-card.v1` allow a grouped amount with a minor part (contract owner)?
- Do not touch: migration 0085 after merge.

# Session 2026-12-24 (second) · AMB-02 · hand mutants

- 17 hand mutants of the lifetime, label format and round code (one wrong attempt repeated): 14 were caught by the tests that stood; 3 were not and now are.
- Tests added for those three: `TestAMB02TheLabelsFormatIsThePacksAndNeverAGuess` (a pack with two locale formats or no zone is refused, and the zone is the pack's), the turn of the year in the pack's zone in `TestTimesAndAmountsAreWrittenInThePacksLocalFormat`, and `TestTheMinorMarkIsWhatThePatternPutsBetweenTheTwoParts`. The code was right in all three; no non-test code changed.
- The index of migration 0085 made not unique is caught twice: by its named test and by two turns at once on real PostgreSQL.
