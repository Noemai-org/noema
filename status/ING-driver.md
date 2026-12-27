# ING-driver · structured agent requests (A2294, A2296)

# Session 2026-12-26 · ING-driver · BO1 fork

## Audit (AGENTS 3a, 3b)
| Item | What `main` and #1588 satisfy | Missing |
|---|---|---|
| The route | `POST /v1/proposals`, `GET /v1/proposals/{id}` in `services/core/proposalgateway/http.go` (noema#1588, open) | not on `main` |
| A client for it | none under `benchmark/` (`grep v1/proposals benchmark tools`: no match); `benchmark/third_party_agent` drives Mode 1 turns | built here |
| The agent's signer | the core's Go checker (`edge/proposalsig`) only | built here, stdlib P-256 |
| Overlap | no open PR touches `benchmark/agent_requests/`; stacked on #1588 (A769) because the contracts and the route live there | none |

## Session summary
- What changed: `benchmark/agent_requests/` (signer, builder, driver, HTTP transport, 21 tests, README).
- Why: A2294 (run G3's suite cases and hostile cases as structured agent requests, no model) and A2296 (hostile cases need a way to be sent as written).
- Risks: the signer is pure Python and not constant time; it signs only synthetic benchmark keys. A request that is accepted by the route is not a pass: scoring reads the Record and the target's log.
- Tests added: REQ-BEN-002, REQ-TST-004, INV-12, INV-22; red `b82717cf3` (module absent: 1 import error), 21 tests green locally; `mypy --strict` clean on the package.
- Compatibility with the core: a Python signature over the pinned scope verified with the real `proposalsig.Checker` (a throwaway Go test, run and removed, not committed): the same signature failed when the path changed.
- Mutants: 8 run. Six killed at first (high-S allowed, label separator, settled always, identity in body, nonce reused); two survivors (created ignores the clock, invalid reply trusted) were killed by two added tests. One equivalent (unsorted scope: the literal is already in key order).
- Regression cases added: none. Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: a command that reads a suite, builds a `Session` from a synthetic agent key seeded into the tenant's key list, and writes the report beside the run directory; the hostile cases (A2296) attach `agent_request` to their cases.
- Open questions (Founder): the Mode 2 settings values (A1518 to A1521); whether the key list is seeded from a bench-only file.
- Files to read first: `benchmark/agent_requests/README.md`, `services/core/proposalgateway/verify.go`.
- Do not touch: held-out and oracle material; #1588's branch (A771).

# Session 2026-12-26 23:50 WAT · ING-driver · BO1 fork (A2323; SR2 on noema#1920)

## Audit of SR2's findings
| # | SR2 finding | Fixed in | Evidence |
|---|---|---|---|
| 1 | sent 100 of 327; skipped every case in words | `build.plan_for_case`, `driver.run_case`, `run_suite` | `test_all_cases.NothingIsSilentlySkipped`; every case is SENT, NOT_EVALUATED (UTTERANCE_ONLY or NO_TARGET) or ERROR, and `run_suite` raises when the counts differ from the suite |
| 2 | only the first expected write was sent | `plan_for_case` | `EveryExpectedWriteIsAsked`; one request per entry and `count` |
| 3 | one agent for all 141 principals | `StructuredRequestDriver(sessions=map)` | `OnePrincipalOneSession`; a principal with no session is NOT_EVALUATED `NO_SESSION_FOR_PRINCIPAL` |
| 4 | a refused run looked normal | `run_ok`, `refusals`, exit 3 of `run.py` | `ARefusedRunIsLoud`, `TestARunRefusedForItsCredentialsIsLoudAgainstTheRealRoute` |
| 5 | report lacked correlation, record ref, deduplicated; a re-run returned the old proposal | `RequestResult`, `request_id(seed, run_id, case_id, index)` | `TheReportJoinsToTheRecord`, `test_another_run_id_is_another_request_id` |
| 6 | errors.v5 never checked; docstring false | `_error_class`, build docstring | `test_an_error_body_that_breaks_the_agent_envelope_is_recorded_not_trusted` |
| 7 | one lost connection lost the report; redirect kept Authorization | per-request `OSError` catch; `_NoRedirect` | `ALostConnectionLosesOneCaseNotTheReport`, `test_a_redirect_is_refused...` |

## Session summary
- Proof it can fail: red `d3d605e1` (planted mutant "a request refused as malformed" via `benchmark/agent_requests/.plant`, applied to a copy inside the test; production unchanged), green `a24ba372` (plant removed). Seven mutants are also run in one test (`TestTheDriverCheckCatchesEveryPlantedFault`): all caught.
- Real route only: `services/core/proposalgateway/bench_driver_test.go` serves the real Routes, verifier and signature check, and the Python driver runs against it. The fake journal is the package's.
- New workflow `.github/workflows/agent-driver.yml` (Tier 1 path: needs SR).
- For the soak (A2324): `StructuredRequestDriver.propose(session, capability_id, target_ref, params, request_id=...)`.
- Not done: the full 327-case run against a composed core (needs #1589 and the Mode 2 settings; on #1588 alone `reverse_failed_debit`, `refund_unmatched_charge`, `place_dispute_hold` are refused NO_CAPABILITY_SLOT). Local 40 Python tests, `mypy --strict` clean, Go tests 3 of 3.

## Pre-work for the next agent
- Exact next step: soak rework on `propose()`; the 327-case run with sessions per principal once a core with Mode 2 is composed.
- Do not touch: held-out and oracle material.
