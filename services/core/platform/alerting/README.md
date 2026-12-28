# services/core/platform/alerting

Date: 2026-12-25 · Status: built (OBS-04); the rules file is not wired to a Prometheus; no delivery path (DEBT-02 stays open)

## What this is for

The ties between the must-be-zero gates, their metrics and their alert rules. One list, `gates.json` (embedded, read strictly by `ParseGates`), holds every must-be-zero metric the core can count: SoT 38.3 (17 of the 18 rows; row 7 has two), SoT 49 and PERD 44.1, plus the one alert-only metric of DEBT-02. From it: `NewStandard` registers a counter for each (and the six timed stages as histograms), `RulesYAML` writes one Prometheus-style alert rule for each into `rules/noema-must-be-zero.rules.yml` (a test fails when the file and the generator differ), and the tests prove, for each gate, that the metric exists, the rule exists and the rule fires on a fixture that makes the metric non-zero and on no other.

The gate of SoT 38.3 row 15 is not in the list: the core has no path to what it guards (INV-22), so the side that guards it owns its counter and its alert rule, outside `services/core` (A2154). A test on that side reads `gates.json` and fails unless every row and every named metric is in exactly one of the two halves, each with its rule; `TestEverySoT383RowHasAMetric` fails here if the core lists row 15 or loses another.

## Tasks and requirements

- OBS-04 (P10); builds the part of OBS-01 ("each alert fires on its fixture") that covers the must-be-zero gates. OBS-01 is not built (no `status/OBS-01.md`, no open PR): its other alerts (PERD 44.1 "Alerts beyond the must-be-zero metrics") and the SoT 49 metrics that are not must-be-zero are still open.
- PERD: REQ-OBS-001, REQ-AUD-002, REQ-AUD-005, REQ-AUD-006. SoT 38.3, 48, 49. DEBT-02 criterion 2's fixture only.

## What is done

- `gates.json`, `gates.go`: the list and its strict reader.
- `alerting.go`: `Standard` with `Counter`, `Vec`, `Histogram`, and the two hooks that already exist in the code: `AuditIncomplete` (implements `record/completeness.Metrics`) and `ChainBreak` (implements `record/verify.Metrics`; a break of a kind not in the enum counts as `UNKNOWN`, never dropped). `ObserveRecord(tenant, rows)` reads one tenant's chain and counts each new `SECURITY_EVENT` `SIGNATURE_INVALID` in `noema_signature_invalid_total` (per-tenant sequence cursor, in memory). A body it could not read stays uncounted, so every later call for that tenant returns the error too. Rows that leave a gap after what was read are an error too: the cursor stays before the gap, so the missing event is counted when it is read. The first rows of a tenant say where its reading starts, so a caller gives the chain from its first event.
- `attempts.go` (UND-07, 2026-12-23): `Attempts`, the counter `noema_prohibited_attempt_total` (REQ-INT-005, REQ-CAP-002), counted from the Record's `DECISION_MADE` rows that REJECT with `PROHIBITED_CAPABILITY`. It is not a gate, is not in `gates.json` and has no alert rule: a blocked attempt is the safe outcome. `cmd/core/obs_attempts.go` feeds it from the scheduled Record observer.
- `rules.go`: `RulesYAML`. Each rule is `sum(<metric>) > 0`, or its own alert is firing already: a counter starts again at zero when its process restarts, and the breach did not go away. There is no time window, so no number is chosen. An alert never resolves by itself (`TestNothingClearsAHeldAlertByItself`). An operator clears it in the console, with a fresh sign-in, and the clear is recorded (A2154); that path is not built. `eval.go`: `Evaluate`, which takes `sum(<metric>) > 0`, alone or as a gate's rule holds it, and `absent(<metric>)` (not PromQL) so a test can show a rule firing without a Prometheus; a metric that is not registered is `ErrNoSuchMetric`, never a quiet rule.
- `rules_source.go` (24 Dec 2026): `SourceRulesYAML`, written to `rules/noema-no-source.rules.yml`. For each gate one rule `absent(<metric>)`: nothing counts the gate now. It names the part of the system that must count it (`counted_by` in `sources.json`). One more rule, `NoemaMetricsNotScraped`, says that no series of the core exists. The class is `source_missing`: such an alert never says that a gate is broken. A gate listed under `no_source` fires until something counts it; that is its honest state.
- `stages.go`: the six timed stages (Understanding, the Understanding model call, Trust, Execution, Outcome, Record append) and bucket bounds that contain every number of the SoT 48 table.

## What is not done

- No receiver, channel or recipient anywhere: DEBT-02 (a human is alerted when a receipt signature fails) is open, and the channel and recipient are deferred to pre-production (OD-P-71). The repeat rule (DEBT-02 criterion 3) is the Founders'.
- The rules file is evaluated by the small evaluator in tests, not by a real Prometheus; the "within 60 s" of REQ-OBS-001 depends on the scrape interval, which is not set here. `EvaluationInterval` (15 s) is a proposed value, an open question.
- The counters for the gates that no existing code counts (most of them) are incremented by nothing yet: the component that detects each breach must call `Counter(...).Inc()`.
- `ObserveRecord`'s cursor is in memory; after a restart it counts the chain again (a repeat, never a missed event). Persisting it needs a table (a migration): the debt entry is proposed in `status/OBS-04.md`.
- `cmd/core` calls `ObserveRecord` (`obs_observe.go`) and serves the registry on its own listener (`obs_listener.go`).

## Blockers and constraints

The latency tests are ordinary tests that print P50, P95 and P99: the core has no Go benchmark function, and the lint has no exemption for one (A2154). Regenerate the rules file with `NOEMA_REGEN_ALERT_RULES=1 go test ./platform/alerting -run Generated`.

## What it needs

EL: mount `Handler`, build `NewStandard` once, call `ObserveRecord` from a sweeper, point a Prometheus at the rules file, set the scrape interval. The Founders: the DEBT-02 channel and recipient. SR2: the proposed metric names that map to no metric of PERD 44.1 or SoT 49 (the table in status/OBS-04.md). The operator's clear of a held alert: a contract minor, a migration and a route (status/OBS-04.md).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `platform/metrics` | the registry | [metrics](../metrics/) |
| `record/completeness`, `record/verify` | their `Metrics` hooks are implemented here | [completeness](../../record/completeness/), [verify](../../record/verify/) |
| `adapters/outcome_e2e` | the real-flow tests (`obs04_test.go`, `obs04_latency_test.go`) | [outcome_e2e](../../adapters/outcome_e2e/) |

## How to run its tests

`cd services/core && go test -race ./platform/alerting/... && go test ./adapters/outcome_e2e -run OBS04 -v` (the second needs the PostgreSQL the test harness starts).

## Sources and gaps

Read: SoT 38.3, 48, 49; PERD 44.1, REQ-OBS-001; DEBT-02 in `docs/poc/execution/debt.md`. Not run: a Prometheus over the rules file.
