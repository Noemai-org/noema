
# Session 2026-11-28 · AMB-03 · SLOT answer path (A563, A743; C1, interim, relayed)

## Session summary
- What changed: `understanding.SupersedeWithSlot` builds the raw document of v(N+1) of an admitted intent that carries one answered slot: version one more, `supersedes` = `<intent id>@<N>`, `created_at` = now, the slot set, and the model markers for the principal type, the assertion and the signature (so the gate admits it and the core overwrites them with the session's values). An answer never overwrites a slot the intent holds (`ErrSlotAlreadySet`); the gate still judges the slot's name and type (UNKNOWN_SLOT, SLOT_TYPE) and re-runs over the document (A743). The model is not asked; the answer is data (AGENT-09).
- Why: A563 (a missing time window makes Trust ask the customer when, CLARIFY) and A743 (an answered SLOT value joins the intent as v(N+1) with supersedes, and the gate re-runs).
- Not built (named): the route that receives the answer (`POST` of a clarification answer, the edge) and the caller that saves the admitted v(N+1) with `intentstore.Save` and re-runs the intake gate; both need the clarification store's reader of the asked slot (the request-by-id read for clarifications) which `main` does not have. This PR is the construction and its tests.
- Tests added (REQ-AMB-001; INV-02, INV-12): `slotanswer_test.go`. Regression cases: the red at `f77a29bf8`. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the clarification answer route reads the open SLOT clarification (its `slot`), calls `SupersedeWithSlot` with the stored latest intent, `Gate.Admit`, `intentstore.Save` and the intake again.
- Do not touch: `Gate.Admit`'s checks.

# Session 2026-12-23 · AMB-03 · G2

## Session summary

- What changed: the messages route is mounted, and an option chosen by the person is applied. `slotanswer.OptionHandler` finds the stored question, checks that its options still stand, asks `decide.Bind` what the answer is, reads the chosen candidate again as the session, saves version N+1 with `supersedes`, and has Trust decide again. No pull request yet: branch `feat/AMB-03-answer-binding`, stacked on `feat/AMB-02-record-question`.
- Why: the handler for text answers and the route were on `main`, but the route was not mounted and refused an `option_id`.
- May it be mounted: yes, by my reading. A1604 and DEBT-102 name the missing mount as a debt for the core wiring. It was held only until the GW1 checkpoint, whose record is filed as passed (21 Dec 2026). The other half of DEBT-102, a plain-text follow-up turn, is the Founder's design decision and is not built: such a message still gets a 400.
- Risks, and how they are contained: what an option means never comes from the request. A fact that is missing or does not fit is an error and saves nothing. The mount is one small last commit.
- Tests added: `cmd/core/compose_messages_test.go` (through the route, on real PostgreSQL), `compose_messages_mount_test.go`, `slotanswer/options_test.go`, `trust/option_target_test.go`, and tests in `decide`, `understanding` and `trustpg2` (REQ-AMB-005, REQ-AMB-006, US-02, PUS-01, PUS-02, EC-A14, EC-A15, INV-02, INV-06, INV-12, EC-E16).
- Regression cases added: the red commit `d593e805e`. Debt entries: none. Conflicts raised: none; the open decision below needs an answer.

## Audit

| done_when | What `main` already satisfies | What this adds | What is missing |
|---|---|---|---|
| The answer produces Intent Object vN+1 with `supersedes` | for a text answer, in the handler only | for an option answer, through the mounted route | a text answer: no part turns the text into a typed value |
| PUS-02: a stale option is `STALE_CANDIDATE_SET` | `decide.Bind` | expired options, a newer set, a changed or missing candidate; resolution runs again | the person does not see the new question (the event-stream producer) |
| PUS-01: "none of these" narrows or escalates | `decide.Bind` | version N+1 that names no target; Trust asks again, and escalates after the second round | the second question lists the same candidates; no rule or wording for a narrowing question exists |
| US-02 passes | the parts | the chosen reference is saved and Trust runs | Trust asks again about the chosen reference: see the open decision |

## Open decision (Architect)

A1297 says Trust ranks every reference itself and lets one stand only when its own ranking picks it alone. A reference the person chose is not exempt, so when two candidates are equal Trust asks a second time after a right answer, and US-02 cannot complete. That rule is not loosened here. Proposed rule: the reference stands when the Record proves that this version was made by an answer to a recorded option question, and the reference is still among the fresh scoped candidates above the floor. It would be wrong if a choice could be recorded without the person making it.

## Overlap

`cmd/core/compose.go`: #1637, #1630, #1629, #1625, #1621, #1610, #1548 and the BEN-39 stack (#1588 to #1597, which also touches `wire_readiness_test.go`). No open pull request touches the other files. No overlap in meaning was found.

## Checks

- Red seen locally: `compose_messages_test.go:280: the messages route is not built`; for the mount, `compose_messages_mount_test.go: built true: mounted false`.
- Hand mutants: 34 run, 34 killed (the handler, the recorded set, the fresh read, the label, the next version, the route and its composition).
- Empty: no option, no options stored, no candidates, an empty chain. Huge: the body limit of the route is unchanged. Replayed: refused with 409 and nothing new on the Record. Concurrent: two different answers at once give one version and one answer event; run with the race detector.
- Crash at each step: before the save nothing is written; after the save and before Trust, the same request runs only Trust, also when the options have expired since.
- Wrong tenant, wrong principal and an unknown question give one same answer (404), and nothing runs.
- Clock skew: the options' end is measured from the time the Record holds for the question to the core's own clock.
- Neutrality guard: no new finding. gitleaks: clean over the branch.

## Known limits

- `ambiguity_flags` of the earlier version stay on the new one. No ruling says that an answer clears one, so an intent that carries one stays unresolved.
- The options' ten minutes (pack data) are applied when the answer arrives. The question itself keeps its 72 hours (A814). A rerun after stale options counts towards the round limit.
- An answer sent again after Trust decided gets 409, also when the first reply was lost.
- After the answer only Trust and Evidence run. No explanation, state change or escalation of the investigation follows from it.
- The `conversation_ref` of the path is not compared with the question, as before.
- `/readyz` now needs the messages route. The bench stacks have not been run on this branch.

## Pre-work for the next agent

- Exact next step: the Architect's answer to the open decision, then its test in Trust's candidate step.
- Open questions (owner): the decision above (Architect); a contract for the value of one slot (model service owner); wording for the option questions (pack owner).
- Files to read first: `slotanswer/options.go`, `cmd/core/compose_messages.go`.
- Do not touch: the A1297 check in Trust's candidate step.

# Session 2026-12-23 (after SR2's review) · AMB-03 · G2

## Session summary

- What changed: one test, `TestAMB03TheScoreComesBeforeTheIDInTheOrderOfTheOptions`. No product code.
- Why: SR2 removed the score rule from the order of the options and every test still passed. The test data gave the offered candidates equal scores.
- Tests added: REQ-AMB-005, US-02. The best candidate has the last id of those offered, and the one below the floor has the first id of all.
- No red commit: the behaviour was already right. Two hand mutants of the order (the score rule removed, and reversed) are both caught by the new test.
- Debt entries: none. Conflicts raised: none.

# Session 2026-12-24 · AMB-03 · G2

Ruling built: A1969. It answers the open decision above and replaces the "Do not touch" line of the first session.

## Session summary
- What changed: `trust/intake/gates_t7_t9.go` (`chosen`), the port `intake.RecordedChoices`, `trustport.ClarifyHistory.Chose` over the Record, `understanding.SupersedeWithReference` (a selection drops the flags it settles) and `cmd/core/compose_settled_flags.go` (those flags come from the intent's own pack). The options' life is asked for the question's own intent (A1972).
- Why: after a right answer Trust asked a second time, so US-02 could not complete.
- The rule: the reference stands when the Record shows that this person's own answer to a question that offered candidates for this slot made this version (or the version before a text answer about another slot), the reference is one of the candidates read now for this person, and its score is at or above the pack's floor. The margin is not applied. Ownership (T8) and freshness (T9) are asked as before. The ranking is recorded as it is.
- Risks, and how they are contained: a Record that cannot be read fails the step. A new message makes a version no answer made, so an earlier choice does not carry over to it.
- Tests added: `t7_choice_test.go` (REQ-AMB-005, INV-02, INV-06, INV-12, INV-16), `TestAMB03TheRecordSaysWhetherThePersonChoseTheReference` (real PostgreSQL), `TestAMB03ASelectionClearsTheFlagsItSettlesAndNoOther`, `TestAMB03TheSettledFlagsAreTheIntentsOwnPacks`; `TestAMB03AChosenOptionBecomesTheNextVersionThatNamesItsOwnTransaction` now requires that Trust goes on to ownership over the chosen reference and asks nothing more.
- Tests changed: two composed expectations said "asked once more" because of A1297; A1969 replaces that rule for a recorded choice.
- Conflicts raised: none. Debt entries: none.

## Audit
| done_when | Now | Missing |
|---|---|---|
| US-02 | one question, one answer, Trust goes on with the chosen reference | nothing here |
| PUS-01 | "none of these" names nothing, keeps the flags, and is handed off after the round limit | nothing here |
| PUS-02 | expired, older, changed or missing options are refused and asked again | nothing here |

Known limit: `COUNTERPARTY_MULTIPLE_MATCH` is not among the pack's `state_flags`, so a selection does not clear it. An intent that carries it stays unresolved and is handled by Trust as before (pack owner's question).

Overlap: `cmd/core/compose_messages.go` and `trust/intake/gates_t7_t9.go`; no open pull request changes the same lines.

## Pre-work for the next agent
- Exact next step: the continuation after the answer is AMB-05, stacked on this branch.
- Files to read first: `trust/intake/gates_t7_t9.go`, `orchestrator/portadapters/trust/recorded_choice.go`.
- Do not touch: the A1297 check for a reference nobody chose.

# Session 2026-12-24 (typed answer) · AMB-03 · G2

## Session summary
- What changed: a person can answer "which one?" in their own words ("The one ending 8372"). `trust/decide/optiontext.go` (the pure match), `trustport.OptionTargets.Described`, `slotanswer/optiontext.go`, `cmd/core/answer_words.go`, the optional `answer_words` of intent-node.v2 (AGENT-15: `contracts/INVENTORY.md`), and `INVESTIGATION_RESUMED` in the answer's own transaction when another session answers.
- Why: the question asks by one attribute, people answer with another, and today every typed answer is compiled as a new message (rehearsal cases AMB-0014, AMB-0032, SESS-0001, SESS-0007).
- The rule: every word is a filler word of the pack or a word of a label; at least one is a label word; exactly one offered candidate holds all the label words. The labels are read again as this session's person. A match is saved through the same `OptionHandler.Answer` path as a click, so life, set version and superseding stay one path. Anything else is a follow-up message, never a silent choice.
- Risks, and how they are contained: a changed, missing or below-floor candidate means no match. "not the one ending 8372" holds the unknown word "not" and is no match. No word list is in the core: without `answer_words` only label words count.
- Tests added: `TestAMB03WordsNameTheOneCandidateWhoseLabelsHoldThem`, the rapid property `TestAMB03AMatchIsTheOnlyCandidateThatHoldsEveryWord`, and ten composed tests in `cmd/core/answer_words_test.go` (REQ-AMB-005, REQ-INT-004, US-02, INV-06, INV-12); `services/model/tests/test_compile_answer_words.py` compares every provider request with and without the words.
- Tests changed: the a905 pin names the new member. The answer worlds use the real session reference; no assertion changed.
- Debt entries: none. Conflicts raised: none.

## Audit
| Item | Now | Missing |
|---|---|---|
| typed answer, `clarification_id` given or not | chooses the one option; nothing is compiled | the pack's words (pack owner) |
| resumed or new session of the same person | answered, and `INVESTIGATION_RESUMED` is recorded | nothing here |
| expired options | a new question, no choice | nothing here |

## QA evidence
- 24 hand mutants, all killed. Three survived the first run and got a test: words compared with the wrong version (two), and a message that names no option while a saved answer is still to run.
- Tried: wrong person and tenant, expired options, two answers at once, both candidates holding the word, a label word with an unknown word, digits that match a time and an account, a crash after the save, the same message sent twice.
- CI has not run on these commits.

Known limits: "none of these" in words is not matched. When there is no match the text becomes a follow-up message, where the PERD's table counts a round and asks again. Each new token of a person counts as another session, so `INVESTIGATION_RESUMED` can be recorded more than once.

Overlap: `contracts/INVENTORY.md`, `cmd/core/README.md`, `cmd/core/compose_messages.go`, `cmd/core/followups.go`.

## Pre-work for the next agent
- Exact next step: the pack owner adds the same `answer_words` to every candidate node.
- Files to read first: `trust/decide/optiontext.go`, `cmd/core/answer_words.go`.
- Do not touch: the rule that every word must be known.

# Session 2026-12-25 01:10 WAT · AMB-03 · G2 (a number is one word)

- What changed: `services/core/trust/decide/optiontext.go`, `wordsOf`. A hostile reading found that a number was split at its separators, so "10,000" was "10" and "000" and could name a payment of 5,000 made at 10:20, an amount nobody had offered. A number is now one word with its separators, and its commas are left out.
- Red: `7aa121406` (`TestAMB03ANumberIsComparedWholeNeverByItsParts`), seen failing locally; its CI run is on the pull request.
- Hand mutants: the old splitting is the red itself. Limit: "1.5" does not name "1.50", and "3pm" does not name "15:00"; both are no match, never a guess.
- Next: the pack's `answer_words` come in the follow-up pack pull request, after this contract is on `main`.

# Session 2026-12-24 (recipient suffix) · AMB-03 · stream C

## Session summary
- What changed: branch `feat/AMB-03-recipient-suffix`, on `feat/AMB-01-named-reference` with `feat/ENV-05-recipient-suffix` merged in. A pack may bind the last four digits of what the other party holds (`source_role: PARTY_CONTAINER_SUFFIX`), show them, ask by them, and word a set without them (`disambiguation.display_template_fallback`).
- Why: when two payments have one amount and one name, every option showed the person's own account, so "the one ending 3334" matched nothing (rehearsal cases AMB-0014, AMB-0032, SESS-0001, SESS-0007; the example of SoT section 43.2 shows the recipient's account).
- The rule: an attribute is offered, and may be in a label, only when every offered candidate has it (`labelRows`, `trust/candidates.go`). Offered means at or above the pack's floor. Otherwise the fallback is used. The core has no wording: a pack that shows the value without a fallback is refused at start.
- Recipients of one name are numbered apart when the source states different digits for them (`partynumbers.go`), whether or not the pack binds the role. A row with no digits takes the first number of its name.
- Risks, and how they are contained: a set that changes between the question and the answer may read differently; the answer route compares the label again and then chooses nothing.
- Tests added: `TestAMB03TwoRecipientsOfOneNameAreNumberedApartWhenTheSourceTellsThemApart`, `TestAMB03TheOtherPartysSuffixIsAnAttributeOnlyWhenItIsBoundAndStated`, `TestAMB03TheOtherPartysSuffixMayBeAbsentAndIsHeldToItsShape`, `TestAMB03AValueIsShownOnlyWhenEveryOfferedCandidateHasIt`, `TestAMB03AValueTheSourceLeftOutIsInNoLabel`, `TestAMB03ATemplateThatMayMissAValueNeedsThePacksOther`, four composed tests in `cmd/core/answer_suffix_test.go`, three in packcheck, and `services/model/tests/test_compile_recipient_suffix.py` (no request byte changes). REQ-AMB-004, REQ-AMB-005, AGENT-13, AGENT-15, INV-14.
- Test changed: the a905 pin names the new optional member.
- Debt entries: none. Conflicts raised: none.

