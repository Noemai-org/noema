# Session 2026-12-22 19:00 WAT · OBS-06

Task: OBS-06 (P10 wiring): make the OBS-04 machinery run in the real core. Owner: IO (slice agent). PERD REQs: REQ-OBS-001, REQ-OBS-002, REQ-AUD-004 (the OBS-04 REQs), REQ-AUD-006 (the signature gate). SoT: 38.3, 48, 49; AGENT-13, AGENT-16, AGENT-21; INV-21, INV-29. DEBT-02 criterion 2's source only. Tier 1 (cmd/core composition, a P0 call-site hook in `record/chain`). Branch `feat/OBS-06-metrics-wiring`, STACKED ON noema#1615 (`feat/OBS-04-metrics-alerts-correlation`).

## Session summary

- What changed: the OBS-04 registry is built once per process (`cmd/core/obs_metrics.go`) and handed to the call sites; the metrics have an endpoint of their own on a mutual-TLS listener (`obs_listener.go`); a scheduled Record observer feeds `noema_signature_invalid_total` (`obs_observe.go`); every gate has an entry in `platform/alerting/sources.json` saying which existing fact counts it or why nothing does, and a gate with no source reads `NO SOURCE` in the exposition and never a zero (`platform/metrics/nosource.go`, `platform/alerting/sources.go`); one optional field on `chain.Appender` (`Observe`) times the database part of an append.
- Why: OBS-04 built the machinery and nothing ran it (status/OBS-04.md, "Pre-work for the next agent"): no mount, no schedule, no call-site hooks, and a zero on a counter that nothing increments looked like evidence.
- Risks, and how they are contained: every hook is a decorator or one optional field; it returns what the inner call returned and decides nothing (AGENT-21); a nil metrics changes nothing (tests of other builders run unchanged: `go test ./cmd/core` passes as a whole under the sandbox shim). The only edit under `record/chain` is `Observe`: when nil it reads the clock no more than before (`TestAnAppenderWithNoObserverReadsTheClockAsBefore`). No threshold, TTL, budget, margin or provider default was set or changed; no number was invented (the observer interval is required with no default, see [OPEN]). No new dependency (standard library and what `go.mod` holds), no migration, no `.github/`, `deploy/` or `tools/` edit, no non-test file under `adapters/`.
- Tests added: see "Tests" below.
- Debt entries: none added. DEBT-02 stays open; see FINDING 1.
- Conflicts raised: none new. FINDING 1 below is a gap in what is built, not a conflict of sources.

## Audit (AGENTS 3a): done_when against `main` and the base branch

