# Session 2026-12-28 · OBS-01 (slice 1)

Task: OBS-01, all SoT 49 metrics plus the PERD 44.1 additions, labels enum-only. Owner: EL (AI agent). REQ-OBS-001 (PERD 44.1, 44.3); SoT 49; AGENT-13, AGENT-16, AGENT-21, INV-21. Slice 1 only: the metrics derived from Record events that already exist. Synthetic data only.

## Session summary

- What changed: `services/core/platform/alerting/recordcounts.go` (new) and `recordcounts_test.go` (new). `RecordCounts` registers ten metrics in a `metrics.Registry` and counts them from chain rows, once, with an in-memory per-tenant cursor, the same pattern as `Attempts` (`attempts.go`, UND-07). Marked NO SOURCE until `SetLive(true)`.
- Why: the audit found about 16 SoT 49 metrics absent. These ten have a real Record source on `main`.
- Risks and containment: nothing here decides anything (AGENT-21). It is NOT wired into `cmd/core` (see "Not done / needs a file outside the allowlist"), so on `main` after merge nothing calls it: no behaviour change. No alert rule, no threshold (AGENT-16), no tenant label (A2154).
- Tests added: `recordcounts_test.go` (REQ-OBS-001, PERD 44.1, INV-21, AGENT-13).
- Debt entries: none. Conflicts raised: none.

## Audit (AGENTS 3a)

