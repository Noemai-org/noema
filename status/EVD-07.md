# Session 2026-12-10 · EVD-07 (A5: SourceReader port)

## Session summary
- What changed: evidence reads through a generic `sourceread.SourceReader` port (`platform/sourceread`). The ledger, switch, destination, case-list and complaint-list topology is pack-declared (`adapters.Topology`, `adapters.ReadSources`); `portread` takes `Sources` and `ListSources` as data. `portread`, `layer/classify`, `candidates_api`, `epochport`, `readseal` and `standinsource` no longer import `adapters`. PR into `feat/STM-01-compose-evidence` (A1046).
- Why: A5 of #1169; shrink the PCK-07 baseline (report-only guard, #1185). REQ-CTX-001, REQ-EVD-001; INV-12, INV-14.
- Baseline delta (PCK-07 guard, report-only): 21 → 14 findings (forbidden_import 15 → 8; pack_id_literal 5, classification_set 1 unchanged).
- Risks: `Provenance`/`Scope` raw-code prefix changed from `FIN:` to `SOURCE:` (no test asserts it). NextEpoch strictness preserved. "No case port"/"no records port" refusals became "no source reader" (a nil port is `ErrUnknownTarget` from `ReadSources`).
- Tests added: `platform/sourceread`, `adapters/sources_test.go`. Existing portread, epochport, candidates_api, readhostility, standinsource tests rewired; no assertion weakened.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: remaining forbidden imports are connector builders (`evidence/caseread` ×2, `evidence/standinsource`, `execution/casesource`) and `execution/bridge` ×4; they need a guard-config decision in #1185 or a separate task.
- Do not touch: the 5 `pack_id_literal` and the `classification_set` finding (not EVD-07).
