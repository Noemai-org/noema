# Session 2027-01-02 · ING-22 (hold events)

## Session summary
- What changed: `record-event.v8` = v7 plus ACTION_HELD, HOLD_RELEASED, HOLD_REFUSED, HOLD_EXPIRED and their payloads; fixtures (red first); inventory row; regenerated models; `not_legacy` excuse for v7.
- Stack: cut from [noema#2124](https://github.com/Noemai-org/noema/pull/2124) (v7), with the branch of [noema#2071](https://github.com/Noemai-org/noema/pull/2071) (hold-reason.v1) merged in (A773). Founder answer of 2 Jan 2027: stack on #2124.
- Tests: `python3 tools/contracts/validate.py` (red: fixtures with no schema; then green), `tools/contracts` unit tests (1274 OK), lint, `make codegen-check`.

## Not built in this PR (next commits, same PR, in this order)
1. Writer admission of major 8 for the four types only (`record/chain/types.go`, `version.go`: `^8\.` minor, rules of v6 carried), red test first.
2. Signing label. Migration 0072 chooses the domain tag by schema_version (`^6\.` uses `noema/record-event/v6`, everything else v1). A v8 row would be checked under the v1 tag and fail. It needs a new forward-only migration (number taken at merge, A2237; EL reads, A685) and the same choice in `execution/signing.RecordEventTagFor`. The tag for major 8 is a decision for the Architect: distinct `noema/record-event/v8` (A1680's rule) is my default.
3. The hold writer (Record-first, EC-E16), the expiry at the configured maximum age (60 minutes approved; config field, no default in code), the reconstruction of hold state.

## Pre-work for the next agent
- Do not touch: pinned contracts; record-event v1 to v7.
