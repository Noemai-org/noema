# REC-20 · record-event.v4 minor 4.5: reason and capability on a refused write (A1154, A1182, A1187, [REC], OD-P-191)

State: In review (PR below).

# Session 2026-12-11 14:00 WAT · REC-20

## Session summary
- What changed (PR link: see the pull request that carries this file): `record-event` minor 4.5 (REVALIDATION_FAILED gains the required `capability_id`; `GrantVoidedPayload` is new; EXPOSURE_RELEASED may carry GRANT_VOIDED); both Execution writers (`execution/ledger`, `execution/controller`); every connector non-dispatch reason maps to `CONNECTOR_TIER_INSUFFICIENT`.
- Why: A1154 (one reason on both refusal paths, no new error code, C2 owns the contract and both writers in one PR), A1182 (GRANT_VOIDED as its own release reason; 4.5 carries `capability_id`).
- Risks, and how they are contained: contract and Execution paths (Tier 1). The definition of REVALIDATION_FAILED in the merged 4.4 gains a required member; no conforming 4.4 payload was ever written (the old writer was a `knownDisagreements` entry), so no stored event is invalidated. The changed-fact reason at E7 is `EVIDENCE_STALE` (no ruling names the code): flagged for the Architect.
- Tests added (REQ-AUD-001, REQ-EXE-003, REQ-EXE-010, REQ-CAP-007; INV-14, INV-34; AGENT-15): `tools/contracts/test_rec20_record_event_v45.py`; `execution/ledger/refusal_reason_test.go`; three tests in `execution/controller/tier_gate_test.go`.
- Regression cases added: the same, committed red first (red commit `4baefb9b3`; local failure `undefined: controller.Refusal`, and 6 of 7 contract tests failing against main's contract).
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: noema#1489 merges this branch and restates its allow-list (`record/reconstruct/payload_allow.go`); noema#1488 adds the GRANT_VOIDED release reason to 0065 and Trust's release of a VOID grant, then merges this branch.
- Open questions (owner): the `errors.v4` code for a changed fact at E7 (Architect); OD-P-191.
- Files to read first: `contracts/README.md` (the 4.5 section), `execution/controller/tiergate.go`, `execution/ledger/complete.go`.
- Do not touch: the definitions of 4.0 to 4.4 other than the three named.

# Session 2026-12-11 16:30 WAT · REC-20 (A1192, A1193, A1202)

## Session summary
- What changed (PR: noema#1503): `capability_id` of `RevalidationFailedPayload` is optional in the schema (A1193(a)) and the ledger refuses a REVALIDATION_FAILED written without it (a test proves every 4.5 writer sets it); EVIDENCE_STALE confirmed (A1193(b)); new optional `changed_fact` (fact kind name only; pattern `^[a-z][a-z0-9_.]*$`, at most 64 characters, A1202), written by the controller from the first changed fact and by the ledger only when the pattern admits it; new optional `predicate_result` on `EffectFindingPayload` (a `$ref` to `enums.v3` `Verdict`, A1192, A1193(d)), written by Outcome's finding writer, read by the finding store's `Find`, so a replay returns the stored verdict (`ErrNoStoredVerdict` for a pre-4.5 finding). VERIFICATION_READ (finding) moves to 4.5 in the table. Main merged in (one conflict in `writer_versions_test.go`).
- Why: A1192, A1193, A1202; SR's follow-up 2 (the audit record no longer says which fact changed).
- Risks, and how they are contained: contract and Execution/Outcome paths (Tier 1). Optional members only; no 4.4 definition gains a required member. The pattern admits digits after the first letter (A1202's "refuse digits" is read as: a value that starts with a digit, an amount, an account fragment, upper case or a space is refused); flagged.
- Tests added (REQ-AUD-001, REQ-EXE-003, REQ-VER-008; INV-03, INV-04, INV-21; AGENT-13, AGENT-15): `tools/contracts/test_rec20_record_event_v45.py`, `execution/ledger/refusal_reason_test.go`, `execution/controller/tier_gate_test.go`, `outcome/effectfinding/writer_test.go`, `outcome/store/finding_test.go`.
- Regression cases added: red commit `9fd791d4d` (compile failures and 6 contract failures locally).
- Debt entries: none.
- Conflicts raised: none. Existing assertions edited: VERIFICATION_READ 4.2 to 4.5 (versions table, three Go tests, two Python tests); the invalid fixture `RevalidationFailedPayload__no_capability.json` is now a valid fixture.

## Pre-work for the next agent
- Exact next step: noema#1489 restates its allow-list (`payload_allow.go`, `reconstruction.v4.json`) for the optional `capability_id` and `changed_fact`, and adds a pre-4.5 fixture (done in a follow-up commit there).
- Open questions (owner): `changed_fact` is one name (the first of the revalidation's list); a later minor may need all of them (Architect).
- Files to read first: `contracts/README.md` (4.5), `execution/ledger/ledger.go`, `outcome/effectfinding/writer.go`.
- Do not touch: the 4.0 to 4.4 definitions other than those named.

# Session 2026-12-11 20:30 WAT · REC-20 (A1207 (3), (5))

## Session summary
- What changed (PR: noema#1503): `changed_fact` pattern is now `^[a-z][a-z_.]{0,63}$` (no digit) in `record-event.v4` and `v5`, the ledger's own check, the generated Pydantic models and the shape-refusal set; a new invalid fixture `changed_fact_acct_4521` and a ledger case refuse `acct_4521`, `case_version_2` and `a1`. The member names the first changed fact in the pack's declared `revalidation_reads` order: `PlanStep.RevalidationReads` (copied by the plan source from `planStepFacts.RevalidationReads`) and `firstFact(declared, changed)`; a fact the pack does not declare follows the declared ones in the revalidator's order.
- Why: A1207 (3) and (5).
- Risks, and how they are contained: `planStepFacts.RevalidationReads` has no production producer yet (the production reader is a later slice, A891), so until it fills it the order is the revalidator's, which is the earlier behaviour. Edited assertions: the pattern in `test_rec20_record_event_v45.py` and in the ledger's value test.
- Tests added (REQ-AUD-001, INV-11, AGENT-13): see the red commit `46c2ed8f9`.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the production `StepFacts` reader fills `RevalidationReads` from the descriptor's `revalidation_reads[].name` in declared order.
- Do not touch: `record-event.v4` members other than `changed_fact`.

## Session 2026-12-11 19:30 WAT (C2) · neutrality guard after the merge of main
- The `checks` job failed at `f7e78f5a1` (run 48853891272): after the merge of main the neutrality guard's own test found `writer_versions_test.go` holding 5 hits of `ledger` while main's exemption says 8 (stale), and its blocking ratchet would have found `refusal_reason_test.go` (new in this PR: its package clause, two comment/message words, two currency examples) above the baseline 0.
- Fix, no check skipped, no baseline raised: the exemption count is lowered 8 to 5 (the guard's own instruction, tightens); the REC-20 ledger tests moved into the package's existing `ledger_test.go` (same assertions; the comment and one message reworded; the example value "NGN 5000" is now "USD 5000", the pattern assertion unchanged), so no new file adds a package-clause hit.
- Local: `test_neutrality_guard.py` 36 OK; `neutrality_guard.py --base-baseline <main's>` exit 0; `./execution/ledger` ok; lint OK.
