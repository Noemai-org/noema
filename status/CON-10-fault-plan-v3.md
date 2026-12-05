# Status · CON-10 · fault-plan.v3 (Core Engineer 2)

Updated 2026-12-05. All data is SYNTHETIC. State: draft against OD-P-165 [OPEN]; red head pushed, green follows.

# Session 2026-12-05 15:50 WAT · CON-10 (fault-plan.v3)

## Session summary
- What changed (PR links): added to the PR body. New `contracts/schemas/fault-plan.v3.json` beside v2 (v2 untouched, pinned by SHA-256), 3 valid and 8 invalid fixtures with `expectations.json`, INVENTORY row and migration note, `tools/contracts/test_fault_plan_v3.py`.
- Why: order A859/A863 item 1 ("fault-plan.v3 from the §7 annex ... as drafts you can start before they land"). OD-P-165 gives the thirteen kinds and leaves the parameters to C2's draft.
- Risks, and how they are contained: no producer or consumer reads v3 yet (the hostility proxy and the runner read v2). The contract is not code-generated (`tools/codegen/excluded.json`), so no model changes. Everything beyond the list of kinds is a draft decision and is named as one (below).
- Tests added (REQ-ENV-005, REQ-ENV-011, AGENT-12, AGENT-15): `test_fault_plan_v3.py` (v2 bytes pinned; every v2 valid fixture is a v3 plan; the kind list is exactly the annex's and closed; each kind valid on a TUSHE and a PROXY plan; exactly one of effect or kind; no kind on mock-case; the delay of the two timed kinds; no parameter on the other eleven; the v2 rules still hold).
- Regression cases added: the eight invalid fixtures. Debt entries: none. Conflicts raised: none.

## Draft decisions the Architect should confirm (not in the annex or OD-P-165)
1. A fault names `effect` or `kind`, exactly one. The annex's "new" kinds are only `lying_ack` and `status_lag`; the other eleven resemble v2 effects (`commit_then_drop` ~ `TIMEOUT_AFTER_COMMIT`, `stale_read` ~ `STALE_READ`, `reorder_events` ~ `REORDER_EVENTS`), and I did not map or retire any effect.
2. `late_original_success` and `status_lag` require `params.delay_ms` (0 to 600000, the v2 bound); the other eleven take none.
3. A PROXY plan may hold any kind; no kind is a mock-case fault (AGENT-12). Which kinds the proxy can really produce is IL's (ENV-21), not decided here.
4. The `target` list is v2's (Tushe-era names). The Vellum targets are not named here.

## Pre-work for the next agent
- Exact next step: the Architect confirms or changes the four points; IL (ENV-21) says which kinds the proxy and the target produce; then a producer moves to v3.
- Files to read first: `contracts/schemas/fault-plan.v3.json`, annex section 7, OD-P-165.
- Do not touch: `fault-plan.v2.json`.
