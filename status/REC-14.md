# Status · REC-14 · causal record completeness, slice 1: the verdict-to-lifecycle table (Core Engineer 2)

Updated 2026-12-04. All data is SYNTHETIC. State: slice 1 red head pushed (the table and its guard tests); slice 2 (the reconstruction shows pre and post state, delegation, policy rule and evidence snapshot together) not started.

# Session 2026-12-04 23:30 WAT · REC-14

## Session summary
- What changed: new package `services/core/orchestrator/verdictlifecycle` (the one mapping table from an Outcome Verdict to the investigation lifecycle) and its guard tests. PR link: in the PR body (`feat/REC-14-verdict-lifecycle`).
- Why: plan v1.35 REC-14 (N10, OD-P-157), A859 (start now); REQ-AUD-001; INV-04, INV-07. The table adds no state and no state machine: every state is one of `transitions.yaml`.
- Risks, and how they are contained: the OD-P-157 default is used as written (a derived table that points to the SoT; the tests are the guard). The lifecycle words are the machine's own states, so no second vocabulary exists.
- Tests added (INV-04, INV-07, REQ-AUD-001): `table_test.go` (every verdict has a row; every row is an arrow of the machine; only ACHIEVED is success; UNKNOWN leads to RECOVERING; COMPLETED is entered only from EXPLAINING and AWAITING_EXTERNAL_OUTCOME).
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: slice 2, the reconstruction showing pre and post state together, the delegation (needs CON-09's nullable fields), the policy rule (with PCK-06's `control_refs`) and the evidence snapshot. It changes the reconstruction contract (a version after `reconstruction.v3`), so it stacks on CON-10 and needs the Architect's word on the field names (AGENT-02).
- Open questions (owner): whether "the reviewers' lifecycle" is the machine's states as used here (Architect; OD-P-157's evidence line asks for a lifecycle word with no single SoT state).
- Files to read first: `services/core/orchestrator/verdictlifecycle/table.go`, `transitions.yaml`, `publicstage/publicstage.go`.
- Do not touch: `transitions.yaml` (a change there is the machine's, not this table's).
