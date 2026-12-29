# EXE-19: the live worker's protections, and removing the unused buildWorker

Date: 2026-12-24 · Owner: HO (A1979; EL built #1694 and #1695) · Status: In progress (three draft pull requests; the Steward owns tasks.csv)

- **Authority:** A1893 (the Architect, 24 Dec 2026, interim, relayed; not yet committed by the Steward), and the Founder's order of 24 Dec 2026, "Build protections first". tasks.csv has no EXE-19 row yet; the Steward adds it.
- **EL ruling of 24 Dec 2026** on a STOP in this session: a missing `NOEMA_TEMPORAL_SHUTDOWN_DRAIN_MS` is a named gap (reading (a), A486, as applied in the committed `DEC-2026-11-23-architect-rulings-a561-a580`), not an error. Stack the protections on #1679 and gate its lapse activities too.
- **REQ:** REQ-EXE-005, REQ-EXE-006, REQ-VER-004, REQ-OPS-003. **SoT:** INV-07, INV-30, AGENT-08, AGENT-16.
- **Pull requests:** PR A `feat/EXE-19-live-worker-protections` (#1694), stacked on #1679. PR B `refactor/EXE-19-remove-buildworker`, stacked on PR A.

## Audit (AGENTS §3a), against `feat/AMB-05-lapse-and-resume` at `e30d1d159` (#1679, itself on top of `main`)

| What is needed | What the base already has | What was missing, and where it is built |
|---|---|---|
| 1. A deadline on every activity port call (REQ-EXE-005, AGENT-16) | Only the unused `buildWorker` (`wire_worker.go:106-142`) wrapped its three ports. `buildComposedWorkerWith` (`compose.go`) passed `acts` to `startWorker` unwrapped, and #1679's lapse activities are registered through `more` with no wrapper at all. | `activityBound` and eight bounded ports in `wire_worker.go`. `buildComposedWorkerWith` wraps the escalation's six ports, and wraps every `more` registration through `gatedRegistry`. |
| 2. A shutdown drain (REQ-EXE-006, INV-07) | `RunningWorker.Stop` (`worker_run.go`) stopped and closed at once. | `RunningWorker.Stop` shuts its `activityGate` first. It waits for at most the drain bound, then reports `ErrWorkerDrainTimeout`. |
| 3. No activity after Stop (AGENT-08, INV-07) | Nothing on the live path. | `activityGate.enter` returns `ErrWorkerStopping` once the gate is shut. |
| 4. The drain setting is required when a worker is configured (AGENT-16) | Never read on the live path. `deploy/compose/bench-stack.yml:188` sets it to 30000, and that is the only profile that configures a worker (netcheck `profiles.py:265` expects it). | `envWorkerShutdownDrain` is added to `workerSettings` and to `workerMissing`'s required list, so a missing drain is a named gap (A486). `checkWorkerSettings` validates a present value with `readMillis`, so an invalid one is fatal and named without its value (A469). There is no default. |
| 5. A missing Executor, Reader or Issuer is refused before a dial | Nothing on the live path, for either the seam or `built`. An activities value of an unknown type also went unchecked. | `buildComposedWorkerWith` names the missing port, and `gatedRegistrations` does a dry run over `noRegistry`. Both happen before the dial. |
| 6. Readiness after a worker dies or stops | The live path exits instead (A442). | **Not in scope. Open for a ruling (EL).** |

No live-path code was changed beyond these five items. The following are unchanged: a gap is not an error (A486); errors name a setting and never a value (A469, A477); a worker that cannot start is an error (A442); the fatal exit path (`fatalChans`, `RunningWorker.Fatal`); and `startWorker`.

## Overlaps (AGENTS §3b)

- `compose.go`: #1679 (stacked on, so not a conflict), #1676, #1670, #1666, #1637, #1630, #1625, #1621, #1610, #1589, #1588 and #1548.
  - Only #1679 changes `buildComposedWorkerWith`.
  - #1630 and #1621 change the `p.Handler` and `p.Close` lines of `newProcess`. This PR does not touch them.
- `worker_run.go`: #1679 (`startWorker` gains `more`). This PR changes only `RunningWorker` and its `Stop`.
- `wire_worker_ports.go`: #1625, #1622, #1588, #1584 and #1464.
  - PR A does not touch the file.
  - PR B deletes only `fatalReporter`, the last three lines. The nearest hunk in another PR is `@@ -162,7` in buildEscalatePorts (#1622, #1588, #1584), which changes line 165.
- `buildEscalatePorts` and its tests are untouched; HO owns them.

## Red, then green

- **Red:** `f4433fb62`, pushed alone, with only `worker_protections_test.go`. Locally, all 8 new tests fail and nothing else does. The CI result is in the PR body.
- **Green:** `f543d94f4`.
- **Test fixtures changed (no assertion edited):**
  - `mcWorkerEnv` (`main_compose_worker_test.go`) gains `NOEMA_TEMPORAL_SHUTDOWN_DRAIN_MS: "30000"`.
  - `mcWorkerDeps` gives its activities probe ports, because `&workflows.EscalateActivities{}` with no ports is now refused (item 5).
  - The new `TestAMissingDrainBoundIsAGapNamedByReadyz` deletes the drain from `mcWorkerEnv`.
  - Before the fixture change, these existing tests failed only because the fixture lacked the drain or the ports:
    - `TestTheProcessFatalChannelsAreTheWorkersAndRecoverys`
    - `TestAnActivityTimeoutNotAboveTheRunTimeoutIsRefused`
    - `TestTheStartDeadlineBoundsTheDial`
    - `TestMainStartsTheConfiguredWorkerOnTheConfiguredQueueAndStopsItOnce`
    - `TestAConfiguredWorkerThatCannotStartIsAnErrorAndDialsNothing`
    - `TestTheProcessReadinessNamesAMissingWorkerAndTheProcessStopsARunningOne`
    - `TestAProcessWithAWorkerThatDoesNotStartIsNotComposed`

## Adversarial QA

**Hand mutants.** Each mutant is applied to the green code, `go test ./cmd/core/` is run, and the mutant is reverted. Every mutant was caught.

| Mutant | Caught by |
|---|---|
| M1: `activityBound.call` sets no deadline | TestEveryLiveActivityPortCallIsBoundedByTheActivityTimeout (and the old TestEveryActivityPortIsBoundedByTheConfiguredTimeout) |
| M2: `shut` does not wait for in-flight calls | TestLiveStopDrainsAnInFlightActivityBeforeStoppingTheWorker, TestLiveStopGivesUpAfterTheDrainBound (and the two old drain tests) |
| M3: `enter` does not refuse after shut | TestNoLiveActivityReachesItsPortAfterStop (and the old TestNoActivityStartsAfterStop) |
| M4a: the drain is not in `workerMissing`'s required list | TestAMissingDrainBoundIsAGapNamedByReadyz |
| M4b: `checkWorkerSettings` does not validate a present drain | TestAnInvalidDrainBoundIsFatalAndNamedWithoutItsValue |
| M5: no reader-port check | TestALiveWorkerMissingAPortIsRefusedBeforeADial |
| M6: `more` passed to `startWorker` ungated (`_ = gated`) | TestEveryLiveActivityPortCallIsBoundedByTheActivityTimeout, TestNoLiveActivityReachesItsPortAfterStop |
| M7: `rw.gate = gate` dropped | TestLiveStopDrainsAnInFlightActivityBeforeStoppingTheWorker, TestLiveStopGivesUpAfterTheDrainBound, TestNoLiveActivityReachesItsPortAfterStop |
| M8: an unknown activities value registered raw | TestAnActivityTheGateDoesNotKnowIsRefusedBeforeADial |
| M9: the escalation activities registered unwrapped | TestEveryLiveActivityPortCallIsBoundedByTheActivityTimeout, both TestLiveStop tests, TestNoLiveActivityReachesItsPortAfterStop |

**Boundary and fault cases.**
- An invalid drain value is tested in five forms: 0, negative, text, a decimal, and an overflow. Each is tested both with the other settings complete and with the address only.
- The drain setting alone is an incomplete worker (a gap).
- A missing port is tested for the seam and for `built`.
- An unknown activities type is tested.
- Stop is called twice.
- Stop runs with an activity in flight, and with one hung past the bound.
- Every activity is called after Stop.
- Every port call is made from a context with no deadline of its own.
- `go test -race` passes on the new tests.

**Try-to-break pass.**
- **An activity added later through `more` would escape the gate.** It is refused before the dial unless the gate knows its type.
- **An activity that hangs would hold the process.** The drain bound gives up and reports it, and the worker is stopped all the same.
- **A retry that arrives after Stop is refused.** It never reaches the port, so nothing is written after shutdown begins (AGENT-08).
- **Clock skew has no effect.** The bound is a context timeout, not a wall-clock comparison. `context.WithTimeout` is the one the existing drain already used, and the `clock` lint passes.
- **Wrong tenant and wrong identity are not reachable.** The gate holds no tenant and no identity, and the ports keep their own checks.
- **The goroutine `shut` starts** to wait for in-flight calls ends when they end, and every port call carries the activity deadline. This is the same as buildWorker's code.

**Checks.**
- `gofmt -l ./cmd`, `go vet ./cmd/core/`, `go build -o /dev/null ./cmd/core` and `go test ./cmd/core/...` all pass.
- `tools/lint/run.py`: lint OK.
- `tools.packcheck.test_manifest -k hard_code`: OK.
- Neutrality guard: exit 0.
- gitleaks, run over the base `..HEAD`: no leaks.
- No `testdata/rapid` file, and no staged file over 1 MB.

## Test map (for PR B, which removes buildWorker and its tests)

Line numbers are on PR A's head.

| Old test (file on the base) | New home | Note |
|---|---|---|
| TestNoTemporalSettingsBuildNoWorkerAndReadinessNamesIt (wire_worker_test.go) | `main_compose_worker_test.go:80` TestWithNoTemporalSettingThereIsNoWorkerAndNoDial; `:120` TestTheProcessReadinessNamesAMissingWorkerAndTheProcessStopsARunningOne | already covered on main |
| TestAStartedWorkerIsReadyAndAStoppedOneIsNot (wire_worker_test.go) | `worker_run_fatal_test.go:89` TestAStoppedWorkerIsNotReadyAndNilIsNotReady; `:37` TestTheHandleDeliversTheSDKFatalErrorOnceAndReadinessFlips; the stop-once events in `main_compose_worker_test.go:67` | item 6, ruling pending; live behaviour is exit (A442) |
| TestAWorkerThatDoesNotStartIsNotReady (wire_worker_test.go) | `main_compose_worker_test.go:90` TestAConfiguredWorkerThatCannotStartIsAnErrorAndDialsNothing; `worker_run_test.go:97` TestAWorkerThatDoesNotStartClosesItsConnection | already covered on main |
| TestAMissingPortOrBadSettingIsRefusedBeforeADial (wire_worker_test.go) | ports: `worker_protections_test.go:343` TestALiveWorkerMissingAPortIsRefusedBeforeADial (new). Bad setting: `main_compose_worker_test.go:90`, `main_compose_worker_gap_test.go:102` TestAPresentButInvalidWorkerSettingIsFatalEvenWithAMissingOne | ports moved in PR A |
| TestEveryActivityPortIsBoundedByTheConfiguredTimeout (wire_worker_test.go) | `worker_protections_test.go:183` TestEveryLiveActivityPortCallIsBoundedByTheActivityTimeout | moved; it now covers all eight ports |
| TestTheRegisteredActivitiesAreTheWorkflowsOwnType (wire_worker_test.go) | `worker_test.go:139` TestTheWorkerRegistersExactlyWhatTheWorkflowsPackageDeclares | already covered on main |
| TestStopDrainsInFlightActivitiesBeforeStoppingTheWorker (wire_worker_ports_test.go) | `worker_protections_test.go:207` TestLiveStopDrainsAnInFlightActivityBeforeStoppingTheWorker | moved. Its readiness part is item 6. |
| TestStopGivesUpAfterTheDrainBound (wire_worker_ports_test.go) | `worker_protections_test.go:251` TestLiveStopGivesUpAfterTheDrainBound | moved |
| TestNoActivityStartsAfterStop (wire_worker_ports_test.go) | `worker_protections_test.go:278` TestNoLiveActivityReachesItsPortAfterStop | moved; it now covers all eight activities |
| TestDrainBoundIsRequiredWhenAWorkerIsConfigured (wire_worker_ports_test.go) | absent: `worker_protections_test.go:294` TestAMissingDrainBoundIsAGapNamedByReadyz; invalid: `:324` TestAnInvalidDrainBoundIsFatalAndNamedWithoutItsValue | The old test asserted an **error** for an absent drain. A486 replaces that with a **named gap**. The property kept is "no worker starts without a drain bound". |
| TestAWorkerThatDiesOnItsOwnIsNotReady (wire_worker_ports_test.go) | `worker_run_fatal_test.go:37` TestTheHandleDeliversTheSDKFatalErrorOnceAndReadinessFlips | item 6, ruling pending; live behaviour is exit (A442) |

## PR B: what is removed (no behaviour change)

- `wire_worker.go`: `buildWorker`, and `workerHandle` with its `Stop`, `watch` and `Readiness`. File and `activityGate` comments now name the live path.
- `wire_worker_ports.go`: `fatalReporter`, the last three lines. Its only user was `buildWorker`.
- `wire_worker_test.go`: removed. It held the six buildWorker tests and the helpers `probeExecutor`, `probeReader`, `probeIssuer`, `seenCtx`, `capWorker`, `capConn`, `newCap`, `dialOf` and `goodPorts`.
- `wire_worker_ports_test.go`: removed the five buildWorker tests (drain, give up, refusal, drain setting, death) and their helpers `blockingExecutor`, `startBlocked`, `fatalConn` and `drainWorker`. The buildEscalatePorts and route-issuer tests are untouched.
- `compose.go`: the doc comment of `buildComposedWorker` named it `buildWorker`. This is a wording fix only.
- Kept, because the live path uses them: `workerPorts` (returned by buildEscalatePorts), `activityGate`, `activityBound`, the bounded ports, `gatedRegistry`, `envWorkerShutdownDrain`, `ErrWorkerStopping` and `ErrWorkerDrainTimeout`.
- The non-test diff of PR B adds only comment lines. `go test ./cmd/core/...` is green.

## Follow-ups

- **Closed by #1739 (A1984).** Drain timeout ignored on close. `processCloser` (`compose_surfaces.go:153`, outside the allowlist) calls `rw.Stop()` and drops its `ErrWorkerDrainTimeout`. EL accepted this as it is on 24 Dec 2026. Making the timeout reach a log needs `compose_surfaces.go` on a card.
- **Closed by A1984 and #1739:** exiting is correct, and `/readyz` refuses while the process stops. Item 6. Readiness after a worker dies or stops. The live path exits instead (A442).

# Session 2026-12-24 10:30 WAT · EXE-19

## Session summary
- **What changed:**
  - #1694 (PR A): one `activityGate` on the live worker, covering the deadline, the drain, the refusal after Stop, the drain setting and the port checks.
  - PR B: removes `buildWorker`.
- **Why:** A1893, and the Founder's order "Build protections first". The five protections existed only in the unused `buildWorker`.
- **Risks, and how they are contained:**
  - A future activity could bypass the gate. Unknown types are refused before the dial.
  - Every existing worker test fixture now needs the drain and real ports. Only fixtures were changed, and they are listed above.
- **Tests added:** 8 in `worker_protections_test.go`, citing REQ-EXE-005, REQ-EXE-006, INV-07, AGENT-08, AGENT-16, A486 and A469.
- **Regression cases added:** the same 8 tests. Each fails on the base, at the red commit.
- **Debt entries:** none.
- **Conflicts raised:** A486 against the brief's safer reading for a missing drain. This session raised it as a STOP. EL ruled for reading (a), the named gap, which is the committed rule.

## Pre-work for the next agent
- **Exact next step:** EL reviews both drafts. #1679 merges, then PR A, then PR B. If #1679 moves, merge its branch into PR A and PR A into PR B, with no rebase.
- **Open questions:** item 6 (EL, for the Architect).
- **Files to read first:** `services/core/cmd/core/compose.go` (`buildComposedWorkerWith`), `wire_worker.go`, `worker_run.go`, `worker_protections_test.go`.
- **Do not touch:** `buildEscalatePorts` and its tests (HO), `compose_surfaces.go`, `deploy/`.

# Session 2026-12-24 15:35 WAT · EXE-19 (HO): a logged drain timeout, and /readyz while stopping (#1739)

Branch `feat/EXE-19-stopping-readiness`, stacked on #1695. Authority: A1984 and A1979 (interim, recorded in docs#433), item 11 of HO's order.

## Audit of #1694 and #1695 against the tasks.csv row

| done_when | Evidence | Result |
|---|---|---|
| The old buildWorker is gone | `git grep -n 'buildWorker\b'` finds only one comment in `worker_protections_test.go` | met, in #1695 |
| In a pull request that changes nothing else | The list of test names of #1694's head and #1695's head differs by exactly the 11 buildWorker tests; the non-test diff only deletes, and rewords comments | met |
| Every test it carried is listed by name with its new home | 11 removed, 11 rows in the test map. Each named new test exists and passes at `fb4f746c6` (17 tests run by name with `-v`, all PASS) | met by name, with three assertions lost (below) |

Read assertion by assertion, not only by name, three properties had no test on the live path. All three are restored here:

| Old test | Assertion that was lost | New test (`stopping_test.go`) |
|---|---|---|
| TestEveryActivityPortIsBoundedByTheConfiguredTimeout | a port's error reaches the caller | TestEveryLiveActivityPassesItsPortsErrorOn (all eight ports). With the error swallowed in `boundedExecutor`, no test already on the base failed |
| TestStopDrainsInFlightActivitiesBeforeStoppingTheWorker | Stop reports no error after a full drain | TestADrainThatFinishesInTimeLogsNothing |
| the same test, and TestAStartedWorkerIsReadyAndAStoppedOneIsNot | readiness is false from the moment Stop begins | TestReadyzRefusesWhileTheDrainRunsAndAfterIt. This was a real defect: `/readyz` answered 200 during the drain |

A1981: EXE-19's red commit `f4433fb62` was run again alone. All 8 tests fail; the result is on #1694.

## What is built

| Requirement | Where | Proof |
|---|---|---|
| A drain that ends by its limit is logged once, through the redactor, naming the setting and no value | `worker_run.go` `reportDrain`, called by `Stop`; `compose.go` gives the worker the process's clock and logger (`plug`), so every path that stops it reports | TestADrainThatEndsByItsTimeLimitIsLoggedOnce |
| A drain that finishes logs nothing | the same | TestADrainThatFinishesInTimeLogsNothing |
| `/readyz` refuses from the moment shutdown begins, before the drain, and never goes back | `stopping.go`; `compose.go` (the handler and Close) | TestReadyzRefusesFromTheSignalOn, TestReadyzRefusesWhileTheDrainRunsAndAfterIt, TestReadyzNeverComesBackUnderConcurrentStops, TestACheckInFlightWhenTheStopBeginsDoesNotReportReady |
| The same with no signal: a dead worker, a failed listener | `stopping.go` `server`; `main.go` | TestAFatalErrorStillExitsNonZeroAndReadyzRefusesBeforeTheServerStops, TestTheProcessesOwnServerBeginsTheStop |
| A signal during start-up | `stopping.go` reads the process's context | TestAProcessStoppedDuringItsStartIsNeverReady |
| Exit with an error when the worker dies: unchanged (A1984) | `compose_surfaces_serve.go`, not edited | the fatal-error test above, with the older TestAFatalErrorShutsTheServerDownAndExitsNonZero |
| `/healthz` unchanged | not edited | asserted in every `spWantStopping` |

## Red, then green
- **Red:** `e8a7c91b8`, `stopping_test.go` alone. 6 of its 8 tests fail, locally and in CI (job `tests (2)`, check run 159495361352); first failing assertion `stopping_test.go:138: drain lines []; want exactly one`. TestADrainThatFinishesInTimeLogsNothing and TestEveryLiveActivityPassesItsPortsErrorOn pass on the base: they are guards.
- **Green:** `924160a4a`. It also adds two tests that name new code and so could not be in the red: TestACheckInFlightWhenTheStopBeginsDoesNotReportReady and TestTheProcessesOwnServerBeginsTheStop.
- **Second red and green (SR's note: the tests waited on real time):** `ed6c6221d`, then `9f815b3c2`. The drain now takes its limit from the process's clock. Three tests fail on the red with "the drain never waited on the process's clock". The tests hold no sleep and no poll: a drain announces itself through the simulated clock, and its limit passes when the test advances that clock. The one real timer left is a one-minute guard that ends a test which would otherwise hang.

## Hand mutants (20, all built, all caught)
No log; a log on every stop; the logger not plugged; the line without the setting; the drain error dropped; a full drain reported as a timeout; Close that does not begin the stop; Close that begins it last; the signal ignored; the flag ignored; no look after the inner check; no look before it; the server stopped before the flag; a fatal error that exits zero; `/readyz` not wrapped; the executor's error swallowed; the server not wrapped; the clock not passed to the drain; half the drain's limit; no wait at all.

A first idea, wrapping the server in `main.go`, could not be tested, so the server is now made by `Process.server`.

## Boundary cases and try-to-break
- Close twice and four at once with a signal and eight readers (race detector): one stop, one line, no return to ready.
- A readiness check already running when the stop begins refuses; it is asked again after it answers.
- While stopping, the inner check is not asked, so no closed pool and no dependency is touched.
- Clock: the drain's limit is `clock.After`. The system clock's `After` is a monotonic timer, so a jump of the wall clock does not move it.
- Load: the six tests of the first red and TestADrainThatFinishesInTimeLogsNothing, 20 times each with `-race` and six busy loops on four cores (load average 11 to 15): 140 runs, 0 failures, 0 data races.
- Wrong tenant and wrong identity are not reachable: the flag holds neither, and the test's tenant, grant and address do not reach the line.

## Overlaps
- **#1621 (OBS-05, IO).** It conflicts with this stack in `compose.go` already without this pull request (#1679 changed the line next to it). The resolution is one line: `newMux(p.stopping.readiness(ctx, withLiveDependencies(withSurfaceReadiness(...), d, c, rw)), api)`, with `stopping` outermost. A trial merge with that line builds and passes the stopping, readiness and dependency tests of `cmd/core`; the trial was thrown away.
- **#1630 (OBS-06)** changes the `serve` call in `main.go`, which this pull request does not touch, and the `p.Close` line of `compose.go`, which it does.
- **`main` at `ac3e6da5c`.** The stack conflicts with it in one file, `services/core/workflows/README.md`, which only #1679 changes. No EXE-19 pull request touches it, so `main` is not merged here: that would put all of `main` in this pull request's diff. A trial merge (thrown away) builds, and the worker, stopping and readiness tests of `cmd/core` pass.

## Not done, and limits
- The public listener closes before the worker drains, as before. From outside, a probe sees 503 only until the listener closes, then no connection. Keeping it open for a while would need a new time limit, which nobody has given.
- An activity that outlives the drain still runs until its own deadline while the pools close, as before.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- **Exact next step:** merge order #1679, #1694, #1695, #1739.
- **Files to read first:** `services/core/cmd/core/stopping.go`, `worker_run.go`.
- **Do not touch:** `buildEscalatePorts` (EXE-16).

# Session 2026-12-26 12:00 WAT · EXE-19 (EL's findings, on the G2 release)

The Founder ordered on 26 Dec 2026 that this starts now, stacked on noema#1830, without waiting for it to merge (A2191 had it wait for noema#1670 and noema#1679).

## Audit
| Item | On `release/G2-core` | Missing |
|---|---|---|
| noema#1694, noema#1695 and noema#1739 | whole: each head is an ancestor of the branch | nothing |
| EL on noema#1694: a port that is added later must not be lost by the bound | `TestTheBoundOfTheActivitiesKeepsEveryPort` (G2) | nothing |
| EL on noema#1694: the log line of a drain that gave up | `reportDrain` (noema#1739) | nothing |
| EL on noema#1694: say that a registration runs twice | no | the comment, here |
| EL on noema#1739: a gate with no clock panics when it is shut | no | the constructor and its test, here |

## Session summary
- What changed (PR links): this pull request. `newActivityGate` is the one way a gate is made; it refuses no clock and a drain bound that is not positive. `plug` keeps the gate's clock when it is given none.
- Why: a stop that panics would drop the writes in flight (REQ-EXE-006, INV-16).
- Risks, and how they are contained: none seen. The composition already passes a clock and a checked bound, so no running process changes.
- Tests added (REQ, INV, US or EC IDs): `TestAGateThatCouldNotBeShutIsNotMade`, `TestPluggingNoClockKeepsTheGatesOwn` (REQ-EXE-006, INV-16, AGENT-16). Red: `ebfee910e0ad9d5c9b39847b8a83dfefae416cfc`.
- Regression cases added: the two tests.
- Hand mutants (4, all caught): no clock check; no bound check; a bound of zero allowed; `plug` takes any clock.
- Overlaps: `compose.go` and `wire_worker.go` are G2's (noema#1830), so this is stacked on it.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when noema#1830 has merged, retarget this to `main`, then close noema#1694, noema#1695 and noema#1739 with a link to noema#1830.
- Open questions (owner): SR's condition 2 on noema#1739, a write still running when the drain gives up fails as the pools close and is left to the recovery of unknown outcomes (HO). It was so before EXE-19.
- Files to read first: `services/core/cmd/core/wire_worker.go`.
- Do not touch: `buildEscalatePorts`' successors in `compose_governed.go` (EXE-16).

# Session 2026-12-26 19:49 WAT · EXE-19 (a write still in flight when the drain gives up; SR's condition 2 on noema#1739)

## Audit
| Item | On noema#1871 | Missing |
|---|---|---|
| A drain that gives up is logged and the worker is stopped | yes | how many calls were inside |
| The calls still inside when the pools close | run on to their activity's own deadline (240 s on the bench stack; the drain is 30 s) | their end, here |
| What a write cut off this way is recorded as | `OUTCOME_UNKNOWN` (`TestADispatchTheCallerCancelsDoesNotCountAgainstTheTarget`), then read back by recovery | nothing |

## Session summary
- What changed (PR links): this pull request. When the drain gives up, the gate ends the context of every call still inside, before the process closes the pools. The log line says how many.
- Why: such a call could still send a write that the process could no longer record, and could hold a pool's close open (REQ-EXE-006, INV-07, AGENT-08).
- Risks, and how they are contained: a call that had sent its write is cut while it waits for the answer. Its outcome is unknown, which recovery reads back; it is never sent again. The same call lost its pools before this change.
- Tests added (REQ, INV, US or EC IDs): five in `drain_cancels_test.go` (REQ-EXE-006, INV-07, AGENT-08, AGENT-13). Red: `663e93ef8b02cb3a58fd31782846fd882aa84bac`.
- Tests changed after the red: the log's count is read as text, because the redacting logger writes numbers as text; two checks read the gate directly so that they do not depend on timing.
- Regression cases added: the five tests.
- Hand mutants (8, all caught): the calls are not ended; the call does not follow the gate; the reason is lost; the calls are ended when the stop begins; the count never falls; it never rises; a call that left at the limit is reported; every call is ended at once.
- No limit is added or changed (AGENT-16). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read. It merges after noema#1871.
- Open questions (owner): none.
- Files to read first: `services/core/cmd/core/wire_worker.go`.
- Do not touch: the drain setting.

# Session 2026-12-26 22:35 WAT · EXE-19, what the target holds when a drain gives up (HO; Codex's review of noema#1899)

## Session summary
- What changed (PR links): tests only, on this pull request. Codex: an ended call does not prove that the target did not commit; tell a write ended before it was sent from one ended after, by the target's own effects, and check every activity.
- Tests added (REQ-EXE-004, REQ-EXE-006; INV-03, INV-07, AGENT-07, AGENT-08): `drain_effects_test.go`, over the composed Execution side, PostgreSQL and the synthetic target's process.

| The drain gives up | The target holds | The Record |
|---|---|---|
| before the spend | nothing | no attempt |
| after the spend, before the write is sent | nothing | one attempt; recovery writes `OUTCOME_UNKNOWN` |
| while the target works on the write (a real lock in its database) | nothing or the one effect | the same |
| after the target made it, before the receipt | the one effect | the same |

  In each case the gate takes no further call and the grant, presented again, sends nothing. `TestAShutGateStopsEveryPortOfEveryActivity` calls every method of the nine ports of both activity types.
- Hand mutants (2, both caught): the call does not follow the gate; one port goes round the bound.
- Regression cases added: the same. Risks, debt entries, conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read. It merges after noema#1871. BO2's noema#1901 drains the same worker on `main`; whichever merges second takes the other in (AGENTS section 3b).
- Open questions (owner): none.
- Files to read first: `services/core/cmd/core/wire_worker.go`.
- Do not touch: the drain setting.

# Session 2026-12-29 · EXE-19 · #1899 rebuilt on main's lapse ports (HO)

## Session summary
- What changed ([noema#1899](https://github.com/Noemai-org/noema/pull/1899)): retargeted to `main` ([noema#1871](https://github.com/Noemai-org/noema/pull/1871) merged), `main` merged in (one comment-only conflict in `wire_worker.go`). The production change is unchanged: a drain that gives up ends the calls still inside (`activityGate.over`, `drainTimeout`).
- The tests no longer build on `main` because the case system took `workflows.GrantExecutor`, `EscalateActivities` and `boundedExecutor` with it (A2309). Rebuilt on the lapse ports, which are the worker's only activity ports now: `drain_cancels_test.go` uses a held `LapseApplier` through `boundedLapseApplier`; `wire_worker_ports_kept_test.go` covers the two lapse ports. `drain_effects_test.go` keeps its Controller rig (target holds, `DISPATCH_ATTEMPTED`, recovery, no resend) and calls the Controller through `activityBound.call`, since the worker has no external write port on `main` now; it pins the composition for any later write port.
- Attack: hand mutant (the drain no longer ends its calls, `g.giveUp` removed) turns `TestADrainThatGivesUpEndsTheCallsStillInside` red ("nothing ended it"); restored, green. The Postgres rig test `TestWhatTheTargetHoldsWhenADrainGivesUpOnAWrite` passes.
- AGENTS 3b, [noema#1901](https://github.com/Noemai-org/noema/pull/1901) (BO2, `fix/EXE-drain-on-stop`): it touches `worker_run.go`, `main.go`, `worker_dial.go` and adds `serve_drain.go`. It starts the drain on a stop signal; this PR ends what the drain gives up on. They are complementary, not duplicates, so neither folds into the other. The overlap is `worker_run.go` (`Stop` and `reportDrain`); the PR that merges second merges `main` and resolves it (A2237).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: merge `main` just before the Founder merges; run `go test -run 'Drain|ShutGate|KeepsEveryPort' ./cmd/core/`.
- Do not touch: `activityGate.shut` ordering.
