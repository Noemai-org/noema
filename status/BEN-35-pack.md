# Status · BEN-35, the A964 pack

# Session 2026-12-07 · BEN-35

## Session summary
- What changed: `packs/benchmark/gwsyn_v1.json`, three input schemas, `packs/tests/test_gwsyn_pack.py`, stacked on #1170 (pack.v2, capability-descriptor.v3).
- Why: A964. Generator 1.5.0 names these capabilities.
- Risks, and how they are contained: the pack declares writes; no connector, binding, manifest or deployment names it (tested). Numbers are synthetic placeholders, copied from the acct pack.
- Tests added (REQ-CAP-006; BD-08, INV-05, INV-14): 12 in `test_gwsyn_pack.py`; 14 hand mutants killed. Red d59e4059.
- Regression cases added: none. Debt: none. Conflicts: none.
- Found: `packs/acct_v1.json` on #1170 fails `packcheck validate` (ranked_candidates with no understanding.ranking or matcher_ref). Not fixed here (EL's branch).

## Pre-work for the next agent
- Exact next step: when a connector for the reference target exists, add adapter bindings in a new pack version.
- Open questions (owner): none.
- Files to read first: `packs/benchmark/README.md`.
- Do not touch: tenant packs.

# Session 2026-12-10 · BEN-35, A1096

## Session summary
- What changed (noema#1353): `packs/benchmark/gwsyn/` (manifest, evidence mapping, reconciliation rules, all SYNTHETIC), the manifest schema and `tools/packcheck` accept the second id `gwsyn.manifest` (closed list).
- Why: A1096: gwsyn declares a complete pack; there is no optional manifest.
- Risks, and how they are contained: the only files outside `packs/benchmark/` that name gwsyn are the schema and the checker (tested). No new number: certainty tiers copied, rule set version 1 declares no window.
- Tests added (A1096, A964, REQ-RES-001, REQ-OPS-003, INV-14, INV-19, INV-21): `packs/tests/test_gwsyn_manifest.py`; 14 hand mutants killed. Red 6a902026d.
- Regression cases added: none. Debt: none. Conflicts: none.
- Not verified: no core composed with this pack directory; hold and record states have no classification (INSUFFICIENT_EVIDENCE).

## Pre-work for the next agent
- Exact next step: a connector for the reference target (adapter bindings, `target_versions`), then the bench tenant's pack set (TRU-19).
- Open questions (owner): Architect: are the mapping and rule rows approved (A208), and what should hold and record states classify as?
- Files to read first: `packs/benchmark/README.md`.
- Do not touch: tenant packs.

# Session 2026-12-10 · BEN-35, A1109

## Session summary
- What changed (noema#1353): the widening of `manifest.v1` and of `tools/packcheck` is reverted byte for byte; `gwsyn/manifest.v1.json` is removed. The evidence mapping and reconciliation rules stay. `gwsyn` is bound as #1170 binds `acct`: a pack file, no manifest.
- Why: A1109 (the widening conflicts with A1096).
- Risks, and how they are contained: no file outside `packs/benchmark/` names gwsyn (tested). Without a manifest nothing pins the SHA-256 of the three files.
- Tests: `packs/tests/test_gwsyn_evidence.py` replaces `test_gwsyn_manifest.py`; the checker and manifest tests went with the manifest. Red first, run locally: 21 tests, 3 failures.
- Regression cases added: none. Debt: none.
- Gap raised to the Steward as an [OPEN] text on noema#1353: `packload` reads a mapping and rules only through a manifest, and `manifest.v1` takes only `fin.manifest`.

## Pre-work for the next agent
- Exact next step: wait for the Steward's [OPEN] entry; do not edit the manifest schema (A1109).
- Open questions (owner): the gap above (Steward).
- Files to read first: `packs/benchmark/README.md`.
- Do not touch: `packs/schemas/manifest.v1.json`, tenant packs.

# Session 2026-12-10 · BEN-35, A1141 and A1142

## Session summary
- What changed (noema#1353; any agent may push to a branch its task needs): `packs/benchmark/gwsyn/manifest.v1.json` pins the pack file, mapping and rules; rules G6 (hold `ACTIVE`) and G7 (record `channel_updated` `YES`) read SUCCESS_CONFIRMED.
- Why: A1141 (each pack's mappings and rules in its own directory, loaded by the TRU-19 loader), A1142 (hold and record cases resolve from the read source of noema#1482 at f002a79df).
- Risks, and how they are contained: no hold seen, `RELEASED`, record `NO` and an unavailable source stay INSUFFICIENT_EVIDENCE (A1111, tested). No new number. `manifest.v1` and `tools/packcheck` unchanged (A1109).
- Tests: red first, run locally: 29 tests, 5 failures, 2 errors. A temporary Go test (not committed) loaded the manifest with `platform/packload` and gave the same classifications through `trust/reconcile`.
- Regression cases added: none. Debt: none.
- The [OPEN] text of 10 Dec on noema#1353 is withdrawn: A1141 answers it.

## Pre-work for the next agent
- Exact next step: when noema#1165 merges, load `gwsyn@1` from `<NOEMA_PACK_SET_ROOT>/gwsyn@1` (a copy or mount of `packs/benchmark/`).
- Open questions (owner): C1: `NOEMA_PACK_MANIFEST` is one relative path for every pack of the set (the bench stack has `fintech/manifest.v1.json`; this pack's is `gwsyn/manifest.v1.json`). Architect (A208): rows G6 and G7.
- Found: `test_no_deployment_service_manifest_or_tenant_pack_names_it` will fail once noema#1482 (`services/core/adapters/gwsyn/`) and this branch are both on main.
- Files to read first: `packs/benchmark/README.md`.
- Do not touch: `packs/schemas/manifest.v1.json`, tenant packs.