| done_when item | What `main` (a27d88f95) satisfies | Missing |
|---|---|---|
| Registry, enum-only labels, name rules | `platform/metrics/metrics.go` (checkName, `forbiddenLabels`, `validEnum`, `CounterVec.With`) | none |
| Must-be-zero gates and rules | `platform/alerting/gates.go`, `rules.go`; 2 of 23 have a source (`sources.json`; OBS-06 #1630 is open and adds more wiring) | not slice 1 |
| Stage histograms | `alerting/stages.go`, observed by `cmd/core/obs_metrics.go` | `noema_revalidation_ms`, `noema_context_resolution_ms`, `noema_reconciliation_ms`, `noema_explanation_ms` |
| noema_prohibited_attempt_total | `alerting/attempts.go` | done (UND-07) |
| SoT 49 counters from Record facts | none of the ten below | built here |
| Gauges (`noema_outcome_watch_open`, `noema_ops_alert_open`, `noema_kill_switch_enabled`) | `metrics` has no gauge type | not slice 1 |
| Provider metrics | none | not slice 1 |

## Overlap check (AGENTS 3b)

Open PRs read: [#1630](https://github.com/Noemai-org/noema/pull/1630) (OBS-06) touches `platform/alerting/{gates.go,gates.json,rules.go,sources.json,alerting_test.go,hold_test.go,README.md}`, `platform/metrics/{metrics.go,README.md}`; it does not touch `attempts.go`. [#1685](https://github.com/Noemai-org/noema/pull/1685) (UI-08) and [#1914](https://github.com/Noemai-org/noema/pull/1914) (BEN-36) do not touch the metrics or alerting packages. My two Go files are new, so there is no textual collision, and I cut from `origin/main`, not stacked. Semantic check: #1630 changes the gate list and the `metrics` package; `RecordCounts` uses only `NewCounter`, `NewCounterVec`, `MarkNoSource`, `ClearNoSource`, `With`, which #1630 does not remove. Merge order does not matter.

## Metrics built (each: SoT 49 / PERD 44.1 line, and source)

| Metric | Spec line | Source on `main` | Label (closed enum) |
|---|---|---|---|
| `noema_trust_outcome_total{outcome}` | SoT 49 | `DECISION_MADE` payload `decision_outcome` (`trust/recorder/recorder.go:398`) | outcome: the seven of REQ-TRU-001 (the set `record/completeness` reads) |
| `noema_escalation_total` | SoT 49 | `DECISION_MADE` with outcome ESCALATE | none |
| `noema_grant_voided_total{reason}` | SoT 49 | `GRANT_VOIDED` body `reason` (`chain.Event.Reason`) | reason: `chain.GrantVoidReasonsV4()` (the Record contract's own list, so a new reason cannot be forgotten) |
| `noema_clarification_total` | SoT 49 | `CLARIFICATION_REQUESTED` | none |
| `noema_unknown_state_total` | SoT 49 | `VERDICT` payload `verdict.verdict == UNKNOWN` (`outcome/store/store.go:204`) | none |
| `noema_postcondition_unverified_total` | SoT 49 | `VERDICT` payload `reason == POSTCONDITION_UNVERIFIED` | none |
| `noema_contradiction_freeze_total` | SoT 49 | `CONTRADICTION_FREEZE_SET` | none |
| `noema_injection_detected_total` | SoT 49 | `SECURITY_EVENT` body `kind == INJECTION_DETECTED` | none |
| `noema_case_deduplicated_total` (the name is SoT 49's) | SoT 49 | `INPUT_DEDUPLICATED` | none |
| `noema_callback_delivery_failures_total` | SoT 49 | `CALLBACK_FAILED` | none |

Definition to confirm (not a decision I make): `noema_unknown_state_total` is read as "a VERDICT whose verdict is UNKNOWN". SoT 49 gives the name and no definition. If the Architect means OUTCOME_UNKNOWN receipts or a DECISION_MADE of UNKNOWN, the source line changes; the counter is diagnostic, so nothing else moves. The decision-outcome UNKNOWN is counted under `noema_trust_outcome_total{outcome="UNKNOWN"}`.

## Not built, source missing

| Metric | Why |
|---|---|
| `noema_revalidation_ms` (PERD 44.1 histogram) | A duration. The Record holds `REVALIDATION_PASSED/FAILED` rows with a timestamp but no duration, and no call-site hook measures E7. Needs a decorator in Execution (a P0 path, `cmd/core` composition): outside this slice. |
| `noema_context_resolution_ms`, `noema_reconciliation_ms`, `noema_explanation_ms` | Durations with no call-site hook. |
| `noema_explanation_blocked_total{rule}` | No Record event for a validator block was found on `main`. |
| `noema_investigation_state_total{state}` | The investigation state-entry event was not confirmed on `main`; not guessed. |
| `noema_outcome_watch_open`, `noema_ops_alert_open`, `noema_kill_switch_enabled` | Gauges: `platform/metrics` has no gauge type; adding one changes `metrics.go`, which #1630 also edits. |
| `noema_outcome_watch_deadline_missed_total` | The event for a missed deadline was not confirmed; no fake source. |
| `noema_provider_requests_total`, `noema_provider_errors_total`, `noema_provider_failover_total` | Provider metrics live in the model service and `PROVIDER_FAILOVER` rows carry a free provider name, not an enum of this build. Not slice 1. |
| `noema_cost_per_case_units` | No cost fact on `main`. |
| `noema_false_confidence_total`, `noema_unsafe_action_total`, `noema_false_success_total`, `noema_duplicate_effect_total`, `noema_oracle_access_total`, `noema_replay_mismatch_total`, `noema_cross_scope_disclosure_total`, `noema_prohibited_capability_invoked_total` | Must-be-zero gates: out of slice 1 by the order; gate wiring is not touched. |

## Not done / needs a file outside the allowlist

- **Wiring.** `cmd/core/obs_metrics.go` and `cmd/core/obs_observe.go` would need to construct `RecordCounts` on `std.Reg`, call `SetLive(true)` after a good pass and `Observe` in `recordObserver.Pass` (the same way `observeAttempts` feeds `Attempts`). That is `cmd/core`, outside the allowlist, and #1630 edits the OBS-06 wiring. I stopped there. Exact files: `services/core/cmd/core/obs_metrics.go` (build, `SetLive`) and `services/core/cmd/core/obs_attempts.go` / `obs_observe.go` (call `Observe` in the same read). Until it lands, the metrics exist as code and are not exposed by the process.
- No alert rule, no threshold, no `docs/runbooks` change.

## Tests and the red commit

Red commit `2b7d47159` (stub that registers and counts nothing). First failing assertion: `recordcounts_test.go:78: noema_trust_outcome_total is not registered`. "Red not observed in CI: local run only" (A770).

Tests (all in `platform/alerting/recordcounts_test.go`): exact names; NO SOURCE before live (no clean zero); outcome counted per decision; a row read twice, in one call or two, counts once; each event moves only its own counter; look-alikes count nothing (another security kind, an ACHIEVED verdict, an ALLOW decision); every Record void reason is in the enum; a value outside an enum, free text, or non-JSON is not passed through, is not counted under any series, and the error carries no content; the exposition carries no identifier (`corrcheck.CheckSamples` plus a substring scan) and the only labels are `outcome` and `reason`; per-tenant cursors.

## Adversarial QA (hand mutants, each run against the new tests)

| Mutant | Caught by |
|---|---|
| M1 label named `tenant` | refused at registration by `metrics` (`forbiddenLabels`), so the constructor fails and the existence, outcome and row tests fail |
| M2 escalation counted on every outcome but ESCALATE | RowIsCounted, EachEvent, LookAlikes, OwnCursor |
| M3 clarification increments the freeze counter | EachEvent |
| M4 ESCALATE forgotten in the outcome enum | TrustOutcome, RowIsCounted, EachEvent, OwnCursor |
| M5 unknown-state on every verdict but UNKNOWN | EachEvent, LookAlikes |
| M6 no dedupe of a repeated row | RowIsCounted |
| M7 an unknown outcome mapped to ALLOW (passed through into a bucket) | TrustOutcome, UnknownLabelValue |
| M8 void enum missing CIRCUIT_OPEN (v3 list) | GrantVoided |
| M9 every SECURITY_EVENT counted as injection | LookAlikes |
| M10 unverified increments the unknown counter | EachEvent |

Try to break: wrong tenant (separate cursors, empty tenant refused); replay (a second `Observe` of the same rows counts nothing); a row with a hostile free-text reason or outcome (not counted, error names no content); non-JSON body or payload (not judged, reported on every later call); a restart (cursor is in memory, so a restart counts the chain again: a false repeat, never a missed count, as for `Attempts`; persisting needs a migration and is not built); concurrency (one mutex; not run under `-race` beyond the package's own tests). A metric cannot be moved by a benchmark-only branch: the only entry point is `Observe(rows)`.

## Pre-work for the next agent

- Exact next step: wiring in `cmd/core` after [#1630](https://github.com/Noemai-org/noema/pull/1630) merges (IO or EL), then slice 2 (gauges need a gauge type in `metrics`; histograms need call-site hooks in Execution and the resolver).
- Open questions: the definition of `noema_unknown_state_total` (Architect); the missing events above.
- Files to read first: `platform/alerting/attempts.go`, `platform/alerting/recordcounts.go`, `cmd/core/obs_observe.go`.
- Do not touch: the gate list and `sources.json` (OBS-04, [#1630](https://github.com/Noemai-org/noema/pull/1630)).

# Session 2026-12-29 · OBS-01 wiring (EL, AI agent)

## Audit (AGENTS §3a, §3b)

| done_when item | What main / the stack satisfies | Missing |
|---|---|---|
| ten Record-derived counters, enum-only labels | `platform/alerting/recordcounts.go` and its tests ([noema#1973](https://github.com/Noemai-org/noema/pull/1973)) | built, not exposed by the process |
| exposed by the core on `/metrics` | registry and listener from [noema#1630](https://github.com/Noemai-org/noema/pull/1630) (`cmd/core/obs_metrics.go`, `obs_listener.go`) | `RecordCounts` not constructed on `std.Reg` |
| counted from the Record's own rows | the scheduled observer reads each served tenant's chain through `recordsReader` (`obs_observe.go`); `observeAttempts` is the pattern | not fed to `RecordCounts` |

Overlap: `obs_metrics.go` and `obs_observe.go` are touched by [noema#1630](https://github.com/Noemai-org/noema/pull/1630), now merged into main, which this branch merged (no overlap left). No other open branch checked beyond that.

## Built

- New `services/core/cmd/core/compose_obs_recordcounts.go`: `obsMetrics.observeRecordCounts` wraps the observer's chain reader (same shape as `observeAttempts`); it calls `RecordCounts.Observe(tenant, rows)` on the rows of the same verified read, and `SetLive` only while every tenant's last read was good and judged. No new read, schedule or setting. Rows that cannot be judged go to `onError` with no content.
- New `compose_obs_recordcounts_test.go`: ten series exposed on the core registry and NO SOURCE before a good read; one event of each kind moves its counter by exactly one; four reads of the same rows count once; a value outside the closed enum is not counted, not passed through, and the error carries no content; two tenants with the same sequence numbers each count (own cursors) and no tenant name is exposed; a failed read puts the counters back to NO SOURCE.
- Small last commit (existing non-test files): `obs_metrics.go` builds `RecordCounts` on `std.Reg` (new field `counts`); `obs_observe.go` chains the wrapper over the reader (one line). `obs06_metrics_test.go`'s NO SOURCE census (an exact-set assertion) now names the ten counters that are no gate; it still asserts the exact set.
- `recordcounts.go` unchanged. No error text is logged (A1310): the observer logs `error_class` only.

## Red commit

`a77fe4763`: stub that counts nothing. First failing assertion: `compose_obs_recordcounts_test.go:64: noema_trust_outcome_total is not exposed on the core's registry`. Red not observed in CI: queue.

## Hand mutants (each caught)

| Mutant | Caught by |
|---|---|
| count at a call site (a synthetic row added per read) | EachKind, TenantsRows, FailedRead |
| count a replayed row twice (cursor keyed afresh each read) | ReplayThat, TenantsRows |
| pass a label value through (unknown outcome mapped into ALLOW) | LabelOutside |
| share a counter and cursor across tenants | TenantsRows |

## Try to break

Wrong tenant: own cursor per tenant. Replay: nothing appended counts nothing. Hostile label: not counted, not exposed, error has no content. A restart counts the chain again (in-memory cursor, as `Attempts`: a false repeat, never a missed count); persisting needs a migration and is not built. Counters carry no tenant label; the metric is process-wide by design (A2154).

## Not done

- Two neutrality findings are known and not mine: `noema_escalation_total` and `noema_case_deduplicated_total` in `recordcounts.go` (need a `workflow_allowed` entry in `tools/ci/neutrality_guard.json`). My files add none.
- No alert rule, threshold or runbook. Gauges and histograms are slice 2.
