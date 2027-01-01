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

# Session 2026-12-23 · AMB-02 · G2 (ask through Trust)

Stacked on noema#1679 (AMB-05).

## Session summary

- What changed: an intent that is not resolved is now put to Trust. Before, both runners moved it to AWAITING_CLARIFICATION on the interpreter's word: no decision and no question were on the Record, so nobody was asked and there was nothing to answer. `orchestrator/unresolved.go` asks Trust, as the turn's own session and with no evidence, and takes the arrow of the decision. An answer that leaves the subject open does the same; before, that run stopped on the evidence adapter's refusal.
- Why: PERD 28.2 names the arrow INTERPRETING to AWAITING_CLARIFICATION "an intent-level clarify via Trust" (REQ-AMB-004, REQ-AMB-006, REQ-TRU-001, US-02, US-11, PUS-01).
- Risks, and how they are contained: an open intent must never write or read evidence for a guessed subject. Any grant, a read, ALLOW, CONFIRM, WAIT, and a question or handoff with no recorded decision are an error with no move. The adapter's refusal is untouched: `cmd/core/compose_unresolved.go` only names it for the runner. The runner asks this way only when no grant was used in the run.
- Tests added: `orchestrator/unresolved_test.go` (both runners and the answer), `cmd/core/compose_unresolved_test.go` with its world (from the message to the recorded question and the answer through the route) (REQ-AMB-002, REQ-AMB-004, REQ-AMB-006, REQ-TRU-001, US-02, US-11, PUS-01, INV-03, INV-06, INV-12, INV-19, EC-E16).
- Regression cases added: `TestAMB02AMessageWithAnOpenSubjectIsAskedAboutOnTheRecordAndItsAnswerIsTaken`, `TestAMB02AnAnswerThatLeavesTheSubjectOpenIsAskedAgainAndHandedOffAfterTheRoundLimit`.
- One existing assertion changed: the case "a clarification is needed" of `TestInterpretationOutcomesTakeTheTableArrows` asserted the move without Trust. `unresolved_test.go` replaces it with the arrow after the decision. No ruling asked for the direct move.
- Debt entries: none. Conflicts raised: none.

What Trust answers for an open intent, observed in the composed core:

| The intent | Trust | The investigation | On the Record |
|---|---|---|---|
| subject ambiguous or missing, 2 candidates | CLARIFY | AWAITING_CLARIFICATION | candidates, decision, question |
| no candidates, one candidate, too many | ESCALATE | ESCALATING | candidates, decision |
| "none of these", first round | CLARIFY | AWAITING_CLARIFICATION | the answer, decision, question of round 2 |
| "none of these", second round | ESCALATE | ESCALATING | the answer, decision |
| options lapsed | CLARIFY; the answer gets 409 | AWAITING_CLARIFICATION | decision, new question |
| every slot resolved, but an ambiguity flag | UNKNOWN | BLOCKED_UNKNOWN | no decision, no question |
| another required slot missing | UNKNOWN | BLOCKED_UNKNOWN | no decision, no question |
| no time to search candidates in | UNKNOWN | BLOCKED_UNKNOWN | no decision, no question |

## Audit

| Item | What the base already satisfies | What this adds | What is missing |
|---|---|---|---|
| US-02: an ambiguous message is asked about | Trust records a question when it is asked (AMB-02) | a run asks Trust, from the message on | wording of the question (pack owner) |
| REQ-AMB-006: rounds and lapses | the answer route and the timer (AMB-03, AMB-05) | an answer that leaves the subject open is asked again, then handed off | nothing in this part |
| REQ-AMB-004: a question about a slot answered in words | not built | nothing | Trust asks only about candidates; the last three rows above are blocked until it can ask for a slot |

## Overlap

- `orchestrator/runwrite.go` (1 line): noema#1589 and its stack (#1592, #1594, #1595, #1596, #1597), and #1593.
- `evidence/readseal/readseal.go` is not changed; #1635, #1657 and #1665 change it. This part needs only that `ErrNoTransaction` keeps its meaning.
- `orchestrator/runanswer.go` (4 lines) and `cmd/core/compose_surfaces_runner.go` (2 lines): #1679, the base, changes the first.

