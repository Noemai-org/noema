# Session 2026-11-25 · UND-07 (C2: out-of-scope and prohibited intents end to end; REQ-INT-005, REQ-CAP-002)

## Session summary
- What changed (PR links): one test file, `services/core/orchestrator/portadapters/trustpack/und07_refusals_test.go`. No production code. This note.
- Why: the Done-when is "US-10, US-22 and PUS-03 pass". What merged already does the work: the pipeline stops an out-of-scope request at `fin.meta.out_of_scope` with no slots (`understanding/pipeline/run.py`, tests in `test_pipeline.py`, `test_compile_assemble.py`); T4 refuses a prohibited or unregistered capability and T5 refuses a node without a trust profile (`trust/intake/gates.go`). What was missing is one test that runs the REAL intake over the REAL pack adapters and asserts the whole of what the PERD asks. This is that test (characterisation, no red: the behaviour exists). Its teeth are shown by hand mutants.
- What the test proves (real `trustpack.Capabilities`, `Scope`, `Authority` of the shipped pack; counting doubles for every port that reads about a target): every prohibited capability of the pack, named by an intent of the investigation node and for every role (customer, ops, audit, none), is REJECT `PROHIBITED_CAPABILITY` at T4; a capability the registry does not know (and near-spellings: upper case, a space) is the same refusal (INV-18, BD-08); the out-of-scope node, an unknown node and an empty node are REJECT `OUT_OF_SCOPE` at T5; T4 comes before T5; in each case NO candidate, ownership, evidence, reconciliation, policy, clock, confirmation, plan or dispatch call is made, no grant exists, and a recorded decision (if the intake records one) has no step and no plan hash. A control shows an allowed capability passes T4 and T5.
- Hand mutants, all killed: prohibited never reported; unknown capability reported registered; scope always true; T4 ignoring Prohibited; T5 not refusing.
- Risks: none (tests only).
- Tests added (REQ-INT-005, REQ-CAP-002; INV-05, INV-16, INV-18, BD-08; US-10, US-22, PUS-03): the file above.
- Regression cases added: the same. Debt entries: none.
- Conflicts raised: none.

## What this does NOT cover, and who owns it
1. **The refusal is not recorded by the intake today.** `intake.evaluate`/`run` return the REJECT of T1 to T9 without calling `Ports.Recorder`; only T13 and T15 record (`gates_t13_t15.go`). PERD 23.1 and REQ-TRU-008 want the Decision Record first for every outcome (A456: "the Recorder port serves every outcome"). The early-decision key and its null basis are A574, A577, A581 (migration 0038 merged): C1's. The test is written to hold before and after that change. **C1: record the early REJECT at T4 and T5 (with the null-basis form), then the assertion "exactly one record, no step, no plan hash" can be made strict.**
2. **"The customer is told what Noema can do instead" has no pack data.** The explanation templates are keyed by outcome and classification (`fin.outcome.*/<classification>`), and `check_templates` refuses other keys; no template exists for a refusal reason (`PROHIBITED_CAPABILITY`, `OUT_OF_SCOPE`). A decline text is new pack data plus a renderer path: a contract and pack-schema question (AGENT-15) and an explanation-module change, not a side edit. **Architect: where does the decline text live (a template keyed by core reason code, in the pack, SYNTHETIC; rendered by the explanation module)?** Safest default if none is ruled: the UI shows a fixed generic decline with no internal code.
3. **Benchmark phrasings** (PERD REQ-INT-005 acceptance: at least 3 per prohibited capability across locales) are BO's.

