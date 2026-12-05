# Status · ENV-23 · Bank reference build (A861) (Integration Lead)

Updated 2026-12-05. All data is SYNTHETIC. State: first slice (mock_ledger, mock_customer) in review, stacked on CON-11 (noema#1195).

# Session 2026-12-05 15:00 WAT · ENV-23

## Session summary
- What changed: `synthetic/mock_ledger/`, `synthetic/mock_customer/` (own module, Dockerfile, PostgreSQL database, credentials; Action Connector routes; bench-only truth listener), `synthetic/test_vellum_conformance.py`, Makefile targets. PR link: in the PR body.
- Why: plan task ENV-23 as rewritten by A861 (docs `tasks.csv`, CR-2026-12-05-a861-vellum); the Founder ordered it to IL in session on 5 Dec 2026 (the owner column still says V).
- Risks, and how they are contained: SYNTHETIC only; no dependency beyond the PostgreSQL driver `mock_case` already uses; credentials file-mounted and separate; the A861 enterprise name only inside `synthetic/` and the Compose profile.
- Tests added (REQ-ENV-009, REQ-CAP-007, INV-33, INV-37): store and server tests per service against a real PostgreSQL, 20-caller concurrency on one slot, database immutability, contract conformance of live responses (which caught a non-scalar fact in the customer seed).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the A861 Compose profile, network and netcheck rule (`deploy/`, Tier 1); fault injection by FaultPlan v3 (ENV-21); the qualification kit self-test (ENV-22).
- Open questions (owner): how a mock service writes its Record emitter events (`mock-ledger`, `mock-customer` exist as `written_by` identities in `record-event.v3`; no document says when or how a mock appends) (Architect); whether separate admin and app database roles are wanted as in mock_case (EL).
- Files to read first: `synthetic/mock_ledger/README.md`.
- Do not touch: `contracts/schemas/action-connector.v1.json` (CON-11, noema#1195); `synthetic/reference_target/` (noema#1196, superseded by this PR).
