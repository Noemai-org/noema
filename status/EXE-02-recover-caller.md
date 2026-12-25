# Session 2026-12-24 · EXE-02 follow-up: the caller of the Execution sweeper (A2030; IO, slice 3a of A2003)

All data is SYNTHETIC. Branch `feat/EXE-02-recover-caller` from `origin/main`. Tier 1 (`execution/`, `cmd/core` composition). Owner: IO slice agent (Claude).

## Session summary
- What changed: `Controller.Recover` (PERD 27.1 sweeper: a spent attempt with no receipt gets one OUTCOME_UNKNOWN receipt, never a dispatch) had no caller. This PR adds `RecoverAged` (the same sweep for attempts spent at least a minimum age ago), `RecoveryLoop` (a loop that calls it every required interval, per tenant, under a required deadline) and its composition in `cmd/core` with two required settings and no default.
- Why: A2030 (Architect's ruling of 24 Dec 2026, interim): "the recovery sweeper gets a caller with a REQUIRED interval; check G2's RCV-02 first, build only if missing". Found by PLT-12 (Finding 2 of `status/PLT-12.md`).
- Tests added (REQ-EXE-006, REQ-OPS-003, REQ-RCV-002; INV-07, INV-12, AGENT-07, AGENT-13, AGENT-16, EC-E09): `execution/controller/recover_loop_test.go`, `cmd/core/compose_execrecovery_test.go`, `cmd/core/compose_execrecovery_wiring_test.go`.
- Conflicts raised: none. Debt entries: none written.

## Audit (AGENTS 3a): A2030 against `main` `b46cbf030` and the open PRs, 24 Dec 2026
| done_when item (A2030) | what `main` and the open PRs satisfy | what is missing |
|---|---|---|
| the recovery sweeper has a caller | `execution/controller/recover.go:13` defines `Recover`; `git grep "\.Recover("` on `origin/main` outside `_test.go` finds only `orchestrator/recovery/recover.go:145` (the investigation recovery, an unrelated `Activity.Recover`); no composition calls it | a caller |
| the caller has a REQUIRED interval, no default | nothing | the settings and the refusal |
| G2's RCV-02 first | `status/RCV-02.md` and the open PRs #1543 (recovery budget property), #1659 (an acknowledged write with no effect goes to a person), #1534/#1554 (audits): RCV-02 is the recovery BUDGET gate (`execution/recovery`, REQ-RCV-003), not the Execution sweeper; none touches `execution/controller/recover.go`, `cmd/core/compose*.go` for a sweeper, or names a sweeper caller (file lists of #1543 and #1659 read; titles of all open PRs searched for recover, sweep, RCV) | built here |

Overlap (AGENTS 3b): open PRs touching `cmd/core/compose.go` and `execution_side.go`: #1548, #1588, #1589, #1625, #1630 (the Steward's table of 23 Dec, A1795). My edits there are one block in `newProcess` (6 lines), one struct field and one field of `Process`; the later PR to merge merges `main` in. New behaviour is in new files.

## Plan (before editing)
1. Red: `RecoverAged` and `RecoveryLoop` with stubs that do nothing, and their tests. Green: the code.
2. Red: the composition (`compose_execrecovery.go` stub) and its tests. Green: settings, gaps, start, wiring (one small final commit).
3. Hand mutants for each layer.

## The design, and the choices that were not obvious
- **The loop is the caller; the interval and the deadline are required settings with no default** (`NOEMA_EXECUTION_RECOVER_INTERVAL_MS`, `NOEMA_EXECUTION_RECOVER_TIMEOUT_MS`, whole positive milliseconds). With the Execution side built and one missing, `/readyz` names it ("execution recovery: NAME missing", fixed text, no value) and no loop runs; present and invalid stops the process naming the setting, never the value. With no Execution side there is no gap of this component (the side's own gaps say why).
- **Minimum age = the larger of the side's own required Execute timeout** (`NOEMA_EXECUTION_EXECUTE_TIMEOUT_MS`) **and the worker's activity timeout** (`NOEMA_TEMPORAL_ACTIVITY_TIMEOUT_MS`, when set; see the 2026-12-25 section), not a new number. Why a minimum age at all: `Ledger.Dispatching` lists every spent attempt with no receipt, with no age. Run at the interval, `Recover` would also take an attempt a LIVE Execute is still dispatching and write OUTCOME_UNKNOWN for a write that is about to be receipted. A live Execute cannot outlast its own context's bound (the Execute timeout) and a workflow activity cannot hold a write past the activity timeout, so an attempt at least the larger of the two old has no live holder. The consequence of a premature sweep is still only OUTCOME_UNKNOWN and never a resend (INV-07, no new grant), so the margin is for the quality of the receipt, not for safety. **Clock skew:** `spent_at` is written from the core's clock (`ledger/spend.go:116`, the same clock interface as the cutoff), so the two agree; only a skew between core replicas could move the cutoff, and no margin is added. A margin on top is a Founder value and none is added (AGENT-16).
- **Each tenant is swept through its own Controller, on that tenant's own execution login** (INV-12): `Recoverers` is keyed by tenant and an unknown tenant is refused at start. One tenant's failure is logged (tenant and error class, never the text, AGENT-13) and does not stop the others or the next round. A sweep that wrote receipts is logged at warn with the tenant and the count: each is an attempt a process died holding.
- **Clock interface only** (`platform/clock`): a jump of many intervals runs one round; a step back runs nothing (`Manual` ignores it).
- **Not done (stated):** (1) nothing alerts beyond the log lines; a metric or alert rule for "receipts written by the sweeper" is OBS's. (2) The loop starts its first round after one interval; a startup pass is not added (a required interval is the Founder's number to choose; a shorter one covers a restart). (3) The settings are not in `deploy/compose/bench-stack.yml` nor `deploy/compose/netcheck/profiles.py` (below).

## For the Integration Owner: deploy files (not edited: `deploy/` is outside my allowlist)
- `deploy/compose/bench-stack.yml` (core service environment) and `deploy/compose/netcheck/profiles.py` (the bench profile, next to `NOEMA_OUTCOME_WATCH_SWEEP_MS`) need the two settings with bench values labelled SYNTHETIC. Until they carry them, `TestTheWholeCoreComposesWithEverySettingAndSeamAndReadyzReportsNoGap` supplies SYNTHETIC `60000` and `5000` itself, only when the file has none (`compose_full_test.go`, `fullEnv`), so the file's own value wins once it is added. A real tenant's values are the Founder's: none is proposed here (no measurement exists; AGENT-16).
- Without the two lines the bench core is NOT ready (`/readyz` names the setting), so GW1 on `bench-gw1-stack` needs them before it runs on a head that contains this PR.

## Red first
- `729bab5e7` (`RecoverAged` and `RecoveryLoop` stubs): `go test ./execution/controller -run 'TestRecoverAged|TestTheRecoveryLoop|TestARecoveryError|TestAClockJump|TestACancelDuring'` FAIL: `TestRecoverAgedLeavesAYoungAttemptAndReceiptsAnOldOne` (exactly the minimum age and older: receipt not written), `TestRecoverAgedRefusesAMissingMinimumAgeAndANoDeadlineContext`, all ten subtests of `TestTheRecoveryLoopRefusesAnyMissingRequiredPart` (`Run = <nil>; want ErrRecoveryLoopConfig`), and the four loop tests (nothing was called).
- `dc8ee71bf` (composition stub): `TestTheExecutionSweeperSettingsAreRequiredAndNamedWhenMissing`, `TestAnInvalidSweeperSettingNamesTheSettingAndNeverTheValue`, `TestASideWithNoExecuteTimeoutBuildsNoSweeper`, `TestTheStartedSweeperUsesTheSettingsAndLogsWithoutTheErrorText`, `TestAStartWithoutARequiredPartIsRefused` FAIL.
- The wiring tests (`compose_execrecovery_wiring_test.go`) and `TestTheMinimumAgeIsTheSidesExecuteTimeout` were written with the green, after the mutants W1 to W4 and P1 asked for them; their kills are in the table below.
- Red not observed in CI (A770); local runs. The IO re-runs the two reds (A1981).

## Hand mutants (each applied alone, the named tests run, the edit reverted)
| # | Mutant | Killed by |
|---|---|---|
| L1 | the age boundary excludes an attempt of exactly the minimum age (`Before` instead of `!After`) | `TestRecoverAgedLeavesAYoungAttemptAndReceiptsAnOldOne` |
| L2 | no age filter (`|| true`) | the same test (young case) |
| L3 | no check of a positive minimum age; L3b: the cutoff added instead of subtracted | `TestRecoverAgedRefusesAMissingMinimumAge...`; the first test |
| L4 | a nil or absent sweeper is not refused (`r == nil` unchecked; the whole check removed) | `TestTheRecoveryLoopRefusesAnyMissingRequiredPart` (nil-call panic, and a hang until the test timeout for the whole-check removal) |
| L5 | a sweep error swallowed | `TestARecoveryErrorIsReportedAndTheOtherTenantsAreStillSwept` |
| L7 | no deadline on a tenant's sweep | `TestTheRecoveryLoopSweepsEveryTenantInOrderEachRoundUnderItsOwnDeadline` |
| L8 | every tenant swept through the first tenant's sweeper | the order test and the error test |
| L9 | cancel not checked between tenants | `TestACancelDuringARoundStopsBeforeTheNextTenant` |
| L10 | `OnWritten` called with no receipt written | `TestARecoveryErrorIsReportedAndTheOtherTenantsAreStillSwept` |
| W1 | the gaps not added to `/readyz` | `TestTheWholeCoreWithoutASweeperSettingIsNotReadyAndNamesIt` |
| W2 | the loop not stopped with the process | `TestTheWholeCoreStartsTheExecutionSweeperWhenBothSettingsAreGiven` (5 s wait for `Done`) |
| W3 | the failure channel not watched | the same test |
| W4 | the loop not kept on the process | the same test |
| P1 | minimum age = the interval | `TestTheMinimumAgeIsTheSidesExecuteTimeout` |
| P2 | gaps named even with no side | `TestNoExecutionSideMeansNoSweeperAndNoGapOfItsOwn` |
| P3 | the error text logged | `TestTheStartedSweeperUsesTheSettingsAndLogsWithoutTheErrorText` |
| P4 | a tenant added that the Controllers do not have | the same test and `TestAStartWithoutARequiredPartIsRefused` (panic on a nil map) |

## Adversarial QA checklist (what I ran)
- [x] Hand mutants: the table above, all killed.
- [x] Faults: wrong tenant (each tenant through its own sweeper only; an unknown tenant refused at start), replay (a second sweep writes nothing because `Recover` lists only attempts with no receipt: existing behaviour, covered by the existing sim and crash suites, NOT newly tested here), concurrency (`-race` on both packages; the loop runs one round at a time), crash (the stranded attempt is the crash at `PointAfterSpend`), a slow or lying clock (the age filter: exactly the minimum, one nanosecond younger, spent in the future; clock jumps and a backward step), a failing sweeper (reported, the others run), a cancelled context mid-round.
- [x] Try-to-break: a loop with a guessed interval (refused: required); a sweep of an attempt still in flight (left until the Execute timeout has passed); an error that quotes a card-like number (not logged); a value echoed in a setting error (never).
- [x] `git diff --stat origin/main..HEAD` inside the allowlist: `execution/controller/{recover.go,recover_aged.go,recover_loop.go,README.md}` and tests, `cmd/core/{compose.go,compose_surfaces_serve.go,execution_side.go,compose_execrecovery.go}` and tests, this file. No `deploy/`, `.github/`, contracts, packs, migrations, adapters.
- [x] gofmt (Go 1.24.13), `go vet`, golint `[]`, `neutrality_guard.py` exit 0 (after renaming a test type: the first draft used a banned term), gitleaks, trace check: see the PR.

## Index rows to add (for the IO)
- `services/core/execution/controller/README.md` is updated in this PR (a module README).
- `docs/architecture.md`: `execution/controller/recover_loop.go` and `cmd/core/compose_execrecovery.go` -> REQ-EXE-006, REQ-OPS-003, REQ-RCV-002 -> SoT 27.1 (PERD), INV-07, EC-E09.
- `services/core/cmd/core` settings list: `NOEMA_EXECUTION_RECOVER_INTERVAL_MS`, `NOEMA_EXECUTION_RECOVER_TIMEOUT_MS` (required, no default).
- `docs/runbooks/failure-modes.md` (PLT-12, #1617): the line "the sweeper has no caller" is stale once this merges; #1617 owns the file.

## Open questions (Founder)
1. The interval and the deadline (and any skew margin on the minimum age) for a real tenant are the Founder's: none is proposed. The bench values are SYNTHETIC.
2. Should the sweeper's write count raise an alert (a receipt written means a process died holding an attempt)? Today it logs at warn.

## Pre-work for the next agent
- Exact next step: the IO adds the two settings to the bench files; SR reads the Tier 1 diff; after #1617 merges, its runbook line is updated.
- Do not touch: the order in `RecoveryLoop.one` (written count reported before the error).

# Session 2026-12-25 · EXE-02-recover-caller (IO: the bench values, A2128, A2147)

## Session summary
- What changed: the Founder approved the bench values (A2147; the Architect's text for #1748, A2128). `deploy/compose/bench-stack.yml` now carries `NOEMA_EXECUTION_RECOVER_INTERVAL_MS=60000` and `NOEMA_EXECUTION_RECOVER_TIMEOUT_MS=5000`, labelled SYNTHETIC, in the bench core's environment only. `deploy/compose/netcheck/profiles.py` pins both (BENCH_CORE_SETTINGS) with four mutant rows (each setting removed; each value changed). The minimum age is the existing Execute timeout; no number was added.
- Red first: commit `3f88ace98` pinned the values in profiles.py and test_profiles.py while the bench file lacked them: `python3 -I deploy/compose/netcheck/profiles.py` listed the core as missing both ("the core's NOEMA_EXECUTION_RECOVER_INTERVAL_MS is '', the Architect's bench value is '60000'") and `test_the_execution_sweeper_settings_are_pinned_and_only_in_the_bench_setup` failed. The green commit adds the two lines to bench-stack.yml.
- Placeholder: `fullEnv`'s SYNTHETIC stand-in for the two settings is removed, only because a new test (`TestTheBenchComposeFileSuppliesTheSweeperSettingsAndTheBaseFileDoesNot`) proves bench-stack.yml supplies them and that `fullEnv` takes them from it (it fails with the bench file at the previous head: "is "", want "60000"").
- A real tenant has no default: `docker-compose.yml` (the base, used by dev, ci and demo) and every other compose file carry neither name (the netcheck test and the Go test both assert it); the existing tests `TestTheWholeCoreWithoutASweeperSettingIsNotReadyAndNamesIt` and `compose_execrecovery_test.go` ("both missing", "interval missing", "timeout missing") show the core is NOT READY (/readyz 503 naming the setting, no loop) without them. Stated exactly: the core with a side built reports a gap in /readyz; it does not exit at start (the design of #1748).
- Risks: `deploy/` is Tier 1 (SR reads). Files in deploy/: `deploy/compose/bench-stack.yml`, `deploy/compose/netcheck/profiles.py`, `deploy/compose/netcheck/test_profiles.py`.

## 2026-12-25 · the activity timeout joins the minimum age (SR blocking finding, EL P1/P2, A2209)
- Finding (SR at `0f843cec`, EL at `95e7e414`): the workflow path (`EscalateActivities` with `bridge.GrantExecutor`) is bounded by `NOEMA_TEMPORAL_ACTIVITY_TIMEOUT_MS`, which may exceed the Execute timeout, so the sweeper could write OUTCOME_UNKNOWN over a write a live activity still held (EC-E09).
- Red first (own commit): `TestTheMinimumAgeCoversTheActivityTimeoutWhenTheWorkerIsConfigured` (45 s activity vs 17 s Execute gave 17 s) and `TestAMalformedActivityTimeoutIsRefusedByName`.
- Fix: `executionRecoveryPlan` reads the activity timeout; minimum age = `max(Execute timeout, activity timeout)`; with no worker configured it is the Execute timeout alone. No new setting, no new number (AGENT-16). A malformed value is refused by name, never by value.
- EL P2: the status text called `spent_at` the database's clock; it is the core's clock (`ledger/spend.go:116`), the same interface as the cutoff. Text corrected above.
- Local: the new tests and the sweeper settings tests pass; the package's Postgres tests need pgsodium (not run locally; CI runs them).
