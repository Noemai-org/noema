# EXE-19: the live worker's protections, and removing the unused buildWorker

Date: 2026-12-24 · Owner: EL · Status: In progress (two draft pull requests; the Steward owns tasks.csv)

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

- **Drain timeout ignored on close (owner EL).** `processCloser` (`compose_surfaces.go:153`, outside the allowlist) calls `rw.Stop()` and drops its `ErrWorkerDrainTimeout`. EL accepted this as it is on 24 Dec 2026. Making the timeout reach a log needs `compose_surfaces.go` on a card.
- **Item 6 (owner EL, for a ruling).** Readiness after a worker dies or stops. The live path exits instead (A442).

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
