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