## Checks

- Red seen locally: `compose_unresolved_test.go:30: events INVESTIGATION_STATE_CHANGED INTENT_ADMITTED INVESTIGATION_STATE_CHANGED; want the question recorded and then the wait`.
- Hand mutants: 21 run, 21 killed (each arrow, each refused answer, the evidence claimed, the missing move, the escalation, asking after a write, asking on any failure, the wiring, the wrapper).
- Empty: no candidates, a missing slot, no outcome. Huge: more candidates than the ceiling.
- Replayed: the message run again is refused at its first move; Trust asked again under the same turn returns the recorded question and adds nothing.
- Crash: a refused move after the decision leaves the question on the Record and the state INTERPRETING; the answer finishes it once the run can no longer be alive. A move the Record does not take stops the run at each step.
- Wrong tenant, wrong identity: neither runs anything of the message, and Trust reads no candidate for either.
- Concurrent: not run here as two processes. The first move compares the row's version, as before, so one of two runs of a message goes on.
- Clock skew: not applicable; this part reads no clock.

## Known limits

- When Trust cannot decide, the investigation is BLOCKED_UNKNOWN, the state every undecided evaluation takes. The person sees "unavailable", where before they saw "needs input" with no question to answer.
- A crash before the question is recorded leaves INTERPRETING with nothing to answer, as a crash in any evaluation does.
- The messages route without the continuation of AMB-05 (a part missing, named by `/readyz`) still fails on an open subject, as before.

## Pre-work for the next agent

- Exact next step: a question about a slot answered in words (REQ-AMB-004), so the last three rows of the table can be asked about.
- Open questions (owner): should an open intent that Trust cannot ask about be blocked, as here, or handed to a person (Architect)?
- Files to read first: `orchestrator/unresolved.go`, `trust/intake/gates_t7_t9.go`, `orchestrator/portadapters/trust/candidates.go`.
- Do not touch: the refusal in `evidence/readseal`.

# Session 2026-12-23 (after SR2's review) · AMB-02 with AMB-04 · G2

## Session summary

- What changed: this note only. The branch also takes in the new test of #1670.
- **Do not merge both #1669 (AMB-04) and #1680 before one ruling on OD-P-270 and OD-P-277.** SR2 found that every clear spoken request is then blocked. Repeated on a local merge of the two heads (04eabb19 and 3d90b211) with one message whose parts are all resolved:

| The message | Events after the intent is admitted | Final state |
|---|---|---|
| typed | `EVIDENCE_READ`, `CANDIDATES_RESOLVED`, `DECISION_MADE`, `CLARIFICATION_REQUESTED` (two equal candidates) | `AWAITING_CLARIFICATION` |
| spoken | none but state changes; no evidence read | `BLOCKED_UNKNOWN` |

- Why: with no threshold stored, #1669 flags every spoken turn as heard with low confidence. #1680 then takes the intent to Trust as open, and Trust has no question for a flag.
- Risks, and how they are contained: nothing is written and no grant is given, so it is the safe side, but REQ-AMB-007 asks for a question that confirms the value.

## Pre-work for the next agent

