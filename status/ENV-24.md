# Status · ENV-24 · Vellum Bank payment rail (Integration Lead)

Updated 2026-12-05. All data is SYNTHETIC. State: first slice (mock_switch, mock_destination) in review, stacked on ENV-23 (noema#1198).

# Session 2026-12-05 17:00 WAT · ENV-24

## Session summary
- What changed: `synthetic/mock_switch/`, `synthetic/mock_destination/` (own module, Dockerfile, PostgreSQL database, read and bench credentials; read-only runtime listener; bench listener with the control and the truth view), `synthetic/test_rail_conformance.py`, Makefile targets. PR link: in the PR body.
- Why: plan task ENV-24 as rewritten by A861 (docs `tasks.csv`, CR-2026-12-05-a861-vellum); the Founder ordered it to IL in session on 5 Dec 2026 (the owner column still says V).
- Risks, and how they are contained: SYNTHETIC only; no new dependency (the PostgreSQL driver `mock_case` already uses); no write route or credential; the control exists only on the bench listener; no Vellum name outside `synthetic/`.
- Tests added (REQ-ENV-012, REQ-ENV-011, EC-S16, EC-S17, INV-22): store and server tests per service against a real PostgreSQL (late, duplicate and out-of-order events, clock only by control, immutable log, truth view, credential separation) and a live contract-shape check.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: ENV-21 defines FaultPlan v3 for the rail; the control here (`events`, `clock`) is the smallest default and should be mapped to FaultPlan v3 effects or replaced; a `vellum` Compose profile, network and netcheck rule (`deploy/`, Tier 1).
- Open questions (owner): (1) the control request shape stands in for FaultPlan v3, which does not exist yet (Architect, ENV-21); (2) how a mock writes its Record emitter events (`mock-switch`, `mock-destination` exist as `written_by` identities in `record-event.v3`) (Architect); (3) the rail has no adapter read contract beyond `read_state`; whether `describe` should allow a connector with no commands (Architect).
- Files to read first: `synthetic/mock_switch/README.md`.
- Do not touch: `synthetic/mock_ledger/`, `synthetic/mock_customer/` (noema#1198), `contracts/schemas/action-connector.v1.json` (noema#1195).
