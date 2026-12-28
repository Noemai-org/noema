# Status · EXE-14 · fix: a release is refused by any confirmation of the epoch (Core Engineer 2)

Updated 2026-12-08. All data is SYNTHETIC. State: red head `f369e572` (noema#1434, tests only; CI read at 13:47 UTC: the two reds fail); green adds migration `0062_effect_slot_release_any_confirmation.sql`, the ledger row and this file.

# Session 2026-12-08 WAT · EXE-14 (A1026)

## Session summary
- What changed (PR links): noema#1434. Migration 0062 patches the stored definition of `effect_slot_release` (drops `AND c.as_of <= v_find.as_of`, so any `EFFECT_CONFIRMED` finding of the slot's epoch refuses the release) and adds the composite foreign key `(tenant_id, settle_finding_id)` to `effect_slot_finding (tenant_id, finding_id)`.
- Why: SR's P1 on #1380, confirmed by A1026. #1380 merged with the P1 still in it (`e8904e94`), so the fix is a new PR and a forward migration. 0061 is taken on main (TRU-17), so this is 0062.
- Risks, and how they are contained: P0 path (execution, migrations). The release is stricter, never looser. No non-test code calls the three functions yet (SR), so no running path changes. The migration refuses to finish if the condition is still there. TRUNCATE of the finding table now fails with 0A000 before its trigger; it stays refused.
- Tests added (REQ-EXE-009, REQ-SEC-004, INV-31, INV-37): `TestEffectSlotAConfirmationReadAfterTheAbsenceRefusesTheRelease` and `TestEffectSlotTheSettlingFindingIsAStoredFindingOfTheSameTenant` (the reds); `TestEffectSlotAConfirmationOfAnotherSlotDoesNotRefuseTheRelease` and `TestEffectSlotTheFindingTableStaysAppendOnlyWithTheKey` (guards that pass either way).
- Regression cases added: `platform/db/effect_slot_release_confirmed_test.go`.
- Debt entries: none. Conflicts raised: none. Points for the Architect: the ledger said 0061 was next free but main already held it; the key does not bind the finding to the slot's key and epoch (a new unique constraint would be needed).

## Pre-work for the next agent
- Exact next step: the full release-flow ledger test is owed before GW1 (A1027). A release must not be wired before this merges.
- Open questions (owner): whether the key should bind the finding to the slot (Architect).
- Files to read first: `services/core/migrations/0062_effect_slot_release_any_confirmation.sql`, `services/core/platform/db/effect_slot_release_confirmed_test.go`.
- Do not touch: `0049_effect_slot.sql`, `0059_effect_slot_findings_move_unknown.sql`, `0060_effect_slot_xid_cast.sql`.
