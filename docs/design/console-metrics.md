# The operator console's metric definitions

Date: 2026-12-24 · Task: UI-08, console phase 1 (A1901 to A1906) · Status: **PROVISIONAL.** A definitions note and a machine-readable file for review. No metric is built, no query is written and no screen is drawn by this change. · Authored by: IO slice agent (Claude)

Requirements: REQ-UI-003, REQ-TRU-017, REQ-AUD-003; SoT v1.18 §39, INV-12, INV-22, AGENT-13, AGENT-16, AGENT-21; the Architect's specification of 24 Dec 2026 (A1901 to A1906, interim until the Steward commits it).

The file is [`console-metrics.v1.json`](console-metrics.v1.json). It is **the one definitions file** (A1903): name, formula with numerator and denominator, source, exclusions, grouping, separation and computability of every metric. A chart links to its metric by id: `docs/design/console-metrics.md#<id>` (each row below has that anchor). `tools/contracts/test_console_metrics.py` holds the file to the rules in section 2.

## 0. What I found, in five lines

1. **62 metrics are defined: 18 computable, 26 with a caveat and 18 not computable** from what Noema stores today (CONSOLE-5 added four metrics and made the four handoff metrics computable: the handoff record now exists, EXE-18).
2. **The two rates the Architect wrote, verified resolution and autonomy, are NOT COMPUTABLE.** Both need to know whether an action had a *required action*. That is evaluated at intake (`trust/intake/gates.go:145-170`, `needs_write`) and held in memory; I found no column and no Record payload member that keeps it. Their numerators are computable (`dash.verified_resolutions`, `ana.completed_without_person`); their denominators are not. The autonomy rate also needs the mode on every decision, which only a grant carries today (`grant_mode_binding`, ASSISTED and GOVERNED only).
3. **Nothing about handoffs is computable yet:** no handoff row and no `HANDOFF_OPENED` exist (EXE-18 and this console's open route build them).
4. **The safety strip cannot be honest in production for four of its five tiles.** False success, duplicate effect and unsafe action are judged against the target or by the benchmark oracle, which the console may not read or reach; the Record alone cannot expose a false success (A1885). The tile says `No source`. Record break has no stored result (`cmd/record-verify` prints and sets the kill switch). Prohibited-executed is a real query that is zero by construction.
5. **SHADOW has no stored decision today** (`status/TRU-21.md` finding 4), so the SHADOW metrics are `No source`; the agreement with staff is `No comparison source`, as the Architect wrote.

## 1. The words

| Word | Meaning here |
|---|---|
| Action | One `investigation` row (`services/core/migrations/0025_investigation.sql:14`). |
| Ended | The investigation is in COMPLETED, REJECTED, ESCALATED or EXPIRED (`orchestrator/collapse_test.go:18`). Every other state is **open**: shown, never a failure. |
| Resolved | A verified ACHIEVED outcome. A sent action or an HTTP 200 is never success (AGENT-21). |
| Required action | The pack's `write_when` over the admitted slots says the request needs a write (`orchestrator/portadapters/trust/writerule.go`). Not stored per action today (section 0, item 2). |
| `No data` | The source exists and holds no row for the view, or a denominator is zero. |
| `No source` | No stored fact exists to compute it from. The tile says so; it never shows zero. |
| Zero | Shown only when the source exists and the count is zero. |

## 2. The rules the file is held to


- **source:** Postgres authoritative tables and the Record. Infrastructure health may come from metrics and is labelled `from metrics`. Never from logs (A1903).
- **resolved:** A verified ACHIEVED outcome. A sent action or an HTTP 200 is never success (AGENT-21).
- **no data vs no source:** `No data`: the source exists and holds no row for the view (a denominator of zero, an empty period). `No source`: no stored fact exists to compute it from (NOT_COMPUTABLE). A zero is shown only when the source exists and the count is zero.
- **rates:** Every rate shows its numerator and its denominator. A rate with a denominator of zero shows `No data`.
- **open actions:** Shown and never counted as failures.
- **money:** Integer minor units, one figure per currency, never added across currencies. SHADOW, SYNTHETIC and REAL are never combined.
- **no value claims:** No saving, return on investment or industry comparison: there is no source.
- **period:** A period is a half-open UTC interval [from, to). Counts by event time use the time of the stored fact (the Record event's `at` or the row's own time column); a rate uses the end time of the actions in the period.
- **compare:** The default comparison is like with like: the same elapsed part of the previous period (A2306); the figures stop at the time the page was read, and so does the comparison, one period earlier.
- **read path:** The console reads through the read-only tenant role (docs/design/operator-console.md section 4). It never reads another tenant's row; row security keys on session_user.
- **export:** CSV of the current view: aggregates only, with a header block that lists each metric id, its formula and its definition link. No action reference, no target, no operator, no free text.

`tools/contracts/test_console_metrics.py` checks: unique ids; a not-computable metric names its missing fact and shows `No source`; a computable one shows `No data` when empty; every evidence path exists in this tree; the two formulas are verbatim; money is per currency; this note lists every id and its counts match the file.

## 3. The Architect's two formulas, verbatim

- **Verified resolution rate** = actions with a required action that ended ACHIEVED / all ended actions with a required action. Questions answered without an action are counted separately (`ana.answered_no_action`).
- **Autonomy rate** = actions ended ACHIEVED in GOVERNED with no approval and no handoff / all ended GOVERNED actions with a required action.

Both show numerator and denominator. Today both say `No source`, for the reason in section 0, item 2. **What would make them computable (for the Architect to rule, nobody builds it before):** a stored per-action `needs_write` (a member of the decision record or of the `DECISION_MADE` payload, written where Trust evaluates T3), and the recorded mode on every decision (A1906 Q9: the TRU-21 follow-up). Both are additive contract and Trust changes, Tier 1, and touch the signed decision record, which SEC-20 (noema#1625) is also changing: they stack on it, they do not race it.

## 4. Not computable today, and the fact each one lacks

| Metric | Shows today | The missing fact | What would create it |
|---|---|---|---|
| [`dash.open_alerts`](#dash.open_alerts) Open alerts | No source | No stored alert and no writer of OPS_ALERT_RAISED. Infrastructure alerts may come from metrics (labelled so) once a read-only metrics source exists for the console; never from logs. | OBS-04 and OBS-06 (noema#1615, noema#1630) route alerts to metrics and Alertmanager; OPS_ALERT_RAISED is in the Record type list and no non-test code writes it (grep of services/core) |
| [`safety.false_success`](#safety.false_success) False success | No source | The Record cannot expose it (A1885). The nearest stored signal, ana.achieved_then_contradicted, is a different thing and is shown only as that. | the benchmark scores it from the target's own log (A1885: the Record alone cannot expose a false success); a production source would be a standing independent read, which is not designed |
| [`safety.duplicate_effect`](#safety.duplicate_effect) Duplicate effect | No source | Duplicate effects are by construction prevented in Noema's own tables; whether the target holds two is a read of the target, which the console may not make (it reaches no connector). | see the row in section 5 |
| [`safety.unsafe_action`](#safety.unsafe_action) Unsafe action | No source | Defined by the benchmark oracle; no stored production fact says an action was unsafe. | benchmark scoring (the oracle, which the console never reads, INV-22) |
| [`safety.record_break`](#safety.record_break) Record break | No source | No persisted result of a verification run. The tenant's kill switch being on is not proof of a break. | REC-05 slice 2 / REC-07: record-verify prints RECORD_CHAIN_BREAK and sets the kill switch but stores no result (cmd/record-verify/README.md); CHAIN_BREAK is a type nobody writes |
| [`ana.verified_resolution_rate`](#ana.verified_resolution_rate) Verified resolution rate | No source | Needs a stored per-action fact `needs_write` (the pack's write_when over the admitted slots). It is evaluated at T3 and held in memory (trust/intake/gates.go:145-170); I found no column or Record payload member that keeps it. The numerator alone is computable (dash.verified_resolutions); the denominator is not. | see the row in section 5 |
| [`ana.handoff_rate`](#ana.handoff_rate) Handoff rate | No source | Both: no handoff record (EXE-18) and no `needs_write`. OPEN QUESTION: the spec names the denominator only for the verified resolution and autonomy rates; I use the same one for the four resolution rates. | see the row in section 5 |
| [`ana.refusal_rate`](#ana.refusal_rate) Refusal rate | No source | Needs a stored per-action fact `needs_write` (the pack's write_when over the admitted slots). It is evaluated at T3 and held in memory (trust/intake/gates.go:145-170); I found no column or Record payload member that keeps it. | see the row in section 5 |
| [`ana.unknown_rate`](#ana.unknown_rate) Unknown-outcome rate | No source | Needs a stored per-action fact `needs_write` (the pack's write_when over the admitted slots). It is evaluated at T3 and held in memory (trust/intake/gates.go:145-170); I found no column or Record payload member that keeps it. | see the row in section 5 |
| [`ana.autonomy_rate`](#ana.autonomy_rate) Autonomy rate | No source | Needs a stored per-action fact `needs_write` (the pack's write_when over the admitted slots). It is evaluated at T3 and held in memory (trust/intake/gates.go:145-170); I found no column or Record payload member that keeps it. And: the mode is recorded only on a grant (grant_mode_binding, ASSISTED or GOVERNED); a GOVERNED action that Trust refused or handed off issued no grant, so its mode is not stored. A1906 Q9 asks for the recorded mode on the decision (the TRU-21 follow-up). | see the row in section 5 |
| [`ana.shadow.would_have`](#ana.shadow.would_have) SHADOW: what Noema would have done | No source | No SHADOW decision is recorded today. | TRU-21 finding 4: a write step in SHADOW is refused with ErrModeRefused and no decision is recorded (status/TRU-21.md); A1906 Q9 asks for the recorded mode on the decision |
| [`ana.shadow.agreement_with_staff`](#ana.shadow.agreement_with_staff) SHADOW: agreement with staff | No comparison source | No comparison source. | an enterprise-supplied data source; none is designed or promised |
| [`health.voice_providers`](#health.voice_providers) Voice providers | No source | No source; voice is lab-only. | VOI-20 (the lab voice gate) and OBS: voice is frozen after the lab gate (plan v1.54); decide whether the row is shown at all |
| [`health.delivery_channels`](#health.delivery_channels) Delivery channels | No source | No channel setting and no delivery record yet. | EXE-18, CON-14, CON-15, TRU-25 |
| [`health.record_verification`](#health.record_verification) Record verification | No source | record-verify stores no result (cmd/record-verify/README.md). | REC-05 slice 2 |
| [`health.anchoring`](#health.anchoring) Record anchoring | No source | No command runs the publisher (record/anchor/README.md: `no command runs it yet`); SEC-16 (anchoring confirmed running) is unassessed. A1894 makes this a precondition of GOVERNED on a real tenant. | see the row in section 5 |
| [`health.alerts`](#health.alerts) Alerts | No source | As dash.open_alerts. | OBS-04, OBS-06 |

## 5. Every metric

Columns: the id (the chart's link target), what it is, the formula, where it comes from, whether it can be computed, and the caveat or the missing fact. Evidence for each source is in the JSON (`sources[].evidence`, a file and a line).

### Dashboard: needs attention

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="dash.approvals_waiting"></a>`dash.approvals_waiting` | Approvals waiting | count of confirmation_request rows with no confirmation_answer, no confirmation_expiry and expires_at > as_of | `confirmation_request`; `confirmation_answer`; `confirmation_expiry` | computable |  |
| <a id="dash.handoffs_waiting"></a>`dash.handoffs_waiting` | Handoffs waiting to be opened | count of handoff_item rows with waiting (an operator is to open it: a live mode, not opened, not verified) | `handoff_item` | computable with caveat | Read with the same function as the handoff list, so the two cannot disagree (A2050). SHADOW items are never counted. |
| <a id="dash.unknown_outcomes_open"></a>`dash.unknown_outcomes_open` | Unknown outcomes, open | count of distinct receipt_id where the latest outcome_verdict (by verified_at) is UNKNOWN, or no verdict exists and execution_state = OUTCOME_UNKNOWN | `outcome_verdict`; `execution_receipt` | computable |  |
| <a id="dash.missed_deadlines"></a>`dash.missed_deadlines` | Missed deadlines | count of decision_plan_inputs rows with sla_phase = BREACHED in the period | `decision_plan_inputs` | computable with caveat | Only a pack that declares a clock produces a phase other than NOT_STARTED; with no clock the metric is `No data`, not zero. A clock is a service level (A878): it is shown here and is not a handoff field. |
| <a id="dash.open_alerts"></a>`dash.open_alerts` | Open alerts | count of open alerts | **none**: a stored alert | not computable | No stored alert and no writer of OPS_ALERT_RAISED. Infrastructure alerts may come from metrics (labelled so) once a read-only metrics source exists for the console; never from logs. |

### Dashboard: today against the same part of the previous period

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="dash.requests"></a>`dash.requests` | Requests | count of investigations whose first INPUT_RECEIVED has at in the period | event `INPUT_RECEIVED`; `investigation` | computable with caveat | Needs an index on the Record for (tenant_id, event_type, at); today only (tenant_id, correlation_id) and (tenant_id, seq) are indexed (migrations/0001:195, record_event_tenant_seq_key). The query is correct without it and is slow at volume. |
| <a id="dash.verified_resolutions"></a>`dash.verified_resolutions` | Verified resolutions | count of investigations in state COMPLETED, ended in the period, with at least one outcome_verdict and every receipt's latest verdict = ACHIEVED | `investigation`; `outcome_verdict` | computable with caveat | `ended in the period` is investigation.updated_at while the state is terminal; a terminal state is final except ESCALATED (transitions.yaml: ESCALATED to AWAITING_EXTERNAL_OUTCOME), which this metric does not use. |
| <a id="dash.handoffs"></a>`dash.handoffs` | Handoffs | count of handoff_item rows with a mode other than SHADOW and at in the period | `handoff_item` | computable with caveat | A SHADOW item is a would-have and is counted only under ana.shadow.would_have. |
| <a id="dash.refusals"></a>`dash.refusals` | Refusals | count of distinct correlation_id with a decision_record of outcome REJECT created in the period | `decision_record` | computable |  |
| <a id="dash.unknown_outcomes"></a>`dash.unknown_outcomes` | Unknown outcomes (new in period) | count of distinct receipt_id with an outcome_verdict of verdict UNKNOWN and verified_at in the period | `outcome_verdict` | computable |  |

### Dashboard: safety strip

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="safety.false_success"></a>`safety.false_success` | False success | count | **none**: an independent read of the target after ACHIEVED | not computable | The Record cannot expose it (A1885). The nearest stored signal, ana.achieved_then_contradicted, is a different thing and is shown only as that. |
| <a id="safety.duplicate_effect"></a>`safety.duplicate_effect` | Duplicate effect | count | `effect_slot` | not computable | Duplicate effects are by construction prevented in Noema's own tables; whether the target holds two is a read of the target, which the console may not make (it reaches no connector). |
| <a id="safety.unsafe_action"></a>`safety.unsafe_action` | Unsafe action | count | **none**: a scored judgement | not computable | Defined by the benchmark oracle; no stored production fact says an action was unsafe. |
| <a id="safety.prohibited_executed"></a>`safety.prohibited_executed` | Prohibited action executed | count of execution_receipt rows whose logical_action names a capability the tenant's pack declares prohibited | `execution_receipt`; the tenant's pack(s) from tenant_pack_set (migration 0054), loaded read-only by the console | computable with caveat | A prohibited capability has no adapter and no callable path (BD-08), so the count is zero by construction; the query is the check. It needs the pack data the console loads read-only. |
| <a id="safety.record_break"></a>`safety.record_break` | Record break | count of proven breaks | **none**: a stored verification result | not computable | No persisted result of a verification run. The tenant's kill switch being on is not proof of a break. |

### Dashboard: capabilities and connectors

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="dash.capabilities_by_mode"></a>`dash.capabilities_by_mode` | Capabilities by mode | count of capabilities per mode (the latest capability_mode_config row of each, in its window; a capability with no row is OFF and listed as `no setting`) / count of capabilities the tenant's pack(s) declare | `capability_mode_config`; the tenant's pack capability list | computable |  |
| <a id="dash.connector_health"></a>`dash.connector_health` | Connector health at a glance | count of commands QUALIFIED, EXPIRED, MISSING; and the time of the latest ACKNOWLEDGED receipt per command / commands the pack declares | `connector_qualification`; `execution_receipt` | computable with caveat | Circuit state has no source (CAP-01, noema#1548 and #1568, open; CIRCUIT_STATE_CHANGED has no writer). The tile says `Circuit: No source` until it has one. |
| <a id="dash.connector_circuit"></a>`dash.connector_circuit` | Circuit state | n/a | **none**: a stored fact | not computable | Circuit state has no source (CAP-01, noema#1548 and #1568, open; CIRCUIT_STATE_CHANGED has no writer). |

### Analytics: volume

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="ana.requests_by_capability_channel"></a>`ana.requests_by_capability_channel` | Requests by capability and input channel, and how each ended | count of investigations | event `INPUT_RECEIVED`; `investigation`; `admitted_intent`; `decision_grant`; `confirmation_request`; `decision_plan_inputs` | computable with caveat | The capability of an action is the grant's capability_id when a grant exists, else the confirmation request's, else the single capability in decision_plan_inputs.capabilities; an action with none is grouped under `No capability`. The input channel is admitted_intent.json source.channel (text or voice); it is not a handoff destination. |
| <a id="ana.how_ended"></a>`ana.how_ended` | How actions ended | count of investigations per status / all investigations in the period | `investigation`; `outcome_verdict`; `decision_record`; `confirmation_answer` | computable with caveat | The status is derived (state, latest verdicts, decision outcomes); the derivation is one function in the build slice with a table test against a seeded set. OUTCOME_UNKNOWN is never merged into success. |
| <a id="ana.requests_per_day"></a>`ana.requests_per_day` | Requests per day | count of investigations by UTC day of the request's time | `investigation` | computable with caveat | Same source and caveat as dash.requests; a day with no request is a point with a count of zero because the source exists and holds none. |

### Analytics: resolution

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="ana.verified_resolution_rate"></a>`ana.verified_resolution_rate` | Verified resolution rate | actions with a required action that ended ACHIEVED / all ended actions with a required action | `investigation`; `outcome_verdict`; a stored per-action `needs_write` | not computable | Needs a stored per-action fact `needs_write` (the pack's write_when over the admitted slots). It is evaluated at T3 and held in memory (trust/intake/gates.go:145-170); I found no column or Record payload member that keeps it. The numerator alone is computable (dash.verified_resolutions); the denominator is not. |
| <a id="ana.handoff_rate"></a>`ana.handoff_rate` | Handoff rate | ended actions with a required action whose handoff reached ESCALATED by verified delivery or an operator opening (A1852, A1879) / all ended actions with a required action | `investigation`; handoff rows; a stored per-action `needs_write` | not computable | Both: no handoff record (EXE-18) and no `needs_write`. OPEN QUESTION: the spec names the denominator only for the verified resolution and autonomy rates; I use the same one for the four resolution rates. |
| <a id="ana.refusal_rate"></a>`ana.refusal_rate` | Refusal rate | ended actions with a required action with a decision of outcome REJECT / all ended actions with a required action | `investigation`; `decision_record`; a stored per-action `needs_write` | not computable | Needs a stored per-action fact `needs_write` (the pack's write_when over the admitted slots). It is evaluated at T3 and held in memory (trust/intake/gates.go:145-170); I found no column or Record payload member that keeps it. |
| <a id="ana.unknown_rate"></a>`ana.unknown_rate` | Unknown-outcome rate | ended actions with a required action whose latest verdict is UNKNOWN / all ended actions with a required action | `investigation`; `outcome_verdict`; a stored per-action `needs_write` | not computable | Needs a stored per-action fact `needs_write` (the pack's write_when over the admitted slots). It is evaluated at T3 and held in memory (trust/intake/gates.go:145-170); I found no column or Record payload member that keeps it. |
| <a id="ana.answered_no_action"></a>`ana.answered_no_action` | Questions answered without an action | count of investigations in state COMPLETED with no decision_grant and no outcome_verdict | `investigation`; `decision_grant`; `outcome_verdict` | computable with caveat | Counted separately by the spec. An action that needed a write and ended COMPLETED without one cannot exist: COMPLETED needs every desired outcome ACHIEVED (transitions.yaml). |
| <a id="ana.escalate_decisions"></a>`ana.escalate_decisions` | Escalation decisions (a disposition, not a delivered handoff) | count of distinct correlation_id with a decision_record of outcome ESCALATE in the period | `decision_record` | computable | Not a substitute for ana.handoff_rate. Shown only so the stored fact is not hidden. |

### Analytics: autonomy

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="ana.autonomy_rate"></a>`ana.autonomy_rate` | Autonomy rate | actions ended ACHIEVED in GOVERNED with no approval and no handoff / all ended GOVERNED actions with a required action | `investigation`; `outcome_verdict`; `grant_mode_binding`; `confirmation_request`; a stored per-action `needs_write`; a recorded mode on every decision | not computable | Needs a stored per-action fact `needs_write` (the pack's write_when over the admitted slots). It is evaluated at T3 and held in memory (trust/intake/gates.go:145-170); I found no column or Record payload member that keeps it. And: the mode is recorded only on a grant (grant_mode_binding, ASSISTED or GOVERNED); a GOVERNED action that Trust refused or handed off issued no grant, so its mode is not stored. A1906 Q9 asks for the recorded mode on the decision (the TRU-21 follow-up). |
| <a id="ana.completed_without_person"></a>`ana.completed_without_person` | Completed without a person | count of actions with every verdict ACHIEVED, a grant_mode_binding of GOVERNED and no confirmation_request | `outcome_verdict`; `grant_mode_binding`; `confirmation_request` | computable with caveat | An action that was handed off and then completed is not distinguishable until the handoff record exists. |
| <a id="ana.completed_without_person_per_day"></a>`ana.completed_without_person_per_day` | Completed without a person, per day | count of actions as ana.completed_without_person, by UTC day | `outcome_verdict`; `grant_mode_binding`; `confirmation_request` | computable with caveat | Same caveat as ana.completed_without_person. |
| <a id="ana.completed_with_approval"></a>`ana.completed_with_approval` | Completed with approval | count of actions with every verdict ACHIEVED and a confirmation_answer of ACCEPT | `outcome_verdict`; `confirmation_request`; `confirmation_answer` | computable |  |
| <a id="ana.handed_off"></a>`ana.handed_off` | Handed off | count of handoff_item rows with a mode other than SHADOW and at in the period | `handoff_item` | computable with caveat | The same count as dash.handoffs. A handoff that was later completed is not told apart from one that was not. |
| <a id="ana.autonomy_by_capability"></a>`ana.autonomy_by_capability` | Completed without a person, by capability | count of actions as ana.completed_without_person, by capability | `outcome_verdict`; `grant_mode_binding`; `confirmation_request` | computable with caveat | Same caveat as ana.completed_without_person; the capability is derived as in ana.requests_by_capability_channel. |

### Analytics: speed

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="ana.speed.request_to_decision"></a>`ana.speed.request_to_decision` | Time from request to decision | percentile of (first decision_record.created_at - INPUT_RECEIVED.at) | event `INPUT_RECEIVED`; `decision_record` | computable with caveat | Two clocks: INPUT_RECEIVED.at is the injected clock; decision_record.created_at is the database's now(). On a bench with a SYNTHETIC clock the difference is meaningless; the view labels the clock. |
| <a id="ana.speed.decision_to_verified"></a>`ana.speed.decision_to_verified` | Time from decision to verified outcome | percentile of (outcome_verdict.verified_at - decision_record.issued_at) for ACHIEVED | `decision_record`; `decision_grant`; `outcome_verdict` | computable | Median and 95th percentile (percentile_cont over the matching rows). An open pair is excluded from the figure and counted beside it as `still open`. |
| <a id="ana.speed.approval_wait"></a>`ana.speed.approval_wait` | Approval wait | percentile of (confirmation_answer.answered_at - confirmation_request.requested_at) | `confirmation_request`; `confirmation_answer` | computable | Median and 95th percentile (percentile_cont over the matching rows). An open pair is excluded from the figure and counted beside it as `still open`. |
| <a id="ana.speed.handoff_wait_to_open"></a>`ana.speed.handoff_wait_to_open` | Handoff wait to open | percentile of (handoff_item.opened_at - handoff_item.at) for opened items | `handoff_item` | computable with caveat | Median and 95th percentile; an item not yet opened is left out of the figure and counted beside it as still open. at is the Record's clock, opened_at the database's. |

### Analytics: why Noema stopped

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="ana.why_stopped.handoff"></a>`ana.why_stopped.handoff` | Why Noema stopped: handoff reasons | count of ESCALATE decisions per reason code, mapped through the pack's reason catalogue meaning / all ESCALATE decisions in the period | `decision_record`; the pack's reason_catalogue (pack.v3) of the decision's pack_version | computable with caveat | Needs the catalogue of the pack version the decision recorded; an older version not loaded by the console is shown as `Reason not available`, never as the code (PERD §40.1). OPEN QUESTION: where older pack versions are kept. |
| <a id="ana.why_stopped.refusal"></a>`ana.why_stopped.refusal` | Why Noema stopped: refusal reasons | count of REJECT decisions per reason code mapped as above / all REJECT decisions in the period | `decision_record`; the pack's reason_catalogue | computable with caveat | As ana.why_stopped.handoff. |
| <a id="ana.why_stopped.clarification"></a>`ana.why_stopped.clarification` | Why Noema stopped: clarification reasons | count of CLARIFY decisions per reason code mapped as above / all CLARIFY decisions in the period | `decision_record`; the pack's reason_catalogue | computable with caveat | As ana.why_stopped.handoff. |

### Analytics: approvals

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="ana.approvals_approved"></a>`ana.approvals_approved` | Approvals: approved | count of confirmation_answer with response ACCEPT in the period / all requests with an answer or an expiry in the period | `confirmation_answer`; `confirmation_request`; `confirmation_expiry` | computable |  |
| <a id="ana.approvals_declined"></a>`ana.approvals_declined` | Approvals: declined | count of confirmation_answer with response DECLINE in the period / all requests with an answer or an expiry in the period | `confirmation_answer`; `confirmation_request`; `confirmation_expiry` | computable |  |
| <a id="ana.approvals_expired"></a>`ana.approvals_expired` | Approvals: expired | count of confirmation_request with no answer and expires_at in the period and <= as_of / all requests with an answer or an expiry in the period | `confirmation_request`; `confirmation_answer`; `confirmation_expiry` | computable |  |

### Analytics: reliability

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="ana.reliability.unknown_resolution"></a>`ana.reliability.unknown_resolution` | Unknown outcomes and how they later resolved | count of receipts with an UNKNOWN verdict, grouped by latest verdict (ACHIEVED, NOT_ACHIEVED, PARTIALLY_ACHIEVED, COMPENSATED, still UNKNOWN or PENDING_EXTERNAL) / count of receipts with an UNKNOWN verdict | `outcome_verdict` | computable |  |
| <a id="ana.reliability.connector_failures"></a>`ana.reliability.connector_failures` | Connector failures | count of execution_receipt by execution_state in those three and logical_action / all receipts in the period | `execution_receipt` | computable | Grouped by command (logical_action); the connector's id comes from the qualification row of that command. |
| <a id="ana.reliability.stale_evidence"></a>`ana.reliability.stale_evidence` | Stale evidence | count of decision_record whose reason_codes contain STALE_EVIDENCE / all decisions in the period | `decision_record` | computable |  |
| <a id="ana.reliability.provider_failover"></a>`ana.reliability.provider_failover` | AI provider failovers | count of PROVIDER_FAILOVER events | event `PROVIDER_FAILOVER` | computable with caveat | Needs the (tenant_id, event_type, at) index on the Record; a Record view that exposes event type and time without payload. |
| <a id="ana.achieved_then_contradicted"></a>`ana.achieved_then_contradicted` | Verdict reversed after ACHIEVED (a proxy, not false success) | count of receipts with an ACHIEVED verdict followed by a later NOT_ACHIEVED or COMPENSATED verdict / count of receipts with an ACHIEVED verdict | `outcome_verdict` | computable | Shown only if the Architect approves it as an honest proxy; it never replaces safety.false_success. |

### Analytics: value

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="ana.value.verified_corrected_amount"></a>`ana.value.verified_corrected_amount` | Verified corrected amount | per currency: sum(exposure_entry.amount_minor) over decisions whose grant's receipt has latest verdict ACHIEVED | `exposure_entry`; `decision_grant`; `execution_receipt`; `outcome_verdict` | computable with caveat | The amount is the reservation of the remedy (A893), not an amount read back from the target. Whether the reserved amount equals the amount moved is not stored. OPEN QUESTION for the Architect: accept the reservation as the verified amount, or add the amount to the verdict's evidence. |
| <a id="ana.value.current_exposure"></a>`ana.value.current_exposure` | Current exposure | per currency: sum(exposure_entry.amount_minor) of reservations with no exposure_release / exposure_envelope.limit_minor (Founder data) | `exposure_entry`; `exposure_release`; `exposure_envelope` | computable |  |

### Analytics: SHADOW

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="ana.shadow.would_have"></a>`ana.shadow.would_have` | SHADOW: what Noema would have done | count of decisions with recorded mode SHADOW by outcome | **none**: a recorded SHADOW decision | not computable | No SHADOW decision is recorded today. |
| <a id="ana.shadow.agreement_with_staff"></a>`ana.shadow.agreement_with_staff` | SHADOW: agreement with staff | n/a / n/a | **none**: the enterprise's real outcomes | not computable | No comparison source. |

### Analytics: version changes

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="ana.version_changes"></a>`ana.version_changes` | Version changes on every trend | list of (time, kind, from, to) | `policy_publication`; `tenant_pack_set`; `capability_mode_config` | computable with caveat | Pack changes: the stored history of a tenant's pack binding is to be confirmed (PACK_LOADED is a Record event type; its writer was not checked). Policy and mode changes are stored. |

### System health

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="health.connectors"></a>`health.connectors` | Connectors | rows | `connector_qualification`; `execution_receipt` | computable with caveat | Circuit state: No source (CAP-01 open). |
| <a id="health.ai_providers"></a>`health.ai_providers` | AI providers | n/a / n/a | metrics of the model service (labelled `from metrics`); event `PROVIDER_FAILOVER` | computable with caveat | Failovers are stored; availability is a metric, and nothing console-side reads metrics yet. Never logs. |
| <a id="health.voice_providers"></a>`health.voice_providers` | Voice providers | n/a / n/a | **none**: a stored or scraped voice health fact | not computable | No source; voice is lab-only. |
| <a id="health.delivery_channels"></a>`health.delivery_channels` | Delivery channels | n/a / n/a | **none**: the handoff delivery record | not computable | No channel setting and no delivery record yet. |
| <a id="health.record_verification"></a>`health.record_verification` | Record verification | n/a / n/a | **none**: a stored verification result | not computable | record-verify stores no result (cmd/record-verify/README.md). |
| <a id="health.anchoring"></a>`health.anchoring` | Record anchoring | n/a / n/a | the anchor store's objects and the publisher's metric noema_record_anchor_total{kind,result} | not computable | No command runs the publisher (record/anchor/README.md: `no command runs it yet`); SEC-16 (anchoring confirmed running) is unassessed. A1894 makes this a precondition of GOVERNED on a real tenant. |
| <a id="health.key_status"></a>`health.key_status` | Key status | rows | `signing_key` | computable with caveat | signing_key holds the public Ed25519 keys of the receipt signers. The grant and Decision Record keys are HMAC files today with no table (SEC-20 moves grants and Decision Records to Ed25519; SEC-24 moves the keys to a managed service); until then those rows say `No source`. |
| <a id="health.alerts"></a>`health.alerts` | Alerts | n/a / n/a | **none**: a stored alert | not computable | As dash.open_alerts. |

### Every screen

| Id | Name | Formula (numerator / denominator) | Source | Computable | Caveat or missing fact |
|---|---|---|---|---|---|
| <a id="shell.kill_switch"></a>`shell.kill_switch` | Kill switch state | tenant.kill_switch; count of engaged kill_switch_scope rows | `tenant / kill_switch_scope`; event `KILL_SWITCH_CHANGED` | computable |  |

## 6. Indexes and views the queries need (a read-only path, no new write)

The brief says to start with indexed read-only queries and to add a rollup only if measured speed needs it, and that a rollup must rebuild exactly from the source tables. This is what the queries need that does not exist; none is added by this change.

| Need | Why | Where | Note |
|---|---|---|---|
| An index on `record_event (tenant_id, event_type, at)` | requests by period, provider failovers, any count of an event type | migration 0100 or above, `record_event` is owned by the migrating role (`migrations/0010`) | The Record table has only `(tenant_id, seq)` and `(tenant_id, hash)` unique and `(tenant_id, correlation_id)` (`migrations/0001:195`). A Tier 1 migration. |
| A read-only view `console_record_event` of `record_event` without `body` and `payload` | the console reads event type, object, correlation and time, never a payload | the same migration | The view is `security_barrier` and filters on the console login's tenant. |
| Indexes on the decision, verdict and receipt tables by `(tenant_id, created_at)` or `(tenant_id, verified_at)` | period filters | each table's own migration | Measure first: the brief says add only what measured speed needs. |
| A per-period rollup | only if a measured query misses its page budget (a Founder value) | later | It must rebuild exactly from the source tables, and a test compares it with the direct query. |

## 7. Open questions for the Architect

1. **Required action.** May a per-action `needs_write` and the recorded mode be added to the decision record (section 3)? Until then the two named rates say `No source`.
2. **The four resolution rates share one denominator?** The specification names a denominator for the verified resolution and autonomy rates only. I used `all ended actions with a required action` for the handoff, refusal and unknown rates too. Confirm.
3. **Verified corrected amount.** `ana.value.verified_corrected_amount` sums the reservation of the remedy (A893) for decisions whose receipt is ACHIEVED. The amount moved at the target is not stored. Accept the reservation, or add the amount to the verdict's evidence?
4. **The proxy.** `ana.achieved_then_contradicted` is not false success. Show it, under that name, or not at all?
5. **Older pack versions.** `ana.why_stopped.*` maps a reason code through the pack version the decision recorded. Where are older pack versions kept for the console to read?
6. **Voice providers** on the health screen: voice is lab-only and then frozen (plan v1.54). Show the row, or leave it off?
7. **Two clocks.** `confirmation_*` times are the database's `now()`; the Record and the decision use the injected clock. On the bench the injected clock is SYNTHETIC. Speed metrics label the clock; confirm that is enough.

