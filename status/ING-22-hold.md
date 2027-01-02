# Session 2027-01-02 · ING-22 (hold events)

## Session summary
- What changed: `record-event.v8` = v7 plus ACTION_HELD, HOLD_RELEASED, HOLD_REFUSED, HOLD_EXPIRED and their payloads; fixtures (red first); inventory row; regenerated models; `not_legacy` excuse for v7.
- Stack: cut from [noema#2124](https://github.com/Noemai-org/noema/pull/2124) (v7), with the branch of [noema#2071](https://github.com/Noemai-org/noema/pull/2071) (hold-reason.v1) merged in (A773). Founder answer of 2 Jan 2027: stack on #2124.
- Tests: `python3 tools/contracts/validate.py` (red: fixtures with no schema; then green), `tools/contracts` unit tests (1274 OK), lint, `make codegen-check`.

## Not built in this PR (next commits, same PR, in this order)
1. DONE in this PR: writer admission of major 8 for the four types (`record/chain`), red first (`v8_test.go`).
2. DONE in this PR: the v8 label (migration 0241, number taken at merge, EL reads; `execution/signing`, `internal/recordsig`, `platform/sigverify`), red first (`signing_label_v8_db_test.go`, `record_label_v8_test.go`). Local note: `TestMigrateRefusesWhileAnExtensionEventTriggerIsEnabled` fails only on the local pgsodium stand-in (no event trigger), not on CI.
3. The hold writer (Record-first, EC-E16), the expiry at the configured maximum age (60 minutes approved; config field, no default in code), the reconstruction of hold state.

## Pre-work for the next agent
- Do not touch: pinned contracts; record-event v1 to v7.
