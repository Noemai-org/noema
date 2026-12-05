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
