# Status · CON-10 · contracts, part 1 (Core Engineer 2)

Updated 2026-12-06. All data is SYNTHETIC. State: first slice in progress (errors.v4, capability-descriptor.v3, integration-contract.v2); red head pushed, green follows.

# Session 2026-12-04 23:00 WAT · CON-10

## Session summary
- What changed: three new contract versions beside the old ones (not edited), their fixtures and `tools/contracts/test_con10_part1.py`. PR link: added to the PR body when it opens (`feat/CON-10-contracts-part1`).
- Why: plan v1.35 task CON-10 (C2, due Tue 8 Dec); PERD v1.32 REQ-CAP-006, REQ-CAP-007; A849 allows additive contract versions before G1; A858 (nothing here un-prohibits a capability).
- Risks, and how they are contained: the field names of `governed_write` are my smallest default (AGENT-02), because PERD v1.32 lists the five things and names no fields; both Founders confirm by approving the contract change.
- Tests added (REQ-CAP-006, REQ-CAP-007, INV-38): `tools/contracts/test_con10_part1.py`; fixtures under `contracts/fixtures/{valid,invalid}/{errors.v4,capability-descriptor.v3,integration-contract.v2}`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: `enums.v2` and `record-event.v4` need the docs state registry and `perd-32-2-event-types.md` to carry the new values first, then a vendored re-point (REQ-OPS-005) and `tools/contracts/drift.py` extended to the new versions. `pack.v2`, `money.v2`, `intent-slot.v3`, `decision-record.v3` and `fault-plan.v3` need an [OPEN] entry with a proposed default (AGENT-02), because no committed text gives their fields.
- Open questions (owner): the field names of `governed_write` and the `WRITE` credential (Architect, Founders); whether AMBIGUOUS_SUBJECT replaces or sits beside AMBIGUOUS_COUNTERPARTY (Architect; this slice adds, never removes).
- Files to read first: `tools/contracts/test_con10_part1.py`, `tools/contracts/drift.py`, PERD v1.32 sections 25.1, 32.2, 39.5.
- Do not touch: `errors.v3`, `capability-descriptor.v2`, `integration-contract.v1` (bytes pinned).


# Session 2026-12-05 15:30 WAT · CON-10 (second slice)

