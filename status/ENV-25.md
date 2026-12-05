# ENV-25 status

State: In progress (red head only; the build follows ENV-23 and CON-11).

# Session 2026-12-05 · ENV-25

## Session summary
- What changed (PR links): `benchmark/environment/test_mock_record.py` (red first): layout, no import from `services/`, two separate credentials, truth listener on `bench_net` only, no runtime service mounts the bench credential (A862). Two guards hold today.
- Why: A861, A862, REQ-ENV-013.
- Risks, and how they are contained: the tests name the pattern of `synthetic/mock_case` (volume names, `bench_net`), not a protocol; the connector protocol and the record schema wait for CON-11 and ENV-23.
- Tests added (REQ, INV, US or EC IDs): REQ-ENV-013, REQ-ENV-008, INV-14, INV-22.
- Regression cases added: none.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when CON-11 (`action-connector.v1`) and ENV-23 merge, stack the build: `synthetic/mock_record` (Go module, own Dockerfile and database, runtime and bench listeners), `deploy/compose/services/mock-record.yml` (IL), the `tel` pack data (PCK), the kit qualification (BEN-38).
- Open questions (owner): the `tel` record schema and commands (PCK owner, C1); the compose file is under `deploy/` (IL, SR path).
- Files to read first: `synthetic/mock_case/README.md`, `deploy/compose/services/mock-case.yml`.
- Do not touch: `services/`.