## Pre-work for the next agent
- Exact next step: C1 records the early REJECT; the Architect rules on the decline template; then a pack-data PR (C2) adds the template and a renderer test.
- Files to read first: `trust/intake/gates.go` (t4, t5), `trust/intake/gates_t13_t15.go` (the record step), `packs/fintech/templates/README.md`.
- Do not touch: `trust/intake` (C1's), the held-out set.

# Session 2026-12-23 · UND-07 · G2

## Session summary
- What changed (local branch `test/UND-07-exactly-one-record`, no pull request yet): tests only, `services/core/orchestrator/portadapters/trustpack/und07_refusals_test.go`. No production file.
- Why: the test of 25 Nov accepted "at most one" record, because the intake did not record an early refusal then. It does since A680, but the test's request named no turn, so no record was ever asked for and the test did not prove one. The request now names a turn, and each refusal must ask for exactly one Decision Record.
- What each refusal now proves (every prohibited capability of the pack for each role, unknown capabilities, out-of-scope and unknown nodes, a prohibited remedy on an out-of-scope node): the one port reached is the Recorder, once; the record is a REJECT with exactly the refusal's reason, no evidence and policy basis, no step, no plan hash and no confirmation request; it names this request's turn, tenant, principal, correlation and intent version; the result carries the recorded decision's ID; no grant exists.
- What that double does not prove, and which test does: one stored row and one `DECISION_MADE` for a T4 refusal, over PostgreSQL, is `trust/recorder/early_reject_test.go:46`; the adapter between them is `orchestrator/portadapters/trust/recorder_early_test.go:138`; a failed append ends UNKNOWN, never an unrecorded REJECT, is `trust/intake/early_reject_test.go:58`.
- Risks, and how they are contained: none to the product (tests only).
- Tests added (REQ-INT-005, REQ-CAP-002, REQ-TRU-007; EC-E16, INV-03; US-10, US-22, PUS-03; A680): the stricter assertions above, in the four existing refusal tests.
- Regression cases added: none (no bug found).
- Debt entries: none.
- Conflicts raised: none.

## Audit

| done_when item | what main satisfied | what this adds | what is missing |
|---|---|---|---|
| US-10, US-22: a prohibited or unknown capability is REJECT with nothing read first | `und07_refusals_test.go:206,226,246` | exactly one record of it | the metric `noema_prohibited_attempt_total` (REQ-INT-005 audit); a stack run of the cases (needs recordings) |
| PUS-03: an out-of-scope request is REJECT with nothing read first | `und07_refusals_test.go:235` | exactly one record of it | the decline that names what Noema can do: a decision (A680 rules a fixed generic message; OD-P-114 is open) |

Overlap: no open pull request touches this file.

## Adversarial QA
- No red: the intake already records the refusal, so the stricter test passed at once. Its teeth are the mutants of `trust/intake`, each run and restored.
- Killed, 9 of 9: the refusal not recorded; the record step run twice; the Recorder called twice; the decision ID dropped from the result; the turn dropped from the record; the wrong principal in the record; T4 ignoring a prohibited capability; T5 refusing with T4's reason; evidence read before T5. The old test accepted the first (its own comment said so).
- Empty: an empty node and an empty role are cases. Replayed: `trust/recorder/early_reject_test.go:64` (the same turn returns the stored record). Failed append: above. Concurrent, huge, wrong tenant: not applicable to this test, which changes no code and holds no state.
- Try to break: a request that names no well-formed turn is refused and records nothing (`trust/intake/early_reject_test.go:49`, A680 as ruled). The orchestrator's port takes the turn from its context (`orchestrator/portadapters/trust/port.go:124`), so this is the one way a refusal could still go unrecorded.

## Not done
1. `noema_prohibited_attempt_total` is counted nowhere. It belongs on the metrics registry of noema#1630.
2. The customer's decline that names the alternative: needs the decision above (Founder or Architect).
3. A stack run of the US-10, US-22 and PUS-03 benchmark cases.

## Pre-work for the next agent
- Exact next step: review; then the metric, stacked on noema#1630.
- Open questions (owner): the decline text (Founder or Architect).
- Files to read first: `trust/intake/gates_t13_t15.go` (`recordRefusal`), this test.
- Do not touch: the held-out set.

# Session 2026-12-24 17:20 WAT · UND-07 (nothing is read before the refusal; the decline is the pack's text)

## Session summary
- What changed: a gate in front of the process's evidence reads (`cmd/core/compose_evidence_gate.go`), and a renderer path for a refusal made before any evidence (`explanation/factsource/rowreader`, `cmd/core/compose_explainer_declines.go`). Branch `feat/UND-07-decline-text`, from `main`.
- Why: run end to end, a refused request did not end as the specification says. The runner reads the evidence before it asks Trust. So a prohibited capability was refused only after the enterprise had been read. A request the pack does not cover has no target, so its read failed and the turn ended in an error with **no decision recorded**. A refused turn that did reach the explainer failed too: a decision with no snapshot was read as a fault.
- The gate decides nothing. It asks the ports T4 and T5 ask, with the same stored intent, and gives Trust no snapshot when either would refuse. Trust makes and records the refusal. If Trust did not refuse, T9 has no snapshot and ends UNKNOWN.
- The text comes from the pack only (A1974): key `<node>/REJECT_<REASON>` for a node with no outcome (noema#1747 lets a pack carry it), and `<no-write outcome>/REJECT_<REASON>` for a prohibited capability at any other node. With no such text the refusal is answered without a sentence, as before.
- Risks, and how they are contained: a decline carries no fact, so a text that asks for one is blocked by the explainer. A decision with two reasons, or a reason the pack does not word, is not explained. A decision other than REJECT with no snapshot is still a fault.
- Tests (REQ-INT-005, REQ-CAP-002, REQ-EXP-002; INV-03, INV-19; US-10, US-22, PUS-03): `TestUND07ARefusedRequestReadsNothingAndIsAnsweredInThePacksWords`, `TestUND07TheEvidenceGateReadsNothingOnlyForWhatTrustRefuses`, `TestUND07TheCompositionPutsTheGateInFrontOfItsReads`, `TestDBAnEarlyRejectIsReadWithItsNodeAndNoClassification`, `TestAnEarlyRejectIsExplainedByThePacksDeclineAndNoFactIsRead`.
- Regression cases added: the first test. Debt entries: none. `services/core/explanation/rejects_test.go`: a part of a refusal, read as a reason, stopped the core.
- Conflicts raised: none. Earlier notes in this file name A680's fixed generic message; A1974 now gives the text to the pack.

## Audit
| done_when item | Evidence | Missing |
|---|---|---|
| US-10, PUS-03: refused, nothing read first, told what can be done | the first test, case 1: real intake, pack scope, Recorder, runner, explainer and signature over PostgreSQL; 0 reads, 0 evidence rows, one DECISION_MADE, one EXPLANATION_RENDERED, the chain verifies | the pack's sentence (its owner) |
| US-22: a prohibited capability is refused, nothing read first | the same test, case 2 | the pack's sentence |
| The prohibited-attempt metric | noema#1684, on noema#1630 | its merge |
| The benchmark cases of the three stories | none | a stack run |

Overlap: `cmd/core/compose.go` gains one line. noema#1737 and noema#1684 touch other lines of `cmd/core`; noema#1684 and this branch both add a section here.

## QA
- Red: `676d05768`: `und07_decline_test.go:201: state EVALUATING, answer "", orchestrator: explain reject: explanation: reject facts: rowreader: the decision has no sealed classification; want REJECTED and the pack's sentence`, `:204: the enterprise was read 1 times before the refusal; want none`, `read_db_test.go:422`, `source_test.go:858`.
- Hand mutants: 12 of 12 killed: the scope not asked; a prohibited, then an unknown capability read for; another principal's intent judged by the gate; the composition without the gate; an early ESCALATE read too; two reasons worded; any reason of the node worded; the prohibited decline lost; a sealed REJECT taken as a decline; a bad node name accepted; the declines not given.
- Runs: all of `cmd/core`, `explanation/...` ok
- Wrong principal and a wrong reference go to the reads' own refusal, which tells the caller nothing. A port that fails gives an error and no read.
- The line of `compose.go` that hands Trust's ports to the gate is proved by `TestUND07TheComposedProcessGivesTheGateTheVeryPortsTrustRefusesWith` (`und07_composed_test.go`): the whole composition with every setting, the stored intent a double. The test came after the line, so its red is the mutant: with the line removed it fails, and with one port left out it fails.
- Not run: CI, a stack run.

## Pre-work for the next agent
- Exact next step: the pack's sentences, after noema#1747.
- Open questions (owner): the wording (pack owner).
- Files to read first: `cmd/core/compose_evidence_gate.go`, `decline` in `explanation/factsource/rowreader/source.go`.
- Do not touch: the order T1 to T15.
