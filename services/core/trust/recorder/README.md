# services/core/trust/recorder

Date: 2026-12-06 · Status: built: writes the Decision Record, grants, clarification and confirmation requests

## What this is for

Record-first: before any grant exists, the decision that justifies it must be in the Record. This package writes the signed Decision Record and, for an ALLOW, each grant with its event, all in one transaction the caller supplies. If any append fails, nothing is written and nothing can be dispatched. It also writes clarification questions and confirmation requests, spends a confirmation once, links an action decision to its escalation disposition, and refuses writes while the tenant's kill switch is on.

## Tasks and requirements

- TRU-05 – Decision Records written durably before grants – tasks.csv says Done
- TRU-07 – Confirmation contract: binding_hash over the exact action, target and evidence – tasks.csv says In progress (blocked: true)
- TRU-08 – Policy versions: the Record shows each version with its rules (A297, A1546) – tasks.csv says In progress (blocked: true)
- TRU-10 – Disposition and action decision linkage: every action decision carries disposition_decision_id – tasks.csv says In progress
- TRU-13 – Basis binding: the Decision's basis (policy rule versions, evidence snapshot, freshness) is built by ... – tasks.csv says Done
- TRU-06 – Clocks and SLA evaluation: transaction time, complaint time, configured SLA (SYNTHETIC), elapsed ... – tasks.csv says In progress (blocked: true)
- TRU-14 – The TRUST_REFUSED Record event: a Trust refusal is a Record event of its own kind (A205, Q4) – tasks.csv says Backlog (blocked: true)
- EXE-06 – Tenant kill switch: no grant issued and no write dispatched while on – tasks.csv says Backlog
- TRU-17 (A1130): the reservation at grant issue; REQ-TRU-014, INV-32.
- PERD REQs in code: REQ-TRU-008, REQ-TRU-001, REQ-TRU-009, REQ-TRU-010, REQ-AUD-001, REQ-EXE-008, REQ-OPS-002, REQ-AMB-004, REQ-SEC-005. SoT: INV-12, INV-25, EC-E16.

## What is done

- `recorder.go` (`Write`), `clarification.go`, `confirmrequest.go`, `confirmation.go`, `inputkey.go` (one decision per input and confirmation state), `sla_event.go`.
- `policy_evaluated.go` (TRU-08): `POLICY_EVALUATED`, in the decision's transaction, before `DECISION_MADE`. One event for each policy version whose rules applied, with `policy_id`, `policy_version` (`<policy_id>@<version>`), the sorted `rule_ids` and the `reason_codes` those rules state (left out when they state none; never the decision's own reasons). A decision that applied no rule writes none, a replay writes no second one, and a rule ID or reason the Record may not hold fails the whole write. The payload is `PolicyEvaluatedPayload` of `record-event.v4` minor 4.10, and the event carries 4.10.
- `sla_decision.go` (TRU-06): one `SLA_EVALUATED` for each clock the evaluation evaluated at T12, in the decision's transaction, after `POLICY_EVALUATED` and before `DECISION_MADE`. The payload is `sla-evaluated-payload.v2` at record-event 4.12: the clock, its phase, its times and its SYNTHETIC label, and never the queue or the priority, which stay in the pack (A1862, A1887). A decision that evaluated no clock writes none, a replay writes no second one, and an evaluation of another tenant or correlation, or one clock named twice, is refused before anything is written.
- `trust_refused.go` (TRU-14): one `TRUST_REFUSED` for each decision whose outcome is REJECT, in the decision's transaction, after `DECISION_MADE` (and after the `SECURITY_EVENT` of a refused ACCEPT). It stands beside `DECISION_MADE`, never in place of it. The payload is `TrustRefusedPayload` of `record-event.v4` minor 4.11: the decision ID and its reason codes. No other outcome writes one, and a replay writes no second one. For example, a prohibited capability (T4) writes `DECISION_MADE`, then `TRUST_REFUSED` with `PROHIBITED_CAPABILITY`.
- `plan_created.go`: the plan of an ALLOW (PLN-03, REQ-AG-003, REQ-AUD-002, A1956). `Request.PlanCreated` names the graph, the intent node, one node for each step and the declared edges that admitted the steps. The event `PLAN_CREATED` is written in the decision's own transaction, after `DECISION_MADE` and before the first `GRANT_ISSUED`; if it cannot be written, there is no decision and no grant. A plan that is not the plan of the steps is `ErrRequest`. Its values are never a step's parameters.
- An agent's step (BEN-39 P5b): a step with `Agent` is issued a decision-grant.v2 through `Issuer.IssueStepV2`, signed with the actor kind AGENT and the delegation, governed or not (`slot_grant_test.go`).
- Disposition linkage: an ALLOW with steps must name an ESCALATE decision, and its steps must be in the pack's escalation set injected as `Writer.Escalation`.
- Kill switch read inside the write: a request with steps is refused while the switch is on.
- The reservation (A1130): `Request.StepReservations` (index-aligned with `Steps`, nil entries reserve nothing) and `Writer.Reserver` (`*exposure.Meter`). The room is taken in the decision's own READ COMMITTED transaction, once per decision, at the first step that carries a reservation and right before that step's grant, so the Record reads DECISION_MADE, the earlier grants, EXPOSURE_RESERVED, the later grants. A meter that refuses (over the envelope, no envelope, not READ COMMITTED) fails the whole decision closed: `ErrReservation`, wrapping the meter's own typed error. A reservation with no meter wired is `ErrReservationNotWired`. A second reservation in one request, a list that does not line up with the steps and a malformed unit or magnitude are `ErrRequest`. A stored decision (a replay) reserves nothing again. The recorder holds no unit and no number; the caller builds the reservation from the finality table's `Reserve` and the pack's unit (`reservation_test.go`). No caller passes one yet.
- The freeze row (RES-02, REQ-RES-002, A794): `freeze.go`. `Request.Freeze` must be of the decision's tenant and correlation and follow from its reconciliation; `Writer.Freezes` says whether a row is already open. The event is appended after `STATE_RECONCILED` and before `DECISION_MADE`; with no `Freezes` the decision is refused (`ErrFreezeNotWired`).
- 21 test files cover these paths, for example `kill_switch_test.go`, `confirmation_spend_test.go`, `escalation_link_test.go`.

