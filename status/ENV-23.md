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

# Session 2026-12-05 23:50 WAT · ENV-23

## Session summary
- What changed (noema#1198): CON-11 head c333822c merged once; `NOT_YET_KNOWN` while a write is in flight; one-snapshot reads; one configured tenant, enforced; null parameters; `subject_ref`; `status_read`; at most 64 corrections per record.
- Why: A886, A894, A906; Codex findings.
- Risks: no CI job runs these modules on this branch; no tenant columns (one tenant per service). noema#1210's Compose needs `MOCK_LEDGER_TENANT_ID` and `MOCK_CUSTOMER_TENANT_ID` (told IL there).
- Tests added (REQ-ENV-009, REQ-CAP-007, INV-11, INV-37): store and server tests for each item; both modules and the live conformance run passed locally. The last commit's database-URL helper is covered by its unit test, not by a later live run.
- Regression cases added: those tests. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the kit self-test stacked on noema#1207 (adapter plus harness controls), then the FaultPlan v3 hooks; "Done when" is not met.
- Open questions (IL): which `fault-plan.v3` kinds the target produces.
- Files to read first: `benchmark/connector_kit/kit.py` (noema#1207), `synthetic/mock_ledger/README.md`.
- Do not touch: noema#1210's Compose, netcheck and CI files (IL's); `contracts/` (IL's, noema#1182).

# Session 2026-12-07 · ENV-23 (A959, A960, A962, A961)

- What changed: the bench listener of mock_ledger and mock_customer never defaults (A959; logic copied from mock_case). Five target-side faults on `POST /control/v1/faults` with list and reset, bench listener and credential only (A960). `GET /v1/principals/{principal_id}` moved here from noema#1199 (A962).
- Choices the ruling left open: `apply_partial` keeps the subject's record change and writes no effect row; `outside_writer` writes when posted; `verification_flaps` flips `find_effect`.
- Tests: written first (red `94e52468`, green `eaa04cb0`), NOT run: not locally (A961), and IL's mock-race job (noema#1344) has no database yet. `go vet` is clean.
- Next: once noema#1344 has a database, the red check and the green run; then SR and Codex reads; then the kit self-test on noema#1207.

# Session 2026-12-07 · ENV-23 (A991, A993, A994)

- What changed: after `apply_partial`, `find_effect` says `NOT_YET_KNOWN` for that key (A991, stored in `partial_applies`). New bench controls: fresh subjects, hold and release, and the `crash_midway` fault (A994).
- A993: `go test -race` passes in the four mocks at `2f7f2bb8` (actions run 47830376958). The race on noema#1345 was in the older test code that noema#1248's branch carries.
- Tests: red `026607b4` on check PR noema#1385; green runs through a check branch with noema#1344's workflow.
- Next: the kit self-test on noema#1207.

# Session 2026-12-07 · ENV-23 (A1017)

- What changed: on mock_ledger a dispute hold refuses every writer (`SUBJECT_HELD`; the outside writer does not write a held record), and `POST /control/v1/clock` advances the SYNTHETIC clock (bench only). The clock route is on mock_ledger only.
- Tests: red `689bbcec` on check PR noema#1399; green through a check branch with the mock-race workflow.
- Next: after noema#1182 merges, merge main into noema#1198 and noema#1199, CI green, ask SR for a read.

# Session 2026-12-08 · ENV-23 (main merged; A1031)

- What changed: `main` merged (noema#1182 is in). On mock_ledger a dispatch that the bench's clock has carried past the declared in-flight horizon never lands (`DISPATCH_EXPIRED`). Finality needed no change; a test pins it. No clock route on mock_customer: no probe needs one.
- Tests: red `6325b3dd` on check PR noema#1427; the finality test passes before and after.
- Not done: the kit has no horizon or finality probe on any branch yet; the kit is the Benchmark Owner's. Live Vellum conformance not re-run.
- Next: CI green, then SR reads.

# Session 2026-12-09 · ENV-23 (horizon race)

- What changed: on mock_ledger an apply holds a shared lock from its horizon check to its commit, and `Advance` takes it alone. Before, an advance in between let the dispatch land past the horizon (Codex on noema#1199; the code is in main from noema#1198).
- Tests: `TestTheClockCannotPassTheHorizonBetweenTheExpiryCheckAndTheCommit`, red `9a1a0aed` on noema#1449.
- Not done: no horizon probe exists in the kit yet (the Benchmark Owner's).
- Next: SR's read.

# Session 2026-12-10 · ENV-23 (A1117: gwsyn connector, acct profile source)

- What changed: `adapters/native` with the `gwsyn` and `acctprofile` bindings; mock_customer records carry `status`, `contact_updated` and `current_channel_kind`; a CI qualification of the three gwsyn commands. All SYNTHETIC. This branch contains noema#1481 (expired held dispatch).
- Tests: red commit first on noema#1482; the qualification prints its records and run ID in the benchmark job log.
- Not done: nothing composes the connector in `cmd/core`; the Evidence Layer's source port (noema#1466) is not merged, so no wrapper for it yet. The gwsyn reconciliation rules (noema#1353) classify entry states only, so a hold or record case still reconciles as INSUFFICIENT_EVIDENCE.
- Next: the measured tiers go on noema#1482.
