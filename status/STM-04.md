# STM-04 · the core's Temporal worker (G1-critical)

Status: task card written 2026-11-17 by EL; updated the same day for A282 (relayed): the worker is an STM task, and the Repo Steward registers its number in `tasks.csv`. **STM-04 is the number EL proposes (STM-01 to STM-03 exist); if the Steward registers another, this file is renamed to it.** Nothing is built.

```
TASK-P7-STM-04  The core's Temporal worker: it polls one task queue, runs the EscalateCase workflow and its activities, and answers readiness
Priority: P0
Requirement IDs: REQ-EXE-006, REQ-RCV-002, REQ-EXE-005, REQ-VER-004 (the part that needs a worker, not the watch itself), REQ-OPS-003; SoT INV-30, INV-03, INV-07, INV-24, AGENT-07, AGENT-08, AGENT-16
Rationale: The escalate case (create the case, read it back by key, route it) is a Temporal workflow that exists and is tested under the Temporal test environment (`workflows/escalate.go`), but nothing runs it: no process registers it with a server. G1 needs the graph to run for real. Workflow code does no I/O and Temporal is never authoritative (INV-30); a write is never retried by Temporal (D8, REQ-EXE-006); a timeout is OUTCOME_UNKNOWN and stops the case (REQ-EXE-005).
Modules touched (allowlist): services/core/cmd/core/worker.go and worker_test.go; services/core/workflows/** (the registration tables only: no new workflow); status/STM-04.md. Protected paths (deploy/compose: the Temporal address and TLS settings for the core service) are IL's, in a separate PR.
Contracts: none; bump required? N
Inputs/outputs: in: settings with NO default (AGENT-16): NOEMA_TEMPORAL_ADDRESS, NOEMA_TEMPORAL_NAMESPACE, NOEMA_TEMPORAL_TASK_QUEUE, the client certificate, key and CA files (mTLS, PERD 36.1), the activity timeout (REQ-OPS-003); the real ports of `EscalateActivities` (Executor, Reader, Issuer) from the composition root. out: a worker that polls the queue; `Components.Worker`; readiness that names the first missing part.
Acceptance criteria: (1) the worker starts only with every setting present and refuses to start with a missing, malformed or plain-text Temporal setting, naming it; (2) it registers exactly the workflows and activities the `workflows` tables declare, and the options it applies come from `workflows/options.go` (write activities MaximumAttempts 1 and no backoff, read activities bounded: D8); (3) a write activity that returns an unknown outcome stops the workflow with a reason and nothing is retried by Temporal (REQ-EXE-005, REQ-EXE-006); (4) workflow code reads no wall clock and does no I/O (a source test over `workflows/*.go`, INV-30); (5) no credential for the core database, the adapters or the grant keys reaches the worker's Temporal client, and the worker never reads the `temporal` database (INV-29, INV-30); (6) the escalate workflow runs end to end under a real worker against the Compose Temporal in the ci profile with the mock-case target, and its Record events are asserted.
Tests to write FIRST (AGENT-11): worker_test.go: a table of refused configurations (each setting missing, an address with no port, a plain-text setting, a zero timeout); the registration set equals the declared set (a workflow added without a table row fails); the applied options equal D8; the source test for (4); the Record events of the escalate run (INVESTIGATION_STATE_CHANGED, GRANT_SPENT, DISPATCH_ATTEMPTED, RECEIPT) are asserted in the ci-profile run.
Faults to exercise (AGENT-12): Tushe or mock-case FaultPlans for a timeout and a 5xx on the create write (the case stops with OUTCOME_UNKNOWN and no second write), a worker restart mid-workflow (the run resumes from history and spends no second grant: replay determinism, INV-21), and Temporal unavailable at start (the core serves health and /readyz says why; it does not crash-loop silently).
Dependencies: PLT-04 (Compose Temporal; done), the composition root (noema#614, merged), the Execution and Outcome adapters of the escalate activities (noema#576 and C1's), TEN-05 (the simulated clock follows Temporal test time: noema#657).
Out of scope: Mode 2; the durable outcome watch workflow itself (REQ-VER-004 is its own task); schedulers; any new dependency (the SDK is approved, DEC-2026-10-25); changing a retry budget, timeout or threshold (AGENT-16).
Definition of done: tests green; boundary/lint green; Record events asserted; docs updated; PR answers the SoT §52 questions
If blocked or conflicting: STOP and emit the CONFLICT block (§71.3)
```

## Open questions (owner)
- Task queue name and namespace: deployment data (IL), not code.
- Whether one worker serves both Execution and Outcome activities in the POC or two task queues are wanted: smallest safe default is one queue, one process (the core), because the model service must hold no Temporal client (INV-29).

## Order of work
1. Settings loader with refusals (tests first). 2. Registration from the declared tables and the D8 options. 3. The source test (no clock, no I/O in workflow code). 4. The worker in the composition root, readiness. 5. The ci-profile run with mock-case (needs the real activity ports from #576 and C1's adapters).

# Session 2026-12-23 · STM-04 · G2

## Session summary
- What changed (PR links): tests only, no PR opened by this session. `services/core/cmd/core/stm04_create_5xx_test.go`, `services/core/workflows/replay_test.go`, one line in `services/core/workflows/README.md`.
- Why: two of the card's faults had no test: a 5xx on the create write inside the workflow, and a worker restart in the middle of a case.
- Risks, and how they are contained: test code only.
- Tests added (REQ, INV, US or EC IDs): REQ-EXE-005, REQ-EXE-006, REQ-RCV-002, INV-04, INV-07, INV-21, INV-30, AGENT-07, AGENT-08, AGENT-12.
  - `TestSTM04A5xxOnTheCreateIsUnknownAndIsNeverCreatedAgain`: the synthetic case target's own FaultPlan answers the create with a 503, before or after it commits. In both the receipt is OUTCOME_UNKNOWN and the target receives one create. Not committed: verdict NOT_ACHIEVED, one dispatch in all, the case stops, the investigation ends ESCALATED. Committed: verdict ACHIEVED, and the case goes on to its two other writes with no second create.
  - `TestEscalateCaseReplaysFromEveryStepOfItsHistory`, `TestAReplayedUnknownCreateIsNotCreatedAgain` and the control `TestAHistoryWithASecondCreateDoesNotReplay`.
- Regression cases added: none; no defect was found. The tests passed at once, so no red commit exists; the mutants below stand in for it.
- Debt entries: none new. DEBT-46 (mutual TLS on the bench) stays open.
- Conflicts raised: none.

**What the replay proves, and what it does not.** It runs the workflow over a history as a new worker would and fails if the workflow asks for a different step. So it proves determinism. It is not a live restart: no server and no second process ran. The histories are written by the test, not exported from a server. The replayer compares the type and id of a step, not its input, so it would not see a different grant id in the same place.

## Audit
| done_when item | what `main` satisfied | what this adds | what is missing |
|---|---|---|---|
| D8 retry options; an unknown outcome stops with no retry | `workflows/retry_test.go`, `workflows/escalate_test.go` | the same through the real ports for a 5xx | nothing known |
| No wall clock, no I/O in workflow code | the source test in `workflows/escalate_test.go` | the replay | nothing known |
| Fault: timeout and 5xx on the create | the timeout only; a 5xx only on the route | the 5xx on the create | nothing known |
| Fault: a worker restart in the middle of a case | nothing | determinism by replay | a live restart against the Compose Temporal |
| Fault: Temporal unavailable at start | `cmd/core/worker_run_test.go` (A442: the process exits non-zero) | nothing | the card's older text says it stays up; A442 is followed |
| Mutual TLS | the client side is supported and tested | nothing | DEBT-46 |

Overlap: two new test files, this file and one README line. No non-test code is touched.

## QA
- Hand mutants, each restored after the run: (M1) an unknown create is executed again: the replay test and the real-port test fail; (M2) any verdict goes on: the real-port test fails; (M3) the workflow takes a step that is not in the history: the replay test fails.
- Crash at each step: by replay, a takeover after each of the ten steps. The replayer does not compare the last step of a history with no end; the next longer history does.
- Replayed: yes. Concurrent, wrong tenant, wrong identity, empty and huge input: not applicable to these two faults; not run.
- Try to break: a create the target committed before its 503 is the case a careless retry would double; it is one of the two cases.

## Pre-work for the next agent
- Exact next step: a live restart on the Compose Temporal: stop the worker after the create and before the route, start another, and assert one create and one GRANT_SPENT per grant.
- Open questions (owner): is a replay enough for the card's restart fault, or is the live restart needed for Done (Engineering Lead).
- Files to read first: `services/core/workflows/replay_test.go`, `services/core/cmd/core/rcv04_g2_partial_test.go`.
- Do not touch: the retry options.

# Session 2026-12-24 · STM-04 · G2 · mutual TLS on the bench

## Session summary
- What changed (PR links): branch `feat/STM-04-temporal-mtls`, not yet a pull request.
  - Core: the CA, the client certificate and its key are one set. A worker is not built, and nothing is dialled, unless all three are given (`cmd/core/worker.go`, `worker_dial.go`, `compose.go`).
  - Bench: Temporal requires a client certificate signed by a CA of its own; `tls_local.sh` makes that CA and two client certificates (the core's, and the one the server image's own CLI shows) at bench start, for 24 hours at most, in the git-ignored folder. The internal frontend is split from the public one, because the server's own worker cannot show a client certificate to the public one. A one-shot, `core-temporal-tls-init`, gives the core its key at mode 0400.
  - `netcheck/profiles.py` requires all of it by value.
- Why: PERD 36.1, INV-29, DEBT-46 (A310, A323). The card orders the split that A310 left to the Engineering Lead and the Architect.
- Risks, and how they are contained: a stack left up for a day refuses new Temporal connections (health goes red); `tls_local.sh` keeps a client set with 12 hours or more left, so a second `make bench-up` does not shut a running core out. After that, `make bench-down` first (README). Residual: the server's internal ports accept any client certificate of the service CA, which the core's model-client certificate is; the core is the only holder on that network.
- Tests added (REQ, INV, US or EC IDs): `cmd/core/worker_mtls_test.go` (INV-29, INV-30, REQ-EXE-006): `TestTheWorkerConnectsToATemporalThatRequiresItsCertificate`, `TestTemporalRefusesAClientWithoutItsCertificateAndTheCoreRefusesAnotherServer`, `TestAHalfSetTemporalTLSConfigurationStartsNoWorker`; `deploy/compose/test_tls_local.sh`; 23 netcheck mutations.
- Regression cases added: none. Debt entries: DEBT-46 can close once a bench run has been seen with this.
- Conflicts raised: none.

## Assertions that changed, old and new
| Old | New | Why |
|---|---|---|
| `TestAConfiguredWorkerRequiresTheCAAndAClientCertificateOnlyAsAPair`: the CA alone builds a worker | `TestAConfiguredWorkerRequiresTheCAAndItsClientCertificate`: the CA alone is refused; every other case is unchanged | A310's exception lasted while the bench asked for no client certificate |
| `TestTheTemporalTLSConfigWithNoClientPairStillVerifiesTheServer`: a configuration with no certificate | `TestTheTemporalTLSConfigWithNoClientPairIsRefused` | the same |
| netcheck: the client pair is never set (A506) | the client pair has exactly its two values | the same |

## Audit
| done_when item | what `main` satisfied, and the test | what this adds | what is missing |
|---|---|---|---|
| The worker starts and runs EscalateCase against a Temporal test environment | `TestEscalateRunsCreateReadBackAndRouteInOrder` (`workflows`), `TestMainStartsTheConfiguredWorkerOnTheConfiguredQueueAndStopsItOnce` (`cmd/core`) | nothing | nothing known |
| The D8 retry options are set | `TestWriteActivitiesRunOnceAndReadsAreBounded`, `TestNoMaximumAttemptsBreaksTheRuleAnywhereInCore`, `TestReadOptionsMatchTheDeclaredPolicy` | nothing | nothing known |
| An unknown outcome stops the workflow with no retry | `TestAWriteThatIsNotAcknowledgedStopsTheCase`, `TestExecuteGrantIsNeverRetriedByTemporal` | nothing | nothing known |
| Workflow code does no wall-clock read or I/O | `TestWorkflowCodeImportsNothingThatDoesIO`, `TestEscalateCaseReplaysFromEveryStepOfItsHistory` | nothing | nothing known |
| The worker connects over mutual TLS | the client could show a certificate; the server did not ask | the server requires it, the core cannot start without it | a full `make bench-up` |
| Its client holds no credential it does not need | the worker's options hold an address, a namespace and TLS | a certificate that opens Temporal and nothing else | nothing known |
| Fault: a timeout and a 5xx on the create | `TestSTM04A5xxOnTheCreateIsUnknownAndIsNeverCreatedAgain`; the timeout in `workflows` | nothing | nothing known |
| Fault: a worker restart in the middle of a case | by replay, `workflows/replay_test.go` | nothing | a live restart (the question of 23 December is open) |
| Fault: Temporal unavailable at start | `TestADialThatFailsBuildsNoWorker`, `TestAProcessWithAWorkerThatDoesNotStartIsNotComposed` | nothing | nothing known |

Overlaps (conflicts when merged, both ways): `cmd/core/compose.go` and `main_compose_worker_test.go` with EXE-19's branches (`feat/EXE-19-live-worker-protections`); `bench-stack.yml`, `netcheck/profiles.py` and the compose README with `fix/SEC-04-publish-revoke`. A test on those branches that builds a worker from the CA alone needs the client pair.

## QA
- Red first, seen locally, not in CI: `worker_mtls_test.go:103: without [NOEMA_TEMPORAL_TLS_CERT_FILE NOEMA_TEMPORAL_TLS_KEY_FILE]: ... want a refusal that names a TLS setting`; `test_tls_local.sh: the Temporal client CA is missing`; netcheck, the bench profile. The two endpoint tests passed at once: the client side existed.
- Live, on the pinned Temporal image, from this branch's own Compose files (Temporal, PostgreSQL and the key step only): Temporal became healthy; the core's own dial, as user 65532 with the key from the volume, connected; with the CA alone the core refused to start a worker; with the core's model-client certificate the server answered `tls: certificate required`. The whole bench was not started.
- Hand mutants: 9 of 9 killed, besides the netcheck mutations. The loader accepts no certificate, or no key; readiness forgets the certificate (`TestAHalfSetTemporalTLSConfigurationStartsNoWorker`); the certificate is not shown (`TestTheWorkerConnectsToATemporalThatRequiresItsCertificate`); the server is not verified (`TestTemporalRefusesAClientWithoutItsCertificateAndTheCoreRefusesAnotherServer`); a client certificate for a year, one from another issuer, an old set kept, a server-only server certificate kept (`test_tls_local.sh`).
- netcheck: every profile and overlay passes; its self-test catches 508 of 508 mutations.
- Wrong identity: a certificate of another CA. Expired or half a day old: made again (`test_tls_local.sh`). Wrong tenant, replay, concurrency: not applicable to a transport.
- gitleaks: clean over the range. Not run: the full CI, a live `make bench-up`.

## Pre-work for the next agent
- Exact next step: one `make bench-up` and a handoff through the worker; then close DEBT-46.
- Open questions (owner): is a replay enough for the restart fault (Engineering Lead); a CA of its own for the server's internal ports (Architect).
- Files to read first: `deploy/compose/tls_local.sh`, the `temporal` service in `deploy/compose/bench-stack.yml`, `services/core/cmd/core/worker_dial.go`.
- Do not touch: the retry options.

# Session 2026-12-25 · STM-04 · G2 · the tests that need a real Temporal server run in CI (A2164)

## Session summary
- What changed (PR links): branch `feat/STM-04-temporal-ci`, cut from `release/G2-core` (noema#1830), not yet a pull request. New: `.github/workflows/core-temporal.yml`, `tools/ci/temporal_gate.py`, `tools/ci/test_temporal_gate.py`. One step in `safeguards.yml` runs the new test; one comment in `compose_lapses_temporal_test.go` and two rows in `tools/ci/README.md` say what is true now.
- Why: `TestAMB05TheTimerRunsOnARealTemporalServerAndSurvivesAWorkerThatDies` was skipped in every CI run. It is the only test of the core that is gated on a Temporal address (`NOEMA_TEST_TEMPORAL_ADDRESS`; searched over the repository).
- How it works: the job starts the database `core.yml` builds and the Temporal image `docker-compose.yml` pins (read from that file, so there is no second pin), runs the gated tests with `go test -json`, and `temporal_gate.py check` refuses the log unless each of them passed. The tests are found in the sources, so a new one is run with no change to the job.
- Risks, and how they are contained: the job reads no secret, uses no GitHub Environment, has `contents: read` only and a time limit on each job (30 minutes for the run, the value of `record-verify-nightly.yml`). The database takes any local connection without a password, as in `core.yml`: it is job-local, on 127.0.0.1, and holds SYNTHETIC data.
- Tests added: `tools/ci/test_temporal_gate.py`, 18 tests (INV-30, REQ-EXE-006). Regression cases, debt, conflicts: none.

## QA
- Red first, seen locally, not in CI: `ModuleNotFoundError: No module named 'temporal_gate'`.
- The job's own steps, taken from the workflow file and run here with other names and ports: PostgreSQL 17.11, the pinned Temporal image, and the test passed in 20.4 s (`temporal gate OK: ... passed on a real server`, exit 0). Without the address: `go test` says PASS, the gate says `skip`, exit 1. With the server stopped: exit 1.
- One difference: the pgsodium image could not be built here (`apk` has no network in this sandbox), so a local image of the same PostgreSQL version stood in. `core.yml` builds that image from the same Dockerfile on every run.
- Hand mutants, 18 of 18 killed: a skip, a failure, an absent test, another package's test, a broken log line or an empty list accepted; the constant not followed; a gate hidden in a helper; no gated test at all; two images, or one with no digest; in the workflow: the check dropped, no address, no time limit, `continue-on-error`, a second pin, a last job that is skipped or that accepts a cancelled run.
- Known gap: a test that reads the address through a helper in another file is not found. A helper in the file that names the setting is refused.

## Pre-work for the next agent
- Exact next step: push, read the job `core-temporal` in CI; SR reads the workflow and the Founder approves it (A2164, A2172).
- Not proven by this job: mutual TLS to Temporal; a worker restart in the middle of `EscalateCase` (the question of 23 December is still open: the timer's workflow is the one restarted here).
- Files to read first: `.github/workflows/core-temporal.yml`, `tools/ci/temporal_gate.py`.
- Do not touch: the image pin outside `docker-compose.yml`.

# Session 2026-12-25 13:55 WAT · STM-04 · G2 · two gaps in the tests of the gate (SR2 on noema#1843)

## Session summary
- What changed: tests only, in `tools/ci/test_temporal_gate.py`. The `check` command must end 1 when it finds a problem, and the change filter must start the real run for a change under `services/core/`. Both hand mutants (return 0; the path dropped from the filter) survived before and are caught now.
- Risks, debt entries, conflicts: none.

## Pre-work for the next agent
- Exact next step: read the `core-temporal` check at this head.
