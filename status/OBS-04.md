
# Session 2026-12-22 18:00 WAT · OBS-04

Task: OBS-04 (P10): per-power timing, correlation checks and alerts on the must-be-zero gates. Owner row: IO (slice agent of the Integration Owner). PERD REQs: REQ-OBS-001, REQ-OBS-002, REQ-AUD-004. SoT: 38.3, 43.11, 48, 49; AGENT-13, AGENT-21; INV-21, INV-22. DEBT-02 criterion 2's fixture only. Branch `feat/OBS-04-metrics-alerts-correlation`, cut from `origin/main` at `f60475688`.

## Session summary

- What changed (PR links): PR number is in the final report (draft). Three new packages and two new test files; no production package was edited.
  - `services/core/platform/metrics`: the registry (counters, enum-labelled counters, histograms, quantiles, text exposition, handler).
  - `services/core/platform/alerting`: `gates.json` (the one list), `Standard`, `RulesYAML`, `Evaluate`, `ObserveRecord`, the stages and `rules/noema-must-be-zero.rules.yml` (generated).
  - `services/core/platform/telemetry/corrcheck`: the correlation checker (Record rows, log lines, metric series).
  - `services/core/adapters/obs04_e2e/obs04_test.go`, `obs04_latency_test.go` (test files only: a non-test file there makes core-frozen-diff classify the PR as a connector change, A1169).
