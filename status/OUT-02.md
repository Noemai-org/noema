# Status · OUT-02 (Core Engineer 2) · predicate language v1 over every pack outcome

Updated 2026-11-06. Plan task OUT-02 (owner C2+AG; REQ-VER-002; Needs OUT-01, merged). Done when: "Every pack outcome definition type-checks and evaluates".

## Session 2026-11-06 · OUT-02 slice 1

### Session summary
- What changed: `services/core/outcome/predicate/outcomes_eval_test.go` only. For each of the five fintech outcomes (case exists by key and count equals, owner queue equals, attachment hash equals, count equals, status set) a table of true and false cases on the data the predicate names, plus a row-order test. A guard fails when the pack gains an outcome that has no evaluation cases.
- Why: the language, the pack scope and the load-time type check already existed (OUT-01 `LoadPack` compiles every outcome); what was missing was proof that each one evaluates to the right answer.
- Tests added: REQ-VER-002. They passed when written (the evaluator was already complete), so they are guards, not seen failing first. Mutants of the pack's predicates, each run and reverted, each make a test fail: owner-queue `==` to `!=`, attachment-hash `==` to `!=`, count `== 1` to `>= 1`, an extra confirmed class.
- Disclosed: my first version asserted that a missing variable makes the predicate an error. The language compares a null with `==` as false by design; an unbound variable is UNKNOWN in the verifier, which checks bindings before it evaluates (OUT-01). I removed that assertion rather than bend the language.
- Not done: reading attachments, complaint references and settlement or switch rows from the target (the verifier's `CaseReader` port knows the `case` entity only); that belongs to the outcome slices that need those readers (OUT-03/OUT-04, ENV-05).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: a reader per entity for the verifier, when the first non-case outcome is on a G1/G2 path.

# Session 2026-11-08 · OUT-02 slice 1 · EL's reviewer-role findings at 8b37cc1

## Session summary
- What changed: `outcome/predicate/outcomes_eval_test.go` only. EL's three blocking mutation survivors now fail a test: dropping `case.created_by_intent == intent_id` (case_opened), `complaint_ref.subject == subject_resource` (complaint_logged), `attachment.case == case_id` (evidence_recorded). A fourth survivor I found while checking (dropping `case.subject == subject_resource` from the `exists` of case_opened) is killed too. Non-blocking notes done: the row-order test uses `case_opened` with three row sets in both orders, and `status_explained` covers all three confirmed classes.
- Mutation results (pack predicate edited, tests run, pack restored): created_by_intent 4 failing cases, complaint subject 3, attachment.case 2, exists subject 1.
- Debt entries: none. Conflicts raised: none.

# Session 2026-12-23 · OUT-02 · G2

## Session summary
- What changed (local branch `test/OUT-02-all-packs-evaluate`, no pull request yet): tests only. New `services/core/outcome/predicate/all_packs_eval_test.go` and `packs/tests/outcome_cases/` (one file of SYNTHETIC cases per pack); `outcomes_eval_test.go` uses the same check; the module README.
- Why: the done-when is "every pack outcome definition type-checks and evaluates". Every pack type-checked (`tools/packcheck`), but only the fintech outcomes were evaluated. Seven outcomes of five other packs had no case.
- The guard: the test walks `packs/`, so a new pack or outcome fails until it has at least one true and one false case. A case fails if it uses an entity, field, variable or Enum value the pack does not declare, or leaves unbound something the predicate reads. The fintech table now goes through the same check; its old check (every outcome has cases, every case an outcome) is included in it.
- Risks, and how they are contained: none to the product; no production file changes. Outcomes of the healthcare and telecom conformance packs read two entities, which `outcome/verifier` refuses today. These tests prove the predicate layer, not that the verifier runs those outcomes.
- Tests added (REQ-VER-002): `TestEveryOutcomeOfEveryPackTypeChecksAndEvaluates`, one subtest per pack file.
- Regression cases added: none (no bug found).
- Debt entries: none.
- Conflicts raised: none.

## Audit

| done_when item | what main satisfied | what this adds | what is missing |
|---|---|---|---|
| Every pack outcome type-checks | fintech: `pack_test.go:23`; all packs in Python: `tools/packcheck/test_packcheck.py:54,57` | every pack through the core's own `LoadPack` | nothing |
| Every pack outcome evaluates: fintech (8) | `outcomes_eval_test.go:30` | both answers required, data checked against the pack | nothing |
| Every pack outcome evaluates: `acct_v1` (1), `gwsyn_v1` (3), healthcare, insurance and telecom conformance (1 each) | nothing | 39 cases | nothing |

Overlap: no open pull request touches these files.

## Adversarial QA
- No red: the evaluator was already complete, so the tests passed when written. Their teeth are the mutants below, each run and restored.
- Mutants of the packs' predicates, 23 of 23 killed: each clause of the seven predicates dropped (subject, status, kind, flag), each count `== 1` relaxed to `>= 1`, `and` turned to `or`, `or` turned to `and`, one value flipped.
- Mutants of the coverage, all killed: an outcome with no case (`ins.outcome.claim.new has 0 cases that want true and 0 that want false`), cases for an outcome that does not exist, a new pack file with no case file, a pack whose `outcome_definitions` key is misspelled, an outcome with only false cases, an undeclared Enum value, an undeclared field, an unbound variable, a fintech outcome that loses its cases.
- Empty: every outcome has a case with nothing on the target. Duplicate effect: every counting outcome has a case of two. Wrong subject: every outcome has one. Concurrent, crash, wrong tenant, wrong identity: not applicable, a pure evaluation with no state, tenant or session.
- Seen while writing, not changed: `gwsyn.outcome.entry.corrected_once` counts a correction whatever its status, so a `PENDING` or `FAILED` entry counts, although the pack declares the status. It is a benchmark-only synthetic pack. No case asserts it either way.

## Pre-work for the next agent
- Exact next step: review.
- Open questions (owner): should `gwsyn.outcome.entry.corrected_once` read `entry.status == 'APPLIED'`? (the pack's owner)
- Files to read first: `all_packs_eval_test.go`, `packs/tests/outcome_cases/`.
- Do not touch: the packs' predicates.

### Correction after the first CI run (23 Dec 2026)
- CI job `core-frozen-diff` failed at `73387406`: `packs/tests/test_gwsyn_pack.py` allows no file under `services/` to name the bench pack, except its connector and one loader test (A964, A1164). The case files named it.
- The guard is right and is unchanged. The case files moved to `packs/tests/outcome_cases/`, a place the guard permits for test material. The cases themselves are unchanged.