## Session summary
- What changed (PR links): added to the PR body when it opens (`feat/CON-10-governed-writes-lists`, stacked on noema#1162): `enums.v2`, `record-event.v4`, the drift guard for both, `capability-descriptor.v3` completed (A869), the vendored registry and event-type copies re-pointed to docs bea8eed.
- Why: A863 to A880 (A869, A870, A871, A879); the registry now holds the values.
- Risks, and how they are contained: the PERD README still names v1.23 as current, so the PERD extract lacks the sixteen events; the guard reads them from the registry (A870 names it). `adapter_binding` value shapes are my default (AGENT-02).
- Tests added (REQ-EXE-009, REQ-VER-007, REQ-CAP-007, INV-31, INV-32, INV-34, INV-37, INV-38): `tools/contracts/test_con10_governed_lists.py`; fixtures under `contracts/fixtures/{valid,invalid}/{enums.v2,record-event.v4}` and the new descriptor cases.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: the PERD README's "Current" row names v1.23 while v1.34 exists (reported to the Steward).

## Pre-work for the next agent
- Exact next step: `benchmark-case.v3` and the judge's gate list (five names, each needs a trip rule and a mutation), then `money.v2`, `intent-slot.v3`, `decision-record.v3`, `fault-plan.v3` (thirteen kinds, annex section 7), and part 2 (OD-P-162 to OD-P-168).
- Files to read first: `tools/contracts/drift.py`, `docs/engineering/state-registry.md` section 11, OD-P-162 to OD-P-168.
- Do not touch: `enums.v1`, `record-event.v3`, `reconstruction.v3` (bytes pinned).


# Session 2026-12-05 21:00 WAT · CON-10 (third slice: A889, A909)

## Session summary
- What changed (PR links): noema#1203. `enums.v2` gains `ActorKind` and `Assurance` with the descriptions noema#1163 wrote; the drift guard compares both with the registry's two delegation rows; new `common.v2.json` (`DelegationId`, `SlotKey`); new `decision-record.v3.json` (decision-record.v2 plus the nine optional members A905 names, signed under `noema/decision-record/v3`); fixtures, INVENTORY rows and migration note, regenerated models.
- Why: A889 (C1's noema#1163 stacks on this change), A905, A909 (the field list is complete; any other member needs an [OPEN] entry first).
- Risks, and how they are contained: nothing writes v3 yet; the old bytes (`common.v1`, `decision-record.v2`) are pinned by SHA-256; every member is optional and typed by an existing or new named list, so a v2 record stays valid once its version says 3.
- Tests added (REQ-TRU-001, REQ-API-001, AGENT-15, OD-P-151): `tools/contracts/test_con10_part2a.py`; `test_con10_governed_lists.py` expects the six lists.
- Regression cases added: the nine invalid `decision-record.v3`, four invalid `common.v2` and three invalid `enums.v2` fixtures. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: C1 rebases noema#1163 onto this change (decision-grant.v2, confirmation-event.v2, intent-object.v4 use `ActorKind`, `Assurance`, `DelegationId`); Trust moves to decision-record.v3 when it needs a member.
- Open questions (owner): none.
- Files to read first: `contracts/schemas/decision-record.v3.json`, `tools/contracts/test_con10_part2a.py`.
- Do not touch: `common.v1`, `decision-record.v2` (bytes pinned).

## Points for the Architect (added 2026-12-05 after Codex's two P2s on noema#1203)
- `capability-descriptor.v3`: `revalidation_reads` names capped at 200 characters; `adapter_binding` at 32 entries with lowercase keys. Smallest defaults (AGENT-02); no ruling covers them; changed only on a ruling.

# Session 2026-12-07 14:00 WAT · CON-10 (record-event.v4 minor 4.1, A983)

## Session summary
- What changed (PR links): `record-event.v4.json` gains the payload definitions of `EFFECT_SLOT_RESERVED` and `EFFECT_SLOT_DISPATCHED` (`slot_key`, `slot_epoch`, `grant_id`, `capability_id`), in place as minor 4.1; models regenerated; the PR link is in the PR body.
- Why: ruling A983 (Architect, 7 Dec 2026; committed in `docs`, `DEC-2026-12-07-architect-rulings-a978-a999.md`). EXE-14 slice 2 (noema#1364) could not write the slot events: the contract had no payload for them.
- Risks, and how they are contained: additive, no consumer; the 4.0 content is pinned by a canonical digest; the chain writer is not moved (after G1, owner V).
- Tests added (REQ-EXE-009, REQ-AUD-001, INV-31, AGENT-15): `tools/contracts/test_con10_record_event_v41.py`; fixtures under `contracts/fixtures/{valid,invalid}/record-event.v4`.
- Regression cases added: 22 invalid payload fixtures with their keyword. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- **EXE-14's "Record events asserted" stays open until the chain writer moves to v4 after G1 (A983, owner V).** The slot events are not appended by any code yet.
- Exact next step: V moves the chain writer to v4 after G1 and appends the two events with these payloads; noema#1364 then asserts them.
- Open questions (owner): none. The other fourteen v4 event types still have no payload contract (Architect).
- Files to read first: `contracts/schemas/record-event.v4.json` (`$defs`), `tools/contracts/test_con10_record_event_v41.py`.
- Do not touch: `record-event.v1` to `v3` (bytes pinned or unchanged).


# Session 2026-12-06 06:10 WAT · CON-10 (A942: the v3 signing code)

## Session summary
- What changed (PR links): noema#1324. `trust/grants/record_v3.go` adds the label `noema/decision-record/v3`, `SignRecordV3`, `VerifyRecordV3` and `VerifyRecordV3At`; `tools/decision_record_vector.py` also writes `contracts/fixtures/decision_record_v3_signing_vector.json`; `docs/decision-record-v3-signing.md`. v2 code, label, tests and vector are not touched.
- Why: A942 (a new PR on main). The contract and the INVENTORY row already named the v3 label (A889), but no code signed or verified it and no test crossed the versions.
- Risks, and how they are contained: nothing calls the new functions yet, so no live signature changes; the v2 vector bytes are unchanged (`--check` passes for both).
- Tests added (REQ-TRU-001, REQ-SEC-005, AGENT-15): `record_v3_test.go` (sign and verify, every member bound, cross-version in both directions for v1, v2 and v3 labels, major refusal, bound fields and window, the independent vector) and `tools/contracts/test_decision_record_v3_signing.py`. Three mutants (v2 label, any major, no key_id) are each caught.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.
- A correction to my own red test, disclosed: two enum values in `TestEveryV3MemberIsCoveredByTheSignature` were not in `enums.v2` (the red head did not compile, so the test never ran); they are now `EFFECT_CONFIRMED` and `IRREVOCABLE`. No assertion was weakened.

## Pre-work for the next agent
- Exact next step: Trust moves to `decision-record.v3` and calls `SignRecordV3` when it needs a member (C1's task); the Record writer and verifiers follow.
- Open questions (owner): none. The task card for this slice is `status/CON-10.md` (no card names the signing code); flagged for the Steward.
- Files to read first: `services/core/trust/grants/record_v3.go`, `docs/decision-record-v3-signing.md`.
- Do not touch: `trust/grants/record.go`, `decision_record_signing_vector.json` (v2 bytes).

# Session 2026-12-06 04:00 WAT · CON-10 (fourth slice: A921, A929)

## Session summary
- What changed (PR links): noema#1290. `decision-record.v3` gains the optional tenth member `evidence_finding_ref`; fixtures, INVENTORY row and migration note, regenerated models.
- Why: A921 (a release requires the decision's `evidence_finding_ref` to equal the stored finding ID; noema#1181 uses it). A929: `ABSENCE_NOT_PROVEN` is not added to `enums.v2` because noema#1226 (RCV-05 slice 1) puts no contract change; it is an internal constant until a slice crosses a contract.
- Risks, and how they are contained: additive and optional on a v3 with no producer; the member's type (the slot-key set, 1 to 200) is my default, named as a point for the Architect.
- Tests added (REQ-TRU-001, REQ-EXE-009, INV-37, AGENT-15): `tools/contracts/test_con10_part2a.py` (ten members, the new member's bounds, the old fixtures stay valid).
- Regression cases added: `invalid/decision-record.v3/evidence_finding_ref_with_space.json`. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: noema#1181 reads the member in its release rule; if RCV-05 later puts `ABSENCE_NOT_PROVEN` in a contract, add it to `enums.v2` (coordinate with V).
- Open questions (owner): the member's type (Architect).
- Files to read first: `contracts/schemas/decision-record.v3.json`.
- Do not touch: `common.v1`, `decision-record.v2` (bytes pinned).

# Session 2026-12-24 14:30 WAT · CON-10 (record-event minor 4.14: A1956, A1957, A1960, TRU-15, CAP-01)

## Audit (AGENTS 3a) and overlaps (3b)

| Item | On the base | Added here |
|---|---|---|
| The payload of PLAN_CREATED, with the edges that admitted the steps (A1956) | the event type only | `PlanCreatedPayload` in v4, v5, v6 |
| A signed approval on CONFIRMATION_RECEIVED (TRU-15) | written at 3.0 with no definition | `ConfirmationReceivedPayload`, `ConfirmationApproval`, `ApprovalSignature` |
| The structured answer on EXPLANATION_RENDERED (A1957) | written at 3.0 with no definition | `ExplanationRenderedPayload`, `ShownText` |
| A security kind for a refused tripwire document (A1960) | none | `TRIPWIRE_RULES_REFUSED` |
| A void reason for an open circuit (CAP-01) | the void says `WRITES_DISABLED` | `CIRCUIT_OPEN` |

Overlaps: the base is `feat/TRU-06-sla-payload-v2` (4.12), which edits the same schemas, table and README; this branch is stacked on it. Minor 4.13 belongs to another branch and is not here. `feat/SEC-20-ed25519-grants` (noema#1625) was read for the signature envelope and is not edited.

## Session summary
- What changed (PR links): none open yet. `contracts/README.md`, "record-event.v4, minor 4.14", has the shapes, the versions, the bytes an approval signs and the migration note.
- Why: five producers wait for a contract; none is changed here.
- Risks, and how they are contained: every payload that is written today at 3.0 stays valid and is served (`test_what_the_writers_store_today_is_of_the_definitions`, `TestAnExplanationIsServedWithTheTextTheWriterStoresToday`); the chain refuses the two new values on an event of "3.0"; no database constraint names a void reason or a security kind, so there is no migration.
- Tests added (REQ-PLN-001, REQ-TRU-011, REQ-EXP-003, REQ-CAP-003, REQ-AUD-001, REQ-AUD-003, REQ-SEC-003, AGENT-15): `tools/contracts/test_g2_record_event_v414.py`, `record/chain/minor_414_test.go`, `record/reconstruct/payload_414_test.go`, `payload_text_test.go`, one codegen test.
- Tests changed, none weakened: the pins of GRANT_VOIDED move from 4.7 to 4.14 (the ledger writes the table's version); the 4.0 digest strips the two appended values by name; the served-payload counts go from 27 to 30; two goldens are regenerated because the story in them has three more events.
- Red: `ce35e248f`. `KeyError: 'PlanCreatedPayload'` (no schema defines it), `EventMinor("CONFIRMATION_RECEIVED") = "3.0", true; want "4.14"`, `undefined: SecurityKindsV4`, and codegen's "does not name a generated type".
- Regression cases added: none (no defect). Debt entries: none.
- Conflicts raised: none. For the reader: PERD 27.1 names nine void reasons and this is a tenth; `plan.v1` types a step's `node_id` as a pack id while a graph names its nodes with a slot name, and the payload follows the graph, which is what the planner writes.

## QA
- Hand mutants, each killed: the void reason not checked against the version, v4 with the v3 kinds, v3 with the v4 reasons (`TestTheNewKindAndReasonNeedVersion4`); no comma rule for an answer (`TestTheDigitRuleGivesTheVerdictOfEverySharedVector`); an answer checked by the claim's rule (`TestTheAllowListEqualsTheContractDefinitionsOfEveryEventType`); a list bound dropped (`TestAnAnswerOutsideItsContractIsNeverServedInPart`); lengths in bytes (`TestAnExplanationIsServedWithTheTextTheWriterStoresToday`); the signature or the key id not matched (`TestAConfirmationIsServedWithItsSignedApprovalWhole`); no masking mark (`TestEachTextRuleAdmitsOnlyItsOwnForm`); a repeated edge, a dropped `also_written_as`, a drift list without the reason (`test_g2_record_event_v414.py`); the reference not followed (`test_codegen.py`).
- Boundary and fault cases: an empty edge list, a root, a step with two edges, 300 and 301 characters, two-byte characters, nine items in a list of eight, a shared key, a digits-only signature, a short signature, another identity's key.
- Try to break: a signature by the shared (HMAC) key or by Execution's key is no approval; a digits-only signature is refused by the Record's guard and is not served; an unsigned approval is not of the contract, so it cannot be shown as signed.

## Pre-work for the next agent
- Exact next step: the writers. Trust appends PLAN_CREATED in the decision's transaction (PLN-03) and signs the approval (TRU-15, which needs a kind for the label in `sigverify`); the explainer stores `answer`; Execution writes `CIRCUIT_OPEN` (CAP-01) and `TRIPWIRE_RULES_REFUSED` with `SchemaVersion` "4.14" (EXE-13).
- Open questions (owner): the label `noema/confirmation-approval/v1` is a new one (SR).
- Files to read first: the README section above.
- Do not touch: `plan.v1` and its hash; `record-event.v3.json`.

# Session 2026-12-24 17:00 WAT · CON-10 (minor 4.14, an empty rule list: TRU-08)

## Audit

| Item | On the branch before | Added here |
|---|---|---|
| TRU-08, "If no rule matched, record an empty rule list" | `PolicyEvaluatedPayload.rule_ids` asked for at least one rule (minor 4.10, A1593) | `rule_ids` may be empty in v4, v5 and v6; POLICY_EVALUATED is written at 4.14 and stays readable as 4.10 |

## Session summary
- What changed (PR links): none open yet; same branch as the section above. `contracts/README.md`, minor 4.14, "An empty rule list".
- Why: an empty list says "evaluated, no rule matched"; an absent event does not say it.
- Risks, and how they are contained: a payload valid at 4.10 stays valid; the member stays required; a repeated, null or text rule stays refused; `reason_codes` keeps its bound.
- Tests added (REQ-TRU-005, REQ-AUD-001, REQ-AUD-003, INV-09, AGENT-15): `test_no_rule_matched_is_an_empty_list`, `test_each_description_says_what_an_empty_list_means`, `test_a_relaxed_member_differs_by_a_dropped_lower_bound_only`, `TestAnEvaluationThatMatchedNoRuleIsServedWithItsEmptyList`; the fixtures `PolicyEvaluatedPayload__no_rule_matched.json` (valid) and `__null_rule_ids.json` (invalid).
- Tests changed: the assertions that an empty `rule_ids` is refused now assert that it is admitted, because the requirement changed; the fixture `empty_rule_ids` moved from invalid to valid. The pin of v5's bytes keeps its hash; its list gains the kind `relaxed` and is undone newest first.
- Red: `8d345bca8` ("'[] should be non-empty'" in v4, v5 and v6; `EventMinor("POLICY_EVALUATED") = "4.10"`; the view omits the payload).
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.
- Golden: `governed_body.v4.json` is regenerated; one `schema_version` (4.10 to 4.14) and the hashes that follow from it differ, and nothing else.

## QA
- Hand mutants, each killed: in v4, v5 and v6 the bound put back, a repeated rule, the member not required; the bound of `reason_codes` dropped in v5; the table and `drift.py` left at 4.10; 3.0 in place of 4.10 in `also_written_as`; the strip's `relaxed` kind without the compare of the present form, with any key dropped, with nothing dropped, and with the minors undone oldest first.
- Boundary and fault cases: an empty list, null, an object, text, a null rule, a rule twice, no member at all, an empty list with no reason, and an event of 3.0, 4.10 and 4.14.
- Try to break: a writer that leaves the member out to say "no rule matched" is refused, and the view omits that payload and counts it; an empty list is served as `[]`, not dropped.

## Pre-work for the next agent
- Exact next step: Trust's writer of POLICY_EVALUATED (TRU-08) records the evaluated version with `"rule_ids": []` when no rule matched, no `reason_codes`, at the version the table gives.
- Open questions (owner): none.
- Files to read first: `contracts/README.md`, minors 4.10 and 4.14.
- Do not touch: the bound on `reason_codes`.

# Session 2026-12-25 09:30 WAT · CON-10 · G2 (minor 4.15, A2156 and A2157)

## Session summary
- What changed: minor 4.15 of `record-event.v4`, carried by v5 and v6, adds three payload forms: `TrustRefusedNoIntentPayload`, `TrustRefusedSummaryPayload` and `ExplanationNoClaimPayload`. No event type is added, and events of 4.11 and 4.14 stay valid.
- Why: a refusal with no intent has no decision to name (A2156); a refusal text with no evidence and no slot has no claim (A2157).
- `counted_from` and `counted_to` are the start and the end of the period the refusals were counted in. The first text said the time of the first and the last refusal, which the core does not keep. Only descriptions and their pin changed.
- Tests added: `tools/contracts/test_g2_record_event_v415.py`, with valid and invalid fixtures. Conflicts raised: none.
- Not done: the writer of `ExplanationNoClaimPayload` (A2157) is another branch's work. The writers of the other two are in `status/TRU-14.md`.

## Pre-work for the next agent
- Exact next step: the A2157 writer names schema version 4.15 itself; the table answers 4.14 for `EXPLANATION_RENDERED`.
- Open questions (owner): `explanation/recorder` stores `template_id` in an advice claim, and the closed claim definition of `ExplanationRenderedPayload` does not list it (explanation's owner).
- Files to read first: `contracts/README.md`, minor 4.15.
- Do not touch: the three forms' members once 4.15 is merged.
