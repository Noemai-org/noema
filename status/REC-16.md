# REC-16 · Record events and reconstruction of remedies, packets and work orders

State: In progress (A1090; the owner of record is C1, A1090/A1101; the plan row names C2).

# Session 2026-12-10 14:20 WAT · REC-16

## Session summary
- What changed (PR link: noema#1474): record-event.v4 minor 4.3 defines `ConnectorQualifiedPayload` and `WorkOrderIssuedPayload` (in place; v5 carries the same two byte for byte, A1062); `record/reconstruct` shows the remedy (the five `EFFECT_SLOT_*` events), the approval packet (`APPROVAL_*`), the work order (`WORK_ORDER_ISSUED`) and the qualification (`CONNECTOR_QUALIFIED`) from the Record alone.
- Why: A1090 and REQ-AUD-008 ("Reconstruction shows every remedy, packet and work order"). The two event types were in the v4 enum since 4.0 but had no payload and no projection.
- Risks, and how they are contained: contract and Record path (Tier 1). Additive: no event type, enum value or envelope member changed, and the payload is not in the hashed body. The projection serves only listed keys, a digest as written and an epoch, a tier and a work order's tier C are checked, so a malformed Record is refused, never served. `TestTheProjectionTableUsesOnlyContractNames` now reads record-event.v4 (every v3 type is in it) because v3 has none of the governed-write types; the check is otherwise the same.
- Tests added (REQ-AUD-008, REQ-AUD-003, REQ-EXE-010; INV-34, INV-11): `tools/contracts/test_rec16_record_event_v43.py`, `record/reconstruct/project_governed_test.go`.
- Regression cases added: the same, committed red first (345760e7).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: a writer for each event (the qualification run writes CONNECTOR_QUALIFIED; Outcome's tier-C path writes WORK_ORDER_ISSUED; the packet events come with TRU-15 and EXE-15). C2's chain writer must accept record-event.v4 minor 4.3 and v5 (the verifier chooses the version rules from the signed `schema_version`, never from the column alone: SR's condition on C2's PR).
- Open questions (owner): the work order's own body is defined by no ruling (Architect); `DISCLOSURE_BUNDLE_EXPORTED` is defined nowhere (OD-P-180).
- Files to read first: `contracts/schemas/record-event.v4.json`, `services/core/record/reconstruct/project.go`.
- Do not touch: the payloads of 4.1 and 4.2; the signing tag.
