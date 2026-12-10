# REC-18 · record-event.v4 minor 4.4: the payloads (A1114, [REC], OD-P-184)

State: In progress (written by a sub-agent of C2; unreviewed work until C2 verifies it and the pull request is read).

# Session 2026-12-10 18:38 WAT · REC-18

## Session summary
- What changed (PR link: none yet, C2 opens it; stacked on noema#1474): record-event.v4 minor 4.4 defines, as closed objects, the payload of nine events that had none (`EffectSlotAppliedPayload`, `EffectSlotUnknownPayload`, `EffectSlotReleasedPayload`, `ExposureReservedPayload`, `ExposureReleasedPayload`, `ExposureRecordedPayload`, `PostRemedyWatchOpenedPayload`, `PostRemedyWatchClosedPayload`, `IncidentOpenedPayload`) and, as open objects, the served subset of seven events whose writers already store a payload (`DispatchAttemptedServedPayload`, `GrantSpentServedPayload`, `ReceiptServedPayload`, `VerificationReadServedPayload`, `VerdictServedPayload`, `WatchCreatedServedPayload`, `RecoveryRequestedServedPayload`), with five helper definitions (`ExposureUnit`, `PostRemedyWatchId`, `IncidentId`, `FindingId`, `VerifierReason`) and `VerdictServedDocument`. record-event.v5 carries the same definitions byte for byte (A1062). Models and `shape_refusals.json` regenerated.
- Why: A1114 (the payload members of C2's table on noema#1461 go into record-event.v4 as minor 4.4, stacked on 4.3), A1110 (the reconstruction view serves only contract-defined members), A1113 (who writes each event).
- Risks, and how they are contained: contract path (Tier 1). Additive: no event type, enum value or envelope member changed, so every valid 4.3 event is a valid 4.4 event, and the payload is not in the hashed body. The five payload definitions of 4.1 to 4.3 are pinned by digest; the 4.0 pin is unchanged. The members are labelled [REC] until a decision record adopts them; a later change is a new minor. Three shapes are not fixed by any committed source and are flagged: the prefixes `prw_` and `inc_` (PERD 32.3 names none) and the shape of a finding id (the database holds 1 to 200 characters; the contract uses the generic `<prefix>_<ULID>` id).
- Tests added (REQ-AUD-001, REQ-AUD-004, REQ-AUD-008, REQ-TRU-014, REQ-EXE-009, REQ-VER-007; INV-14, INV-31, INV-32, INV-37; AGENT-15): `tools/contracts/test_rec18_record_event_v44.py` and 44 valid and 92 invalid fixtures `contracts/fixtures/{valid,invalid}/record-event.v4/<Def>__*.json`. The only edit of an existing test is `tools/contracts/test_con10_record_event_v41.py`: two lists of later definition names, no assertion changed.
- Regression cases added: the same, committed red first.
- Debt entries: none.
- Conflicts raised: none. Open points for C2: see the report (the id shapes above, `status` INCOMPLETE, `triggers` left out).

## Pre-work for the next agent
- Exact next step: the writers of the nine events (Trust: EXPOSURE_*; Outcome: POST_REMEDY_WATCH_* and INCIDENT_OPENED; Execution: EFFECT_SLOT_APPLIED and UNKNOWN; A1113) build against these definitions; the `post_remedy_watch` and `incident` migrations (A1115, `0064` or above) use the `prw_` and `inc_` shapes; the reconstruction view (A1110) builds each payload by allow-list from the served definitions, never from the stored JSON. The chain writer still writes v3 and must accept v4 (all minors) and v5.
- Open questions (owner): OD-P-184 (the members, the two id prefixes, the finding id shape; the Steward and the Architect); whether `triggers` of WATCH_CREATED and the verification id prefix should be served (Architect).
- Files to read first: `contracts/schemas/record-event.v4.json`, `contracts/README.md` (the 4.4 section), `tools/contracts/test_rec18_record_event_v44.py`.
- Do not touch: the definitions of 4.0 to 4.3; the signing tag.
