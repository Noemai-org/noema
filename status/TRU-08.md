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