- Exact next step: after the ruling, whichever of #1669 and #1680 merges second adds a composed test with a spoken, clear message, beside its typed control.
- Open questions (owner): OD-P-270 and OD-P-277 together (Architect).
- Files to read first: `understanding/interpreter/keyslot.go` (#1669), `cmd/core/compose_unresolved_test.go`.
- Do not touch: the speech threshold (AGENT-16).

# Session 2026-12-24 · AMB-02 · G2 (ask through Trust: A1970, A1971)

## Session summary
- What changed (noema#1680, stacked on #1679, with #1669 and #1676 merged in): an unclear message gets the pack's question for the missing part; with no text for the question, or no round left, it is handed off.
  - `trust/intake/clarify_missing.go`: the `PackQuestions` port, `MissingPartError` and the three ways T7 asks for a part (the part the candidates search needs, the first required slot that is not resolved, a key slot of a spoken turn that was not heard well).
  - `cmd/core/compose_questions.go`: `packQuestions` answers that port from the same words, locale and text check as the events feed, so Trust never records a question the feed would withhold for its words.
- Why: A1971 (OD-P-270) and A1970 (OD-P-277). Before, a message with a missing part ended BLOCKED_UNKNOWN.
- Audit against done_when (US-02, EC-A01 to EC-A04, labels of at most four digits): the label and option tests of #1666 stand; new here are the open intents of A1971.

| The message | Before | Now | Test |
|---|---|---|---|
| no time to search in | BLOCKED_UNKNOWN | asked with the pack's `when` question | `TestAMB02WhatTrustAnswersForEveryOpenIntent` |
| a required part missing, no question in the pack | BLOCKED_UNKNOWN | handed off | the same |
| a required part missing, the pack has a question | BLOCKED_UNKNOWN | asked | `TestAMB02TheTenantsWordsDecideBetweenAQuestionAndAHandoff` |
| two candidates, no words for the question | a question that could not be shown | handed off | the same |
| spoken, heard at the threshold | BLOCKED_UNKNOWN | the events and state of the typed message | `TestAMB04AClearSpokenMessageRunsAsATypedOneAndAnUnclearOneIsAskedAbout` |
| spoken, heard below it | BLOCKED_UNKNOWN | asked; no evidence read, no search, no grant | the same |

- **#1669 and #1680 may both merge, in this order: #1669, then #1680.** The warning of the earlier session is closed by the composed test above.
- Risks, and how they are contained: **merge order with the pack.** The shipped pack has no text for its questions about candidates, so a message with several candidates is handed off, on the safe side, until the wording ships.
- Tests changed: `TestAMB02WhatTrustAnswersForEveryOpenIntent` (three rows, by A1971) and `TestAMB02AMessageWithAnOpenSubject...` (by A1969, as in #1679). None is weaker.
- Two runs of one message at once: `TestAMB02TwoRunsOfOneMessageAskOnce`.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the wording of the five candidate questions and of the `amount` and `counterparty` questions, in the pack's own pull request.
- Open questions (owner): none.
- Files to read first: `trust/intake/clarify_missing.go`, `cmd/core/compose_questions.go`.
- Do not touch: the speech threshold (AGENT-16).

# Session 2026-12-24 (later) · AMB-02 · G2 (the free rehearsal's silent turns)

## Session summary
- What was asked: in the free rehearsal on `main`, eleven cases (BEN-AMB-0001, BEN-AMB-0019 and nine of BEN-AUTH) ended with `INPUT_RECEIVED`, `INTENT_ADMITTED` and state changes only: no question and no decision. Does this branch cover them?
- Answer: yes. On `main` a message that needs input is moved to `AWAITING_CLARIFICATION` without Trust being asked. Here both ways of running a turn ask Trust first (`askUnresolved`), and Trust records a question or a handoff.
- Tests added: `TestAMB02NoOpenMessageOfAnyIntentEndsInSilence` (A1971; REQ-AMB-004, REQ-AMB-006, REQ-AUD-004): every intent of the shipped pack, four ways to be incomplete, RunWrite and RunRead, over a real PostgreSQL. Each ends in one question or one recorded decision, with no grant.
- Seen red: with the line of `main` put back in RunWrite, and then in RunRead, the test fails for each (`want one question or one recorded decision`). No code change was needed.
- Not covered here: a turn whose compile is refused at the gate (`INTENT_REJECTED_AT_GATE`) still ends in `REJECTED_AT_GATE` (PERD 28.2), and its person is told only that more input is needed.
- Risks, debt entries, conflicts: none.

## Pre-work for the next agent
- Exact next step: run the free rehearsal again on the stack.
- Open questions (owner): what a person is told after a gate refusal (Architect).
- Files to read first: `orchestrator/unresolved.go`.
- Do not touch: the speech threshold (AGENT-16).

# Session 2026-12-24 20:30 WAT · AMB-02 · G2 (the rehearsal: an open message ended with no decision)

## Session summary
- What changed (PR noema#1680): `orchestrator/portadapters/trust/writerule.go`. A required slot that the stored intent holds as ambiguous, unresolved or absent is now null to the pack's `write_when`. Before, the rule refused to answer, Trust stopped at T3 and the question of T7 was never asked.
- Why: seen in the free rehearsal of the fifteen stories on the combined copy (SYNTHETIC REHEARSAL, not gate evidence): more than fifteen cases ended this way. `TestAMB02NoOpenMessageOfAnyIntentEndsInSilence` did not show it because its Trust read a double of the intent and of the write rule; it now reads the stored intent and the pack's own rule.
- Risks, and how they are contained: an intent with an open required slot can only be asked about or handed off (`decide.Admit`), so a null can never lead to a write. A slot said to be resolved, or of which nothing is said, with no value is refused as before.
- Tests added (REQ-AMB-001, REQ-AMB-004, INV-06): `TestWriteRuleReadsAnOpenRequiredSlotAsNull`; the composed test over every intent of the pack, both ways of running a turn.
- Hand mutants: any status counts as open; only an ambiguous slot counts as open: both killed. Dropping "required" from the condition changes nothing a caller can see, because the status map holds required slots only (equivalent).
- Regression cases added: the two tests above. Debt entries: none. Conflicts raised: none.

## Session 2026-12-24 · mutants of the question about a missing part

- What changed: tests only. No code changed.
- Of 16 hand mutants, 11 were caught before and the other five are now caught: `TestAMB02OnlyAQuestionThatCanBeShownIsAQuestion` (two), `TestAMB04TheSlotsThatMustBeHeardWellAreTheAmountThePartyAndTheTime`, `TestAMB02ANodeDeclaredTwiceGivesNoQuestions` and `TestA1971TheUnclearValueThatWasGivenIsAskedAboutFirst`.
- The new tests came after the code, so the mutants are their only red.
# Session 2026-12-24 (second) · AMB-02 · hand mutants

- 17 hand mutants of the lifetime, label format and round code (one wrong attempt repeated): 14 were caught by the tests that stood; 3 were not and now are.
- Tests added for those three: `TestAMB02TheLabelsFormatIsThePacksAndNeverAGuess` (a pack with two locale formats or no zone is refused, and the zone is the pack's), the turn of the year in the pack's zone in `TestTimesAndAmountsAreWrittenInThePacksLocalFormat`, and `TestTheMinorMarkIsWhatThePatternPutsBetweenTheTwoParts`. The code was right in all three; no non-test code changed.
- The index of migration 0085 made not unique is caught twice: by its named test and by two turns at once on real PostgreSQL.

---

# Session 2026-12-28 · AMB-02 (IO findings pass)

## Session summary
- EL P2 fixed: `askUnresolved` finished a REJECT of an unresolved intent without checking that the decision was recorded (CLARIFY and ESCALATE were checked). A REJECT with no recorded decision or a malformed id is now `ErrBadPortAnswer` and nothing moves (INV-16, EC-E16; TRU-14 says every REJECT is recorded). UNKNOWN stays as it was (it may have no record). Red `2dc11c479` `TestAnAnswerAnUnresolvedIntentCannotHaveMovesNothing` (cases "a refusal nobody recorded", "a refusal of a malformed one": `State:REJECTED ... want ErrBadPortAnswer`), seen locally (red not observed in CI: queue, A770).
- EL P1 (the body's stack line names only #1679 while the diff carries #1669 and #1676): corrected in the body.
- Not done, not IO's: OD-P-270 and OD-P-277 (Architect) before #1669 and this PR both merge; the pack's question texts (OD-P-271, #1782); Codex's mounted-core race tests.
