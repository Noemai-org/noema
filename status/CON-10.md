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
