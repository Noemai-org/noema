# Status · CON-10 · fault-plan.v3 (Core Engineer 2)

Updated 2026-12-05. All data is SYNTHETIC. State: A894 applied (OD-P-165 closed); green follows the red head.

# Session 2026-12-05 15:50 WAT · CON-10 (fault-plan.v3)

## Session summary
- What changed (PR links): added to the PR body. New `contracts/schemas/fault-plan.v3.json` beside v2 (v2 untouched, pinned by SHA-256), 3 valid and 8 invalid fixtures with `expectations.json`, INVENTORY row and migration note, `tools/contracts/test_fault_plan_v3.py`.
- Why: order A859/A863 item 1 ("fault-plan.v3 from the §7 annex ... as drafts you can start before they land"). OD-P-165 gives the thirteen kinds and leaves the parameters to C2's draft.
- Risks, and how they are contained: no producer or consumer reads v3 yet (the hostility proxy and the runner read v2). The contract is not code-generated (`tools/codegen/excluded.json`), so no model changes. Everything beyond the list of kinds is a draft decision and is named as one (below).
- Tests added (REQ-ENV-005, REQ-ENV-011, AGENT-12, AGENT-15): `test_fault_plan_v3.py` (v2 bytes pinned; the kind list is exactly the annex's and closed; each kind valid on a PROXY plan; TUSHE and the four removed effects refused; the two new targets and `connector_ref`; exactly one of effect or kind; no kind on mock-case; the delay of the two timed kinds; no parameter on the other eleven; the v2 rules still hold).
- Regression cases added: the eight invalid fixtures. Debt entries: none. Conflicts raised: none.

## Ruling applied (A894)
1. `source` TUSHE is removed; `source` is `PROXY` or `MOCK_CASE`. The four effects `SPLIT_STATE`, `DEBIT_WITHOUT_CREDIT`, `DELAYED_SETTLEMENT` and `DELAYED_REVERSAL` are removed. Their scenarios map onto generic kinds: `contradictory_settlement`, `apply_partial`, and `status_lag` (twice, with `params.delay_ms`).
2. A fault names `effect` or `kind`, exactly one. `late_original_success` and `status_lag` require `params.delay_ms` (0 to 600000); the other eleven take none. A PROXY plan may hold any kind; no kind is a mock-case fault.
3. `target` adds `mock-record` and `connector-target`; `connector-target` requires `connector_ref` (`^[a-z][a-z0-9_.-]{0,63}$`) and no other target accepts it.
4. No vendor or domain word in the contract.

## Pre-work for the next agent
- Exact next step: IL (ENV-21) says which kinds the proxy and the target produce; then a producer moves to v3.
- Files to read first: `contracts/schemas/fault-plan.v3.json`, annex section 7, OD-P-165.
- Do not touch: `fault-plan.v2.json`.