## QA evidence
- 27 hand mutants, all killed (22 in the core, 5 in packcheck).
- Tried: a value on one of two rows, on none, below the floor only; three, five and non-digit values; two nodes that word the fallback differently; two transactions alike in everything the source said (they go to a person).
- CI has not run on these commits.

## Limits
- Fineract gives no account of the other party, so its sets use the fallback. No Tushe document states such a value.
- With recipients numbered apart, a pack that asks by that number before it asks by the account can ask "recipient 1 or recipient 2", which tells the person nothing. The pack lists the account first.
- The question still asks by the first attribute of the pack's order that separates the candidates. When the time does, the options show the times, and an answer that names the account is still matched.

## Pre-work for the next agent
- Exact next step: the pack owner binds the role in all four nodes that search candidates, in a pull request of its own (A1053), after this contract is on `main`.
- Files to read first: `trust/candidates.go` (`labelRows`), `labeller/labeller.go`, `evidence/candidates_api/partynumbers.go`.
- Do not touch: `CONTAINER_SUFFIX`, which stays the person's own side.
# Session 2026-12-25 01:20 WAT · AMB-03

- Found by an adversarial read and fixed, failing test first: a bare number that could be a place in the list ("2" for the second) chose the candidate dated the 2nd. It now names nothing alone (`trust/decide/optiontext_position_test.go`).