## What is not done

- TRU-23: `Request.RefusalReason` (empty is CONFIRMATION_BINDING_MISMATCH, as before; or APPROVER_NOT_ELIGIBLE) is the `refusal_reason` of SECURITY_EVENT CONFIRMATION_REFUSED; any other value, or one with no `RefusedRequestID`, is `ErrRequest` (`refusal_reason_test.go`).
- `doc.go`: a refusal before any evidence is read cannot be written (decision-record.v2 needs a snapshot); the display and signature of confirmation-request.v1, expiry and the answer events are not built here.
- `doc.go`: no KILL_SWITCH_* event is emitted here; the control plane is `execution/controlplane` (EXE-06).
- Building the escalation set from the pack's escalation plan is the production adapter's job (`orchestrator/portadapters`).

## Blockers and constraints

- The import rules in `trust/doc.go`: Trust may import `platform/*`, `internal/contracts` and read-only `evidence`; it must never import `execution`, `outcome`, a model, a provider or an explanation package (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Trust is deterministic, uses no model and no float for anything it decides on, and reads time only through `platform/clock` (INV-21).
- `/services/core/trust/` is a protected path in `.github/CODEOWNERS`, and it is a Tier 1 path for review (AGENTS.md section 11), so a change needs SR READY, green CI and a Founder approval.
- INV-14 / AGENT-04: no industry or country term and no hard-coded pack identifier in core code. Policy, thresholds and routing are pack data (REQ-OPS-003, AGENT-16).
- A change that weakens an invariant or a threshold stops with a CONFLICT block (AGENTS.md section 2).
- Record-first (PERD §32.4, EC-E16): a failed append fails the write. The writer never commits or rolls back the caller's transaction.

## What it needs

- Pack escalation plan and confirmation TTL ceiling as data; the Record writer (`record/chain`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust/grants | issues each grant | [services/core/trust/grants/README.md](../grants/README.md) |
| trust/decide | the decision it records | [services/core/trust/decide/README.md](../decide/README.md) |
| trust/confirm | binding hash | [services/core/trust/confirm/README.md](../confirm/README.md) |
| record/chain | appends events | [services/core/record/chain/README.md](../../record/chain/README.md) |
| orchestrator trust adapters | call Write | [services/core/orchestrator/portadapters/trust](../../orchestrator/portadapters/trust) |
| execution/controlplane | sets the kill switch | [services/core/execution/controlplane/README.md](../../execution/controlplane/README.md) |
| migrations | decision and confirmation tables | [services/core/migrations](../../migrations) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |

## How to run its tests

From `services/core/`: `go test -race ./trust/recorder/` (the command in the earlier `trust/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). Tests that need PostgreSQL build a throwaway database through `internal/testpg`; they need a reachable PostgreSQL server. 

## Sources and gaps

- Read: `doc.go` (long), file and test lists, importers.
- Not recorded: which rulings quoted as interim in the source have since been committed.
