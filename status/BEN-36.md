# Status · BEN-36

State: suite and driver built; the soak has not run (no driver for governed writes).

# Session 2026-12-07 · BEN-36

## Session summary
- What changed: `benchmark/governed/soak.py` and its test: 3,000 seeded writes, the soak loop, the report.
- Why: BEN-36 (plan rev 3 §9; done when: soak report with n, method and bound). Not met: no run.
- Risks, and how they are contained: a write that is not driven or read is never a pass; no bound unless all completed with no failure.
- Tests added (REQ-TST-012; INV-31, INV-32): `test_soak.py`; 17 hand mutants killed. Red 0d1fd61.
- Regression cases added: none. Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: a driver (a model-free way to submit a governed write, a connector, and the trips input read from the Record and the target), then the dry run, then the release run on frozen code (A860).
- Open questions (owner): which model-free entry point submits a governed write (Architect)? How does the core evaluate `gwsyn` when A964 keeps it out of every tenant's pack set (Architect)? The full list of missing pieces is in noema#1367.
- Files to read first: `benchmark/governed/soak.py`, `trips.py`.
- Do not touch: the distribution of `writes` once a release seed is chosen.

# Session 2026-12-07 · BEN-36 (A1014, A1015)

## Session summary
- What changed (PR links): noema#1367: `benchmark/scripted_provider/` and `benchmark/governed/bench_tenant.*`.
- Why: A1014 (the soak uses the normal ingress with a scripted provider), A1015 (one synthetic tenant for `gwsyn`).
- Risks: neither has run in a stack. The database does not itself refuse `gwsyn` for another tenant.
- Tests added: REQ-TST-006, INV-21, A964, A1015.
- No soak has run.

## Pre-work for the next agent
- Exact next step: IL's compose service and provisioning; then the driver over the conversation routes.
- Open questions (owner): who writes the `gwsyn` pack manifest that `tenant_pack_set` hashes (Architect).
- Do not touch: `benchmark/provider_modes/` (closed at eight files).