# Session 2026-12-25 15:02 WAT · AMB-03 · G2 · EL's findings on noema#1806

## Session summary
- What changed (noema#1830): packcheck refuses a filler word that denies or doubts (`163dd6891`, `7744e67f0`).
- Why: EL's adversarial review of 25 Dec 2026.
- Tests: each red was its own commit, seen failing first, locally. Hand mutants were caught.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1830.
- Files to read first: the green commit above.
||||||| 18784df51
---

# Session 2026-12-28 · AMB-03 (IO findings pass)

## Session summary
- EL P2 (a request id used for two questions): `TestAMB03TheRequestIDOfOneQuestionGivesAnotherQuestionItsOwnDecision` (`cmd/core/compose_messages_test.go`) sends the request id that decided the first question as the request id of the answer to the second; the answer is applied as version 2 and Trust writes a decision of its own, not the first question's. The behaviour already held (the decision key carries the intent's hash, `trust/recorder/recorder.go`), so the test passed when first written and there is no red commit; it pins G2's answer of 25 Dec. Run locally with the pgsodium shim (not committed).
- Not done, not IO's: Codex's database-level proof for two concurrent answers (`TestAMB03TwoAnswersAtOnceGiveOneNextVersion` exists); A1969 equal-candidate choice is built (`634ea4d52`); the Architect's OD-P-269.
