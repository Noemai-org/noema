# Session 2026-12-07 · BEN-03 (A1001, mock-case seed route)

## Session summary
- What changed: `POST /control/v1/cases/seed` on mock-case's bench listener (bench credential); the stand-in fixture loader seeds a fixture's existing cases with it.
- Why: A1001; a fixture with existing cases was `FIXTURE_UNAVAILABLE`.
- Risks: a new write on mock-case. Contained: bench listener only (bound to bench_net), refused for every runtime identity, absent from the case listener; no schema change.
- Choices: seeded cases are epoch 0, priority = mock-case's default, reason and creating intent `SYNTHETIC_SEED`; CLOSED is refused (mock-case holds no closed case); not in the command log.
- Tests added: `synthetic/mock_case/internal/api/seed_test.go`, `benchmark/fixtures/test_seed_cases.py` (REQ-ENV-002, REQ-ENV-008).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: IL's next journeys run; no deploy change is needed (the runner already holds the bench credential and `--tenant-id`).
- Open questions: none.
