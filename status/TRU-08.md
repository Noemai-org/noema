# TRU-08 · policy publication

State: slice 1 in review (Draft, stacked on noema#163). Owner per tasks.csv: C1; built by the Engineering Lead at the Founder's instruction of 7 Nov 2026.

# Session 2026-11-07 12:15 WAT · TRU-08

## Session summary
- What changed: `trust/policystore` and migration `0015_policy_publication.sql` (number by Founder decision D12): the policy versions a tenant has published, the active version of a policy_id (the highest), and the refusal of the same version or a downgrade by a database trigger. E4 reads it end to end in `adapters/outcome_e2e/policy_store_test.go`.
- Why: close the "active policy version" limitation properly (the stand-in binder always returned the grant's own version).
- Risks, and how they are contained: the void is lazy at E4 by design: Founder decision D8 (7 Nov 2026) rules out an eager void at publication, and only `execution_rw` writes `decision_grant.status`. DEBT-23 (docs#131) stays open for the composite production binder, the control plane, the policy document store and `AT_ADMISSION` rules.
- Tests added: REQ-TRU-005 and REQ-OPS-003 in part; INV-09, INV-21. `trust/policystore/store_test.go` (7 tests plus a catalog test) and the three end-to-end tests.
- Regression cases added: the downgrade and the unpublished-policy cases.
- Debt entries: DEBT-23.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the composite production binder; then the control plane (route names: Founder decision D14); no eager void (D8).
- Open questions (owner): migration number (Steward, noema#183).
- Files to read first: `trust/policystore/doc.go`, `migrations/0015_policy_publication.sql`.
- Do not touch: `execution/controller` E4 (noema#163).

# Session 2026-11-07 (later) · TRU-08

## Session summary
- What changed: SR's notes on noema#259. Notes 1 and 2: a version has one spelling (CHECK and Go pattern: no leading zeros, no third component of 0, components of at most nine digits). Note 4: the insert-only tests assert the SQLSTATE and the trigger is exercised as the owner (23000); Trust's attempts are asserted as 42501.
- Why: SR review at `5b12ae1`; a typo such as `2147483647.0` could never be superseded (no revoke), and `3.1` versus `3.1.0` made E4's exact-string compare disagree with the numeric key.
- Risks: a version such as `1.0.0` is now refused (use `1.0`). Packs use two components today (`3.1`, `3.2`). Reversible by a forward migration if a Founder prefers to admit the trailing zero.
- Tests added (REQ-TRU-005, INV-09): `TestAMalformedPolicyIDOrVersionIsRefused` (5 new cases), `TestTheDatabaseRefusesANonCanonicalOrOversizedVersionAndTheTriggerRefusesEdits`; `TestVersionsCompareAsNumbersAndNotAsText` and the downgrade test now expect ErrRequest for non-canonical spellings. Seen failing first.
- Not done: note 3 (where the control-plane credential injects `PublishedBy`: waits for OD-P-79); note 5 (owner policy under a non-superuser owner is catalog-only; unproven in CI).

# Session 2026-11-11 · TRU-08 follow-up (the production Binder, DEBT-23)

## Session summary
- What changed: `execution/ledger/binder.go`: `StoreBinder`, the production `controller.Binder`. Its database half (the active policy version and "is the decision still an ALLOW under it") reads `policy_publication` and `decision_record` as the tenant's Execution login; the intent hash (E3) and the plan (E5) are ports (`IntentSource`, `PlanSource`) that other tasks build and `cmd/core/compose.go` plugs in; the kill switch reads through the Ledger.
- Why: the TRU-08 slice 1 note named it as the next step; the G1 slice needs E4 to read the real store, not the stand-in binder.
- Risks, and how they are contained: it duplicates the one active-version query of `trust/policystore` because Execution never imports Trust's internals (the e2e test of slice 1 proves the two agree). The control plane (publish route) and the policy document store stay open under DEBT-23.
- Tests added (REQ-TRU-005, REQ-EXE-001, INV-09, INV-12): `TestTheActivePolicyVersionIsTheHighestPublishedOne`, `TestADecisionIsStillAllowedOnlyWhileItsPolicyVersionIsActive`, `TestAnUnknownDecisionOrAnUnpublishedPolicyIsNeverAllowed`, `TestARecordedDecisionThatIsNotAnAllowIsNeverAllowed`, `TestAnotherTenantsGrantIsNeverAllowedThroughThisTenantsLogin`, `TestTheBinderNeedsADeadlineAndItsSources`, `TestTheBinderPassesTheIntentAndPlanReadsThroughToTheirSources`. Eight mutants (outcome ignored, active version ignored, an empty active version accepted, a missing decision allowed, versions ordered as text, an unwired source answering empty, and two more) are killed by named tests; one is equivalent: dropping the tenant filter on the decision read changes nothing while row-level security and the second tenant-bound read hold (defence in depth, kept).
- Regression cases added: the same tests.
- Debt entries: DEBT-23 stays open (control plane and document store).
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: `cmd/core/compose.go` plugs `StoreBinder` into the controller once the intent and plan sources exist; then the control-plane publish route (route names: D14) with the EDG-01 role check.
- Open questions (owner): who builds the intent and plan sources (the Steward names the task).
- Files to read first: `execution/ledger/binder.go`, `trust/policystore/doc.go`.
- Do not touch: `execution/controller` E4.

## Session 2026-11-12 · TRU-08 follow-up, policy_version_key no longer executable by PUBLIC (A165, noema#462)

## Session summary
- What changed: forward migration `0024_policy_version_key_not_public.sql` (`REVOKE ALL ... FROM PUBLIC`, `GRANT EXECUTE ... TO trust_rw`); `platform/db/function_privileges_test.go`. Migration 0015 is not edited.
- Why: 0015 left `policy_version_key(text)` with its default EXECUTE for PUBLIC, the only non-trigger function in `public` without a REVOKE; it turned noema#268's `TestEvidenceVerifyHoldsExactlyTheGrantsD9Names` red (EL's condition 3 on `evidence_verify`, noema#282). `trust_rw` keeps EXECUTE because the CHECK `policy_publication_key_is_the_version` is evaluated by the inserting role.
- Tests added (REQ-SEC-004): `TestNoNonTriggerFunctionInPublicIsExecutableByPublic` (generic, so the next function created without a REVOKE fails here, not in another PR), `TestOnlyTheTrustRoleCanExecutePolicyVersionKey`. Written first; red on `main` at `609bdc1c` naming only `policy_version_key(text)`. The publication path still works: `execution/ledger` binder tests publish as `trust_rw` and pass.
- Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: noema#268 merges `main` and its `evidence_verify` test goes green; no change to that test.
- Do not touch: migration 0015 (merged, forward-only).

# Session 2026-11-29 · TRU-08 · A798 (C1, interim, relayed): a grant with no policy version is refused at the spend
- What changed: `policySuperseded` (the spend transaction's read, `execution/ledger/spend.go`) returned "not superseded" for a grant whose `PolicyVersion` had no `@`. A grant that carries no policy version, or one without a policy id or without a version, now gives `PolicySuperseded` at the spend: nothing is written, the grant stays ISSUED, and the Controller voids it with the existing `POLICY_SUPERSEDED` (E4 already voids such a grant earlier; this makes the spend itself refuse it, since the spend is the one decision the database makes). A policy with no publication still goes to E4, as before; the behaviour for a grant with a version is unchanged.
- Tests added (REQ-TRU-005, REQ-EXE-001; INV-03, INV-17): `TestAGrantWithNoPolicyVersionIsRefusedAtTheSpendAndNothingIsWritten` (empty, no `@`, no policy id, no version: no `grant_spend`, no idempotency record, grant still ISSUED, no `GRANT_SPENT` or `DISPATCH_ATTEMPTED`). Regression cases: the red at `69a3762d7`. Debt entries: none. Conflicts raised: none.
- Hand mutant: dropping the new check (the old `!ok` return) fails three of the four cases. The "no version" case (`<policy>@`) already refused through the publication comparison before this change, so a mutant that keeps only `id == ""` survives that one case by design.
- This is a code push after a possible READY: it needs a fresh SR READY at the new head.

# Session 2026-12-23 · TRU-08 · G2

State: noema#1658, stacked on noema#1668 (the contract). Branch `feat/TRU-08-policy-evaluated`.

## Audit

| done_when item | What `main` already satisfied | What this adds | What is missing |
|---|---|---|---|
| US-08 and US-20 pass | the publication store, the void at E4 and at the spend (sessions above) | nothing | the benchmark cases of US-08 and US-20 on the full stack were not run |
| an end-to-end test with two policy versions (A297) | `adapters/outcome_e2e/policy_between_e4_and_spend_test.go`: both versions in the Decision Record's table, the grant voided | the same, read from the Record's own events: `adapters/outcome_e2e/policy_evaluated_test.go`, in the stacked test pull request (A1053) | nothing |
| the Record shows both versions per rule | no: only `decision_record.policy_versions_json` named the rules; no code wrote `POLICY_EVALUATED` | `trust/recorder/policy_evaluated.go`: one event for each policy version, each with its own rules | the reconstruction does not serve `rule_ids` yet (REC-14), nor `control_refs` (PCK-06) |

## Session summary
- What changed: Trust writes `POLICY_EVALUATED` in the decision's transaction, before `DECISION_MADE`: `policy_id`, `policy_version`, `rule_ids`, and `reason_codes` when the rules state them. `decide.PolicyRuleVersion` gains `ReasonCode`, filled by the policy adapter from the rule that matched.
- Why: A297, A1546, A1593, A1752, A1754; REQ-TRU-005, REQ-TRU-007, REQ-AUD-001; INV-09.
- The contract is a separate change (the section below): `record-event.v4` minor 4.10 defines `PolicyEvaluatedPayload`. This branch merges it and writes 4.10. It merges after the contract.
- The emitter registry (migration 0056) already holds `core-trust` for Trust's login, and it does not limit event types. No migration.
- Safer readings, not rulings: (1) one event for each policy version, because one `policy_id` in a payload cannot say which rule came from which version; (2) `reason_codes` are the reasons of the rules that applied, never the decision's own, because another step may have given those; (3) an early decision (no snapshot) whose rules were evaluated still records them, as `policy_versions_json` already does.
- Risks, and how they are contained: a rule ID with more than four digits in a row, or a reason that is not a reason code, now fails the decision (fail closed, nothing written). No rule in `packs/` has one. Every decision that applied a rule has one more event for each version, so event counts and head hashes of new runs differ from runs of older commits; the replay tool compares runs of one commit only. No golden changed. No recorded model fixture holds a Record event, so no recording is affected.
- Tests added: `trust/recorder/policy_evaluated_test.go` (12), `trust/recorder/policy_evaluated_contract_test.go` (2) and, in the stacked test pull request, `adapters/outcome_e2e/policy_evaluated_test.go` (1): US-08, US-20, REQ-TRU-005, REQ-AUD-001, INV-09, INV-21, EC-E16.
- Tests changed: those that count or index the events of a decision expect the new event (`trust/recorder`: clarify, kill switch, recorder, reservation, slot grant, state events; `orchestrator/portadapters/trust`: confirm row, non-allow, recorder); `trust/intakeadapters/policies_test.go` now also checks each rule's reason. No check was removed.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Overlap
- `trust/recorder/recorder.go`: #1622, #1625, #1629, #1637. This branch adds one call (three lines) and one comment line there.
- `trust/recorder/README.md`: #1586, #1590, #1625, #1629, #1637. Tests: `slot_grant_test.go` (#1586, #1590, #1625), `recorder_test.go` (#1625), `portadapters/trust/recorder_test.go` and `confirmrow_e2e_test.go` (#1590, #1625).
- Whichever merges second changes its event counts: a decision that applied a rule has one more event for each policy version.

## QA
- Second red, after the merge of the contract: `schema_version "3.0" in the column, "3.0" in the signed body; want 4.10`, and `writer_versions_test.go` refused the writer (`the table says [4.10]`). Green: the writer names 4.10. The payload is checked against the patterns of the contract file, and the contract's invalid fixtures fail that check.
- After publication the neutrality guard failed on two test files (INV-14, A1051). Now `policy_evaluated_test.go` uses a neutral synthetic policy, and the expected reason of each rule is in `trust/intakeadapters/testdata/rule_reasons.json`, written by hand and never read from the pack. No assertion changed meaning; no baseline or exemption changed. The mutants were run again: all killed.
- Red: `da61fa806`, seen failing locally (not in CI: nothing was pushed): `policy_evaluated_test.go:80: events [CANDIDATES_RESOLVED:... STATE_RECONCILED:... DECISION_MADE:...], want the step events, POLICY_EVALUATED twice, then DECISION_MADE`.
- Hand mutants, 15 of 15 killed, each restored: one event for all versions; version ignored; policy ID ignored; rules not sorted; rules repeated; reasons repeated; append error swallowed; rules read from the decision's copy; free-text reason accepted; an empty reason list; a bare version; another object; the call not wired; early decisions skipped (`TestAnEarlyDecisionWhosePolicyWasEvaluatedStillRecordsIt`); the reason not carried from the rule (`trust/intakeadapters`).
- Empty: no rule, no event. Repeated rule: once. Concurrent: four writers of one input, one set. Replayed: no second event. Crash at the first event, the second and `DECISION_MADE`: nothing remains. Rolled back: nothing remains.
- Wrong tenant: the existing `TestARequestNamingAnotherTenantIsRefusedByTheDatabaseAndLeavesNothing` now meets the refusal at this event. Wrong identity: the actor is always `core-trust`; the request has no field for it.
- Huge: not run; the list is bounded by the rules of the published policy.
- Try to break: a caller that changes the decision's copy of a rule's reason changes nothing, because the writer reads the evaluated set. Clock skew: not applicable, the event takes no time of its own.
- Runs: the touched packages and their importers pass. With `-race` on a loaded machine `TestP95ForATwoHundredEventCaseIsUnderOneSecond` (`record/reconstruct`, untouched) was over its 1 s budget (1.09 s); without `-race` it passes. gitleaks over the range: no leaks. After the merge of the contract the same packages, `record/...`, `cmd/core`, `execution/e2e` and `tools/contracts` pass.
- Latency (PERD §47): not measured. A decision does one or two more appends in the same transaction.

## Not done
- A decision for which the policy ran and no rule matched (`NO_PERMITTING_RULE`) writes no `POLICY_EVALUATED`: the evaluated set names no policy version without a rule. `DECISION_MADE` holds the reason. Carrying the versions to the writer needs a wider change.
- The effects of the rules, which the PERD's audit line also names, are not in the payload: A1752 adds `rule_ids` only.
- `docs/security/record-provenance-audit.md` still says "Not built" for this event; it is a dated audit outside this card.

## Pre-work for the next agent
- Exact next step: REC-14 adds `rule_ids` to the projection in `record/reconstruct/project.go`, then PCK-06 serves `control_refs`, both stacked on #1601.
- Open questions (owner): whether a no-match evaluation must be recorded (Architect).
- Files to read first: `trust/recorder/policy_evaluated.go`.
- Do not touch: the order of the events of a decision.

# Session 2026-12-23 · TRU-08 · G2 (the contract of POLICY_EVALUATED, record-event.v4 minor 4.10)

## Session summary
- What changed: `PolicyEvaluatedPayload` (`policy_id`, `policy_version`, `rule_ids`, optional `reason_codes`) in `record-event.v4`, byte for byte in v5 and carried into v6; the version table gives POLICY_EVALUATED 4.10; `reconstruction.v4` and the view's allow-list serve it to the audit principal; generated Go and Python types; the migration note in `contracts/README.md`. Stacked on noema#1607 (minor 4.9).
- Why: A1593: the contract pull request comes before the producer when the payload lacks `rule_ids`. A1546, A1752 and A1754 say the event names the rule IDs.
- Risks, and how they are contained: an event recorded as 3.0 still verifies (only the payload's hash is in the hashed body); a payload that is not of the definition is omitted and counted by the view, never served in part. If an earlier minor is dropped, 4.10 is renumbered.
- Tests added (REQ-TRU-005, REQ-TRU-007, REQ-AUD-001, REQ-AUD-003, INV-09, AGENT-15): `tools/contracts/test_tru08_record_event_v410.py`, `record/reconstruct/payload_policy_test.go`, eleven fixtures in v4 and the same in v6.
- Regression cases added: none (no defect).
- Debt entries: none.
- Conflicts raised: none.

### Audit
| Item | What the base had | What this adds | What is missing |
|---|---|---|---|
| The contract names `rule_ids` (A1593) | the type since v1, no payload definition | the definition at 4.10 | nothing |
| v5 and v6 carry it (A1062, A1828) | 4.9 carried | 4.10 carried, the v5 hash unchanged | nothing |
| Reconstruction serves the rule IDs (A1754) | policy ID, version and reasons in the policy section | the whole payload in `payloads`, to the audit principal | the pack's `control_refs` beside them (PCK-06) |
| A producer writes the event | none on `main` | nothing: not in this change | the producer's own pull request must write the version of the table |

### Overlap
- noema#1607: this is stacked on it. noema#1570, noema#1568 and noema#1548 edit the same lists in `contracts/record-event-versions.json`, the three record-event schemas, `tools/contracts/drift.py`, the pins in `tools/contracts/`, `record/reconstruct/payload_allow.go`, its tests and the two goldens. A merge keeps both sides' entries, counts the types served again, and regenerates the types and the goldens.
- noema#1601 edits `record/reconstruct/project.go`, which this does not touch.

### Adversarial QA (AGENTS §12)
- Red: `'PolicyEvaluatedPayload' not found in` the definitions of `record-event.v4`, and `EventMinor("POLICY_EVALUATED") = "3.0", true; want "4.10"`.
- Hand mutants, fifteen, each caught: in v4, `minItems` or `uniqueItems` of `rule_ids` dropped, `rule_ids` optional, the object opened; v5's definition different; v6's absent; the table at 3.0 and at 4.1; the view bound to another definition; in the allow-list, `minItems` ignored, `minItems` of the rules absent, the rules optional, a reason code missing; the chain refusing 3.0; the chain reading one-digit minors only.
- Boundary: no rule, a rule twice, an ID that is text, a null, a version without its policy, an empty list of reasons, a reason that is text, every core reason at once, a member the contract does not name: refused or dropped as the tests say.
- Huge: a list has no limit in this contract (no precedent, AGENT-16). The view's bound on the number of payloads (`reconstruction.v4`, 1000) is unchanged. No large list was run.
- Concurrent, replayed, a crash at each step: not applicable, nothing here writes. Wrong tenant and wrong identity: unchanged; the view's own tests cover them, and the payload names no principal and no tenant.
- Try to break: a payload cannot carry the outcome, a second version or free text (closed object, one version string, coded reasons). A rule ID with a long run of digits is not served (the guard of A184). The schema cannot check that `policy_version` names the event's own `policy_id`: the writer builds one from the other.
- The probe with the producer's file: as it stands, `writer_versions_test.go` refuses it (`writes POLICY_EVALUATED as schema_version "3.0"; the table says [4.10]`); with the version named, it passes.

## Pre-work for the next agent
- Exact next step: the producer's branch merges this one and writes the table's version.
- Open questions (owner): one event for one policy version is the safer reading, not a ruling (Architect).
- Files to read first: `contracts/README.md` (minor 4.10), `tools/contracts/test_tru08_record_event_v410.py`.
- Do not touch: `V5_SHA256`; the 4.9 entries (noema#1607).

# Session 2026-12-24 · TRU-08 · G2 (US-08 and US-20 in one run; the decision with no matching rule)

## Audit (`done_when`)

| done_when item | Shown by |
|---|---|
| US-08, US-20, including an end-to-end test with two policy versions (A297) | `adapters/outcome_e2e/policy_superseded_redecided_test.go` `TestASupersededGrantIsVoidedAndTheNextDecisionUsesTheNewVersionAndKeepsTheAdmissionRule`: decided under 3.1, 3.2 published, the grant void POLICY_SUPERSEDED with nothing dispatched, decided again under 3.2, the new grant run once, the old one refused on a replay. The part between E4 and the spend: `policy_between_e4_and_spend_test.go` |
| The Record shows both versions per rule | the same test, and `policy_evaluated_test.go`: the admission rule stands at 3.1 and the decision rule at 3.2, each in the event of its own version |

## Session summary
- What changed: one test. No product code. It passed at its first correct run, because each part was already built, so there is no red; hand mutants stand in (4 of 4 caught): the admission rule read at the reading's time; every event naming the first version; two versions in one event; the newest version not read.
- The rules are the real engine's answer over the real publication table and the pack's own document (with one SYNTHETIC admission rule added). The facts are a stand-in. The publications are inserted at the stack's own time as the Trust login, because the store takes the database's clock.
- Conflicts raised: the ruling asks for an event with an empty rule list when no rule matched. `PolicyEvaluatedPayload` of minor 4.10 forbids it (`rule_ids` has `minItems` 1, a fixture and a test refuse `[]`, and the reconstruction omits such a payload). Nothing is written for such a decision today; its Decision Record holds the default deny. The contract has to be widened first (in the shared minor 4.14), then the writer.
- Not measured: latency (PERD §47). Not run: the benchmark cases of US-08 and US-20.

## Pre-work for the next agent
- Exact next step: when the contract admits an empty `rule_ids`, `decide.Basis` must carry the versions the policy step evaluated (`PolicyEvaluation.Versions`, kept today only for the Decision Input), and `appliedPolicies` starts from them, so that a version with no matching rule has its event.
- Files to read first: `trust/recorder/policy_evaluated.go`, `trust/intake/steps_t10_t12.go`, `record/reconstruct/payload_allow.go` (its `minItems`).

# Session 2026-12-24 · TRU-08 · a policy that was evaluated and matched no rule

## Audit
| Done when | main satisfied | This adds | Missing |
|---|---|---|---|
| The Record shows each policy version with its rules | No: the writer is noema#1658, merged in here | One `POLICY_EVALUATED` for each version the evaluation used; `rule_ids` is `[]` when no rule of it matched | Nothing in this slice |

The brief decides it: "If no rule matched, record an empty rule list". The section above that left it open is closed by this one.

## Session summary
- What changed: T11 gives the evaluated set every version it used (`BasisBuilder.RecordPolicy`, `PolicyVersions`), and the writer makes one event of each. The event is written at 4.14, the version of the contract table. `reason_codes` is left out when no rule matched.
- Why: an absent event did not say whether the policy was asked.
- Risks, and how they are contained: the basis digest does not cover the versions, as it does not cover a rule's reason; the writer reads them from the sealed evaluated set and never from the decision. What a decision rests on, its digest, its record and its grants do not change. T11 now fails closed on an answer that names a version with an empty part (INV-16).
- Tests added (REQ-TRU-005, REQ-TRU-007, REQ-AUD-001, INV-09, INV-16, INV-21): `trust/recorder/policy_no_rule_test.go` (real PostgreSQL), `trust/intake/policy_versions_recorded_test.go`.
- Tests changed: the version the tests of noema#1658 expect is 4.14, not 4.10, and their contract check admits an empty list, because the contract changed; `TestADecisionThatAppliedNoRule...` is named for what it shows, a decision made before the policy was asked. Its assertion is the same.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.
- Overlaps: stacked on `feat/G2-record-event-414`, with noema#1658 merged in.

## Adversarial QA
- Red: `075d5a24e`, seen failing locally, not in CI (nothing was pushed): `0 POLICY_EVALUATED events [], want 2` and `the evaluated set holds the versions [], want [{fin.pol 3.1} {fin.pol 3.2}]`.
- Hand mutants, 11 of 11 killed. The writer: `null` for an empty list, a version given another version's rules, an empty version skipped, the event at 4.10, an empty `reason_codes` written. The evaluated set: a version only a rule names left out, a repeat kept, the versions not ordered, the sealed copy without them. T11: the versions not handed over, a version with an empty part taken. The tests are `TestAPolicyThatWasEvaluatedAndMatchedNoRuleIsRecordedWithAnEmptyRuleList`, `TestADecisionOverTwoPolicyVersionsRecordsEachVersionWithItsOwnRules`, `TestEveryPolicyEvaluatedIsTheEventTheContractDefines`, `TestT11RecordsTheVersionsItUsedAlsoWhenNoRuleMatched` and `TestT11RefusesAnAnswerWhoseVersionIsNotNamed`.
- Boundary: no version (nothing written), one version named twice (once), a version only a rule names, two versions of which one matched. Replayed, concurrent, a crash at each append, rolled back, wrong tenant: the tests of noema#1658, which pass here.
- Try to break: a decision cannot claim a version, since it has no member for one; a change of the returned list changes nothing, it is a copy. Clock skew: the event takes no time of its own.
- Not measured: latency (PERD §47). A refusal by the default deny now does one append more.

## Pre-work for the next agent
- Exact next step: merge after the contract (4.14) and noema#1658.
- Open questions (owner): none.
- Files to read first: `trust/recorder/policy_evaluated.go`, `trust/decide/basis_builder.go`.
- Do not touch: the basis digest.
# Session 2026-12-25 01:40 WAT · TRU-08 · G2 (a version published while the core runs)

## Audit
| Done when | On `main` | Missing |
|---|---|---|
| US-08 and US-20 pass, with an end-to-end test over two policy versions (A297) | the spend refuses a superseded grant (migration 0015, `execution/ledger`); `adapters/outcome_e2e/policy_superseded_redecided_test.go` | the running core held the document of its own pack's version only, so after a publication every decision of the tenant failed with `ErrNoDocument` (found by the free rehearsal of BEN-POL-0002) |
| The Record shows both versions per rule | the Decision Record's policy versions; `trust/intakeadapters` | nothing here |

Overlap: `compose_trust_wiring.go` and `compose_trustinputs.go` are also touched by HO's and G2's open branches, in other lines; a trial merge into the combined copy is clean.

## Session summary
- What changed: an optional setting, `NOEMA_POLICY_PACK_FILES`, gives the core the pack files of other versions of a loaded pack's policy; each goes into the policy book of the pack whose policy it is. The bench policy-publisher overlay sets it to the one approved document. `benchmark/policies/README.md` says so.
- Why: US-08 says the policy changes during an investigation. Trust failed closed, which is safe, but nothing could be decided for the tenant again until a restart with another pack.
- Risks, and how they are contained: a file here publishes nothing. Trust evaluates a version only when the operator's path published it and the document's hash is the published one (A413, `ErrDrift`). A file that is missing, too large, relative, repeated, of no loaded policy or of another vocabulary stops the core.
- Tests added (REQ-TRU-004; INV-16, INV-26): four in `services/core/cmd/core/compose_policyversions_test.go`.
- Hand mutants, eight, each caught. One survived at first (the setting read but not used) and got its own case.
- Regression cases added: the same file. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: run BEN-POL-0002 and BEN-POL-0011 on a bench stack with the publisher overlay.
- Open questions (owner): none.
- Files to read first: `compose_policyversions.go`.
- Do not touch: `trust/intakeadapters/policies.go`, `inForce`.

# Session 2026-12-25 02:10 WAT · TRU-08 · G2 (the bench document must load)

- What changed: this branch now stacks on noema#1800. The rehearsal on the combined copy found that the core did not start with `bench-policy-publisher.yml`: the bench copy of version 3.2 named a capability the pack no longer registers. noema#1800 corrects the copy, and its own test (`benchmark/policies/test_policy_3_2.py`) holds the copy to the pack. A Go test that did the same was written here and taken out again: the lint rule `benchmark-branch` keeps every word of the benchmark out of the core, tests included.
- Red: `7ec17bb5b`, seen failing locally with the stale copy ("the policy document is not valid"). Green: the merge of noema#1800.
- Merge order: noema#1800 first, then this pull request, never the other way.

# Session 2026-12-27 02:00 WAT · TRU-08 (A2303: no rule matched is an event of its own)

## Session summary
- What changed (PR links): in the release noema#1830, on the contract of noema#1745. A policy version that was evaluated and of which no rule matched is recorded as `POLICY_NO_RULE_MATCHED` (record-event 4.14, `policy_id` and `policy_version`) in the place where the writer put a `POLICY_EVALUATED` with an empty `rule_ids`. `POLICY_EVALUATED` carries 4.10 again and always names a rule. This replaces what the sections above say about an empty rule list.
- Readers: the reconstruction shows the new event as one item of POLICY with the version and no rule list, and refuses a `POLICY_EVALUATED` whose list is empty, as it did before the list could be empty (`rule_ids.go`). The chain, the audit payloads and the export step came with the contract. A disclosure and an export carry nothing of the payload. The correlation checker, the completeness check and the database name no policy event, so they do not change and there is no migration.
- Why: A2303. Dropping a bound inside a minor breaks a reader that relies on it (AGENT-15).
- Risks, and how they are contained: a decision still has one event for each version, in the same place, in the same transaction; a failed append fails the decision (EC-E16).
- Tests added (REQ-TRU-005, REQ-AUD-001, REQ-AUD-003, INV-09, EC-E16): `TestAPolicyThatWasEvaluatedAndMatchedNoRuleIsRecordedAsNoRuleMatched`, `TestAFailedNoRuleMatchedAppendFailsTheWriteAndLeavesNothing`, `TestAnEvaluationNoRuleMatchedShowsTheVersionAndNoRuleList`; the disclosure and export tests gain the event.
- Red: `5986a4bf6`. `0 POLICY_EVALUATED events [], want 2` (the shared helper's text: no `POLICY_NO_RULE_MATCHED` was written), `schema_version "4.14" in the column ... want 4.10`, `an empty list: rule_ids [] was served`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none for this change.
- Open questions (owner): PERD §32.2 does not list the type yet (Architect).
- Files to read first: `services/core/trust/recorder/policy_evaluated.go`.
- Do not touch: `PolicyEvaluatedPayload`.
