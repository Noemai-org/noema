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
