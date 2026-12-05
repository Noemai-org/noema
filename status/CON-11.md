# Status · CON-11 · connector contracts (Integration Lead)

Updated 2026-12-05. All data is SYNTHETIC. State: first slice (action-connector.v1) in review; mapping and qualification record not started (spec gap, below).

# Session 2026-12-05 12:00 WAT · CON-11

## Session summary
- What changed: `contracts/schemas/action-connector.v1.json`, its fixtures, `tools/contracts/test_con11.py`, regenerated models, inventory and README notes. PR link: in the PR body.
- Why: plan v1.36 task CON-11 (IL, due Sat 5 Dec); ENV-23 needs it (A860).
- Risks, and how they are contained: member names are my smallest default (AGENT-02); both Founders confirm by approving. No value is fixed in the schema.
- Tests added (REQ-CAP-007, INV-37): `tools/contracts/test_con11.py` (22 cases); 14 valid and 21 invalid fixtures.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: `connector-mapping.v1` and `qualification-record.v2` need a ruling: PERD v1.32 gives no fields for the mapping, and `qualification-record.v1` is the model record (UND-13), so the connector record needs a name or a fields decision (Architect).
- Open questions (owner): the member names above (Architect, Founders); name of the connector qualification record (Architect).
- Files to read first: `tools/contracts/test_con11.py`, PERD v1.32 section 39.5.
- Do not touch: `qualification-record.v1`.
