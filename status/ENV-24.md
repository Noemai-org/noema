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

# Session 2026-12-05 23:50 WAT · ENV-24

## Session summary
- What changed: Codex P2 fixes (noema#1199): a redelivered event ID changes nothing, equal times are ordered by event ID, each rail read is one REPEATABLE READ snapshot, the conformance run builds each database URL properly and never reuses a port; noema#1198 (CON-11 head c333822c) merged in.
- Why: A894, A906.
- Risks: the live rail conformance run on this head did not pass. It failed once with a connection reset on `POST /v1/apply` (the 404 answer leaves the body unread; likely cause, not proven). A drain fix is written, unverified and not pushed (local branch `wip/V-rail-drain`); the re-run was stopped by the machine running out of memory.
- Tests added (EC-S17): redelivery, tie order and version-movement store tests. Switch and destination Go tests passed before the merge, which changes no rail Go code.
- Regression cases added: those tests. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: add the body drain to both rail servers, run `make env-rail-conformance`, push; then the FaultPlan v3 hooks.
- Open questions (IL): which `fault-plan.v3` kinds the target produces and which the proxy produces.
- Files to read first: `synthetic/test_rail_conformance.py`.
- Do not touch: noema#1210's Compose, netcheck and CI files (IL's).

# Session 2026-12-07 · ENV-24 (A959, A961, A962)

- What changed: the bench listener of mock_switch and mock_destination never defaults (A959). The principal route now lives on noema#1198 (A962); this branch has it through the merge. No new fault route here (A960).
- Tests: written first (red `8aa82304`), NOT run: noema#1344's job has no database yet. The A927 tests of 2026-12-06 have not run either.
- Next: red check and green run through noema#1344 once it has a database.

# Session 2026-12-09 · ENV-24 (A1043)

## Session summary
- What changed (noema#1199): the rail event feeds need `tenant_id` (400 missing or malformed, 404 for another tenant); IL's bench-only `POST /control/v1/load` on mock_customer, mock_switch and mock_destination.
- Why: A1043; IL's request on noema#1199 (A927), shape of `benchmark/fixtures/vellum.py` on noema#1273.
- Risks, and how they are contained: a load truncates the rail's transfers and events, so it is made before a case, not during one; it is bench listener and bench credential only (INV-22). A restart adds the seed rows back beside the loaded ones.
- Tests added: `load_test.go` in the three mocks (REQ-ENV-005, REQ-ENV-011, INV-22); `TestTheEventFeedNeedsTheTenantTheServiceServes` (REQ-SEC-004). Red: noema#1440.
- Regression cases added: the event feed tenant test.
- Debt entries: none.
- Conflicts raised: `read_state` answers 403 for another tenant (A930) and the feed answers 404 (A1043).

## Pre-work for the next agent
- Exact next step: SR's read of noema#1199 at its green head. The horizon race is fixed in its own PR on main.
- Open questions (owner): whether `read_state` should also answer 404 for another tenant (Architect).
- Files to read first: `synthetic/mock_switch/internal/store/load.go`.
- Do not touch: noema#1273 and noema#1210 (IL).
