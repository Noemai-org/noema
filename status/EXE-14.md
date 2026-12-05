# Status · EXE-14 · the effect slot, slice 1: the table and its functions (Core Engineer 2)

Updated 2026-12-05. All data is SYNTHETIC. State: slice 1 red head pushed (the DB property and rule tests); green built (migration `0049_effect_slot.sql`, three functions, README note), pushed 20 minutes or more after the red.

# Session 2026-12-05 03:30 WAT · EXE-14

## Session summary
- What changed: tests first for `effect_slot` (`platform/db/effect_slot_test.go`): the unique key is exactly `(tenant_id, slot_key, slot_epoch)` (A851), holder rules, state graph, release only on a new ALLOW decision, tenant scoping, no direct write path, and a concurrent property test (24 originals, 8 writers each, plus 16 concurrent retries). PR link: in the PR body (`feat/EXE-14-effect-slot`).
- Why: plan v1.36 EXE-14 (REQ-EXE-009), A851, A859, A860; INV-31, INV-37, AGENT-08.
- Risks, and how they are contained: a P0 path (execution, migrations); SR reads the schema. No threshold or TTL is touched.
- Tests added (REQ-EXE-009, INV-31, INV-37, INV-12): `platform/db/effect_slot_test.go`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step (slice 2): wire `effect_slot_reserve` into the spend transaction (E8) once a grant carries the slot key (EXE-15, TRU-16); append `EFFECT_SLOT_RESERVED` and `EFFECT_SLOT_RELEASED` in the same transaction once `record-event.v4` exists (CON-10; needs the Steward's event-type table); map `taken` to `REMEDY_SLOT_TAKEN` (errors.v4, #1162); the crash-point matrix P3.
- Open questions (owner): whether the slot key is derived by Trust or by the connector binding (Architect); the grant FK on `last_grant_id` is deliberately absent (the spend transaction checks the grant).
- Files to read first: `services/core/migrations/0049_effect_slot.sql`, `platform/db/effect_slot_test.go`.
- Do not touch: `0001` to `0048`.

# Session 2026-12-05 13:10 WAT · EXE-14 (CON-11 alignment, A861)

## Session summary
- What changed: the slot key accepts exactly the characters `action-connector.v1` allows for `apply.slot_key` (`^[A-Za-z0-9_.:|-]{1,200}$`), so a slot can never hold a key its connector would refuse. Target-neutral; no connector, no vertical term. Migration 0049 is unmerged, so it is edited in place.
- Why: A861 (build the slot code against CON-11, target-neutral).
- Risks, and how they are contained: a key outside the set is now refused at reserve (23514); no caller exists yet (slice 2), so nothing is affected.
- Tests added (REQ, INV, US or EC IDs): TestEffectSlotKeyUsesTheConnectorContractCharacterSet (REQ-EXE-009, REQ-CAP-007, INV-37).
- Regression cases added: the same test.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: slice 2 (spend wiring) once EXE-15/TRU-16 carry the slot key on the grant and record-event.v4 lands; take the slot key from the grant, never build it from a connector or target name.
- Do not touch: the slot table's key (A851).

# Session 2026-12-05 15:20 WAT · EXE-14 (SR findings on noema#1181)

## Session summary
- What changed: a repeat release is refused and the evidence of the first never changes (guard trigger plus the function); the instant of the absence comes from a recorded find_effect answer (`effect_slot_absence`, `effect_slot_record_absence`), and `effect_slot_release` has no timestamp argument. Migration 0049 is unmerged, so it was edited in place.
- Why: SR findings on noema#1181, ordered under A863 to A877.
- Risks, and how they are contained: the database cannot call a connector, so the answer's `as_of` is still passed by Execution; slice 2 must take it unchanged from `FindEffectResponse` (the only caller). Bounds: not from the future, not before the slot's last transition, no read reference refused.
- Tests added (REQ-EXE-009, REQ-CAP-007, INV-37): `TestEffectSlotRepeatReleaseNeverOverwritesEvidence`, `TestEffectSlotReleaseTakesTheAbsenceFromTheRecordedFindEffectAnswer`, `TestEffectSlotAbsenceAnswerMustFollowTheLastDispatchAndNotBeInTheFuture`.
- Regression cases added: the three above. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: slice 2 (spend wiring) on EXE-15 (noema#1166) and TRU-16 (noema#1176), with the Record events `EFFECT_SLOT_*` from record-event.v4 (the CON-10 second slice).
- Do not touch: the slot key (A851).
