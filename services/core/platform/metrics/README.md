# services/core/platform/metrics

Date: 2026-12-22 · Status: built (OBS-04); not mounted in `cmd/core`

## What this is for

The core's metric registry: counters, counters with enum labels, histograms with fixed buckets, and the Prometheus text exposition. Standard library only (`platform/clock` for the injected clock). It enforces the PERD 44.1 rules in code: a name is `noema_<name>`, a counter ends in `_total`, a histogram in `_ms` or `_units`, a label is an enum (a short word of letters, digits and underscores; never an identifier, a digit run of five or more, a sentence), and no label is named after an identifier of the correlation chain (SoT 43.11) or a person or tenant. A value outside its enum is refused at the call and nothing is counted under it. A metric is diagnostic, never proof of an outcome (AGENT-21).

## Tasks and requirements

- OBS-04 (P10) – per-power timing, correlation checks, alerts on the must-be-zero gates (tasks.csv: Unassessed).
- PERD: REQ-OBS-001, REQ-OBS-002, REQ-AUD-004. SoT: 48, 49. AGENT-13, AGENT-21, INV-21.

## What is done

`metrics.go`: `Registry` (`NewCounter`, `NewCounterVec`, `NewHistogram`, `Samples`, `Has`, `WriteText`, `Handler`), `Counter`, `CounterVec.With`, `Histogram` (`Observe`, `Count`, `Quantile`, `Time`). A counter is exposed at zero from registration (an absent series is not a zero). `Quantile` is the upper bound of the bucket that holds the rank, so it never understates a latency; an overflow is `+Inf`; no observation is `NaN`. `Time(clock)` reads the injected clock, so a test with `clock.Manual` fixes the duration. An observation that is `NaN`, infinite or negative is refused, never clamped.

## What is not done

- `Handler` is not mounted: composition in `cmd/core` is EL's, and the exposition must be served on the internal network only.
- No gauge (PERD 44.1 lists `noema_ops_alert_open`, `noema_kill_switch_enabled`; both are OBS-01's to build. The second counts the tenants with the switch on, with one label, the scope kind (`TENANT`, `CAPABILITY`, `PRINCIPAL`); no metric has a tenant label, A2154), no exemplars, no push or exporter loop.
- Instruments are not attached to the production call sites of Trust, Execution, Outcome or the model-service client (those are P0 paths and the composition's).

## Blockers and constraints

Standard library only (AGENT-14). No threshold lives here (AGENT-16): the bucket bounds are in `platform/alerting/stages.go`.

## What it needs

Mounting `Handler` and building the registry once in `cmd/core` (EL); the rest of the SoT 49 and PERD 44.1 metrics (OBS-01).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `platform/alerting` | registers the gates and stages in a registry | [alerting](../alerting/) |
| `platform/telemetry/corrcheck` | checks that no exposed series carries an identifier | [corrcheck](../telemetry/corrcheck/) |
| `platform/clock` | the injected clock for `Time` | [clock](../clock/) |

## How to run its tests

`cd services/core && go test -race ./platform/metrics/...`.

## Sources and gaps

Read: PERD 44.1 and 44.2, SoT 48 and 49. Mutation results are in `status/OBS-04.md`.
