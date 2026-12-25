# RES-03 · resend advice

Updated 2026-11-28. All data is SYNTHETIC. Owner: C2 (plan row RES-03; order of the Architect A777 to A783, "Start G2", relayed by the Founder, committed in `docs` as `DEC-2026-11-28-architect-rulings-a777-a783`; that record names no detail of RES-03, so the plan row and PERD REQ-RES-003 are the specification).

## Task card
- Task: RES-03 · REQ-RES-003 (POC-FR-14, US-04) · SoT: INV-14, INV-13, AGENT-16, AGENT-17 · Needs: RES-02, EXP-01 (EXP-01 is open as noema#1051; this slice does not use it).
- Done when (plan): US-04 passes. **Not met by this PR.** US-04 needs the question route (the fresh state read after "should I send it again?") and the pack's `advice_do_not` sentences; neither is here.
- Allowlist: `services/core/explanation/factsource/rowreader/{source.go,source_test.go}`, this file.
- Acceptance criteria for this slice: the explanation facts carry the advice codes the pack lists for the sealed classification, and none for any other classification; the core holds no advice list and no resend vocabulary.

## State
- **Built (noema, this PR):** `rowreader.Config.Advice` (classification to advice codes). `Source.Facts` puts the codes of the decision's sealed classification in `facts.advice` (sorted, a private copy, an empty array otherwise). `NewSource` refuses a key that is not a classification, a code that is not an upper-case code, a repeated code and a class with no code (`ErrConfig`). No default (AGENT-16): a nil map gives no advice.
- **Why pack data and not a core list:** REQ-RES-003 names the eight classifications and the code `DO_NOT_RESEND`. `DO_NOT_RESEND` is a money word, so a core constant would put industry vocabulary in core (INV-14, AGENT-04); the classification set is core's (`reconcile.Classification`), the advice per class is the pack's.
- **Not built, and why:**
  1. The pack member that holds the map (`advice` by classification) and the composition that fills `Config.Advice`: a pack-schema and `cmd/core` change (a Tier 1 path and EL's composition list). Decision needed: see below.
  2. The `advice_do_not` sentences (`<outcome>/<classification>/advice_do_not`) in the pack's templates: the wording is the Founder's and a native speaker's (REQ-EXP-002; status/EXP-01-parts.md); `en-NG` would be a draft with the review flag, as for A757.
  3. The question route: "should I send it again?" forcing a fresh state read (an `EVIDENCE_READ` after the question) and the `fin.expl.do_not_resend.v1` template when the state is not KNOWN failed: `cmd/core` and the investigation route (EL, INP-01).
  4. The case where a reconciliation of the fresh read says KNOWN failed: no advice is configured for it, which is the PERD's rule.

## Decision needed (AGENT-02)
- **Missing decision:** where the advice map lives in the pack. **Why it matters:** without it the core cannot fill `Config.Advice` and US-04 cannot pass. **Smallest safe default:** an optional member of `understanding` (or of the outcome definition) `advice_by_classification`, additive in the pack schema, checked by packcheck (a key is one of the twelve classifications; a code is `[A-Z][A-Z0-9_]*`; the eight REQ-RES-003 classes each carry `DO_NOT_RESEND`). **Evidence that would invalidate it:** the Architect putting the advice in the templates file or in `recon_rules`. Needs: an [OPEN] entry through the Steward and both Founders for a pack change.

## Session 2026-11-28 · C2 · RES-03

### Session summary
- What changed (PR links): the advice seam on the row reader (this PR).
- Why: REQ-RES-003 requires `advice` in the explanation facts; the row reader built an always-empty array.
- Risks, and how they are contained: a new optional configuration member with no default; the facts are unchanged where it is unset. The classification in the rows is the sealed one, so the advice cannot be chosen by the model or the customer's text (INV-02).
- Tests added (REQ-RES-003, INV-14, AGENT-16): `TestTheAdviceOfAListedClassificationIsInTheFacts`, `TestAnUnlistedClassificationOrNoConfigurationGivesNoAdvice`, `TestTheAdviceIsSortedAndIsACopyOfTheConfiguration`, `TestABadAdviceConfigurationIsRefused`. Red at `5a5c4c6ce` (assertions, local run; CI red not observed: queue). Hand mutants: no sort, no copy, duplicate allowed, empty list allowed, wrong key: 5 run, 5 killed.
- Regression cases added: none beyond the tests.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the Steward's [OPEN] entry for the advice map; then the pack member and packcheck check (Tier 1, both Founders), then the `en-NG` draft sentences with the native-speaker flag, then EL's composition and the question route.
- Open questions (owner): where the map lives (Architect); the wording (Founders, native speaker).
- Files to read first: `services/core/explanation/factsource/rowreader/source.go`, `status/EXP-01-parts.md`.
- Do not touch: `explanation-facts.v2.json` (it already has `advice`).

# Session 2026-12-23 · RES-03 · G2

## Audit (done_when: US-04 passes)

| Item | What `main` satisfied | What this adds | What is missing |
|---|---|---|---|
| The facts carry the advice for the eight classes (REQ-RES-003) | `rowreader/source.go` (`Config.Advice`), `explanation_advice` in the pack, `adviceOfPack` in `compose_explainer.go` | The other packs of a tenant's set carry their own advice too: `extraSources` dropped it (`compose_explainer_packs.go`) | Nothing |
| The advice is rendered by template, and a missing template blocks | `FallbackPart` had no caller: the advice was dropped and the summary shown as COMPLETED | `explanation/advice.go`: the text is in the answer, or the answer is EXPLANATION_BLOCKED by `NO_ADVICE_TEMPLATE` | The text itself: OD-P-148, a person's decision (A790). None is written here, not even a draft |
| The claim map includes the advice (REQ-RES-003, Audit) | One claim per event | The recorder writes the advice as a second claim with its own `template_id`; the reconstruction serves it | Nothing |
| The question forces a fresh state read | Already so: the evidence adapter has no cache | A table over the twelve classes on the composed path (`resend_question_test.go`): tests only, no red | The same for a follow-up turn of an open conversation: that route is not mounted (INP-01) |
| No write, no grant, no prohibited capability | Already so: the pack's `write_when` is false for the question | The same table | Nothing |
| 100% of the eight classes contain the advice (acceptance) | No | With a text, each class Trust answers shows it | See "Open" 2: five of the eight are not answered at all |

Overlap with open pull requests (file lists against `origin/main`): #1078 changes `explanation.go` and `question_test.go`, #1464 `rowreader/source.go`, #1593 `realpack_slots_test.go`. This branch changes none of these files, so it is cut from `origin/main`.

## Session summary
- What changed (no pull request yet): `explanation/{advice,explainer}.go`, `explanation/recorder/recorder.go`, `cmd/core/compose_explainer_packs.go`, two READMEs and the tests.
- Why: REQ-RES-003 says a missing template blocks the explanation; the code dropped the advice without a trace.
- Risks, and how they are contained: more answers are blocked until the text exists (Open 1). A block is the prescribed behaviour, is recorded with its rule, and shows no text.
- Tests added (REQ-RES-003, US-04, REQ-EXP-002, REQ-AUD-003, INV-03, INV-13, INV-14, INV-17): `explanation/advice_test.go`, `explanation/recorder/advice_test.go`, `TestRESTheReconstructionServesTheAdviceClaim`, `cmd/core/compose_explainer_advice_test.go`, `cmd/core/resend_question_test.go`.
- Regression cases added: the tests above; no benchmark case.
- Debt entries: none. Conflicts raised: none.

## Open
1. **Until OD-P-148 is answered, a "still pending" answer (`SETTLEMENT_PENDING` in the stored names) changes from a summary without the advice to EXPLAINING_BLOCKED.** So does any answer about a write whose sealed class is one of the eight. For the Founder: whether to merge before or after the text.
2. On this path Trust answers three of the eight classes (origin applied and counterpart unconfirmed, finality pending, compensation pending). Two escalate (execution outcome unknown, contradictory state) and three are held as UNKNOWN (possible duplicate, event order uncertain, insufficient evidence). No explanation is rendered for those five, so the advice is not shown there. The acceptance line of REQ-RES-003 asks for it in all eight; what the person is told on a hold or a handoff is not decided.
3. PERD 28.2 has a blocked explanation show a "safe fallback text" and lead to an ESCALATE decision. The run ends in EXPLAINING_BLOCKED with no text and no ESCALATE, as before this change. The pack has no such text; it is not built here.

## QA
- Red: `4a777f6a9`, local run, by assertion (`TestRESAdviceWithNoTemplateBlocksTheAnswerAndIsNeverDropped`: the summary was returned, not blocked). Not seen in CI: nothing is pushed.
- Hand mutants, 17 of 17 killed: the hook dropped; a missing text shows the summary; the wrong part; the summary borrowed as the advice; the advice not validated; its version not compared; advice shown with none in the facts; not in the answer; not in the event; its facts dropped; the recorder ignores it; its part not checked; a blocked event that carries it; another pack's advice dropped; every intent a write; an earlier snapshot reused; Trust given the earlier snapshot.
- Boundary cases run: no, nil and present advice; another class's or another part's text only; an unfilled slot; a forbidden claim; an empty, a too long and a digit-run text; two template files; the state changed between two reads. Not applicable: concurrency (the explainer holds no state), replay and crash (the append is one transaction, unchanged and covered in `recorder_test.go`), wrong tenant and wrong identity (no new input; covered in `recorder_test.go` and `readseal_test.go`).
- Try to break: a customer's or a model's text cannot add or remove the advice, because it is keyed by the sealed class; clock skew does not matter, because no snapshot is reused at any age.
- In the composed test the evidence adapter, runner, intake, Trust port, write rule, facts source and explainer are real. The stores, policies, clock and state world are SYNTHETIC doubles, so it does not show Record events from a database.

## Pre-work for the next agent
- Exact next step: when OD-P-148 is answered, add `<outcome>/<class>/advice_do_not` to the pack's template file (the same file as the summaries), at most 300 characters each.
- Open questions (owner): the text and the merge order (Founder); Open 2 and 3 (Architect).
- Files to read first: `services/core/explanation/advice.go`, `services/core/cmd/core/resend_question_test.go`.
- Do not touch: the pack's `explanation_advice` map.
# Session 2026-12-24 15:40 WAT · RES-03 (template keys for the unclear states and the decline; A1974, A1957, UND-07)

| Item | On `main` | Added here |
|---|---|---|
| The parts of the answer (found, not known, advice, next) and its `done` sentence | keys exist: `<outcome>/<classification>` and `/<part>` | nothing |
| The fallback text of the five unclear states | four can be keyed; `EVENT_ORDER_UNCERTAIN` was refused by packcheck, because no reconciliation rule produces it | `<outcome>/<state>` for each state `explanation_advice` names |
| The decline text of an out-of-scope request (US-10, PUS-03) | refused: the node has no outcome to key it by | `<node_id>/REJECT_<REASON>` for a node with no outcome |

Overlap: noema#1672 edits this status file, not `check_templates`.

## Session summary
- What changed (PR links): none open yet. `tools/packcheck/checks.py` (`check_templates`), its test and its README. No pack file and no sentence.
- Why: the wording pull request could not hold these two texts.
- Risks, and how they are contained: both keys are allowed and never required, so no pack becomes invalid; a key of an outcome, a node, a state or a part the pack does not have is still refused.
- Tests added (REQ-RES-003, REQ-EXP-002, US-10, PUS-03): two in `TemplateCoverage`.
- Red: the first commit of the branch: `template key fin.meta.out_of_scope/REJECT_SYN_REASON is not an outcome/classification (or one of its parts) of this pack`.
- A correction to my own red test, disclosed: it asked that a decline's part be allowed with no decline sentence beside it. The rule for an outcome's refusal (A1650) refuses that, so the test now asks for the same here and checks the part beside its sentence.
- Hand mutants, each killed by those two tests: the advice not read; any node may decline; any suffix is a decline; no parts for the new keys; an advised state required.
- Regression cases, debt, conflicts: none.

## Pre-work for the next agent
- Exact next step: the wording (Founder and a native speaker), then the renderer path that looks a decline up by the node's id.
- Open questions (owner): the sentences (Founder).
- Files to read first: `tools/packcheck/README.md`, `check_templates`.
- Do not touch: `packs/*/templates` in the same pull request as core.

# Session 2026-12-24 18:10 WAT · RES-03 (the texts of the OPTIONS and ATTRIBUTE questions; AMB-02, AMB-03, A1971)

| Item | On the branch before | Added here |
|---|---|---|
| The text of a SLOT question (`slots[].question_key`) | allowed and required | nothing |
| The text of an OPTIONS question (`disambiguation.options_key`) and of each ATTRIBUTE question (`attribute_order[].question_key`) | refused: "not an outcome/classification" | allowed, exactly the keys the pack names |

## Session summary
- What changed (PR links): noema#1747. `choice_question_keys` and `check_templates` in `tools/packcheck/checks.py`, one test, the README. No pack file and no sentence.
- Why: the core asks with these texts, and no pack could hold them.
- Risks, and how they are contained: the keys are allowed, not required, because the shipped pack has none today; the core hands off a question with no text (A1971). A key the pack does not name, a near miss and a part of a question stay refused, and an empty text is refused.
- Tests added (REQ-EXP-002, INV-14): `test_the_options_and_attribute_questions_the_pack_names_may_have_a_text`. Red: `8438a2ad1`, "template key fin.clarify.options is not an outcome/classification (or one of its parts) of this pack".
- Hand mutants, five, each killed: the keys not allowed; the keys required; a question given parts; the attribute questions left out; the options question left out.
- Regression cases, debt, conflicts: none.

## Pre-work for the next agent
- Exact next step: the wording of the five texts (Founder and a native speaker); then packcheck may require them, in a change of its own.
- Open questions (owner): the sentences (Founder).
- Files to read first: `choice_question_keys` in `tools/packcheck/checks.py`.
- Do not touch: `packs/*/templates` in the same pull request as core.


# Session 2026-12-24 · RES-03 · G2 (A1974)

## Audit

| Item | Before | What this adds | What is missing |
|---|---|---|---|
| The five unclear states give the pack's fallback text and a handoff | Two escalated, three stopped as an internal error; none gave a text ("Open" 2 above) | Each is handed off, with the pack's reason or, where the pack names none, `INSUFFICIENT_EVIDENCE` (`trust/intake/unclear.go`); the person is then told what is known (`orchestrator/handoffanswer.go`; `cmd/core/resend_question_test.go`) | The sentences: they are in the wording pull request (PCK-08), not here |
| A read about a contradiction gives no settled answer | A frozen target's read went on | It is handed off when the state is unclear and no write was asked for. This narrows A225 and A254 for reads, on A1974 | Nothing |
| A question "should I send it again?" reads the state afresh | Built | Unchanged; asserted for all twelve classes | Nothing |
| A contradictory required fact stops a settled answer | REC-14's branch (`4cc34cc46`) builds it | Nothing: not repeated here | That branch must merge |
| An advice list that cannot be read | Counted as "no advice" | An error at the start | Nothing |

Overlap: `runwrite.go` and `steps_t10_t12.go` are changed by other open branches; this branch changes one line and one step there.

## Session summary
- Why: A1974 answers "Open" 2 above. "Open" 3 (a blocked explanation leads to an ESCALATE) is not in that ruling and stays not built.
- Risks, and how they are contained: a text could be taken for a delivered handoff. The state stays ESCALATING, the handoff starts first, and a text that fails never stops it.
- Tests added (REQ-RES-003, REQ-RES-001, INV-04, INV-07, INV-12, INV-20): `orchestrator/handoffanswer_test.go`, `explanation/handoff_test.go`, `TestRESTheBuiltExplainerIsAskedAboutHandoffs`, and cases in the tests named above.
- Debt entries: none. Conflicts raised: none.

## QA
- Red `c31efce7d` (tests, and stubs that answer "no"), local: `steps_t10_t12_test.go:279: ... UNKNOWN [INTERNAL_ERROR], want ESCALATE [INSUFFICIENT_EVIDENCE]`; `resend_question_test.go:88: EXECUTION_OUTCOME_UNKNOWN: handed off in ESCALATING with the answer ""`. Green `9aa299430`.
- Two expectations changed on A1974: a read on a frozen target in an unclear state is handed off and no longer continues; the classes the pack maps to nothing are handed off and no longer an internal error.
- Hand mutants: 14 run, 14 killed, four of them after a test was added for them.

## Pre-work for the next agent
- Exact next step: merge the wording first (without it these answers are blocked, with no text), then this branch.
- Open questions (owner): none new.
- Files to read first: `services/core/orchestrator/handoffanswer.go`.
- Do not touch: the order in `handedOff` (the handoff, then the text).

# Session 2026-12-24 (later) · RES-03 · G2 (A1957: the stored answer)

- What changed (new pull request, stacked on noema#1672 and noema#1745): `explanation/structured.go`, `explanation/answer/builder.go`, `rowreader/verdicts.go`, and small edits in `explainer.go`, `recorder.go`, `compose_explainer.go`, `compose_explainer_packs.go`. The answer in parts (`customer-answer.v1`) is in the EXPLANATION_RENDERED event at version 4.14, so a reload is served from the Record.
- Rules kept: every word is a pack template's, checked like the summary; `done.verified` needs an ACHIEVED verdict of the decision's own write, and a write with no verdict counts as UNKNOWN (INV-04, INV-07); an answer that cannot be made whole is not stored in part. The claims stand, and the log names a fixed code.
- Missing: the pack words no `next_what` for any class, and the contract requires one. Until it does, no structured answer is stored (`NO_NEXT_STEP_TEMPLATE` in the log). `case_ref_masked` is not filled: nothing tells the core which outcome opens a case.
- An amount with a fraction inside a sentence is refused by the Record's guard, in the claims as in the answer: no special handling.
- Tests added (REQ-EXP-001, REQ-EXP-002, REQ-UI-001, REQ-AUD-003, INV-04, INV-13): `structured_test.go`, `recorder/answer_test.go` (PostgreSQL and the reconstruction), `verdicts_test.go`, `compose_explainer_answer_test.go`. Red: `answer_test.go:48: versions [3.0 3.0]`; `structured_test.go:66: a read: <nil>`. Hand mutants: 11 run, 11 killed.
- Debt entries: none. Conflicts raised: none.
- Next step: the event stream serves this answer (EDG-02).
# Session 2026-12-24 20:00 WAT · RES-03 · G2 (the rehearsal: a handoff on an unclear state ended unavailable)

## Session summary
- What changed (PR noema#1672): `explanation/factsource/rowreader/early_class.go`. Trust records a handoff it decides at T10 with no snapshot in the decision (A663), so the explainer found no state for it and every such run ended with an error after its handoff. The reader now takes the snapshot that the same evaluation sealed: the newest of the investigation when the decision was issued, and only for a decision whose authority says that T10 made it.
- Why: seen in the free rehearsal of the fifteen stories on the combined copy (SYNTHETIC REHEARSAL, not gate evidence). The unit tests used a double that named a snapshot.
- Risks, and how they are contained: a handoff made before T10 names no state, though an earlier turn sealed one; evidence sealed after the decision is never used; two states sealed at one instant are ambiguous and refused.
- Tests added (REQ-RES-003, A1974, A663): `TestDBAHandoffDecidedOnTheReconciliationIsExplainedByTheSnapshotOfItsTurn`, on PostgreSQL.
- Hand mutants, 3 of 3 killed: any handoff counts as T10's; later evidence counts; the oldest snapshot is taken.
- Regression cases added: the test above. Debt entries: none. Conflicts raised: none.

# Session 2026-12-25 15:02 WAT · RES-03 · G2 · EL's findings on noema#1672

## Session summary
- What changed (noema#1830): the joined answer is checked, not only its two parts (`2d9b20af8`, `136a8c207`).
- Why: EL's adversarial review of 25 Dec 2026.
- Tests: each red was its own commit, seen failing first, locally. Hand mutants were caught.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1830.
- Files to read first: the green commit above.
