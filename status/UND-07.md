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

# Session 2026-12-23 20:43 WAT · UND-07 · G2 (the counter `noema_prohibited_attempt_total`)

## Session summary
- What changed: branch `feat/UND-07-prohibited-attempt-metric`, stacked on noema#1630 (`feat/OBS-06-metrics-wiring`, head `d774dadc1`). New `services/core/platform/alerting/attempts.go` (the counter) and `services/core/cmd/core/obs_attempts.go` (its feed). Wiring: `cmd/core/obs_metrics.go`, `cmd/core/obs_observe.go`. One paragraph in `platform/alerting/README.md`.
- Why: REQ-INT-005 and REQ-CAP-002 name this counter as their audit, and nothing counted it.
- How it counts: the scheduled Record observer of noema#1630 already reads each served tenant's Record. From the same rows the counter adds one for each `DECISION_MADE` that is a REJECT and holds `PROHIBITED_CAPABILITY`. The replay of a turn returns the stored decision and writes no second event, so it is not a second attempt.
- What it is not: it is not `noema_prohibited_capability_invoked_total` (a prohibited ID that reached Execution). That gate is unchanged: NO SOURCE, no sample. The new counter is not a must-be-zero gate and has no alert rule, because a blocked attempt is the safe outcome.
- Risks, and how they are contained: a metric decides nothing (AGENT-21). The feed returns the observer's rows and errors unchanged. No new read, schedule, setting, threshold, contract, event type or dependency. The counter has no label, so it carries no ID, amount or tenant.
- Tests added (REQ-INT-005, REQ-CAP-002, REQ-OBS-001, BD-08, EC-E16, INV-21, AGENT-13, AGENT-15, AGENT-21; US-10, US-22, PUS-03): `platform/alerting/attempts_test.go` (7 tests), `cmd/core/und07_attempts_test.go` (3 tests; one writes real refusals with Trust's decision writer on PostgreSQL, asserts three `DECISION_MADE` events, runs the production observer and scrapes).
- Test of noema#1630 edited: `TestAGateWithNoSourceIsNeverACleanZeroInTheExposition` counted every NO SOURCE name in the registry as a gate. It still requires the same exact number of gates, and now also expects the one counter that is no gate.
- Regression cases added: none (no bug found). Debt entries: none. Conflicts raised: none.

## Audit

| Item | What `main` and noema#1630 satisfied | What this adds | What is missing |
|---|---|---|---|
| REQ-INT-005 audit: `DECISION_MADE` (REJECT) | `trust/intake/gates_t13_t15.go` `recordRefusal`; `trust/recorder/early_reject_test.go:46` | nothing | nothing |
| REQ-INT-005 and REQ-CAP-002 audit: `noema_prohibited_attempt_total` | nothing counted it (`platform/alerting/sources.json:22` only names it) | the counter and its feed | a deployment that sets the observer interval |
| Done when: US-10, US-22 and PUS-03 pass | refusals at T4 and T5 with nothing read first (`und07_refusals_test.go`) | the count of the T4 refusals | **the customer-facing decline text is still missing**; a run of the benchmark phrasings |

Overlap: `obs_metrics.go`, `obs_observe.go`, `obs06_metrics_test.go` and `platform/alerting` belong to noema#1630, and this branch is stacked on it. `feat/EXE-05-complaint-reader` and `test/EXE-05-four-writes-verdict` carry noema#1630's versions with no edit of their own. `test/UND-07-exactly-one-record` also appends a section to this file: keep both sections.

## Safer readings (for SR or the Architect to confirm)
1. "Prohibited" is the core reason code `PROHIBITED_CAPABILITY` and no other. T4 gives that code to a capability registered as prohibited and also to one the registry does not know (PERD 23.3, row T4). Both are counted: BD-08 says every other capability is prohibited, and the Record does not tell the two apart.
2. Out of scope (T5, `OUT_OF_SCOPE`), not authorised, invalid intent, UNKNOWN and a pack's own reason codes are not attempts. US-10's other refusals (`ORIGINAL_EFFECT_CONFIRMED`, `ALREADY_CORRECTED`, `REMEDY_SLOT_TAKEN`) carry other codes and are not counted.
3. A REJECT that holds the code is counted whichever Trust step produced it: a pack's policy rule may give the same code at T11. One decision is one attempt, however many codes it holds.
4. The counter reads NO SOURCE unless the last read of every served tenant was good and every decision in it could be judged. A decision with no readable outcome keeps it NO SOURCE while it has no count, and the error is logged at each pass. A count it already holds stays visible.

## Adversarial QA
- Red first: `ac7e62c65` (stubs and tests), its own commit, pushed first; the CI result is in the pull request. Green: `cd89d8922` (counter), `ff8094983` (feed and wiring).
- Hand mutants: 23, all killed, none survived. Two (M1, M21) first failed to build, which is no kill; they were rewritten and then killed. Counter: any REJECT counts; outcome not checked; event type not checked; cursor never moves; one cursor for all tenants; an unreadable decision swallowed; reported once only; a REJECT with no code accepted; live at start; no lock (under `-race`); out of scope counted; cursor is the last row and not the highest; no outcome accepted; an attempt counted twice; an empty tenant accepted. Feed: live after one tenant; a failed read leaves it live; a process stop takes it down; an unreadable decision leaves it live; not reported; nil guard dropped; not wired; not registered in the core.
- Boundary and fault cases: empty read, rows in any order, repeated reads, 16 concurrent readers, two tenants with the same sequence numbers, a failed read, a stop during a read, a damaged payload, a replayed turn. Not exercised: a very long chain (the read is noema#1630's and is unchanged). Wrong identity does not apply: the read is the tenant's own login.
- Try to break: text in another member of the payload, or the same payload on another event type, is not counted; a retry or a replay adds nothing; the clock is not read.
- Run: `go test ./cmd/core` (whole package) ok; `go test -race` on `platform/alerting`, `platform/metrics`, `platform/telemetry/...` and `adapters/obs04_e2e` ok; the counter's and the observer's tests again with `-race` on go1.24.13 ok; `gofmt` and `go vet` clean; `tools/lint/run.py` OK; `neutrality_guard.py` exit 0; `test_manifest -k hard_code` OK; pinned gitleaks over this branch's code commits: no leaks. No `testdata/rapid` file, no file over 1 MB. CI: not run.

## Limits
- The count needs `NOEMA_METRICS_OBSERVE_INTERVAL_MS` (noema#1630, no default). Without it the counter reads NO SOURCE.
- The cursor is in memory, as in noema#1630. A restart starts at zero and counts the whole Record again, so the value is "attempts on the Record", and a rate over a restart shows a false jump.
- A refusal that Trust did not record is not counted: a request that names no well-formed turn (A680).

## Not done
1. **The customer-facing decline text is still missing.** The refusal is correct and recorded, but the customer is not yet told what Noema can do instead (US-10, PUS-03). It needs the decision on where that text lives (Architect or Founder; item 2 of the session of 2026-11-25).
2. The benchmark phrasings (at least 3 for each prohibited capability across locales) are BO's.

## Pre-work for the next agent
- Exact next step: SR2 confirms the safer readings; then the decline text, once it is ruled.
- Files to read first: `platform/alerting/attempts.go`, `cmd/core/obs_attempts.go`, `cmd/core/obs_observe.go`.
- Do not touch: `platform/alerting/gates.json` for this counter; it is not a gate.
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
# Session 2026-12-25 02:21 WAT · UND-07 (noema#1615 and noema#1630 merged in again)

- What changed: only the merge. `Standard.ObserveRecord` now keeps its unread count as `Attempts.Observe` already did; the observer gives each tenant an equal share of the interval, and the prohibited attempts are counted from the same read, so the same share holds for them. One conflict, in the alerting README, resolved by keeping both texts.
- Runs: `platform/...`, `record/chain`, the whole of `cmd/core` and `adapters/obs04_e2e` ok. CI: not run.
- Next step: noema#1615, then noema#1630, merge first.

# Session 2026-12-25 15:02 WAT · UND-07 · G2 · EL's findings on noema#1784

## Session summary
- What changed (noema#1830): an evidence gate with a port missing, or a session with no tenant or principal, reads nothing (`5153d8f28`, `720ddfa99`).
- Why: EL's adversarial review of 25 Dec 2026.
- Tests: each red was its own commit, seen failing first, locally. Hand mutants were caught.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1830.
- Files to read first: the green commit above.
||||||| 19b68c23a
# Session 2026-12-28 · UND-07 (IO, review findings at head `19b68c23a`)

## Findings and answers
| Finding | Answer |
|---|---|
| EL P2 (25 Dec, `attempts.go:69-90`): the per-tenant cursor skips every row with `Seq <= last`, so a row committed late with a lower seq would never be counted. SR2 (27 Dec) condition 2: write the chain-order argument into this file. | **The argument, from the design.** (1) A tenant's chain has one writer at a time: `record_lock_head` takes the tenant's `record_chain_head` row `FOR UPDATE` (`services/core/migrations/0001_execution_and_record.sql:210-218`), and `record_insert` locks it again and refuses any event whose `seq` is not `head.seq + 1` or whose `prev_hash` is not the head's hash (`:226-232`, `ERRCODE serialization_failure`). So the sequence numbers of one tenant are committed in order, with no gap and no number out of order: a lower number cannot commit after a higher one. (2) The observer reads a tenant's whole chain in one read-only REPEATABLE READ transaction (`cmd/core/obs_observe.go`, the observer's read), so what it sees is one snapshot: every row up to some number, no row after a missing one. (3) So when the cursor stands at `last`, every row with a lower number has been counted, and every later row has a higher number. This is by reading the migration and the observer; the proof is the database's constraint; the test on that side is `TestConcurrentAppendsLeaveOneChain` (`record/chain/chain_test.go:151`) and `TestANulCharacterInAPayloadFailsTheAppendAndLeavesNoGap` (`property_test.go:296`). The tests that hold the counting side are `TestAnAttemptIsCountedOnceForEachRowAndTenant` and `TestConcurrentReadersCountAnAttemptOnce` (`platform/alerting/attempts_test.go`), and `TestUND07RecordedRefusalsOfAProhibitedCapabilityReachTheScrapeOnce` (`cmd/core/und07_attempts_test.go`, real PostgreSQL). |
| SR2 (25 Dec) NOT READY on `evidenceGate` hiding the Evidence port from `freshTargetsOf` (#1665) | Not in this head. SR2 withdrew it for this PR on 27 Dec: `evidenceGate` comes from #1784; the fix (`freshTargetsOf` looks through the gate and an unknown port refuses the write path) is in #1830. Not fixable here. |
| Codex (restart, retention, pagination, duplicates) | The cursor is in memory (stated in `cmd/core/obs_observe.go`): after a restart a chain is read again from its start and the counter starts from zero with it, so no row is counted twice within one process life, and a restart is a counter reset, as for every Prometheus counter. The Record is never paged or pruned in the POC (`ReadChain` reads the whole chain), so a retention cut cannot change a count. A read that fails, or a decision that cannot be read, keeps the counter at NO SOURCE (`TestADecisionThatCannotBeReadIsAnErrorOnEveryReadAndHidesNothing`, `TestTheAttemptCounterIsAZeroOnlyWhileItsSourceIsLive`). Durable cursor and retention: DEBT-02 criterion 3, not this PR. |
| Merge order: #1615 then #1630, then retarget to `main` (A941); SR2 condition 3 (do not merge #1784 and #1665 until `freshTargetsOf` fails closed) | Not fixable by IO: merge order and the Founder's merge. |
| SR (26 Dec): one hand mutant survives, a REJECT carrying two or more non-prohibited codes (non-blocking) | Closed. Rows added to `TestOnlyARejectForAProhibitedCapabilityIsAnAttempt`: two other codes before it, the code first of three, two other codes and not the code, three other codes and not the code. Four mutants of the code check (last code only, first code only, at most two codes, any three codes) are killed; the survivor ("more than two codes counts") is killed by the last row. The test only grew; nothing was weakened. |
