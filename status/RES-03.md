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
