# Status · EXE-14 · fix: the xid cast of the effect slot (Core Engineer 2)

Updated 2026-12-07. All data is SYNTHETIC. State: red head `50602782` (noema#1398, tests only); green adds migration `0060_effect_slot_xid_cast.sql`, the ledger row and this file.

# Session 2026-12-07 WAT · EXE-14 (A1006)

## Session summary
- What changed (PR links): noema#1398. Migration 0060 replaces `effect_slot_reserve` and `effect_slot_release` with the same bodies but for the cast `pg_catalog.pg_current_xact_id()::pg_catalog.xid`. Tests: `platform/db/effect_slot_xid_test.go` (a structural red, a semantics test, the slot as the non-superuser migration login); `newSlotWorldOn` in `effect_slot_test.go` (test-only).
- Why: A1006. `pg_current_xact_id()::text::xid` raises 22003 once the transaction counter passes 2^32 - 1; every governed write would stop. A1006 said to fix it inside #1181, which is merged, so the fix is a new forward migration (CONFLICT block in the PR).
- Risks, and how they are contained: P0 path (execution, migrations). No behaviour change below 2^32. The migration patches the stored definitions and refuses to finish unless both end with the direct cast.
- Tests added (REQ-EXE-009, REQ-SEC-004, INV-31, INV-37): `TestEffectSlotFunctionsDoNotCastTheTransactionIdThroughText` (the red), `TestPostgresKeepsTheLowBitsOfATransactionIdOnTheDirectCastAndRefusesTheTextCast` (documents the server), `TestEffectSlotReservesAndReleasesAsTheNonSuperuserMigrationLogin` (C1's finding 1 on #1364).
- Regression cases added: `platform/db/effect_slot_xid_test.go`.
- Debt entries: none. Conflicts raised: A1006's premise (#1181 merged).

## Pre-work for the next agent
- Exact next step: after #1188 merges, unify `emitterMigrator` (REC-17) and C1's `nonSuperMigrated` into one helper (a refactor PR). If #1380 changes its release body again, 0060 still applies after 0059.
- Open questions (owner): whether to run a job that advances the counter past 2^32 (Architect; not done here).
- Files to read first: `services/core/migrations/0060_effect_slot_xid_cast.sql`, `services/core/platform/db/effect_slot_xid_test.go`.
- Do not touch: `0049_effect_slot.sql`.
