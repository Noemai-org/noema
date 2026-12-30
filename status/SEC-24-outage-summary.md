# Session 2026-12-25 · SEC-24 outage summary (A2133)

## Session summary
- What changed: one summary Record event after a signing outage, `SIGNING_OUTAGE_RECOVERED` at record-event.v4 minor **4.17** (A2133, A2139, A2141, A2018; all Interim). The port `platform/signoutage`, the tracker `record/outage` over a new table `signing_outage` (migration `0150`, a PLACEHOLDER number), the contract, the served payload, and the four places where a signing failure already refuses work: the Record appender (`RECORD_APPEND_SIGNING`), Trust's Decision Record (`DECISION_RECORD_SIGNING`) and grant issuance (`GRANT_ISSUANCE`), Execution's receipt at E11 and in the sweeper (`RECEIPT_SIGNING`). The sweeper (`controller.Recover`) settles after each pass.
- Why the number is 4.17: noema#1745 holds 4.8 to 4.14, noema#1797 4.15, noema#1839 (A2135) 4.16. Checked with the REST API on 25 Dec 2026 before and after the coordinator's message: no open pull request held 4.17 or higher. The branch merges `origin/feat/TRU-RELEASE-2c-rulings` (#1839), and the pull request is stacked on it.
- Stacked: base `feat/TRU-RELEASE-2c-rulings` (#1839), which contains #1797. #1777's managed signer is NOT merged; the port is what it can implement later.

### Design decisions (the brief asked to decide and document)
1. **Where the start is kept: a table, not the Record.** While a signing service is down the Record cannot be signed either, so a refusal cannot be written to it, and a refusal before dispatch leaves nothing else behind. Deriving the start from `TRUST_REFUSED` or `OUTAGE`-like events is therefore impossible in the one case that matters. `signing_outage` (tenant-scoped, row security forced, immutable start, counts that only grow, never deleted) is the smallest durable thing. Migration number 0150 is a PLACEHOLDER: no open PR used it; the PR that merges takes the next free one (A2008).
2. **What ends an outage.** There is no debounce and no threshold (AGENT-16). An outage is a refusal followed by the recovery of what it refused. Because a managed deployment has one key per power, "any signing success" would end a Trust outage whenever Execution signed, and write one event per refused grant. So each refused class has a flag, set by a success of that class and cleared by a later refusal of it; the outage ends when every class it refused is recovered. A class that never signs again keeps the outage open: the summary waits for it (stated limitation, below).
3. **Exactly one event per outage.** `Settle` locks the oldest ended outage without a summary (`FOR UPDATE`), appends the event with the chain appender in the same transaction and writes the event's ID into the row in that transaction; a unique index (tenant, summary_event_id) and the row guard back it. Two sweepers: the second waits, then finds none. A failed append (signing down, a database error) rolls everything back: the outage stays with its counts and the next call retries.
4. **Tenant.** The database takes the tenant from the login; every function takes the tenant as a check argument and refuses (42501) a different one. An outage is a tenant's; its event is on the tenant's own Record.
5. **The emitter.** `Tracker.WrittenBy` is the emitter of the pool's login (core-execution when the sweeper runs it). The summary's actor is the emitter itself.
6. **The tracker's own signing is not counted.** The `Appender` given to the `Tracker` has no `Outage`, so retries of the summary are not refused work.
7. **A failure to report never changes the refusal**: it is joined to the signing failure (`signoutage.Join`); `Recovered` never fails the signing that succeeded (the tracker logs its own failure).
8. **No new timeout invented**: `Tracker.Timeout` is a required setting with no default (as `Ledger.RollbackTimeout`); a tracker without it refuses to act. The composition of the tracker in `cmd/core` is NOT done (see "Not done").

## Audit (AGENTS 3a)
| done_when (brief) | what `main`/the base already satisfied | what was missing |
|---|---|---|
| A2133 event type, payload, additive minor after #1745 | nothing (no outage type, `OPS_ALERT_RAISED` is a different, unused type) | built: contracts, v4/v5/v6, table row, served payload, fixtures |
| A2018 refusal before dispatch, open attempt after | `controller.Recover` writes OUTCOME_UNKNOWN (`execution/controller/recover.go`); E11 failure returns an error with the attempt open | the report of both, and a summary |
| one event per outage, restart, double recovery | none | table, lock, unique index |
| core + contracts only | | no `.github`, `deploy`, packs or connectors touched |

Overlap check: open PRs touching my non-test paths: #1839 and #1797 (contracts, base), none on `record/outage`, `platform/signoutage`; `trust/recorder`, `execution/controller`, `record/chain/chain.go` are touched by other open branches (EXE-18/G2 stacks) in other places; my changes there are three small hunks (a field and a call at each signing site).

## Tests added
- `tools/contracts/test_sec24_record_event_v417.py` (REQ-AUD-001; AGENT-15): table row, last type, closed object, closed class set, counts, id shape, timestamps, no provider text; fixtures `SigningOutageRecoveredPayload__*` (3 valid, 10 invalid, v4 and v6); pins in the existing contract tests updated by names and counts only.
- `services/core/platform/signoutage` (classes equal the contract's).
- `services/core/record/outage/tracker_test.go` (real PostgreSQL, real chain): summary content; double recovery and four concurrent sweepers write one; nothing refused → no event; a class still down → no event; restart mid-outage; wrong tenant and two tenants; unknown class; clock jump (end before start) refused; table refuses end-before-start, shrinking counts, reopening, delete, truncate, a change after summary; a failed append (signing down; a lying signature) loses nothing and is retried; a crash at each step of Settle; the appender reports a refused append and its recovery; a tracker without its settings refuses.
- `execution/controller/outage_port_test.go` (A2018): receipt signing down after dispatch: written once, attempt open, refusal reported once, sweeper recovers, nothing resent; a failure to report is joined; a good run reports recovery only.
- `trust/recorder/outage_port_test.go`: decision record and grant signing refusals by class, recovery reported, report failure joined.
- Record events asserted: `SIGNING_OUTAGE_RECOVERED` at 4.17 (decoded schema_version, payload, actor, written_by) and the chain verifies.

## Conflicts raised
- None new. Coordinator's number collision (4.16, 0105) resolved by moving to 4.17 and 0150 on the base of #1839.

## Not done, stated
- The `Tracker` is not composed in `cmd/core` (no sweeper caller exists in `cmd/core` today: A2030 / #1748; `Timeout` has no value to give: AGENT-16). Until composed, no writer has an `Outage` and nothing is reported.
- No class for a confirmation request (no confirmation request is signed in this tree; A2009's branch). A new class is a new minor.
- A class that never signs again after an outage keeps it open; a tenant with no further traffic of that class gets its summary at the next success of it. Per process: another process's pending class is learnt from the database when this one first calls `Recovered`.
- The local sandbox has no `pgsodium`; with the shim the database accepts every signature, so `TestAFailedAppendLosesNothingAndIsRetried/lie` (a signer that lies) cannot pass locally (it fails with "Settle wrote 1"); it is judged by logic and by CI.

## Index rows to add (for the IO)
- `services/core/platform/README.md`: `signoutage` — the port by which work that a signing failure refused is reported; `record/outage` — the tracker and the one summary event.
- `services/core/migrations/README.md`: `0150 signing_outage` (PLACEHOLDER) — what a signing outage refused, until its summary event is written (SEC-24, A2133).
- `docs/architecture.md`: `SIGNING_OUTAGE_RECOVERED` (record-event.v4 4.17), `record/outage`, `platform/signoutage`.

## Pre-work for the next agent
- Exact next step: compose `outage.Tracker` and set `Outage` on the appender, the Trust writer and the controller in `cmd/core` once #1748 gives the sweeper its caller and the Founder gives the call timeout; renumber `0150` at merge.
- Do not touch: `0013`, `0072` (A2014).

## Adversarial QA (what was run)
Hand mutants, each reverted after its run; the test that killed it and its first failure line:
| # | Mutant | Killed by | First failure |
|---|---|---|---|
| M1 | summary row never marked | `TestDoubleRecoveryAndTwoSweepersWriteOneEvent` | four sweepers wrote 26304 events |
| M2 | an outage ends when ANY refused class recovers (SQL) | `TestNoEventWhenNothingWasRefusedOrWhileAClassIsStillDown` | grant issuance is still down and Settle wrote 1 |
| M3 | refusal does not check the tenant (SQL) | `TestWrongTenantIsRefusedAndTenantsAreKeptApart` | a refusal counted for another tenant |
| M4 | a second refusal is not counted (SQL) | `TestOneSummaryEventAfterRecoveryGivesStartEndAndWhatWasRefused` | refused GRANT_ISSUANCE = 1, want 2 |
| M5 | a check violation is not read as an end before the start | `TestAnEndBeforeTheStartIsRefusedAndTheOutageStaysOpen` | an end an hour before the start: (raw database error) |
| M6 | the appender does not report a refused append | `TestTheAppenderReportsARefusedAppendAndItsRecovery` | Settle wrote 0 |
| M7 | the appender does not report a recovery | same | Settle wrote 0 |
| M8 | the controller does not report a refused receipt | `TestAReceiptThatCannotBeSignedAfterDispatchIsReportedAndRecoveredBySweeper` | refusals reported [] |
| M9 | the sweeper does not settle | same | recovered [..] settle [] |
| M10 | the report failure is dropped, not joined | `TestARecoveryIsReportedAndAFailureToReportIsJoined` | the error hides one of the failures |
| M11 | a grant signing failure is not reported | `TestAGrantThatCannotBeSignedIsRefusedAndReported` | refused [] |
| M12 | no required timeout | `TestATrackerWithoutItsSettingsRefusesToAct` | no timeout: context deadline exceeded |
| M13 | the summary's start is the end | `TestOneSummaryEventAfterRecoveryGivesStartEndAndWhatWasRefused` | start == end |
| M14 | contract: a count of 0 admitted | `test_sec24_record_event_v417.py` | `test_a_count_is_a_whole_number_of_one_or_more (count=0)` |

Try-to-break pass: a clock that jumps back (end before start refused, outage stays open); a tenant that names another (refused by the database, 42501); a retry storm of one sweeper (one event); a restart in the middle (the counts are in the database); a signer that fails the summary's own append (nothing lost, retried); a crash after the append and before the commit (rolled back together); a refusal that arrives after recovery (a new outage, never reopens the ended one: the table refuses it).

# Session 2026-12-28 · SEC-24 · merge of #1839's head (3856e5711), which carries main a18216d30 and #1797's 944f9fcb5

## Session summary
- What changed: merged `feat/TRU-RELEASE-2c-rulings` (3856e5711). The first to merge keeps its numbers: minor 4.14 (main), 4.15 (#1797) and 4.16 (#1839) stand as they are; this PR keeps only its own minor, **4.17**: the event type SIGNING_OUTAGE_RECOVERED, the last of RecordEventType, after POLICY_NO_RULE_MATCHED (4.14), with SigningOutageId, SigningRefusedCounts and SigningOutageRecoveredPayload. Every list and count that named the last type moved with it (types[-5:], 77 to 78 event types in the versions test, the governed-lists test, schema_versions_test.go, payload allow-list 33 to 34), the versions table gains the row, and `reconstruction.v4.json` carries the SIGNING_OUTAGE_RECOVERED entry LAST in `PayloadEntry.allOf` so the indexes the v1 pin names do not move (the same rule #1797 followed for DECISION_MADE). `chain.Appender` and `recorder.Config` keep both main's fields (Observe, Freezes) and this PR's Outage port. Generated files and the two reconstruct goldens were regenerated, not edited.
- Migrations: `0150_signing_outage.sql` and the inherited `0105_investigation_shadowed_end.sql` keep their numbers (neither collides with main's 0220 to 0225; `Migrate` accepts the gap).
- Tests run: 1083 contract tests; codegen and shape-refusal checks; go vet ./...; `record/reconstruct` (with -update for the goldens, then without), `record/export`, `internal/contracts`. Two tests fail only under the local pgsodium shim, and fail the same on this PR's previous head (`TestAFailedAppendLosesNothingAndIsRetried`, `TestTheDatabaseRefusesAnEventSignedAsAnotherVersion`): CI has the real extension.
- Open: the neutrality guard reports `contracts/schemas/capability-evidence-record.v2.json: workflow_term:case 4 > baseline 0`, inherited from #1839 (see its status file); an Architect decision.

# Session 2026-12-28 · SEC-24 · merge of #1839 (e8b63790b), renumbering, and the reviewer findings

## Session summary
- What changed: merged `feat/TRU-RELEASE-2c-rulings` (e8b63790b, which carries main and #1797 at 4.16). The first to merge keeps its number (A2304): main holds minors to 4.15, #1797 holds 4.16 and #1839 holds 4.17, so this PR's minor moves **4.17 to 4.18** (schemas v4, v5 and v6 re-applied at JSON level onto #1839's files, versions table, drift, pins, contracts README, generated Go and Python, golden, status) and the placeholder migration `0150_signing_outage.sql` becomes **`0237_signing_outage.sql`** (above #1839's 0236). The test file is now `tools/contracts/test_sec24_record_event_v418.py`. The `signing_outage` PLT-11 review entries stay. Earlier sections of this file name 4.17 and 0150: they are history, and this section is the current state.
- EL P2 1 (`execution/controller/recover.go`): a failed `Settle` turned the whole pass into an error after its receipts were written. It is now a `*controller.SettleError` beside the true count (`errors.As`); `RecoveryLoop.OnSettleError` (optional; nil goes to `OnError`) receives it apart from a receipt failure. Red `2dbf9f643` (`outage_port_test.go:146`, "want one receipt and a *SettleError"; `recover_loop_test.go:351`, "OnError 1, OnSettleError 0, want 0, 1"), green `7a9805271`.
- EL P2 2 and SR2 (`record/outage/tracker.go`, `platform/signoutage/README.md`): the README now says that with two cores the waiting set is per process and an outage's end, so its summary event, can be late; and that the tracker is not composed in `cmd/core` (the open follow-up, named, not built). A `Recovered` racing a `Refused` of the same class could delete the newer mark and leave the second outage open until a restart: fixed with a per-class refusal count (red `943fa7a41`, `tracker_test.go:450` "Settle wrote 1; want 2", green `eaf2b835f`).
- EL P2 3 and SR condition: the migration is renumbered to 0237 (claim it on the noema#183 ledger: the Steward's).
- Risks: none added to the safety path. `Recover` returns the same count; the error is a different type. The tracker change only keeps a mark it used to lose.
- Tests added: `TestAFailedSettleIsReturnedApartFromTheReceiptsTheSweeperWrote`, `TestASettleFailureOfAPassIsReportedApartFromAReceiptFailure` (REQ-EXE-006, REQ-AUD-001, INV-07); `TestARefusalThatLandsDuringARecoveryOfTheSameClassIsNotForgotten` (REQ-AUD-001, INV-07).
- Checks run: `go vet ./...` clean; `gofmt` clean; codegen, shape-refusal and `validate.py` OK; 1101 contract tests OK; PLT-11 guards (`TestEveryTenantTable|TestTenantReach|Reviewed|TestEveryTenant|TestTenant|TestEverySecurity`) OK with the pgsodium shim; `execution/controller`, `record/reconstruct` (golden regenerated with `-update`: one added `SIGNING_OUTAGE_RECOVERED` event, head `recev_mem0035`), `record/export`, `platform/signoutage`, `trust/recorder` OK. Shim-only failures (the database signature checks the shim does not do): `record/outage` `TestAFailedAppendLosesNothingAndIsRetried/lie`, and `record/chain` `TestTheDatabaseRefusesAnEventSignedAsAnotherVersion` when run without the shim.
- A1737: the two reds were seen failing locally, at their commits, and not in CI ("red not observed in CI: queue").
- Open: the neutrality guard still reports the inherited `capability-evidence-record.v2.json workflow_term:case 4 > baseline 0` (an Architect decision on extending #1954 to a new major of a published contract).

## Pre-work for the next agent
- Exact next step: compose `outage.Tracker` in `cmd/core` once #1748 gives the sweeper its caller and a call timeout is configured (AGENT-16).
- Open questions (Architect): the second-core waiting set (a database read at each recovery, or accept a late end).
- Files to read first: `platform/signoutage/README.md`, `record/outage/tracker.go`, `execution/controller/recover.go`.
- Do not touch: merged migrations 0013, 0072; the SYNTHETIC timing values.

## Session 2026-12-28 · SEC-24 · adversarial pass on the tracker gap (the Architect's order of 28 Dec 2026, Interim)

The gap: the outage tracker (`record/outage`) is not composed in `cmd/core`, so every writer (`chain.Appender`, `recorder`, `controller`) runs with `Outage == nil` in the shipped core. What I tried, and what I found:

| Attempt | Result |
|---|---|
| Refusal with no tracker: does the writer still refuse (INV-07)? | Yes. `Append` returns the signing error, the transaction rolls back, no row is left. New test `TestAWriterWithNoTrackerStillRefusesAndWritesNothing`. Mutant (`Append` returns nil on a signing failure) is caught. |
| A tracker that fails on every call: can it hide the refusal or make the work look done? | No. `signoutage.Join` keeps both errors visible to `errors.Is`; a failing `Recovered` does not fail the append that signed. New test `TestAFailingTrackerNeverHidesTheRefusalNorTurnsItIntoSuccess`. Mutant (`Join` returns only the report error) is caught. |
| Two cores, one per-process `waiting` set | By design the outage and its counts live in the table; the set only skips a database call. A core that restarted reloads it (`TestARestartMidOutageStillWritesOneSummary`); two sweepers write one event (`TestDoubleRecoveryAndTwoSweepersWriteOneEvent`). |
| Crash between Refused and Settle; at each step of Settle | Covered, one event, nothing lost (`TestACrashAtEachStepOfSettleLosesNothingAndWritesOneEvent`). |
| Recovered racing Refused of the same class | Covered (`TestARefusalThatLandsDuringARecoveryOfTheSameClassIsNotForgotten`). |
| Clock skew (end before start) | Refused, outage stays open (`TestAnEndBeforeTheStartIsRefusedAndTheOutageStaysOpen`). |
| Wrong tenant / class outside the set / replayed Settle | Covered (`TestWrongTenantIsRefused...`, `TestAClassOutsideTheSetIsNeverCounted`, double settle). |
| Huge count | Not tested: the columns are bigint, and 2^63 refusals are unreachable in a test. Open point, no known defect. |

Finding: the gap is a visibility gap only. With no tracker in the core, a signing outage refuses work exactly as before and is logged by the caller, but no SIGNING_OUTAGE_RECOVERED summary reaches the Record, so REQ-AUD-001's after-the-fact summary does not exist in production until the tracker is composed. Nothing can turn a refusal into a success. I did not build the composition (not asked).

Open, named follow-up: compose `outage.Tracker` in `cmd/core` (a login per tenant for the emitter, the call timeout from configuration with no default, the sweeper calling `Settle`). Owner: the Architect to assign (EXE/SEC task).

Local note: with the pgsodium shim, `TestAFailedAppendLosesNothingAndIsRetried/lie` fails because the shim's signature verification always returns true; it is a shim artifact, not a code defect (CI uses the real extension). Not observed in CI: queue.

# Session 2026-12-28 · SEC-24-outage-summary · folded
- [#1841](https://github.com/Noemai-org/noema/pull/1841) (head `1f662782a`) was merged, with a merge commit and no rebase, into [#1797](https://github.com/Noemai-org/noema/pull/1797)'s branch `feat/TRU-RELEASE-2b-decision-members-oidc` on the Founder's order of 28 Dec 2026 (Release bundle). Further work on this task goes on that branch. Its checks and attack notes are in the 28 Dec section of `status/TRU-RELEASE-2b.md`.

# Session 2026-12-29 · SEC-24 · compose the signing-outage tracker in `cmd/core` (A2401; IO)

## Session summary
- What changed (PR: the one this file travels in, STACKED ON [#1797](https://github.com/Noemai-org/noema/pull/1797), which carries migration 0237 as edited by A2390a): `cmd/core/compose_signing_outage.go` builds one `record/outage.Tracker` for each tenant (`signingOutagePort`, a `signoutage.Port` that routes by tenant and refuses a tenant with no login, `ErrNoOutageTrackerForTenant`). Settings: `NOEMA_SIGNING_OUTAGE_DSN_DIR` (one file per tenant, the tenant's own `orchestrator_rw__<tenant>` login, read through the checked secret reader `loginPools`/`keyfiles`: a regular file you own, mode 0400, no link) and `NOEMA_SIGNING_OUTAGE_TIMEOUT_MS` (`Tracker.Timeout`, no default). Neither set: no tracker, nothing changes. One without the other, an invalid value, no orchestrator key ring, or a login that is not the tenant's `orchestrator_rw` login: the core refuses, naming the setting and never a value, login or password.
- The one small wiring commit: `buildComponentsWith` builds the port after the orchestrator Recorder (its key ring signs the summary as `core-workflows`; `orchestratorRecorder.signer`), keeps it on `Components.SigningOutage` and on the process's metrics; `obsMetrics.appender`, the decision writer's configuration (`wire_decisions.go`, and `RecorderConfig.Outage` in `orchestrator/portadapters/trust`, one field and its pass-through) and each Execution controller (`Outage`, which the sweeper's `Recover` settles through) take it from there.
- INV-29: the login is the orchestrator's, the database grants EXECUTE on the five functions to `orchestrator_rw` alone and gives it no privilege on the table (migration 0237 as edited in #1797), the model service has no database login, and `TestTheModelServiceNeverSeesTheTrackersSettingsOrLogin` finds no mention of the settings, `signing_outage_` or `orchestrator_rw` under `services/model` and none in the model's Compose service. A2401 said "INSERT-only on its own summary table": the built form is stricter (no table privilege at all; only the five functions).
- Founder's value: `Tracker.Timeout` 10 s (A2401) is configuration, `NOEMA_SIGNING_OUTAGE_TIMEOUT_MS=10000`; it is in no code and in no deployment file in this PR.
- Red `d373e45d9` (does not build: undefined `signingOutagePort`, `buildSigningOutage` ...; first failing assertion once it builds: `TestAnUnsetTimeoutRefusesToStartTheTracker`), green `compose_signing_outage.go` commit; red `wire` commit (does not build: `RecorderConfig.Outage`, `Components.SigningOutage`, `obsMetrics.outage`), green adapter commit, then the wiring commit. "red not observed in CI: queue" (A770).
- The inventory guard `TestEveryRecordAppenderOfTheCoreIsObservedOrNamed` names `compose_signing_outage.go` as not observed, with its reason (the tracker's own summary appender reports to nobody on purpose). `wire_readiness_test.go` lists `SigningOutage` as not a component /readyz names (the core serves without it, as before).
- Tests (REQ-AUD-001, REQ-SEC-001, REQ-SEC-004, REQ-SEC-009; INV-07, INV-12, INV-29, AGENT-16): `cmd/core/compose_signing_outage_test.go`, `compose_signing_outage_wire_test.go`, `orchestrator/portadapters/trust/recorder_outage_test.go`.

## Attack
| Mutant (each reverted) | Killed by |
|---|---|
| a default of 10 s when the timeout is unset | `TestAnUnsetTimeoutRefusesToStartTheTracker`, `TestTheComponentsHoldTheTrackerOnlyWithTheOrchestratorsKeys` |
| the setting ignored (a fixed 10 s) | `TestTheTimeoutIsTheSettingsAndEachTenantHasItsOwnTracker` (2500 ms case) |
| no check of the login name | `TestOnlyTheOrchestratorLoginOfTheTenantIsAccepted` (no user, a reader) |
| the check names the group only (another tenant's login accepted) | same test ("another tenant") |
| a tenant with no login is answered with another tenant's tracker | `TestATenantWithNoLoginHasNoTrackerAndNothingIsCounted` |
| the tracker's own appender reports to a port | `TestTheTimeoutIsTheSettingsAndEachTenantHasItsOwnTracker` |
| appender, controller, decision writer not given the port | `TestAnAppenderBuiltThroughTheMetricsReportsToThePort`, `TestTheDecisionWriterAndEveryControllerAreGivenThePort` |
| the metrics never given the port | `TestBuildComponentsGivesTheProcessMetricsThePort` (first run of this mutant survived; the test was added) |
| a signer-less tracker accepted | `TestATrackerWithoutTheOrchestratorSignerIsRefused` |
Also tried: a group-writable login file and a symlinked one (both refused), a trust/execution/emitter/reader/superuser login in the file (refused), a malformed tenant file name (refused by `loginPools`), the same login in two tenants' files (refused by `loginPools`), a timeout of `0`, `-5`, `10s`, `1.5`, ` 10000` and an overflow (all refused and never echoed).

## Not built, and why
- The login itself and its mount in the deployment (`deploy/compose/postgres/init.sh`, `deploy/compose/bench-stack.yml`, `netcheck/profiles.py`): `deploy/` is outside this PR's paths and needs its own PR with SR's read and the Founder's provisioning (A2401). Until then no deployment sets the two settings, so no deployment reports an outage.
- The appenders that do not go through `Obs.appender` (evidence, explainer, confirmation, recorder-facts, outcome-watch, pack set, gateway, the orchestrator's investigations) do not report; each is named in `obs06_wiring_test.go` as not observed. Trust's grant issuer and the decision writer do report (via `RecorderConfig.Outage`).
- A tracker per tenant means a connection pool per tenant for it; if the dedicated login is the same orchestrator login the Recorder uses, the database sees two pools of one login.
- Real pgsodium (CI only): `record/outage` `TestAFailedAppendLosesNothingAndIsRetried/lie` fails locally under the shim, as before.

## Pre-work for the next agent
- Exact next step: a `deploy/` PR that mounts the `orchestrator_rw__<tenant>` login file at a path and sets `NOEMA_SIGNING_OUTAGE_DSN_DIR` and `NOEMA_SIGNING_OUTAGE_TIMEOUT_MS=10000` on the core only.
- Do not touch: migration 0237 here (it lives in #1797).


---

# Session 2026-12-29 · SEC-24 (the silent appenders report to the tracker)

## Session summary
- Built (STACKED ON [#2020](https://github.com/Noemai-org/noema/pull/2020), A2381): the ten Record appenders of `cmd/core` that were named in `obs06_wiring_test.go` as "not plumbed" are now built through `obsMetrics.appender`, so each reports a signing refusal to the tracker's port and its append is timed with the others: the Evidence adapter's and the held-evidence seal's (`compose_evidence_adapter.go`, `compose_held_evidence.go`), the Evidence recorder (`compose_evidence_recorder.go`), the explainer, the confirmation route, the Trust recorder-facts freeze row, the Outcome watch (its writer and the exposure driver), the pack set's `PACK_LOADED`, the Input Gateway and the orchestrator's investigation store. The eight classes of the brief are these ten files (evidence is three of them).
- The orchestrator's Recorder is built before the tracker (its key signs the summary), so its appender cannot have the port when it is made. `obsMetrics.setOutage` keeps every appender made through the metrics and gives them the port when it is set, so an appender is given the port whether it was built before or after it.
- Each builder gets the process's metrics in the way its neighbours do: a field (`explainerIn.Obs`, `exposureIn.Obs`, `packSetsIn.Obs`, `evidenceFromTrust.Obs`, `heldEvidenceIn.Obs`, `Components.Obs`, which is not a component `/readyz` names and is listed so in `wire_readiness_test.go`) or a parameter named `procObs` (`buildRecorder`, `buildEvidenceRecorder`, `buildConfirmationRoute`, `buildGateway*`).
- The allowlist in `TestEveryRecordAppenderOfTheCoreIsObservedOrNamed` keeps one entry, the tracker's own summary appender (it reports to nobody on purpose). No test was weakened; `TestTheCompositionHandsTheMetricsToEveryCallSite` gained the new hand-offs as ratchet strings.
- Red `87a2e80bc` (first failing assertion: `compose_confirmations.go builds a chain.Appender that is neither observed (Obs.appender) nor named as not observed`, ten files; red not observed in CI: queue). Then the wiring and `compose_signing_outage_appenders_test.go`.
- Tests (REQ-AUD-001, REQ-SEC-001; INV-07, INV-29): `TestAnAppenderBuiltBeforeThePortIsGivenItWhenItIsSet`, `TestTheEvidenceRecorderAppenderReportsToThePort`, `TestTheInvestigationStoreAppenderReportsToThePortOnceItIsSet`, `TestTheExposureDriverAppenderReportsToThePort`, plus the two ratchets above.

## Attack
| Mutant (each reverted) | Killed by |
|---|---|
| `setOutage` does not update appenders built earlier | `TestAnAppenderBuiltBeforeThePortIsGivenItWhenItIsSet`, `TestTheInvestigationStoreAppenderReportsToThePortOnceItIsSet` |
| the exposure driver's appender not built through the metrics | `TestTheExposureDriverAppenderReportsToThePort` |
| the evidence recorder's appender not built through the metrics | `TestTheEvidenceRecorderAppenderReportsToThePort` |
| the recorder-facts appender not built through the metrics | `TestEveryRecordAppenderOfTheCoreIsObservedOrNamed` |
| the explainer is given no metrics (`explainerIn{Obs: d.Obs`) | `TestTheCompositionHandsTheMetricsToEveryCallSite` |
| the gateway surface is given nil metrics | `TestTheCompositionHandsTheMetricsToEveryCallSite` |
| the port never handed to the metrics (`setOutage` not called) | `TestBuildComponentsGivesTheProcessMetricsThePort` |
- Wrong tenant: unchanged; the port answers per tenant and a tenant with no tracker is refused (`ErrNoOutageTrackerForTenant`); a refusal of an appender whose tenant has no tracker costs only the report (the signing failure is still the append's error). Replay: a retried append that signs reports again; the tracker counts per class and does not double an open outage. Clock skew: the tracker's own clock stamps the outage, not the appender's.
- Not proved by a behaviour test (only by the source ratchet, because they need a live database or a full pack set): the confirmation route, the explainer, the pack set, the gateway, the held-evidence seal, the recorder-facts freeze row and the Evidence adapter's seal. A hand-off dropped at one of their call sites is caught by the ratchet strings; an appender that is wrapped but whose builder is never reached in a deployment is not.
- Timing side effect: these appends now also feed `noema_record_append_ms`; the gate counters are untouched (`TestInTheComposedCoreOnlyAGateWithALiveSourceReadsAZero` passes).
- Not run: the full `go test ./...` of other packages; CI. The `cmd/core` package passes under the local pgsodium shim apart from what is named in the PR.

## Pre-work for the next agent
- Exact next step: the `deploy/` PR that mounts the tracker's login and sets its two settings (unchanged from the section above).
- Do not touch: migration 0237 (in [#1797](https://github.com/Noemai-org/noema/pull/1797)).

# Session 2026-12-30 10:30 WAT · SEC-24 · SR's finding on [noema#2020](https://github.com/Noemai-org/noema/pull/2020)

- What changed: the tracker accepts a tenant's login only when it equals `orchestrator_rw__<tenant>` exactly. The earlier `strings.HasPrefix` check accepted `orchestrator_rw__ten_aab` for tenant `ten_aa` and a suffixed login. Red commit first (`TestATenantWhoseIdIsAPrefixOfAnotherCannotTakeTheOthersLogin`: two cases accepted), then the one-line fix.
- Hand mutant: restoring the prefix check fails the new test (run locally). The existing login tests (another power, another tenant, model login, reader, emitter, superuser) pass at this head.
- Not run here: the full `cmd/core` suite and CI (local run only: the named tests).
- Pre-work for the next agent: read CI at this head; merge this branch into [noema#2025](https://github.com/Noemai-org/noema/pull/2025) and [noema#2030](https://github.com/Noemai-org/noema/pull/2030).