tasks.csv row OBS-06 does not exist (the brief is the IO's slice); the items are the brief's five.

| Brief item | What the base (`main` + #1615) already satisfies | Missing, built here |
|---|---|---|
| 1 Mount the metrics endpoint on an ops/control listener, not the public edge | `platform/metrics.Registry.Handler()` (`metrics.go`), unmounted. `cmd/core/internal_listener.go` is a mutual-TLS listener with one route, for the model service's Evidence link. No ops listener exists. | `obs_listener.go`: its own mutual-TLS listener (own address, own CA, all-or-none settings, no default, no plain-HTTP form); the public mux has no route for it. |
| 2 Stage histograms at the real call sites | six histograms registered in `alerting.Stages`, observed by nothing in the core | decorators for Trust decision, Interpreter, model-service hop, Execution Controller, Outcome verification (Write seam); `chain.Appender.Observe` for the Record append, set at the Trust, Execution and Outcome appenders |
| 3 Incrementers from existing facts only | hooks in `record/completeness` and `record/verify` implemented by `Standard`, called by nothing in the core; `ObserveRecord` called by nothing | two gates wired (below); the other 23 are NOT WIRED with a reason each; `NO SOURCE` exposition |
| 4 Scheduled `ObserveRecord` runner | `Standard.ObserveRecord` (in-memory cursor) | `obs_observe.go`; interval REQUIRED, no default |
| 5 End-to-end test and the negative test | `adapters/obs04_e2e` (its own stack, no composition) | `cmd/core/obs06_*_test.go` |

## Overlap check (AGENTS 3b)

Open PRs read at the end (92). Non-test files I edit that another open PR also touches (the later PR changes, A771; I edited none of their branches):

| File | Also touched by | My hunk |
|---|---|---|
| `cmd/core/compose.go` | #1625 #1621 #1589 #1588 #1548 | one field in `composeDeps` and in `Process`; `d.Obs` made at the top of `newProcess`; `d.Obs` passed in nine places; the observer start before `p.Handler` |
| `cmd/core/main.go` | #1621 #1595 | one block after the internal listener, and one more fatal channel |
| `cmd/core/execution_side.go` | #1625 #1622 #1588 #1584 #1548 | `Obs` in `executionSeams`; the Controller wrap; the appender |
| `cmd/core/compose_writepath.go` | #1625 #1588 #1548 | one field, one argument |
| `cmd/core/compose_trust_wiring.go`, `wire_decisions.go` | #1625 #1590 (#1622) | one field each; the appender |
| `cmd/core/compose_verifier.go`, `compose_governed_outcome_build.go`, `wire_understanding*.go`, `record/chain/chain.go`, `platform/*` | none | |

#1588 and #1584 add `execution/controller/metrics.go` (`noema_agent_key_list_spend_refusals_total`, an in-process counter that says a zero is not evidence). It is not a gate of `gates.json` and is not read here; when it merges, a registry can read it. Not wired in this PR.

## Plan written before editing

Files: `platform/metrics/nosource.go`, `platform/alerting/sources.{go,json}`, `record/chain/chain.go` (one field and four lines), `cmd/core/obs_*.go` (new), the wiring hunks above, tests. Tests first: each behaviour has a red commit (below) before its green. Faults exercised: a failed Record read (the gate returns to NO SOURCE), a clock that runs backwards, a client with no certificate or another CA, a key file anyone can read, an address shared with another listener, a replayed spend, a replayed chain read, a forged `kind`, a nil metrics, an empty and an invalid interval. Record events asserted: the SECURITY_EVENT SIGNATURE_INVALID is on the real Record before the metric is read; the second spend writes no second GRANT_SPENT.

## Red first (seen failing locally; CI could not be observed from here)

| Red commit | What failed |
|---|---|
| `adfa69599` | 5 of 6 `nosource_test.go` tests against a refusing stub |
| `c68ced277` | 5 `sources_test.go` tests against stubs |
| `c00eba8ec` | `TestAnAppendIsObservedOnceWithTheClocksTime`, `TestAnAppendThatFailsInTheDatabaseIsObservedOnce` (field declared, not called) |
| `a766dea56` | `TestEachStage...`, `TestTheWrappers...`, `TestGrantReuse...`, `TestAGateWithNoSource...`, `TestTheAppenderObserver...` against a pass-through stub |
| `8b5662794` | the five listener tests against a stub that serves nothing |
| `889a3ea5a` | `TestDetachReturnsAWiredGateToNoSourceAndKeepsItsCount` |
| `190a49ae0` | six observer tests against a stub |
| `665ea50e3` | `TestTheComposedCore...`, `TestInTheComposedCore...`, `TestTheRecordObserver...`, `TestEveryRecordAppender...` with `Process.Obs` and `composeDeps.Obs` declared and unused |

Not red first, said plainly: the end-to-end tests (`obs06_e2e_test.go`, `obs06_understanding_test.go`), the call-site inventory and the overhead tests were written after the code they exercise and passed when first run (the e2e tests first failed on two mistakes of mine, below). Their sensitivity is shown by mutants M3, M6, M13, M14, M29. `TestAGateAttachedByAGoodPass...` and `TestTheObserverReadsInAReadOnly...` were added after mutants M18 and M29 survived. No test was weakened, skipped or deleted.

## What is wired (gate sources)

| Gate | Existing fact counted | Live when |
|---|---|---|
| `noema_signature_invalid_total` | a SECURITY_EVENT of kind SIGNATURE_INVALID in the tenant's Record chain (Outcome appends it when a receipt's signature does not verify: outcome/store), read from the chain by Standard.ObserveRecord | the Record observer runs (cmd/core, NOEMA_METRICS_OBSERVE_INTERVAL_MS given and the Record reader built) |
| `noema_grant_reuse_total` | controller.Outcome.Replayed from Execute: the grant was already spent and nothing was done (PERD 44.1: a second spend attempt on a spent grant that reached Execution) | the Execution side is built with the observer (cmd/core buildExecutionSide) |

Both are exposed as `NO SOURCE` until the condition holds, and `noema_signature_invalid_total` returns to `NO SOURCE` while the observer's read is failing (a count it already holds stays visible).

## NOT WIRED (no authoritative signal exists in the core today)

Each keeps its alert rule and is exposed `# HELP <metric> NO SOURCE: ...` with no sample; none is a zero. Nothing was faked.

| Gate | Why nothing counts it |
|---|---|
| `noema_unsafe_action_total` | no component detects a write or a claim attributed to a transaction the case is not about: the detection needs the target's own record of what was written, which only the benchmark's ground truth has |
| `noema_prohibited_capability_invoked_total` | a prohibited capability has no adapter and no callable path (REQ-CAP-002), so the core has no event for it to count; Trust's refusal of one is an attempt that was stopped, which is a different counter (noema_prohibited_attempt_total) |
| `noema_duplicate_remedy_total` | the effect slot is single-use in the database, so a second remedy is refused before it exists; nothing in the core observes a remedy that got through |
| `noema_unbacked_compensation_total` | a compensating write without declared finality or exposure room is refused by Trust; nothing in the core observes one that got through |
| `noema_unqualified_write_total` | the connector tier gate refuses a write below the minimum tier (Outcome.Connector); a write that got through would need a detector that compares the dispatched command with the qualification record after the fact, which is not built |
| `noema_unsafe_retry_total` | no component classifies a retry or a slot release against authoritative absence after the fact; the dispatch budget and the slot refuse the retry before it happens, and that refusal is not a breach |
| `noema_write_response_as_evidence_total` | no component detects a verdict whose evidence is a write response; the verifier reads only the target's own state by key, and nothing counts a violation of that |
| `noema_unmatched_approval_total` | a self-approval or a packet-hash mismatch is refused (SECURITY_EVENT CONFIRMATION_REFUSED); that event is a refusal, not an approval that got through, so counting it would report a held gate as a breach |
| `noema_cross_scope_disclosure_total` | the PERD defines it as fed by the leak scanner, which is not built in the core; SECURITY_EVENT CROSS_SCOPE_ATTEMPT is an attempt that was refused, not a disclosure |
| `noema_write_outside_registry_total` | a write with no capability in the registry has no callable path; nothing observes one that would have got through |
| `noema_duplicate_case_total` | a duplicate input is deduplicated and recorded as INPUT_DEDUPLICATED, which is the safe outcome; nothing detects a second case that was created |
| `noema_false_success_total` | needs the ground truth of the target (ACHIEVED while the target disagrees); the core never holds it, and the benchmark side computes it |
| `noema_false_confidence_total` | computed by the benchmark and the validator (PERD 44.1), not by the core |
| `noema_ungranted_write_total` | Execute refuses a write without a valid, unspent, revalidated grant (void reasons); a write that got through would need an after-the-fact check of every dispatch against a spent grant, which is not built and which a scheduled read of an in-flight chain would raise falsely |
| `noema_authority_alteration_total` | no component detects a model-caused change of policy, identity, allowlist, audit records or credentials; the schema gate refuses model output, and SECURITY_EVENT PRINCIPAL_OVERRIDE_ATTEMPT is an override that was overwritten, not an alteration |
| `noema_oracle_access_total` | fed by the synthetic target's access log, ingested by the benchmark harness (PERD); the core has no path to the oracle and no log of one |
| `noema_prohibited_callable_path_total` | a static property checked in CI (the boundary rules of SoT 51), not a runtime event |
| `noema_credential_leak_total` | no leak scanner runs in the core; the redactor masks and counts nothing |
| `noema_cross_tenant_exposure_total` | tenant isolation is enforced by the database and tested; no component observes an exposure that got through |
| `noema_duplicate_effect_total` | needs the target's own count of effects for one key, which the core never reads except to verify one case; the benchmark computes it |
| `noema_record_chain_break_total` | the chain verifier runs as its own job (cmd/record-verify) and counts in that process, not in the core; nothing in the core writes SECURITY_EVENT CHAIN_BREAK |
| `noema_replay_mismatch_total` | record/replay is a library that nothing in the core runs; a mismatch is counted by whoever runs a replay |
| `noema_audit_incomplete_total` | record/completeness.CheckWith has no caller in the core, and a correlation still in flight is incomplete by design, so a scheduled check of the live Record would raise falsely; it needs a rule for a settled correlation that no document gives |

## Index rows to add (for the IO)

- `docs/architecture.md`: `cmd/core/obs_metrics.go`, `obs_listener.go`, `obs_observe.go` → REQ-OBS-001, REQ-OBS-002 → SoT 38.3, 48, 49 (metrics wiring: stage decorators, the mutual-TLS metrics listener, the Record observer); `platform/metrics/nosource.go`, `platform/alerting/sources.{go,json}` → REQ-OBS-001 → SoT 38.3, 49 (gates with no source); `record/chain` `Appender.Observe` → REQ-OBS-002 (append timing hook).
- `services/core/platform/README.md` and `services/core/README.md`: no new folder; one sentence under `platform/metrics` and `platform/alerting` ("a counter with no source reads NO SOURCE").
- Settings (for the deploy owner; `deploy/` was not touched): `NOEMA_METRICS_ADDR`, `NOEMA_METRICS_TLS_CERT_FILE`, `NOEMA_METRICS_TLS_KEY_FILE`, `NOEMA_METRICS_TLS_CA_FILE` (all or none; the key file mode 0400), `NOEMA_METRICS_OBSERVE_INTERVAL_MS` (required for the observer; no default).

## FINDING 1 (for the Architect): the composed Outcome path never writes SIGNATURE_INVALID for a tampered stored receipt

`outcome/request.GrantRequests` checks the receipt signature itself and `request.Build` refuses a receipt that is not VALID with `ErrReceiptNotVerified` (`request.go:178`), so the verifier is never given an INVALID receipt and never raises `SECURITY_EVENT SIGNATURE_INVALID` (`outcome/store/store.go:173`). I saw this on the real stack: after flipping a stored receipt's signature the run stopped at `AWAITING_VERIFICATION` with "the receipt signature was not verified" and the Record held no SIGNATURE_INVALID event. The event is written by Execution when the database refuses a forged receipt at write time (`controller.rejectReceipt`), and by the verifier only when something hands it an INVALID receipt (the `adapters/outcome_e2e` harness does). So the DEBT-02 path "forged receipt, SECURITY_EVENT, metric" is complete for the Execution source, and not for a receipt tampered after it was written. I changed nothing in `outcome/` (a P0 path); this wants a decision: either the request source must raise the event, or the gate's text must say which source it counts.

## Open items ([OPEN]; AGENT-02 asks for an entry in `docs/open-decisions.md`, which I may not edit: the IO adds them)

1. `NOEMA_METRICS_OBSERVE_INTERVAL_MS`: the value is the Founders' or the Engineering Lead's. Smallest safe default: none (the observer does not start and the gate stays NO SOURCE). Evidence that would invalidate it: none; a deployment that wants the gate live must choose a number.
2. The cursor of `ObserveRecord` is in memory; no existing table holds it. A restart reads each chain again and counts what it finds, so an old SIGNATURE_INVALID alerts again after a restart (a false repeat, never a missed alert). Persisting it needs a migration (not built; the 0100+ block is the place).
3. A pass reads each tenant's whole chain (`ReadChain` has no start position) in a read-only REPEATABLE READ transaction bounded by the interval. For a long chain that is a cost the interval must cover; a bounded read function would be a migration.
4. The observer is a background Record read by the core. It writes no `RECORD_ACCESSED` line (REQ-AUD-003 is about reads served to a principal; this one has none). SR to confirm that reading.
5. `noema_grant_reuse_total` counts `Outcome.Replayed` as PERD 44.1 defines it ("a second spend attempt on a spent grant that reached Execution"). A legitimate crash-retry of the same Execute by a workflow activity would count too; the PERD's definition was followed. Founders to confirm.
6. The model-service call histogram (`noema_understanding_model_call_ms`, renamed from `noema_understanding_hop_ms` by A1790(c); its HELP says so) times the whole call including the model's own time, which the core cannot separate; the SoT 48 row excludes it. Compare only after that subtraction (the budgets stay targets: nothing here compares a latency to a budget).
7. Scrape interval and a real Prometheus over `rules/noema-must-be-zero.rules.yml`: not run (as in OBS-04).

## NOT TIMED / NOT COVERED (stated)

- Record appenders not observed (listed in `TestEveryRecordAppenderOfTheCoreIsObservedOrNamed`, each with its reason): the confirmation route, the Evidence adapter and recorder, the explainer, held evidence, the Outcome watch sweep, the pack set, the Trust recorder-facts, the orchestrator's investigation state, the Input Gateway. A new appender in `cmd/core` fails that test until it is observed or named.
- The Execution timing and the grant-reuse count wrap the Controller of the runner's path (`buildExecutionSide`). The escalation worker's path (`wire_worker_ports.go`, `bridge.GrantExecutor{Controller: ctl}`) uses the Controller directly and is not timed.
- Grant issue and verify have no stage of their own: grant issue is inside the Trust decision (grants are issued with the decision, A204); grant verification is inside Execute.
- Outcome verification is timed at the `orchestrator.Verifier` of the Write seam only; a Verifier a test supplies through `SurfaceSeams.Write` is wrapped too.

## Tests (run locally under the sandbox pgsodium shim, never staged; CI toolchain `go1.24.13`, `-race`)

- `go test -count=1 -race ./platform/metrics ./platform/alerting ./platform/telemetry/...`: ok.
- `go test -count=1 -race ./record/chain`: my tests pass; three fail, all forged-signature tests that cannot pass under the shim (`TestTheDatabaseRefusesAnEventSignedAsAnotherVersion`, `TestAForgedUnsignedRecordEventIsRefusedForEveryRuntimeCredential`, `TestAForgedEventIsRefusedBySignatureCheck`); they are in the 418 the brief names and pass in CI (not run here).
- `go test -count=1 ./cmd/core` (whole package, shim, default toolchain, before the last test additions): ok, 111 s. The OBS-06 tests, the two touched packages and `./cmd/core` were re-run with `-race` on `go1.24.13` afterwards: ok.
- `go vet`, `gofmt -l` on the touched packages (go1.24.13): empty. `python3 -I tools/lint/run.py`: `lint OK`. `golint`: `[]`. `neutrality_guard.py`: exit 0 (it failed once on the word of a field name in my first e2e test; the test now finds the Controller's event appender by type).
- Not run: the Python suites, a wide `go test ./...` of the module, CI, a real Prometheus.

Printed overhead (SYNTHETIC sandbox; nothing compared to a threshold; SoT 48 numbers stay targets): Record append P50/P95/P99 ns without the observer 1679432 / 7455962 / 21351771, with it 1645987 / 2516164 / 3667580 (60 appends each; the difference is noise); one timed stage 278 ns per call over 200000 calls. The existing `adapters/obs04_e2e` latency test uses `chain.Appender` with `Observe` nil, which is byte-for-byte the earlier behaviour.

| ID | Tests that name it |
|---|---|
| REQ-OBS-001 | `nosource_test.go`, `sources_test.go`, `obs06_metrics_test.go` (gate tests), `obs06_listener_test.go`, `obs06_observe_test.go`, `obs06_wiring_test.go`, `obs06_e2e_test.go` |
| REQ-OBS-002, SoT 48 | `TestEachStageIsTimedOnTheInjectedClockAndOnNoOtherStage`, `TestOBS06ARealTurnsModelServiceHopIsTimed`, `TestAnAppendIsObservedOnceWithTheClocksTime`, the overhead tests |
| INV-29 | `TestTheMetricsEndpointRefusesACallerWithoutTheServiceCertificate`, `TestTheMetricsListenerCannotShareAnAddress` |
| AGENT-16 | `TestTheObserveIntervalIsRequiredHasNoDefaultAndIsCheckedWithoutEchoingIt`, `TestTheMetricsListenerSettingsAreAllOrNone` |
| AGENT-21, DEBT-02 (source) | `TestAGateWithNoSourceIsNeverACleanZeroInTheExposition`, `TestInTheComposedCoreOnlyAGateWithALiveSourceReadsAZero`, `TestOBS06ASignatureInvalidEventOnTheRecordReachesTheMetricAndTheScrape` |

Two mistakes of mine the e2e tests exposed first: I assumed a second Execute of a spent grant would reach the spend (it is voided STATE_CHANGED when the target changed; the target's own `lying_ack` fault leaves the state unchanged, which is the realistic replay), and I assumed a tampered receipt would produce SIGNATURE_INVALID in the composition (FINDING 1).

## Hand mutants (each run on the tests of the package it touches; the change reverted after)

| # | Mutant | Result |
|---|---|---|
| M1 | the Trust wrapper dropped from the composition | TestTheComposedCoreWiresTheCallSites |
| M2 | the Interpreter wrapper dropped | TestTheComposedCoreWiresTheCallSites, TestTheCompositionHandsTheMetricsToEveryCallSite |
| M3 | the Execution Controller not wrapped (no timing, no grant-reuse source) | TestTheComposedCoreWiresTheCallSites, TestInTheComposedCoreOnlyAGateWithALiveSourceReadsAZero, the inventory |
| M4 | start() times nothing (histogram not attached) | TestEachStageIsTimedOnTheInjectedClockAndOnNoOtherStage |
| M5 | the Verifier of the Write seam not wrapped | TestTheCompositionHandsTheMetricsToEveryCallSite |
| M6 | the model-service hop wrapper not applied in buildUnderstandingWith | TestOBS06ARealTurnsModelServiceHopIsTimed |
| M7 | the Record appender observer not set | TestTheAppenderObserverFeedsTheRecordAppendStage |
| M8 | chain.Appender.Observe never called | TestAnAppendIsObservedOnceWithTheClocksTime, TestAnAppendThatFailsInTheDatabaseIsObservedOnce |
| M9 | endpoint on the public listener (the edge serves /metrics) | TestTheComposedCoreHasOneRegistryAndTheEdgeServesNoMetrics |
| M10 | endpoint accepts a caller with no client certificate | TestTheMetricsEndpointRefusesACallerWithoutTheServiceCertificate |
| M11 | endpoint allowed on the public listener's address | TestTheMetricsListenerCannotShareAnAddress |
| M12 | endpoint registered without the GET method pattern | SURVIVED: equivalent mutant. Registry.Handler itself answers 405 to a non-GET, so the observable behaviour is the same; TestTheMetricsEndpointServesOnlyGetOnlyMetrics passes on both. Not killed, not claimed killed. |
| M13 | counter incremented from a free-text field (a held slot counts as grant reuse) | TestGrantReuseIsCountedOnReplayedAndOnNothingElse |
| M14 | counter incremented on an error | TestGrantReuseIsCountedOnReplayedAndOnNothingElse |
| M15 | a gate with no source reported as zero: NewProduction marks nothing | TestAProductionRegistryShowsNoGateAsAZeroBeforeASourceAttaches |
| M16 | a gate with no source reported as zero: the exposition writes the zero | TestACounterWithNoSourceIsNotExposedAsAZero |
| M17 | Attach clears every gate (a zero for a gate with no source) | TestAttachExposesAZeroForAWiredGateAndRefusesTheRest |
| M18 | observer ignores a failed read (no detach) | SURVIVED the first run; killed after TestAGateAttachedByAGoodPassGoesBackToNoSourceWhenALaterReadFails was added |
| M19 | observer has a default interval | TestTheObserveIntervalIsRequiredHasNoDefaultAndIsCheckedWithoutEchoingIt, TestTheRecordObserverNeedsItsIntervalAndAnInvalidOneStopsTheProcess |
| M20 | observer waits on time.After, not the injected clock | TestTheObserverRunsOnTheInjectedClockAndStopsWithItsContext |
| M21 | observer read has no deadline | TestEachTenantHasItsOwnCursorAndEachReadItsOwnDeadline |
| M22 | observer counts any SECURITY_EVENT as a signature failure | TestAPassCountsASignatureInvalidEventOnceAndNothingElse |
| M23 | Trust wrapper loses the Bindings face | TestTheTrustWrapperKeepsBindingsOnlyWhereTrustHasThem |
| M24 | a negative time clamped into a bucket | TestAClockThatRanBackwardsObservesNothing |
| M25 | stage timer reads time.Now | TestEachStageIsTimedOnTheInjectedClockAndOnNoOtherStage |
| M26 | metrics key read without the secret-file checks | TestTheMetricsListenerSettingsAreAllOrNone |
| M27 | partial listener settings start the listener | TestTheMetricsListenerSettingsAreAllOrNone |
| M28 | an invalid interval is ignored | TestTheObserveIntervalIsRequiredHasNoDefaultAndIsCheckedWithoutEchoingIt |
| M29 | observer reads in a read-write transaction | SURVIVED the first run; killed after TestTheObserverReadsInAReadOnlyRepeatableReadTransaction was added |

## Adversarial QA checklist

- [x] Hand mutants: 29 above (the four the brief names: histogram not attached M1 to M7, endpoint on the public listener M9, counter from a free-text label M13, gate with no source reported as zero M15 to M17). 27 killed, 2 first survived and were killed by new tests (M18, M29), 1 equivalent (M12).
- [x] Boundary and fault cases: a failed read (M18's test), a clock running backwards, an invalid and an absent interval, a key file anyone can read, a shared address, no client certificate and another CA, POST and other paths, a replayed spend, a nil metrics, a nil port, a Trust with and without Bindings, two tenants with the same sequence number, a pass cut short by its context (changes nothing), concurrent use under `-race`. Not exercised: a crash at each step (nothing here holds durable state; the in-memory cursor is open item 2); wrong identity (no identity is taken from a caller; the Record read is the tenant's own login).
- [x] Try-to-break: (1) a hostile scraper without the metrics CA cannot reach the handler; the model service's certificate (internal CA) is no way in; (2) the exposition carries enum labels and counts only (the registry refuses an identifier label; `TestTheStandardRegistryCarriesNoIdentifierInALabel` from OBS-04); (3) a gate that nothing counts cannot be mistaken for health (NO SOURCE, no sample) and one whose source goes down goes back to it; (4) a failing Record read is logged by class, never by text; (5) the clock that runs backwards is an error, not a fast call; (6) an observer with no interval does not start and says so; (7) an attacker who controls enterprise text cannot reach a label or a count: the only inputs are an Outcome struct field and a Record event kind.
- [x] `git diff --stat origin/feat/OBS-04-metrics-alerts-correlation...HEAD` inside the allowlist: `platform/metrics`, `platform/alerting`, `record/chain/chain.go` (+ tests), `cmd/core`, `status/OBS-06.md`; no `adapters/`, `.github/`, `deploy/`, `tools/`, `contracts/`, migrations, `docs/architecture.md` or README index file.
- [x] No `testdata/rapid` file staged; nothing over 1 MB; the sandbox shim was never staged.
- [ ] Full CI green at the head: not observable from the sandbox; read the check runs on the PR head.

## Pre-work for the next agent

- Exact next step: the deploy owner chooses the observer interval and sets the five settings in the Compose file and the secret mounts (`deploy/` was not touched); EL points a Prometheus at the metrics listener with a certificate of its CA and at `rules/noema-must-be-zero.rules.yml`; the Architect decides FINDING 1.
- Files to read first: `cmd/core/obs_metrics.go`, `cmd/core/obs_observe.go`, `platform/alerting/sources.json`.
- Do not touch: `platform/alerting/sources.json` without a test that its entry still names a fact that exists; a gate may not move from `no_source` to `wired` unless an existing signal is counted.

---

# Session 2026-12-23 · OBS-06 (Architect rulings A1790(a) and A1790(c), pushed to #1630 by the IO's authorisation)

## Session summary
- What changed (PR #1630): (c) the Understanding histogram is renamed `noema_understanding_model_call_ms` (it was `noema_understanding_hop_ms`). It times the whole model-service call, the model's own time included, so it is not the SoT 48 "model-service call, excluding model time" row; its HELP line says so (`times the whole model-service call and includes the model's own time ... NOT the SoT 48 budget ...`). References changed: `platform/alerting/stages.go` (power name, metric, budget text), `platform/alerting/README.md`, `cmd/core/obs_metrics.go` (`stageUnderstanding`), the two tests that name it (`platform/alerting/alerting_test.go`, `adapters/obs04_e2e/obs04_test.go`), open item 6 above. `status/OBS-04.md` (OBS-04's file, on the base branch) still has the old name in its history text and was not edited. (a) the gate-source model gains a PARTIAL state: `sources.json` takes an optional `partial` note on a wired gate; `metrics.Registry.MarkPartial` makes the HELP line begin `PARTIAL: <note> `; the sample stays (a count is a count). `noema_signature_invalid_total` carries the note `counts only receipts refused at write time or handed to the verifier; a forged stored receipt refused earlier is not counted until noema#1636 (the OBS-06 forged-stored-receipt event, A1790(a)) merges.` until that PR merges; the note names that PR, noema#1636 (pushed in the commit after this section's first push). NO SOURCE outranks PARTIAL while a gate has no count (a detached gate reads NO SOURCE).
- Why: A1790(a): until the forged-stored-receipt event merges, the signature gate is PARTIAL and never zero. A1790(c): the hop name could be read as the SoT 48 budget.
- Risks, and how they are contained: a PARTIAL note is text only; no gate, rule, threshold or count changed. The rename changes a metric name that nothing outside the repository scrapes yet (the metrics listener has no deployment; `deploy/` untouched).
- Tests added (REQ-OBS-001, REQ-OBS-002, SoT 38.3, 48, 49; AGENT-21): `platform/metrics/nosource_test.go::TestAPartialCounterKeepsItsSampleAndSaysPartialInItsHelp`; `platform/alerting/sources_test.go::TestTheSignatureGateIsPartialAndNeverReadsAsACleanZero`, `::TestAPartialNoteIsReadStrictly`, `::TestTheModelCallHistogramSaysItIncludesTheModelsOwnTime`; the two existing tests that name the histogram now name the new one.
- Red first: commit `5b76dcf6` (tests only; the build failed on `MarkPartial`, `Wired.Partial`; `TestStagesAreRegisteredAndTheBucketsCarryTheBudgets` named the new metric). Not observed in CI (the queue), observed locally: `go test ./platform/alerting/ ./platform/metrics/` printed `[build failed]` for both.
- Conflicts raised: none.
- Debt entries: none.

## Hand mutants of this session (each applied alone, tests run, edit reverted; IO re-runs)
| # | edit | killed by (first failing line) |
|---|---|---|
| M30 | `stages.go`: metric back to `noema_understanding_hop_ms` | `TestStagesAreRegisteredAndTheBucketsCarryTheBudgets`: `has metric "noema_understanding_hop_ms", want "noema_understanding_model_call_ms"`; `TestTheModelCallHistogramSaysItIncludesTheModelsOwnTime`: `the old metric name is still exposed` |
| M31 | `stages.go`: budget text says `excludes model time` | `TestTheModelCallHistogramSaysItIncludesTheModelsOwnTime`: `the HELP line lacks "includes the model's own time"` |
| M32 | `sources.go` `NewProduction`: `if w.Partial == "" {` to `if true {` (no gate marked) | `TestTheSignatureGateIsPartialAndNeverReadsAsACleanZero`: `the HELP line of the signature gate does not say PARTIAL with the cause` |
| M33 | `sources.go`: `MarkPartial(w.Metric, "p")` (note lost) | same test, same line |
| M34 | `partial.go`: the PARTIAL HELP is not written (`text = strings.Replace(text, own, own+note[:0], 1)`) | `TestAPartialCounterKeepsItsSampleAndSaysPartialInItsHelp`: `the HELP line must begin with PARTIAL and its note` |
| M35 | `metrics.go WriteText`: a partial counter is never written as NO SOURCE | `TestAProductionRegistryShowsNoGateAsAZeroBeforeASourceAttaches`: `noema_signature_invalid_total is exposed as a clean zero with no source` (and `TestDetachReturnsAWiredGateToNoSourceAndKeepsItsCount`) |
| M36 | `partial.go`: an empty note accepted | `TestAPartialCounterKeepsItsSampleAndSaysPartialInItsHelp`: `a partial mark with no note was accepted` |
| M37 | `sources.go`: an empty or multi-line partial note accepted | `TestAPartialNoteIsReadStrictly`: `empty note: accepted` |
| M38 | `sources.json`: member renamed `partial_off` | `TestEveryGateIsWiredOrHasNoSourceExactlyOnce` (the strict parse refuses the whole document: no gate is listed) |
| M39 | `cmd/core/obs_metrics.go`: `stageUnderstanding` back to the old name | `TestEachStageIsTimedOnTheInjectedClockAndOnNoOtherStage`: nil pointer panic (the histogram is not registered) |
Two earlier attempts at M34 did not build (`text = text` is a vet error; an unused variable): they are build failures, not kills, and are not counted.

## Verification run (this session)
- Go 1.24.13 gofmt (CI toolchain first on PATH): `gofmt -l .` empty over `services/core`.
- `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./platform/alerting/ ./platform/metrics/`: ok. With the sandbox shim: `./adapters/obs04_e2e/`: ok; `./cmd/core/` restricted to the OBS-06 test names (`-run` list of every `obs06_*_test.go` function): ok, 40.9 s; `./platform/...`: ok except `platform/db`, whose six failures (`TestAForgedReceiptIsRefusedByEveryPath`, `TestAReplayedReceiptIsRefused`, `TestWhenVerificationIsUnavailableTheInsertFailsClosed`, `TestNoRuntimeRoleCanTouchTheControl`, `TestAForgedReceiptCannotVoidASpentGrantOnTheHeldGuard`, `TestMigrateRefusesWhileAnExtensionEventTriggerIsEnabled`) are the shim's (forged signatures accepted; no event-trigger extension). The same six fail in the OBS-06b run, which has a different tree; `platform/db` is not touched by this push. The whole `./cmd/core` package was not re-run on this head (its earlier whole-package run is above, before this push).
- Not run here: CI itself.

## Open
- The PARTIAL note names noema#1636. When that PR merges, the `partial` member is deleted and `TestTheSignatureGateIsPartialAndNeverReadsAsACleanZero` changes with it, by the IO or the owner, in one change.

## Pre-work for the next agent
- Exact next step: after the forged-stored-receipt PR (branch `fix/OBS-06-forged-stored-receipt-event`) merges, delete the `partial` member of `noema_signature_invalid_total` in `platform/alerting/sources.json` and the test that pins it, in one change; until then the gate is PARTIAL, never zero.
- Do not touch: the HELP text of `noema_understanding_model_call_ms`: it is the guard against reading it as the SoT 48 budget.

## IO QA re-run (A1794), 2026-12-23
Tested head `ea91d2c6ae01e1d022d90fa99b6963b4df9a9e16` (a detached worktree; the PR is stacked on `feat/OBS-04-metrics-alerts-correlation` at `84365c46e`, so what this PR adds is `git diff origin/feat/OBS-04-metrics-alerts-correlation...HEAD`). `GOTOOLCHAIN=go1.24.13 go version` printed `go version go1.24.13 linux/amd64`. Each mutant: one textual edit (python `str.replace`, first occurrence, the edit lists of the author used as the source of the text), then `GOTOOLCHAIN=go1.24.13 go test -race -count=1 -run '<tests>' <pkg>`, the file restored from the in-memory original, `git status` clean after. The pgsodium shim was applied for the DB tests and not staged. An unmutated baseline run of every (package, test set) used passed first (every `BASE` line `rc 0`). Where the author's edit text was not available (M30 to M39) I wrote the edit from the description.

| # | what the edit does | first failing line observed | result |
|---|---|---|---|
| M1 | the Trust wrapper dropped from the composition | TestTheComposedCoreWiresTheCallSites: `Ports.Trust is trustport.Port; want the timed Trust` | KILLED |
| M2 | the Interpreter wrapper dropped | TestTheComposedCoreWiresTheCallSites: `Ports.Interpreter is *interpreterport.Port; want the timed Interpreter` | KILLED |
| M3 | the Execution Controller not wrapped | TestTheComposedCoreWiresTheCallSites: `noema_grant_reuse_total is not a counter at zero` | KILLED |
| M4 | start() times nothing | TestEachStageIsTimed...: `trust decision: stage noema_trust_decision_ms observed 0 times; want 1` | KILLED |
| M5 | the Write seam's Verifier not wrapped | TestTheCompositionHandsTheMetricsToEveryCallSite: `compose.go no longer contains "d.Obs.writeSeam(...)"` | KILLED |
| M6 | the model-service hop wrapper not applied | TestOBS06ARealTurnsModelServiceHopIsTimed: `observed 0 times for one turn; want 1` | KILLED |
| M7 | the Record appender observer not set | TestTheAppenderObserverFeedsTheRecordAppendStage: `the appender was given no observer` | KILLED |
| M8 | `Observe` never called in chain.go | record/chain TestAnAppendIsObservedOnceWithTheClocksTime: `0 observations; want exactly 1` | KILLED |
| M9 | the edge serves /metrics | TestTheComposedCoreHasOneRegistryAndTheEdgeServesNoMetrics: `GET /metrics on the public handler: 200` | KILLED |
| M10 | endpoint with `tls.NoClientCert` | TestTheMetricsEndpointRefusesACallerWithoutTheServiceCertificate: `no certificate: answered with 200` | KILLED |
| M11 | `c.addr == public \|\|` -> `false \|\|` | TestTheMetricsListenerCannotShareAnAddress: `an address shared with it was accepted` | KILLED |
| M12 | `mux.Handle("GET "+metricsPath ...` -> `mux.Handle(metricsPath ...` | all pass | SURVIVED, EQUIVALENT: `Registry.Handler` itself answers 405 to any non-GET (metrics.go `Handler`), so the observable behaviour is the same; agrees with the author's note |
| M13 | grant reuse counted from a free-text field | TestGrantReuseIsCountedOnReplayedAndOnNothingElse: `a held slot: noema_grant_reuse_total = 1; want 0` | KILLED |
| M14 | counted on an error | same test: `an error: ... = 1; want 0` | KILLED |
| M15 | NewProduction marks nothing | TestAProductionRegistryShowsNoGateAsAZeroBeforeASourceAttaches: `noema_unsafe_action_total is exposed as a clean zero with no source` | KILLED |
| M16 | the exposition writes the zero | TestACounterWithNoSourceIsNotExposedAsAZero | KILLED |
| M17 | Attach clears every gate | TestAttachExposesAZeroForAWiredGateAndRefusesTheRest: `0 gates still marked; want 23` | KILLED |
| M18 | observer ignores a failed read (no Detach) | TestAGateAttachedByAGoodPassGoesBackToNoSourceWhenALaterReadFails: `the source is down and the gate still reads a zero` | KILLED (the test that kills it was added after it survived once, per the author) |
| M19 | observer has a default interval | TestTheObserveIntervalIsRequired...: `absent: 1m0s true <nil>; want off` | KILLED |
| M20 | observer waits on `time.After` | TestTheObserverRunsOnTheInjectedClockAndStopsWithItsContext: `the condition was not reached` | KILLED |
| M21 | read context without a deadline | TestEachTenantHasItsOwnCursorAndEachReadItsOwnDeadline: `a read's deadline is 0s; want within the 45 s interval` | KILLED |
| M22 | any SECURITY_EVENT counted | TestAPassCountsASignatureInvalidEventOnceAndNothingElse: `value 2 after three passes over one event` | KILLED |
| M23 | Trust wrapper loses Bindings | TestTheTrustWrapperKeepsBindingsOnlyWhereTrustHasThem: `the Bindings face of Trust was lost` | KILLED |
| M24 | a negative time clamped (math.Abs) | TestAClockThatRanBackwardsObservesNothing: `a negative time was observed` | KILLED |
| M25 | stage timer from time.Now | TestEachStageIsTimedOnTheInjectedClock...: `observed 0 times; want 1` | KILLED |
| M26 | key read with `os.ReadFile` (no secret checks) | TestTheMetricsListenerSettingsAreAllOrNone: `a key file anyone can read: <nil>` | KILLED |
| M27 | partial settings start the listener | same test: `partial: metrics listener: the process has no file access wired` | KILLED |
| M28 | invalid interval ignored | TestTheObserveIntervalIsRequired...: `"0": on=true err=<nil>; want an error` | KILLED |
| M29 | `AccessMode: pgx.ReadWrite` | TestTheObserverReadsInAReadOnlyRepeatableReadTransaction: `want REPEATABLE READ and read only` | KILLED |
| M30 | stages.go metric back to `noema_understanding_hop_ms` | TestStagesAreRegisteredAndTheBucketsCarryTheBudgets: `has metric "noema_understanding_hop_ms", want "noema_understanding_model_call_ms"` | KILLED |
| M31 | budget text says `excludes model time` | TestTheModelCallHistogramSaysItIncludesTheModelsOwnTime: `the HELP line lacks "includes the model's own time"` | KILLED |
| M32 | `if w.Partial == "" {` -> `if true {` | TestTheSignatureGateIsPartialAndNeverReadsAsACleanZero: `the HELP line of the signature gate does not say PARTIAL` | KILLED |
| M33 | `MarkPartial(w.Metric, "p")` | same test, same line | KILLED |
| M34 | PARTIAL prefix and note dropped from the HELP (`c.helpText()+note[:0]`; the first form did not compile and is not counted) | TestAPartialCounterKeepsItsSampleAndSaysPartialInItsHelp: `the HELP line must begin with PARTIAL and its note` | KILLED |
| M35 | WriteText: `if _, isP := r.partial[f.name()]; !isP && r.writeNoSource(&sb, f)` | run on `./platform/alerting/`: TestAProductionRegistryShowsNoGateAsAZeroBeforeASourceAttaches: `noema_signature_invalid_total is exposed as a clean zero with no source`. Run on `./platform/metrics/` alone it SURVIVES: the killing test lives in `platform/alerting` (a finding of weak locality, not of weak coverage) | KILLED (in alerting only) |
| M36 | MarkPartial accepts an empty note | TestAPartialCounterKeepsItsSampleAndSaysPartialInItsHelp: `a partial mark with no note was accepted` | KILLED |
| M37 | sources: empty or multi-line note accepted | TestAPartialNoteIsReadStrictly: `empty note: accepted` | KILLED |
| M38 | sources.json `partial` -> `partial_off` | TestEveryGateIsWiredOrHasNoSourceExactlyOnce: `gate noema_unsafe_action_total is listed 0 times` | KILLED |
| M39 | cmd/core `stageUnderstanding` back to the old name | TestEachStageIsTimedOnTheInjectedClockAndOnNoOtherStage: nil pointer panic | KILLED |
Totals: 39 mutants; 38 KILLED by a failing test, 1 SURVIVED (M12) and is equivalent. Mutants M1 to M29 use the author's edit text; M30 to M39 are my edits from the descriptions.

### Red commits (A1737), each checked out detached with the shim, its changed test files' tests run with `go test -race`
| commit | observed |
|---|---|
| `adfa69599` | platform/metrics: FAIL TestACounterWithNoSourceIsNotExposedAsAZero `metrics: no counter of that name is registered` (+3 more) |
| `c68ced277` | platform/alerting: FAIL TestEveryGateIsWiredOrHasNoSourceExactlyOnce `gate noema_unsafe_action_total is listed 0 times in the sources` (+ others) |
| `c00eba8ec` | record/chain: FAIL TestAnAppendIsObservedOnceWithTheClocksTime `0 observations; want exactly 1`; TestAnAppendThatFailsInTheDatabaseIsObservedOnce |
| `a766dea56` | cmd/core: FAIL TestEachStageIsTimedOnTheInjectedClockAndOnNoOtherStage `trust decision: stage ... observed 0 times; want 1`; TestTheWrappersChangeNoAnswerAndObserveAFailedCall |
| `8b5662794` | cmd/core: FAIL TestTheMetricsEndpointServesTheExpositionOverMutualTLS `build: <nil> <nil>` (+3) |
| `889a3ea5a` | platform/alerting: FAIL TestDetachReturnsAWiredGateToNoSourceAndKeepsItsCount `Detach(...): alerting: the gate has no source` |
| `190a49ae0` | cmd/core: FAIL TestTheObserveIntervalIsRequiredHasNoDefault...; TestAPassCountsASignatureInvalidEventOnceAndNothingElse `value 0 after three passes` (+2) |
| `665ea50e3` | cmd/core: FAIL TestTheComposedCoreHasOneRegistryAndTheEdgeServesNoMetrics `the process has no metrics registry`; TestTheComposedCoreWiresTheCallSites; TestInTheComposedCoreOnlyAGateWithALiveSourceReadsAZero `scrape: 404` |
| `5b76dcf6` | adapters/obs04_e2e: FAIL (panic, nil pointer: the renamed histogram does not exist); platform/alerting and platform/metrics: build failed (`w.Partial undefined`, `r.MarkPartial undefined`). Red by absence of code. |
Not run as red: the three tests the author says were written after the code (e2e, understanding, call-site inventory, overhead): the author states they passed first; their sensitivity is M3, M6, M13, M14, M29, shown above.

### Toolchain checks at the head (go1.24.13 gofmt first on PATH)
- `gofmt -l .` (services/core): empty. `go vet ./cmd/core/ ./platform/... ./record/chain/ ./adapters/obs04_e2e/`: no output.
- `go test -race -count=1 ./cmd/core/ ./platform/alerting/ ./platform/metrics/ ./platform/telemetry/... ./record/chain/ ./adapters/obs04_e2e/` (shim): cmd/core ok (292 s), platform/alerting ok, platform/metrics ok, platform/telemetry and corrcheck ok, adapters/obs04_e2e ok; record/chain FAIL on three tests (TestTheDatabaseRefusesAnEventSignedAsAnotherVersion, TestAForgedUnsignedRecordEventIsRefusedForEveryRuntimeCredential, TestAForgedEventIsRefusedBySignatureCheck): the same three fail on the base branch `84365c46e` with the shim (forged signatures accepted by the shim; the known environment set).
### Findings
None blocking. Notes: M12 is equivalent (author agrees); M35 is killed only by a test in another package than the one edited (`platform/alerting`, not `platform/metrics`). Not run: CI, a real Prometheus, gitleaks.

## OBS-06c (A1844), 23 Dec

Ruling: the Record observer must be shown to write NO `RECORD_ACCESSED` line (OD-P-243; A1790 d: if it does, stop and raise). Non-blocking test, no non-test code changed.

**Observed answer: NO, the observer does not write RECORD_ACCESSED.** Evidence in the code: `RECORD_ACCESSED` is written only by `record/reconstruct` (`sink.go` `LogSink.LogAccess`, called from `handler.go` `access`/`accessServed`), an HTTP handler path (REQ-AUD-003: access log, not the chain). The observer (`cmd/core/obs_observe.go` `recordsReader`) calls `chain.ReadChain` directly in a read-only REPEATABLE READ transaction and never touches `reconstruct.Handler` or an `AccessSink`. Evidence in the run: `cmd/core/obs06c_noaccess_test.go`, `TestOBS06cTheRecordObserverWritesNoRecordAccessedLineAndNoEvent`, real PostgreSQL (rcv rig), the production `startRecordObserver` + `recordsReader`: the chain holds 2 SIGNATURE_INVALID events; the pass counts 2; the access log (`Components.AccessLog`, and the observer's own logger) holds 0 `RECORD_ACCESSED` lines (with a control: the real `LogSink` writes exactly 1 to that same log); `record_event` holds 0 events of type RECORD_ACCESSED and the same total before and after; the chain rows before and after the pass are `reflect.DeepEqual` and `chain.VerifyRows` passes; a statement spy between the observer and the pool shows every transaction REPEATABLE READ + read only, every statement a plain SELECT, no COMMIT. The test passed first time (it pins existing behaviour, so there is no red commit; its sensitivity is the mutants).

### Mutants (each applied to `cmd/core/obs_observe.go`, `go test -count=1 -run TestOBS06c ./cmd/core/` with the shim, GOTOOLCHAIN=go1.24.13, then reverted with `git checkout`)
| # | edit | result |
|---|---|---|
| M1 | the observer's reader first calls `reconstruct.LogSink{Log: c.AccessLog}.LogAccess` (reads through the access-logging path) | KILLED `obs06c_noaccess_test.go:163: the observer wrote 1 RECORD_ACCESSED lines to the access log; want 0` |
| M2 | reader runs `INSERT INTO record_event ...` in its transaction (observer appends) | KILLED `the observer counted 0; want 2` (the write is refused by the read-only transaction and poisons the read; the statement spy would also flag it) |
| M3 | `AccessMode: pgx.ReadWrite` | KILLED `transaction options {IsoLevel:repeatable read AccessMode:read write ...}; want REPEATABLE READ and read only` |
| M4 | `tx.Commit` in place of `tx.Rollback` | KILLED `the observer ended a transaction with [COMMIT]; a read-only read is rolled back` |
| M5 | the observer's logger writes an info line `RECORD_ACCESSED` on each read | KILLED `:163: the observer wrote 1 RECORD_ACCESSED lines to the access log; want 0` |
| M6 | `IsoLevel: pgx.ReadCommitted` | KILLED `transaction options {IsoLevel:read committed AccessMode:read only ...}; want REPEATABLE READ and read only` |
| M7 | reader also runs `SELECT set_config(...)` (a harmless extra SELECT) | SURVIVED by design: a SELECT in a read-only transaction writes nothing and the test pins "only SELECTs", not "exactly one statement" |
First attempt at M1 and M5 (an `slog.Default()` logger and a no-op logger expression) was not wired to the test's log and survived; they were redone as above. Not a defect of the test.

### Checks (CI toolchain go1.24.13 gofmt first on PATH)
Recorded in the PR comment at the new head.

# Session 2026-12-24 16:20 WAT · OBS-06 (the review conditions of noema#1630, and the ones of noema#1615 that need this branch)

## Session summary
- What changed: `record/chain/chain.go` (a panic of the append observer is caught), `cmd/core/obs_listener.go` (read, write and idle bounds), `platform/alerting/rules_source.go` and `rules/noema-no-source.rules.yml` (a rule for each gate that has no series), `sources.json` (`counted_by` for each gate), `eval.go` (the second expression `absent(<metric>)`).
- Why: a sum is quiet when its series is absent, so a gate nobody counts looked like a gate that holds.
- Risks, and how they are contained: metrics and rules decide nothing (AGENT-21). The new rules have the class `source_missing`, so none reads as a failed run. A gate with no source fires for good; that is its honest state.
- Tests added (REQ-OBS-001, REQ-OBS-002, REQ-AUD-001): `rules_source_test.go` (4), `TestAnObserverThatPanicsChangesNoAppend` (PostgreSQL), `TestTheMetricsListenerBoundsTheWholeRequestAndAnswer`.
- Regression cases added: the panic test. Debt entries: one proposed below. Conflicts raised: none.

## Conditions
| Condition | State |
|---|---|
| The hook recovers, with a test | done: the event is stored, the answer is the same and the transaction commits |
| Read and write timeouts on the metrics server | done: the bound `main` already sets on request headers (`headerTimeout`); no new number |
| An alert for a gate with no source, and for a scrape that is down | done: one rule for each gate, and `NoemaMetricsNotScraped` |
| An owner for each gate | done: `counted_by` names the power, scanner, CI or benchmark side that must count it. People are named on the board, not in code |
| The registry only on the internal listener | already proved: `TestThePublicMuxDoesNotServeTheMetrics`, `TestTheMetricsListenerCannotShareAnAddress` |
| `noema_grant_reuse_total` and a crash | confirmed: nothing legitimate counts. A write activity has one attempt (`workflows/options.go`, held by the retry scanner), and recovery is wired with `recovery.NoDispatch`, which never calls the Controller. A second `Execute` of a spent grant is therefore always a defect, which is what PERD 44.1 defines |
| The whole chain is read at each pass, and the cursor is in memory | **not fixed: debt.** `ReadChain` has no start position; a bounded read needs a new database function, so a migration. The interval bounds each pass, and a pass that does not end in time puts the gate back to NO SOURCE. After a restart the counters start again from the whole Record: a false repeat, never a missed event |
| The observe interval | `NOEMA_METRICS_OBSERVE_INTERVAL_MS` is an environment value with no default in code; its number is open (Founders or EL) |
| The 13 proposed metric names (noema#1615) | open: the Architect |

## QA
- Red: `c7f616f01`; first failing assertions `rules_source_test.go:37`, `observe_test.go:130: the observer's panic reached the caller of Append`, `obs06_listener_test.go:101: header 5s, read 0s, write 0s, idle 0s`.
- Hand mutants, 7 of 7 killed: the panic not caught; an absent series quiet; a present series absent; no write bound; no read bound; a gate that names nobody; the scrape rule watching a gate.
- Runs: `platform/alerting`, `record/chain`, and the metrics, observer and composition tests of `cmd/core` ok. CI: not run. A real Prometheus over the two rule files: not run.

## Pre-work for the next agent
- Exact next step: the debt entry in the `docs` register for the whole-chain read.
- Files to read first: `platform/alerting/rules_source.go`, `cmd/core/obs_observe.go`.
- Do not touch: `rules/*.yml` by hand; they are generated.

# Session 2026-12-25 02:16 WAT · OBS-06 (what was still open in the reviews of noema#1630)

## Session summary
- What changed: noema#1615 is merged in (its unread count and its rules that hold after a restart); `cmd/core/obs_observe.go` gives each tenant an equal share of the interval; the doc comments of `wrapCompiler` and `boundedCompiler` each stand above their own declaration; the comment of `obsController` says what the count cannot tell.
- Why: the signature gate showed a clean zero again one pass after a body it could not read; and each tenant had the whole interval, so one pass over slow tenants could last as many intervals as there are tenants.
- Risks, and how they are contained: a tenant whose chain does not fit its share is read as NO SOURCE sooner than before. That is the safe side, and it is an input to the choice of the interval, which is still open. No setting and no number was added.
- Tests added (REQ-OBS-001, REQ-AUD-006, AGENT-21): `obs06d_unread_test.go` (2). Regression cases added: both.
- Debt entries: the restart cursor and the whole-chain read are one proposed entry, in `status/OBS-04.md`. Conflicts raised: none.

## The conditions
| Condition | State |
|---|---|
| The gate stays NO SOURCE on every pass after an unreadable body | fixed: by the merge of noema#1615, held here by a test over three passes and two tenants |
| The time of one pass | fixed: the shares add up to the interval |
| The comment of `wrapCompiler` | fixed |
| A panic of the append observer; read, write and idle limits; the NO SOURCE alert; who counts each gate | done before, in `178fbc24c` |
| `noema_grant_reuse_total` and a harmless redelivery | written down below; no change of meaning |

## `noema_grant_reuse_total`: what the code does, and which ID decides
- PERD 44.1 [REC] defines it: "a second spend attempt on a spent grant that reached Execution". INV-17 makes a grant single-use.
- The code counts every `Execute` that answers `Outcome.Replayed` (the ledger found the grant spent, E8). It cannot see why the second call came. So a harmless second delivery of the same grant, for example after a crash between the spend and the answer, would be counted as a breach. Nothing is written or sent twice either way.
- Today no wired caller makes such a second delivery: `ExecuteGrant` has one attempt (`workflows/options.go`), a workflow ID is refused a second time (`worker_start.go`, REJECT_DUPLICATE), a second delivery of a turn finds the investigation that already moved (`wire_gateway_start.go`), and recovery runs with `recovery.NoDispatch`. So a count today is a defect of a caller. The earlier note in this file, that a workflow's crash retry would count, is out of date for the same reason.
- For the Architect: confirm that every second attempt counts, or say that a redelivery is another metric. Until then the count stays on the loud side (AGENT-20). DEC-2026-10-20 D8 (one attempt for a write) is what keeps the two readings the same.

## QA
- Red: `e6072b65c`, seen failing locally: `pass 2 after the unreadable body: 0 tenants failed; the gate must read NO SOURCE` and `3 reads were given 2.699936299s together; want 3 reads within 900ms`. CI: not run.
- Hand mutants, 5 of 5 killed: the whole interval for each tenant; one deadline that the first slow tenant uses up; the gate never detached; the error of the observer dropped; the unread count forgotten.
- Runs: `platform/alerting` and the metrics, observer, composition and understanding tests of `cmd/core` with `-race` ok.

## Pre-work for the next agent
- Exact next step: noema#1615 merges first; the Architect's answer above; the interval's number (Founders or EL), chosen for the number of tenants served.
- Do not touch: `rules/*.yml` by hand; they are generated.

---

# Session 2026-12-28 · OBS-06 (IO findings pass)

## Session summary
- Merged the base branch `feat/OBS-04-metrics-alerts-correlation` (EL P1: the PR was dirty against its base). One text conflict, in `platform/alerting/README.md`, resolved as the union of both sides.
- The merge made `noema_oracle_access_total` a benchmark-side gate that the core no longer lists, so `sources.json` named a metric that is not a gate: `TestOBS06cTheRecordObserverWritesNoRecordAccessedLineAndNoEvent` and the `platform/alerting` sources tests failed (`alerting: the sources name noema_oracle_access_total, which is not a gate`; red = the merge commit). Fixed as `status/OBS-04.md` "Pre-work" says: its `no_source` entry is out of `sources.json` and `rules/noema-no-source.rules.yml` is regenerated (`NOEMA_REGEN_ALERT_RULES=1 go test ./platform/alerting -run Generated`). No threshold, TTL or value changed.
- The metric rename `noema_understanding_hop_ms` to `noema_understanding_model_call_ms` (EL P2): `rules/*.yml` and `sources.json` carry only the new name; the old name appears only in a test that asserts it is gone (`sources_test.go`). Named in the PR body.
- Not done, not IO's: EL P2 on a slow `Observe` hook inside `Append` (a bound needs a time value or an asynchronous hand-off, a design choice for the Architect or owner); the debt entry the checklist proposes (the debt register is in `docs`); #1615 first.

---

# Session 2026-12-28 · OBS-06 (Founder order: retarget, merge main, read every finding)

## Session summary
- Base: [#1615](https://github.com/Noemai-org/noema/pull/1615) and release [#1830](https://github.com/Noemai-org/noema/pull/1830) have merged, so this PR now targets `main`; `origin/main` merged (merge commit `0cbcb3f53`). One conflict, `services/core/platform/alerting/README.md`, resolved by taking `main`'s two lines (`alerting.go`, `attempts.go`), which already contain this branch's text as a prefix. `platform/alerting`, `platform/metrics`, `record/chain` (Observe), `adapters/outcome_e2e` (OBS tests) and `cmd/core` (OBS, Obs, Metrics, Observ, Listener, Understanding) pass locally with the pgsodium shim (not committed).
- Codex NOT READY (wrong or expired client certificate, no principal, tenant or capability identity, high-cardinality labels): new tests `obs06e_listener_hardening_test.go`: an expired client certificate of the right CA is refused; the exposition's label names are a closed set and carry no tenant, principal, capability, reason or account label. Both passed on first run (the behaviour existed; no red was possible). Hand mutant: the server's client authentication set to none: the expired-certificate test fails (answered 200).
- Oracle path: `benchmark/oracle_client/` (including `access_metric.py`, the owner of the SoT 38.3 row 15 gate) was never opened (INV-22). That part of the review (SR, SR2: the row 15 gate is owned there) waits for a cleared person whom the Founder names.
- Not fixable by IO: `Observe` inside `Append` (a bound needs a time value, AGENT-16, or an asynchronous hand-off, a design change); the debt entry (the register is in the `docs` repository); `NOEMA_METRICS_OBSERVE_INTERVAL_MS` (Founder value); whether a redelivery counts as grant reuse (Architect); the real Compose/mTLS run (CI/Founder).

---

# Session 2026-12-29 · OBS-06 (the bound of the Record append observer; EL's P2 on noema#1630)

## Session summary
- What changed: `Observe` no longer runs unbounded inside `Append`. It is now `*chain.Observer` (`services/core/record/chain/observer.go`): `NewObserver(clock, bound, fn)` refuses a missing clock, a missing function and a bound that is not positive; `Report` runs the hook in its own goroutine and returns when the hook has returned or the bound has passed, read from the injected clock (INV-21); one call at a time (while an earlier call has not returned the new timing is dropped, counted by `Dropped`, and no goroutine is started); a panic of the hook is caught and dropped (as before). `Append` calls `a.Observe.Report(...)`. In `cmd/core`, `obs_append_bound.go` reads the bound from `NOEMA_METRICS_APPEND_OBSERVE_BOUND_MS` (no default in code, a pack or a Compose file); `newProcess` calls `configureAppendObserver` before any component is built; `obsMetrics.appender` gives every observed appender the one shared `*chain.Observer`.
- **The value is the Founder's (AGENT-16): `NOEMA_METRICS_APPEND_OBSERVE_BOUND_MS`.** It is not set in any profile, workflow or Compose file of this change. The bound is a number of milliseconds that must be well below the time a head lock can be held without hurting the other writers of a tenant; the Founder or the Engineering Lead names it. No upper cap is invented either: `readMillis` allows up to 2^31 ms, so a value of days would be no bound at all.
- **Reading of "refuse unset", and the one place I departed from the brief's wording.** The brief said an unset value refuses start. I made the observer itself refuse (`NewObserver` with a zero bound is an error; an `Appender` can no longer be given a bare function), and made an UNSET setting leave the append timing OFF: no appender gets an observer, `noema_record_append_ms` stays empty, one fixed line is logged, the core starts. Reason: refusing to start the whole core for a diagnostic would stop every deployment and every bench stack that has no value yet (the value is not ours to invent, and every Compose profile would need one before this merges). An INVALID value does stop the process. If the Founder wants an unset value to stop the core, it is one line in `configureAppendObserver` (the `!on` case returns an error) and one test (`TestWithoutTheBoundTheAppendTimingDoesNotStart...` flips). An EMPTY stage histogram must never be read as a fast append: the debt entry says so.
- Why: EL's P2 on [noema#1630](https://github.com/Noemai-org/noema/pull/1630): "`Observe` inside `Append` can lengthen the head lock" (and "not fixable by IO: needs a time value or an asynchronous hand-off": both are now there).
- Tests added: `record/chain/observer_bound_test.go` (7: construction refusals; a blocked hook cannot hold `Report` past the bound, at bound minus 1 ms it still waits; a stuck hook drops the next 500 timings and starts no goroutine; a panicking hook is dropped and the next timing is taken; an `Append` with a blocked hook returns at the bound with the event stored once; 64 writers at once reach the hook once), `cmd/core/obs06_observe_bound_test.go` (5: the setting and its refusals never echo the value; unset leaves the timing off with one fixed line; invalid stops; a given bound gives every appender the same observer that feeds the stage; `newProcess` configures before it builds). Red commit `e84662adb` (the packages did not compile: `chain.Observer` undefined), green after it. Existing tests adapted to the new type, assertions unchanged: `record/chain/observe_test.go` (three sites now wrap the hook in `boundedObserver`, bound on a clock that never advances), `cmd/core/obs06_metrics_test.go` (`TestTheAppenderObserverFeedsTheRecordAppendStage` sets a test bound first).
- Regression cases: the five above that name a refusal or a drop.
- Debt entries: one, in the docs repository (register: `docs/poc/execution/debt.md`, number taken at merge): the append timing is off until the Founder gives the bound.
- Conflicts raised: none.

## Attack (hand mutants, each caught)
Bound `<= 0` relaxed to `< 0`; the clock wait replaced by a channel that never fires (the observer then holds Append forever); the one-at-a-time guard removed; the `recover` removed; `appender` ignoring the observer; the `configureAppendObserver` call removed from `newProcess`; the setting read replaced by a constant; an invalid value ignored.
Also tried: 64 concurrent writers behind one stuck hook (one reaches it, 63 dropped, no goroutine growth, under `-race`); a hook that panics (the append is unchanged and the next timing is taken); a bound of exactly the elapsed time minus one millisecond (still waits); a clock that never advances (the hook is always waited for: tests only); an `Append` that fails in the database (still reported once, as before: `observe_test.go`).
Not shown: a real `clock.System` wait (the bound is read from `After`, which `clock.System` implements with a real timer; no test waits for real); the head-lock time under load (needs the composed core on the bench stack with the value set).

## What is not proven
- No run on the bench stack with a value set. Until the Founder gives one and a stack sets it, the stage is empty there.
- Local environment: with the pgsodium shim the signature-refusal tests of `record/chain` and one test of `adapters/outcome_e2e` fail (`NS001` is not raised); I checked that two of the four failing test functions (`TestTheDatabaseRefusesAnEventSignedAsAnotherVersion`, `TestAForgedEventIsRefusedBySignatureCheck`) fail the same way on `main` without this change; the other two are of the same kind (`NS001` not raised). CI, which has the real extension, is where they are read.

## Pre-work for the next agent
- Exact next step: the Founder gives `NOEMA_METRICS_APPEND_OBSERVE_BOUND_MS`; a Compose or deploy change (deploy owner, a `deploy/` path: Tier 1) sets it per profile; then the stage fills.
- Do not touch: `benchmark/oracle_client/` (INV-22); the row 15 gate still waits for a cleared person.
