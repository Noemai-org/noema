# Status · ENV-23 · reference target (Integration Lead)

Updated 2026-12-05. All data is SYNTHETIC. State: first slice in review, stacked on CON-11 (noema#1195).

# Session 2026-12-05 13:30 WAT · ENV-23

## Session summary
- What changed: `synthetic/reference_target/` (store, HTTP server, main, Dockerfile, README, conformance test), two Makefile targets. PR link: in the PR body.
- Why: plan v1.36 ENV-23, first priority (A859, A860). Owner in `tasks.csv` is V; the Founder assigned it to IL in session on 5 Dec 2026, and no branch of V's existed. The Steward should correct the owner column.
- Risks, and how they are contained: SYNTHETIC only; no money; credentials file-mounted and separate; no new dependency.
- Tests added (REQ-ENV-009, REQ-CAP-007, INV-37): 8 store, 7 server and 1 live conformance test. Red heads: d21cbb57 (store), 8ce45c31 (server).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: compose profile and netcheck rule for the reference profile (EL or IL, `deploy/`, Tier 1); the qualification kit self-test (ENV-22); fault injection (ENV-21).
- Open questions (owner): task owner column (Steward); CON-11's other two contracts (Architect).
- Files to read first: `synthetic/reference_target/README.md`.
- Do not touch: `contracts/schemas/action-connector.v1.json` (CON-11, noema#1195).