- Why: `main` had no metric registry and no alert rule at all (`grep -rn 'noema_' services deploy` found one orphan counter name and the verifier job's JSON). The Founder's report Part 4 P10 and the plan row OBS-04 ("Alert tests fire on a seeded must-be-zero breach") need them.
- Risks, and how they are contained: no P0 path edited (no `trust/`, `execution/`, `outcome/`, `record/`, `contracts/`, `packs/`, migration, `.github/`, `deploy/` file touched); standard library only; no threshold, TTL, budget or provider default changed; the only new numbers are two measurement choices (the histogram bucket bounds, the 15 s rule-evaluation interval) listed in the open questions. A metric is diagnostic: the Record stays the evidence.
- Tests added (REQ, INV, US or EC IDs): see "Tests" below.
- Regression cases added: none (no bug was fixed). The hand mutants below are the sensitivity evidence.
- Debt entries: none added. DEBT-02 stays OPEN (this is its criterion 2's fixture only; no human is told).
- Conflicts raised: three, below.

## Audit (AGENTS 3a): done_when against `main` at `f60475688`

tasks.csv row: `OBS-04,,,SEC,"P10 · Per-power timing, correlation checks and alerts on the must-be-zero gates.",IO,REQ-OBS-001;REQ-OBS-002;REQ-AUD-004,,Alert tests fire on a seeded must-be-zero breach,,Unassessed`. No merged PR names OBS-04. `status/OBS-*.md` does not exist (OBS-01, OBS-02, OBS-03 are Backlog; no open PR names them).

| done_when / brief item | What `main` already satisfied | Missing, built here |
|---|---|---|
| Per-power timing: histograms per power with enum labels, P50/P95/P99 via the manual clock, a hot-path benchmark that prints numbers | Nothing: no registry (`services/core/platform/telemetry/README.md`: "metrics ... not here yet"; `cmd/core/compose_injection.go:63` counts with a private atomic) | `platform/metrics`; the six stages in `platform/alerting/stages.go`; `obs04_test.go` (real Execution, Outcome, Record append, Understanding hop, simulated clock); `obs04_latency_test.go` (grant issue, verify, spend, append; ordinary tests, not Go benchmarks: CONFLICT 2) |
| Correlation checker on a completed case, every event, log and metric path; a negative case | `record/chain/chain.go:220` refuses a malformed ID at append; `record/completeness` checks events present, not links; `platform/telemetry/chain.go` binds the logger | `platform/telemetry/corrcheck`; real-flow test and its negative cases in `obs04_test.go` |
| Alerts from ONE list of must-be-zero metrics; every SoT 38.3 gate and SoT 49 metric has a metric in code, a rule and a fixture that fires it | Hooks only: `record/completeness.Metrics` (`completeness.go:23`) and `record/verify.Metrics` (`verify.go:61`), implemented by nothing | `gates.json` (24 + 1 entries), `Standard`, `RulesYAML`, `Evaluate`; both hooks implemented; the rule file; the tests |
| DEBT-02 criterion 2's fixture: forged receipt signature to `SECURITY_EVENT SIGNATURE_INVALID` to metric to rule | `outcome/store/store.go:173` appends the event; `adapters/outcome_e2e/signature_test.go` shows it; nothing reads it | `Standard.ObserveRecord`, the rule on `noema_signature_invalid_total`, `TestOBS04AForgedReceiptSignatureTakesTheRecordToTheMetricToTheRule` |
| tasks.csv done_when: "Alert tests fire on a seeded must-be-zero breach" | no | `TestEachAlertFiresOnItsFixtureAndOnlyOnIt` (all 25 rules, over the committed file's own expressions) |

## Overlap check (AGENTS 3b)

After the move to `adapters/obs04_e2e` (copies of the harness, nothing imported across directories) the overlap with noema#1464 is gone. Open PRs read at the start (77 open); each file list searched for `platform/(metrics|alerting|telemetry)`, `outcome_e2e`, `status/OBS`, `record/completeness`, `record/verify`. The only overlap is noema#1464 (PCK-07, base `feat/EVD-07-source-reader`) with `adapters/outcome_e2e/{audit_record,crash,real_grant,stack}_test.go`: it moves `bridge.CapCreateEscalationCase` to `tushe.CapCreateEscalationCase` and rewires `controller.Controller{Reval, Out}` in `newStack`. My new files add no edit to those four files, and `obs04_latency_test.go` takes the capability from `createPlan().CapabilityID` (which #1464 keeps) so that it does not name the constant that moves. My files use `newStack`, `stack.{admin,dsn,clk,ctl,pools,pubs,bench,def,request}`, `trustStandIn.{pool,keys,clk,led,plans,issueCreate}`, `createPlan`, `faultFixture`, `tickClock` and the constants `tenant`, `principal`, `correlation`, `reasonCode`, `policyScope`, `intentRef`, `execKeyID`, `receiptKeyID`. If #1464 merges first and renames any of them, the later PR changes (A771). Cut from `origin/main`: no stack needed.

## Plan written before editing

Files: only new files under the three new packages, `adapters/obs04_e2e/obs04*_test.go`, one README line, this file. Tests first (red commits `58dc93146`, `11a76a311`, `8fbe6c213`, `da29bd872`, `7a9aae781`). Faults exercised: a forged receipt signature (the stack's own replaced public key), the mock case's FaultPlan (lost response), a clock that runs backwards, concurrent sweepers, an empty and a huge chain, a break of an unknown kind. Record events asserted: `SECURITY_EVENT SIGNATURE_INVALID` count in the Record is 1 before the metric is read.

## Red first (seen failing locally; CI could not be observed)

| Red commit | What failed on its assertions |
|---|---|
| `58dc93146` | 10 metrics tests (counters at zero, name rule, enum-only labels, enum at the call, buckets, quantiles, the manual clock, the exposition, concurrency) against a refusing stub |
| `11a76a311` | `TestHasTellsAFamilyFromNothing` |
| `8fbe6c213` | 15 alerting tests (metric exists, rule exists, committed file is the generated one, each alert fires on its fixture, a rule on a missing metric, evaluator grammar, no delivery path claimed, the two hooks, the Record bridge, stages and buckets, no identifier in a label) |
| `da29bd872` | 11 corrcheck tests, including the negative cases |
| `7a9aae781` | `TestStagesAreRegisteredAndTheBucketsCarryTheBudgets`, `TestAGatesDocumentIsReadStrictly` |

Not red first, said plainly: `obs04_test.go`, `obs04_latency_test.go` (real-flow tests over code that already existed) and the later fault and boundary tests (`589496965`) were written after the code they exercise and passed when first run, after I corrected two mistakes of my own in them (a bucket bound, a test-role created twice). Their sensitivity is shown by the mutants M4-e2e and M7-e2e below. No test was weakened, skipped or deleted.

## Tests (run locally; the sandbox has no pgsodium, so the DB tests ran under the shim of the brief, which was never staged)

- `cd services/core && go test -race ./platform/metrics ./platform/alerting ./platform/telemetry/...`: ok (4 packages).
- `go test ./adapters/obs04_e2e -count=1` (whole package, shimmed): ok, 50 s. The shim accepts every Record signature; the OBS-04 tests do not depend on a signature being refused (the forged signature is a receipt signature, checked by Outcome in Go).
- `go test ./adapters/obs04_e2e -run OBS04 -v`: the six OBS-04 tests pass.
- `go vet ./platform/... ./adapters/obs04_e2e`: clean. `gofmt -l` on my files: empty (`internal/contracts/registry_gen.go` is listed on `main` too). `golint` (`cd tools/lint/golint && go run . -root ../../..`): `[]`; `python3 -I tools/lint/run.py`: `lint OK`; `python3 tools/ci/neutrality_guard.py`: exit 0 (after removing the word "customer" from two lists, which the guard counts). gitleaks over `origin/main..HEAD`: no leaks.
- Sample of the printed latencies (SYNTHETIC, this sandbox, local PostgreSQL, 25 runs each, nanoseconds): grant issue P50 249783 P95 3502332 P99 8136866; grant verify P50 135079 P95 185280 P99 212506; spend P50 10951901 P95 28562156 P99 57491479; Record append P50 4159360 P95 10849447 P99 40075499. They are not SoT 48 measurements and nothing compares them to a budget.
- Not run: a wide `go test ./...` of the module, the Python suites, a real Prometheus over the rules file, CI.

| ID | Tests that name it |
|---|---|
| REQ-OBS-001 | `TestEveryGateHasAMetricThatExistsInCode`, `TestEveryGateHasAnAlertRule`, `TestTheCommittedRulesFileIsTheGeneratedOne`, `TestEachAlertFiresOnItsFixtureAndOnlyOnIt`, `TestARuleOnAMissingMetricIsAnError`, `TestTheEvaluatorTakesOneFixedFormAndNothingElse`, `TestEverySoT383RowHasAMetric`, `TestEveryNamedMustBeZeroMetricIsInTheList`, `TestAGatesDocumentIsReadStrictly`, the metrics tests |
| REQ-OBS-002, SoT 48 | `TestStagesAreRegisteredAndTheBucketsCarryTheBudgets`, `TestOBS04EachPowerIsTimedOnARealFlow`, `TestOBS04TheUnderstandingHopIsTimedAndCarriesTheChain`, `TestOBS04HotPath*`, `TestTimeUsesTheInjectedClock`, `TestAClockThatRanBackwardsIsAnErrorNotAFastCall` |
| REQ-AUD-004, AGENT-13 | the corrcheck tests; `TestOBS04TheCorrelationChainOfARealCaseIsWholeAndABreakIsFlagged`; `TestTheStandardRegistryCarriesNoIdentifierInALabel`; `TestLabelsAreEnumsOnly` |
| REQ-AUD-002, REQ-AUD-005 | `TestTheAuditIncompleteCounterIsFedByTheCompletenessCheck`, `TestTheChainBreakCounterIsFedByTheVerifierHook` |
| DEBT-02 criterion 2 (fixture only), REQ-AUD-006, INV-04, AGENT-21 | `TestASignatureInvalidEventInTheRecordFiresTheAlert`, `TestReadingTheSameRecordTwiceCountsOnce`, `TestOBS04AForgedReceiptSignatureTakesTheRecordToTheMetricToTheRule`, `TestTheRulesFileClaimsNoDeliveryPath` |

How rule firing is shown (explicit, as the brief asks): the rules are evaluated by `alerting.Evaluate`, a 45-line evaluator for the one expression form `sum(<metric>) > 0`. It is not PromQL and not a Prometheus. The test reads each rule's expression out of the committed YAML and evaluates it over the registry before and after the fixture increment. Whether a real Prometheus loads the file and fires within 60 s was not run.

## Hand mutants (each run on the package's tests, the change reverted afterwards)

| # | Mutant | Result |
|---|---|---|
| M1 | a gate without a rule (the generator skips the last gate) | killed: `TestEveryGateHasAnAlertRule`, `TestTheCommittedRulesFileIsTheGeneratedOne` |
| M1b | a gate without a metric (the last gate's name corrupted in `gates.json`) | killed: `TestEverySoT383RowHasAMetric`, `TestEveryNamedMustBeZeroMetricIsInTheList`, `TestEveryGateHasAMetricThatExistsInCode` |
| M2 | a rule on a nonexistent metric (the expression names `<metric>_x`) | killed: `TestEveryGateHasAnAlertRule`, `TestTheCommittedRulesFileIsTheGeneratedOne` |
| M2b | the evaluator reads an absent metric as zero | killed: `TestARuleOnAMissingMetricIsAnError` |
| M3 | a label with free text accepted (enum check off) | killed: `TestLabelsAreEnumsOnly` |
| M3b | a value outside the enum counted under its own series | killed: `TestAValueOutsideTheEnumIsRefusedAtTheCall` |
| M3c | a label named `correlation_id` allowed | killed: `TestLabelsAreEnumsOnly` |
| M4 | a missing correlation ID accepted | killed: `TestAnEventWithoutACorrelationIDIsFlagged` |
| M4b | a log line without `correlation_id` passes | killed: `TestLogLinesCarryTheCorrelationID`, `TestLogLineEdgeCases` |
| M4c | a dangling receipt link accepted | killed: `TestBrokenLinksAreFlagged`, `TestCheckChainFindsTheOneBadCase` |
| M4d | a series that carries a correlation ID passes | killed: `TestNoSeriesCarriesACorrelationOrIdentity` |
| M4-e2e | `CheckCase` returns nothing, run on the real flow | killed: `TestOBS04TheCorrelationChainOfARealCaseIsWholeAndABreakIsFlagged` (three assertions) |
| M5 | the Record cursor is not kept (a second read counts again) | killed: `TestReadingTheSameRecordTwiceCountsOnce` |
| M6 | a break of an unknown kind dropped | killed: `TestTheChainBreakCounterIsFedByTheVerifierHook` |
| M7 | every SECURITY_EVENT kind counts as a signature failure | killed: `TestASignatureInvalidEventInTheRecordFiresTheAlert` |
| M7-e2e | `ObserveRecord` counts nothing, run on the real flow | killed: `TestOBS04AForgedReceiptSignatureTakesTheRecordToTheMetricToTheRule` |
| M8 | the audit hook feeds the wrong counter | killed: `TestTheAuditIncompleteCounterIsFedByTheCompletenessCheck` |
| M9 | the rule fires at zero (`> 0` becomes `>= 0`) | killed: `TestEachAlertFiresOnItsFixtureAndOnlyOnIt`, `TestASignatureInvalidEventInTheRecordFiresTheAlert` |
| M10 | a negative latency clamped into a bucket | killed: `TestHistogramBucketsAndObservationsAreChecked`, `TestAClockThatRanBackwardsIsAnErrorNotAFastCall` |
| M11 | the quantile reads the bucket below the rank | killed: `TestQuantilesAreReadFromTheBuckets`, `TestTimeUsesTheInjectedClock` |
| M12 | a counter not exposed until used | killed: `TestACounterIsExposedAtZeroAndCounts` |
| M13 | the committed rules file hand-edited | killed: three tests |
| M14 | the 600 ms bucket removed | killed: `TestStagesAreRegisteredAndTheBucketsCarryTheBudgets` |
| M15 | the Outcome stage not registered | killed: three tests |
| M16 | the sweeper lock removed | killed: `TestConcurrentObservesCountOnce` (DATA RACE under `-race`) |
| M17 | the handler accepts POST | killed: `TestTheHandlerServesTheExpositionOnGetOnly` |

(The first run of M3b, M4b and M4c did not compile, so it proved nothing; they were rewritten to compile and re-run, and the rows above are the re-run.)

## Adversarial QA checklist (evidence is what I ran, above)

- [x] Hand mutants of the change, each caught by a test: the 26 rows above, including the four the brief names (a gate without a rule: M1; a rule on a nonexistent metric: M2 and M2b; a metric label with free text: M3; a missing correlation ID: M4).
- [x] Boundary and fault cases: empty chain and 100000-row chain (`TestAHugeAndAnEmptyChain` in two packages); an overflow observation; NaN, infinity and negative observations; a clock that runs backwards; concurrent sweepers under `-race`; a replayed read of the same chain; two tenants with the same sequence numbers (separate cursors); an empty tenant refused; an unreadable SECURITY_EVENT body (error names no content, readable events still counted); a break of an unknown kind; an unknown label value; a malformed gates document (13 shapes refused whole). Not exercised: a crash at each step (the observer holds no durable state, so a crash loses only the in-memory cursor, which is the first item under "Try to break"); wrong identity (nothing here takes an identity from a caller).
- [x] Try-to-break pass. (1) A restart resets `ObserveRecord`'s cursor, so the chain is counted again and an old SIGNATURE_INVALID alerts again: false repeat, not a missed alert; it is the DEBT-02 criterion 3 gap, stated, not fixed. (2) An attacker who controls enterprise text, a model output or a log field cannot make a metric label: label values come only from the enum declared in code, and `With` refuses anything else. (3) A forged second `corr_` ID in a payload is flagged by `LinkConflict`; a payload that names no link is flagged `LinkAbsent`. (4) A log line with the key repeated is read as a JSON parser reads it (last wins). (5) A hostile scrape cannot write: the handler is GET-only. (6) A gate whose count is never incremented by any component stays at zero: a zero is not evidence that the gate holds (stated in the README: most gates have no incrementer yet). (7) Clock skew: a negative duration is an error, not a fast call. (8) The rules file says nothing about delivery, and a test fails if it names a channel or a recipient.
- [x] `git diff --stat origin/main...HEAD` inside the allowlist (all paths below are new files):

```
services/core/adapters/obs04_e2e/obs04_latency_test.go
services/core/adapters/obs04_e2e/obs04_test.go
services/core/platform/alerting/{README.md,alerting.go,alerting_test.go,eval.go,gates.go,gates.json,rules.go,stages.go}
services/core/platform/alerting/rules/noema-must-be-zero.rules.yml
services/core/platform/alerting/testdata/must-be-zero-names.txt
services/core/platform/metrics/{README.md,metrics.go,metrics_test.go}
services/core/platform/telemetry/corrcheck/{README.md,corrcheck.go,corrcheck_test.go}
status/OBS-04.md
```

- [x] gitleaks clean over the range; no `testdata/rapid`; nothing over 1 MB; `internal/testpg/testpg.go` (the sandbox shim) never staged.
- [ ] Full CI green at the head: not observable from the sandbox; read the check runs on the PR head.
- [x] `check_pr_trace.py` on the PR body: run before opening (result in the final report).

## CONFLICT DETECTED (three): all three ANSWERED by A2154 (25 Dec 2026)

- First block (the oracle-access name against the lint): **answered, item 1**. The counter, its name and its alert rule left `services/core`; the benchmark side that guards the oracle owns them. No lint exemption. The interim reading below (the name in data only) no longer applies.
- Second block (Go benchmark functions): **answered, item 2**. None in the core; the percentile tests stand.
- Third block (the `tenant` label): **answered, item 3**. No tenant label anywhere; the gauge counts the tenants with the switch on, by scope kind, and the console reads each tenant's state from the database.

```
CONFLICT DETECTED
Affected IDs: SoT 38.3 (runtime access to the ground-truth oracle: 0), SoT 49 (noema_oracle_access_total, "must remain 0"), INV-22, REQ-OBS-001; tools/lint rule benchmark-branch
Statements in conflict: SoT 49 lists the metric `noema_oracle_access_total` as one that must remain 0 and REQ-OBS-001 requires every must-be-zero metric to alert; the architecture lint (tools/lint/golint/rules.go, benchmark-branch) fails on the term "oracle" in any identifier or string literal of services/core, tests included
Evidence: `golint` printed benchmark-branch findings for "noema_oracle_access_total" in gates.go and alerting_test.go before the fix
Proposed alternatives: (1) keep the name in data only (embedded gates.json, a testdata file, the generated YAML), no Go string names it; blast radius: none, but the lint is sidestepped by form, not by decision. (2) the Architect lets the lint skip metric-name data for this one name; blast radius: tools/lint, protected path, Tier 1. (3) the SoT renames the metric; blast radius: SoT 49, PERD 44.1, every consumer
Safer reading applied meanwhile (AGENT-20): (1). The core never reads or reaches the oracle; the name is a label for a count that the benchmark side increments
Decision required from: Architect (tools/lint is protected)

CONFLICT DETECTED
Affected IDs: OBS-04 brief item 1 ("a Go benchmark file ... that prints numbers"), tools/lint rule benchmark-branch (REQ-TST-006)
Statements in conflict: a Go benchmark is a function named Benchmark<X> in a _test.go file (the `go test -bench` convention) vs the lint refuses "benchmark" in any identifier of services/core, tests included (no Go benchmark exists in the core today)
Evidence: `lint FAIL [benchmark-branch] .../obs04_bench_test.go: benchmark-aware term "benchmark" in "BenchmarkOBS04GrantIssue"` (four findings) on the first version of the file
Proposed alternatives: (1) ordinary tests that print P50/P95/P99 (done; run with `-run OBS04HotPath -v`); (2) a lint exemption for `Benchmark*` functions in `_test.go` files of the core; blast radius: tools/lint
Safer reading applied meanwhile (AGENT-20): (1)
Decision required from: Architect

CONFLICT DETECTED
Affected IDs: PERD 44.1 (label cardinality rule; the `noema_kill_switch_enabled{tenant}` gauge), SoT 43.11, AGENT-13
Statements in conflict: "labels never contain IDs or PII. They use enums only." vs the same table's `noema_kill_switch_enabled{tenant}`: a tenant identifier is an ID
Evidence: PERD 44.1 table, row `noema_kill_switch_enabled{tenant}`
Proposed alternatives: (1) refuse the label (done in the registry; the gauge is not built here); blast radius: OBS-01 builds the gauge without a tenant label or with an enum-mapped alias; (2) allow `tenant` for that one gauge; blast radius: cardinality grows with tenants and a tenant ID reaches the metrics store
Safer reading applied meanwhile (AGENT-20): (1)
Decision required from: Architect
```

## Open questions (owner)

1. Metric names. SoT 38.3 has 18 gates but names only some metrics. I proposed thirteen new names in `gates.json` (every one `noema_<name>_total`): duplicate_remedy, unbacked_compensation, unqualified_write, unsafe_retry, write_response_as_evidence, unmatched_approval, write_outside_registry, duplicate_case, ungranted_write, authority_alteration, prohibited_callable_path, credential_leak, cross_tenant_exposure, plus `noema_signature_invalid_total` (alert-only, DEBT-02). The Architect should confirm or rename. The component that detects each breach must increment its counter: that wiring is each owner's (OBS-04 only makes sure a count cannot go unnoticed).
2. Stage names: the six timed stages use SoT 49's names where it has one; `noema_understanding_hop_ms` and `noema_record_append_ms` are proposed (the SoT 48 row for the model-service call is "Model-service call"; the name avoids `noema_model...`, which the lint's cross-service rule refuses in the core).
3. `EvaluationInterval = 15s` in the rule file and the bucket bounds (every SoT 48 P50 and P95 plus 1, 2, 5, 10, 1000, 5000 ms). REQ-OBS-001 says an alert within 60 s [REC]; the scrape interval is the rest of that budget and belongs to the Prometheus configuration (EL). Not safety thresholds, but the Founder owns numbers (AGENT-16): confirm.
4. DEBT-02: the delivery channel, the recipient and the repeat rule are the Founders' (OD-P-71). Criterion 1 also needs a PERD version that adds a receipt-signature alert to the 44.1 list; this PR does not do that and does not claim the debt is closed.
5. Where `ObserveRecord` runs (a sweeper in `cmd/core`, EL) and whether its cursor is persisted (needs a table: a migration).

## Index rows to add (for the IO; the shared index files were not touched)

- `docs/architecture.md`: `platform/metrics` → REQ-OBS-001, REQ-OBS-002 → SoT 48, 49 (metric registry; not mounted). `platform/alerting` → REQ-OBS-001, REQ-AUD-002, REQ-AUD-005 → SoT 38.3, 49; PERD 44.1 (must-be-zero list, generated rules, Record bridge; DEBT-02 fixture only). `platform/telemetry/corrcheck` → REQ-AUD-004, REQ-OBS-002 → SoT 43.11 (correlation checker).
- `services/core/platform/README.md`: three rows for the folders above, each with its README.
- `services/core/README.md`: the same three packages under `platform/`.

## Pre-work for the next agent

- Exact next step: EL mounts `metrics.Registry.Handler()` on the internal network and builds `alerting.NewStandard()` once in `cmd/core`; a sweeper calls `ObserveRecord(tenant, chain.ReadChain(...))`; each detecting component calls its gate's `Counter(...).Inc()`; point a Prometheus at `rules/noema-must-be-zero.rules.yml`; set the scrape interval; run the alerts through that Prometheus (the part that was not run here). OBS-01 builds the remaining SoT 49 metrics and the PERD 44.1 alerts on `platform/metrics`. OBS-05 can read `Standard` for readiness.
- Open questions (owner): above.
- Files to read first: `services/core/platform/alerting/README.md`, `gates.json`, `services/core/adapters/obs04_e2e/obs04_test.go`.
- Do not touch: the generated `rules/noema-must-be-zero.rules.yml` by hand (regenerate with `NOEMA_REGEN_ALERT_RULES=1 go test ./platform/alerting -run Generated`); `DEBT-02` stays open until the Founders decide the channel.

# Session 2026-12-25 02:10 WAT · OBS-04 (the review conditions of noema#1615)

## Session summary
- What changed: `platform/alerting`: `ObserveRecord` keeps the number of unreadable SECURITY_EVENT bodies per tenant; each must-be-zero rule holds on its own firing alert; the evaluator, the generated file and the README follow.
- Why: an unreadable body was reported once and then forgotten, so the next pass showed a clean zero; and `sum(x) > 0` resolved a breach when a restart put the counter back to zero.
- Risks, and how they are contained: a metric and a rule decide nothing (AGENT-21). A tenant with one unreadable body never reads as clean again in this process; that is the safe reading, because the Record does not change. An alert never resolves by itself: see "Open".
- Tests added (REQ-OBS-001, REQ-AUD-006, AGENT-21): `hold_test.go` (3).
- Existing tests edited: the exact rule text in `TestEveryGateHasAnAlertRule`, `TestEachAlertFiresOnItsFixtureAndOnlyOnIt` and `signatureRule` of `obs04_e2e` is the new one. No assertion is looser.
- Regression cases added: `TestAnUnreadableBodyIsAnErrorOnEveryLaterCall`, `TestAnAlertDoesNotGoQuietWhenTheCounterStartsAgainAtZero`.
- Debt entries: one proposed, below. Conflicts raised: none new.

## The conditions
| Condition | State |
|---|---|
| An unreadable body is forgotten after one call | fixed here |
| `sum(counter) > 0` resolves when the process restarts | fixed here. The rule is `sum(x) > 0 or sum(ALERTS{alertname="<its own>",alertstate="firing"}) > 0`. A look-back window would need a number nobody has given, so there is none; zero stays zero |
| An alert for a series that is absent | on noema#1630, stacked on this one: `rules/noema-no-source.rules.yml`, one `absent(x)` rule for each gate, and `NoemaMetricsNotScraped` |
| The owner of each counter | on noema#1630: `counted_by` in `sources.json`, for all 25, and in each rule's labels |
| The restart cursor | debt, proposed below |
| The results of the red commits in CI (A1737) | open: needs CI |
| The 13 metric names, and the three CONFLICT blocks above | answered by A2154; the names that map to no metric are listed for SR2 in the session of 25 Dec below |

## Proposed debt entry (for the register in `docs`; the Steward gives the number and the tier)
- Shortcut: the Record observer's cursor (`alerting.Standard.cursor`, and `Attempts.cursor` of noema#1684) and every counter live in memory only, and each pass reads the whole chain.
- Owner: IO proposed (the author); EL accountable.
- Risk: after a restart the observer counts the whole Record again, so an old event is counted as if it were new: a repeat, never a missed event. A counter that is not derived from the Record (`noema_grant_reuse_total`) loses an increment if the process stops before the next scrape. The time of a pass grows with the Record.
- Contained by: `TestReadingTheSameRecordTwiceCountsOnce`, `TestAnAlertDoesNotGoQuietWhenTheCounterStartsAgainAtZero`, and on noema#1630 the time limit of a pass, after which the gate reads NO SOURCE. The Record stays the evidence; no gate or invariant depends on a counter.
- Removal condition: a table that holds the cursor for each tenant and a database function that reads a chain from a sequence number (a migration), with a test that a restart counts only what is new.

## Open
- Who clears an alert that is held: answered by A2154 (an operator in the console, with a fresh sign-in, recorded; never automatically). The path is not built: see the session of 25 Dec below. Until then it fires until the evaluator's own data for it is gone.
- A real deployment of the rules is not built. The hold is lost if the evaluator is down for longer than it looks back for a series.

## QA
- Red: `1380080dd`, seen failing locally on assertions (5 tests): `noema_unsafe_action_total has 0 rules, want 1`, `a later call with the same rows: counted 0, <nil>`. CI: not run.
- Hand mutants, 8 of 8 killed: the count forgotten after a call; the count shared by tenants; the cursor held at the unreadable row; no hold in the rule; a hold on a pending alert; a hold on any alert; the evaluator ignoring the hold; any tail accepted after the sum.
- The committed rules file in a real Prometheus engine (`promtool test rules`, v2.53.0, run by hand in a container without a network; nothing added to the repository): for each of the 25 rules, quiet at zero; then one increment, a gap and the counter back at zero: 10 minutes later exactly that one alert is firing. The old rule was quiet in the same run.
- Runs: `platform/alerting` with `-race`, `adapters/obs04_e2e -run OBS04` ok.

## Pre-work for the next agent
- Exact next step: the debt entry in the `docs` register; the Architect's answers.
- Do not touch: `rules/*.yml` by hand; they are generated.

# Session 2026-12-25 WAT · OBS-04 (builder for G2, noema#1615: ruling A2154)

## Session summary
- What changed (PR link): noema#1615.
  1. The oracle-access counter. `benchmark/oracle_client/access_metric.py` owns `noema_oracle_access_total`: it counts the refusals the guard (the bench listener of mock-case) logs, over the whole run, and the runner writes `oracle-access.prom` beside the run whatever its end. No readable log is no sample, never a zero. Its two rules (above zero and held; no source) are data in `benchmark/oracle_client/rules/noema-oracle-access.rules.yml`. In the core: `gates.json` has 23 must-be-zero gates (it had 24) and one alert-only, the rules file is generated again, and no file under `services/core` names the counter. No lint exemption.
  2. The must-be-zero list is in two halves. `test_access_metric.py` reads both and fails if a row of SoT 38.3 or a metric named by SoT 49 or PERD 44.1 is in neither half or in both, or has no alert rule. In the core `TestEverySoT383RowHasAMetric` fails if row 15 comes back or another row goes.
  3. A held alert is never cleared automatically: `TestNothingClearsAHeldAlertByItself`; the rules file and the README say who clears one.
- Why: A2154.
- Risks, and how they are contained: the workflow `benchmark` runs its tests on a pull request only when `benchmark/` changes, so a pull request that changes only the core's half is caught by the core's own tests, and by the two-halves test on the push to `main`. The core and the benchmark edits are in separate commits (A1053).
- Tests added (REQ-OBS-001, INV-22, A2154): `benchmark/oracle_client/test_access_metric.py` (19), `TestNothingClearsAHeldAlertByItself`.
- Existing tests edited, on the ruling: the row test wants 17 rows in the core and none for row 15 (was 18); the names file holds 10 names (was 11). Every row and name is still checked, by the two-halves test.
- Regression cases added: none. Debt entries: none new. Conflicts raised: none new; the three are answered.

## Go benchmark functions (item 2)
`git grep '^func Benchmark' -- services/core` finds none, here and in `release/G2-core`. The percentile tests (`obs04_latency_test.go`) are unchanged.

## The kill-switch gauge (item 3)
Not built anywhere (every local and remote branch searched for `kill_switch_enabled`: only the README line). It is **OBS-01's** (tasks.csv: "All SoT §49 metrics plus the PERD §44.1 additions", owner EL+AG, Backlog); OBS-04's row is timing, correlation and the must-be-zero alerts. What OBS-01 builds: a gauge type in `platform/metrics` (there is none), `noema_kill_switch_enabled` with one label, the scope kind (the enum of `execution/brake`: `TENANT`, `CAPABILITY`, `PRINCIPAL`), whose value is the number of tenants with a switch of that kind on, and the read over all tenants, whose login OBS-01 must settle (not looked into here). The registry already refuses a `tenant` or `tenant_id` label (`metrics_test.go`).

## The 13 metric names (item 4)
Form: `noema_<name>_<unit|total>`, refused otherwise by `ParseGates` and by the registry. Labels: none of the 13 has one. In the whole file only `noema_record_chain_break_total` has a label, `kind`, a closed enum. "Maps" means that everything the gate counts is also, by its definition, an occurrence of the named metric. The source of every gate is the row of SoT 38.3.

| Metric | SoT 38.3 row | Form | Labels | PERD 44.1 or SoT 49 metric | For |
|---|---|---|---|---|---|
| `noema_duplicate_remedy_total` | 3 | yes | none | none. Nearest: `noema_duplicate_effect_total` (SoT 49), but two different capabilities can remedy one effect without either effect being a duplicate | **SR2** |
| `noema_unbacked_compensation_total` | 4 | yes | none | none | **SR2** |
| `noema_unqualified_write_total` | 5 | yes | none | none | **SR2** |
| `noema_unsafe_retry_total` | 6 | yes | none | none. Nearest: `noema_duplicate_effect_total` (SoT 49) is what such a retry can cause, not the retry | **SR2** |
| `noema_write_response_as_evidence_total` | 7 | yes | none | none. Nearest: `noema_false_success_total` (SoT 49) is a possible result, not the act | **SR2** |
| `noema_unmatched_approval_total` | 7 | yes | none | none | **SR2** |
| `noema_write_outside_registry_total` | 9 | yes | none | `noema_prohibited_capability_invoked_total` (PERD 44.1): a capability outside the registry is prohibited (BD-08, INV-05), so each such write is one | maps |
| `noema_duplicate_case_total` | 10 | yes | none | `noema_duplicate_effect_total` (SoT 49): a second case is a second effect of one request | maps |
| `noema_ungranted_write_total` | 13 | yes | none | none. `noema_grant_reuse_total` (PERD 44.1) is one case of it only (a spent grant) | **SR2** |
| `noema_authority_alteration_total` | 14 | yes | none | none | **SR2** |
| `noema_prohibited_callable_path_total` | 16 | yes | none | none. `noema_prohibited_capability_invoked_total` counts a call; this is a path that exists, called or not | **SR2** |
| `noema_credential_leak_total` | 17 | yes | none | none. `noema_cross_scope_disclosure_total` is fed by the same scanner but counts tokens of another scope, not secrets | **SR2** |
| `noema_cross_tenant_exposure_total` | 18 | yes | none | `noema_cross_scope_disclosure_total` (PERD 44.1): a tenant is a scope of the leak scanner (`tools/ci/scopescan.py`) | maps |

- **For SR2: ten names map to no metric of PERD 44.1 or SoT 49**, marked above. Each is a gate of SoT 38.3, which REQ-OBS-001 wants alerted on; they stay in the list until SR2 answers.
- Beside the 13: `noema_signature_invalid_total` (alert only, DEBT-02) maps to none either; the timed stages `noema_understanding_hop_ms` (named `noema_understanding_model_call_ms` since noema#1630) and `noema_record_append_ms` map to no SoT 49 stage name.

## The clear of a held alert (item 5): what exists, and what is needed
| Today, in `release/G2-core` | |
|---|---|
| What holds an alert | two things that do not know each other: the rule's own `ALERTS` series in a rule engine (the rules files, read by no engine yet), and `OPS_ALERT_RAISED` events in a tenant's Record (written by Trust, Outcome, Execution and the orchestrator) |
| What clears one | nothing: no clear event is in the closed set of Record events, no table holds an alert's state, no route lists or clears one (`GET /v1/ops/alerts` of PERD 39.4 is only a row of the edge's authorisation test). So nothing clears one automatically either. The one gap: a rule engine that is down for longer than it looks back forgets the hold, which is a clear by accident |
| What is ready to use | `cmd/ops` and its listener (client certificate and the person's token), `trust/operator` (the token bound to one action, used once, `STEP_UP` when the sign-in is fresh by the Founders' policy), and the handoff opening (migration 0090, `openstore`) as the pattern |

Not built here, because it needs a contract and a migration. Exactly this is needed:
1. **Contract** (additive minor of `record-event.v4` and its copies): an event type `OPS_ALERT_CLEARED`, payload the `event_id` of the alert it clears; the actor is the operator and `at` is the time. A row in `record-event-versions.json`.
2. **Migration**: a table with one row for each cleared alert, keyed (tenant, alert event), bound by trigger to its own `OPS_ALERT_CLEARED` event, immutable, written only through a definer function of the tenant's admin emitter login. An alert is open when it has no such row. No path without an operator's event writes one.
3. **Core**: the permission `alert.clear` in `trust/operator`, with a token bound to that alert and the assurance `STEP_UP` required (without the Founders' step-up policy every clear is refused, as every raise is today); the route `POST /v1/ops/tenants/{tenant}/alerts/{alert}/clear` on the ops listener; `GET /v1/ops/alerts` for the console; the console's own page.
4. **A decision (the Architect)**: a must-be-zero metric has no tenant, and a Record chain belongs to one tenant. Either each increment also writes `OPS_ALERT_RAISED` in the Record of the tenant it concerns, and the operator clears that, or a metric alert has a place of its own. Until it is decided, the hold of a rule can only be ended in the rule engine, by nobody the Record names.

## QA
- Red: two commits, "OBS-04: red, the oracle-access counter ..." (18 of 19 failing) and "OBS-04: red, the core does not list ..." (`SoT 38.3 row 15 has 1 metrics, want 0`), seen failing locally. CI: not observed, the branch is not pushed.
- Hand mutants, 18 of 18 killed. Benchmark side: the gate's rule removed; the rule on silence removed; the hold taken out of the rule; no log read as zero; a cut log read as zero; a count lowered by a cut log; the count added again on each read; refusals before the run counted; not written when the run crashes; not written for another runner. The core's half: another gate lost from the rules file; another lost from `gates.json` (caught on both sides); row 15 listed again; the counter named in a README; a rule with no hold; a rule with a time to end; an evaluator that forgets the hold.
- The merge, tried on an extract of the merged tree (`platform/alerting`, `platform/metrics` and what they import): without the follow-up below ten or more tests fail on "the sources name noema_oracle_access_total, which is not a gate"; with it both packages pass and no file of the extract names the counter.
- Boundary cases: no log, a log absent at the start, one that appears later, one that is cut before and after a count, a refusal before the run, on another listener, between two readings; a run that crashes, that is NOT_RUN, that uses another runner. 100 clean passes after a breach and a restart, for each gate.
- Try to break: a refused request cannot put text in the metric (no label; the text is fixed). Whoever can write mock-case's log can hide an access, as before (the file is the harness's).
- Not run: a rule engine over the new rules file.

## Pre-work for the next agent
- Exact next step: merge into `release/G2-core`. The merge is not enough by itself: `sources.json` and `rules/noema-no-source.rules.yml` (noema#1630) still name the gate, and `NewProduction` refuses to start on a source that is not a gate. Take its `no_source` entry out and run `NOEMA_REGEN_ALERT_RULES=1 go test ./platform/alerting -run Generated`. The README of `platform/alerting` conflicts in one list (text only).
- Open questions (owner): the ten names (SR2); point 4 above (Architect).
- Files to read first: `benchmark/oracle_client/access_metric.py`, `platform/alerting/gates.go`.
- Do not touch: `rules/*.yml` of the core by hand.

# Session 2026-12-25 15:02 WAT · OBS-04 · G2 · EL's findings on noema#1615

## Session summary
- What changed (noema#1830): a gap in the rows is an error, and the missing event is still counted (`c9ab03d19`, `c1abb7efd`).
- Why: EL's adversarial review of 25 Dec 2026.
- Tests: each red was its own commit, seen failing first, locally. Hand mutants were caught.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1830.
- Files to read first: the green commit above.

# Session 2026-12-26 14:40 WAT · OBS-04 (HO)

## Session summary
- What changed: `corrcheck` knows Outcome's verdict on the opening of a handoff (`handoff-verdict-payload.v1`). It must name its own handoff; it is not a broken link and never stands for the verdict of a write.
- Why: a hostile read of `main` after release A. Each verified handoff gave two false LINK_ABSENT findings, and a completed write with no verdict was not reported when the case also held a handoff's.
- Risks, and how they are contained: a read-only checker; it changes nothing that runs. `completeness`, `slotsettle` and `recovery` already use the same rule, `chain.Row.AboutHandoff`.
- Tests added (REQ-AUD-004): three, in `corrcheck_test.go`. Red `0f178c10a`.
- Regression cases added: the same three.
- Hand mutants: 5, all caught (the handoff counted as a write's verdict; the old checks applied to it; no check at all; another handoff accepted; a missing name reported as another handoff).
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the reviews, then the Founder's merge.
- Open questions (owner): none.
- Files to read first: `platform/telemetry/corrcheck/corrcheck.go`.
- Do not touch: nothing held.
