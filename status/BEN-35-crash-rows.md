# Session 2026-12-26 23:00 WAT · BEN-35 (CRASH_DBFAIL rows)

## Audit (AGENTS §3a, §3b)
| P-row | What `main` already proves | Added here |
|---|---|---|
| P1 kill after DECISION_MADE, before the grant | `orchestrator/runwrite_recovery_test.go::TestA1434AResumeFromRecoveringOrEvaluatingAsksTrustAndNeverDispatches`, `orchestrator/runwrite_test.go::TestACrashAtEachBoundaryResumesFromTheRecordAndNeverDispatchesTwice` (state-level resume, in-process, not a process kill) | none |
| P2 kill with grant issued, unspent | nothing named | `crash_rows_test.go::TestAGrantLeftUnspentByADeadCoreIsVoidedAsExpiredAndNothingIsDispatched` (real SIGKILL via `killAt`, then E2 expiry) |
| P3 spend committed, dispatch refused, then kill | `crash_test.go::TestCrashMatrix/after the spend commits and before dispatch`; `failure_named_test.go::TestATargetWhoseWritePathIsDownAndReadPathIsUpIsVerifiedByKeyAndNeverRetriedBlind` | none. The hostility proxy refusal is not combined with the kill in one run (gap in the exact wording) |
| P4 commit_then_drop, then kill | `crash_test.go::TestCrashMatrix/the target commits and the response is lost` (real TIMEOUT_AFTER_COMMIT) | none |
| P5 kill after RECEIPT, before verdict | `crash_test.go::TestCrashMatrix/after the receipt commits` (the verdict half is #1919's S9.3, not stacked here) | none |
| P6 revoke Record writer role | `failure_named_test.go` stalls and cuts logins, never revokes record_append | `crash_rows_test.go::TestTheRecordWritersRoleRevokedDuringTheRunStopsTheWriteBeforeTheSpendAndNothingIsDispatched` (real REVOKE) |
| P7 stop the Noema database | `failure_named_test.go::TestADatabaseFailureBeforeTheSpend…`, `…AfterTheDispatch…` (real login refusal and session termination, not a container stop) | none |
| P8 kill the Temporal worker mid-watch | nothing | **gap** |

Overlaps: #1919 (crash_verdict files), #1913 (chaos workflow), #1923 and #1909 (matrix JSON and README): this PR adds new keys only, so a merge of `main` resolves by hand if they land first.

## Gaps and why
- P8: the Go harness has no Temporal server or worker process to kill; `workflows/` tests use the in-process test environment. A real kill needs a Temporal container in CI (a service, AGENT-14), so it stays uncovered and is reported, not mocked.
- P7 is mapped to the real database-login refusal tests. A literal container stop needs Docker control from the Go test, which testpg does not offer; the Founder decides whether that is wanted.
- P3 and P5 map to the nearest kill point; the exact combined fault is not asserted.

## Adversarial QA
Hand mutants: matrix.py accepting a `tests` list without checking existence (killed by `test_a_name_that_does_not_exist_is_reported_not_trusted`); treating a row with an empty `tests` as covered (`test_p1_to_p7…`); P6 test with the REVOKE removed (the run would dispatch, `wantEvents` fails); P2 without the clock jump (the grant would run, VoidExpired assertion fails). Go tests need CI (no pgsodium locally): `go vet` and `gofmt` clean.

## Pre-work for the next agent
- Read CI once at the head; fix own failures. Decide P7 container stop and P8 Temporal kill with the Founder.
