# services/core/trust/intake

Date: 2026-12-06 · Status: built: the Trust evaluation service, steps T1 to T15

## What this is for

The intake assembles the fifteen evaluation steps T1 to T15 of PERD §23.3 into one service, `Service.Evaluate(ctx, Request)`. The order, the stop rules and the fail-closed behaviour belong to `trust/decide`; the intake supplies the step functions and reaches everything outside Trust through the small interfaces (ports) in `ports*.go`, so Trust imports no execution, evidence or understanding package. A missing port, or no clock, pack version or deadline, is an error and never a decision. T15 is the only step that can end in ALLOW, and only after the Decision Record is written.

## Tasks and requirements

- TRU-02 – Gate order T1 to T15 with evaluation trace – tasks.csv says Done
- TRU-04 – Three-layer authority – tasks.csv says In progress (blocked: true)
- TRU-06 – Clocks and SLA evaluation: transaction time, complaint time, configured SLA (SYNTHETIC), elapsed ... – tasks.csv says In progress (blocked: true)
- TRU-07 – Confirmation contract: binding_hash over the exact action, target and evidence – tasks.csv says In progress (blocked: true)
- TRU-10 – Disposition and action decision linkage: every action decision carried disposition_decision_id while a handoff had write steps; none has now (A2309)
- TRU-12 – Mode 2-compatible Trust interface kept clean: Trust takes a typed request, not a conversation – tasks.csv says In progress
- TRU-14 – The TRUST_REFUSED Record event (A205, Q4): a Trust refusal is a Record event of its own kind, defined ... – tasks.csv says Backlog (blocked: true)
- RES-02 – Rules R3 to R7 from pack data – tasks.csv says Backlog
- PERD REQs in `doc.go`: REQ-TRU-002, REQ-TRU-003, REQ-AMB-001 to REQ-AMB-004, REQ-CTX-003, REQ-RES-001, REQ-RES-002, REQ-TRU-004, REQ-TRU-006, REQ-TRU-008, REQ-TRU-009, REQ-NFR-002, REQ-TRU-011. SoT: INV-01, INV-25, §51.

## What is done

- Steps T1 to T6 (intent, session, kill switch, capability, scope, role), T7 to T9 (target resolution, ownership, evidence), T10 (reconciliation and freeze), T11 (policy, once per capability of the authorized set, `policy_combine.go`), T12 (clocks, dispatch budget, and ESCALATE for a write the target acknowledged and whose effect it does not show, PERD 30.2, A1549 D-2; the alert of that row is written by `outcome/store` with the verdict, A1964), T13 to T15 (confirmation, plan, record and grants through the `Recorder` port). `doc.go` states every step is built.
- The end of T11 for a write that would go on: `steps_governed.go` (the finality gate), then `steps_modes.go` (A2285, REQ-TRU-017): a capability of the plan with no mode setting ends in REJECT with `CAPABILITY_MODE_NOT_SET`, on the Record.
- Clarification and continuation evaluation (`clarify_record.go`, `ports_clarify.go`, `ports_continuation.go`).
- A part of the message that is missing (`clarify_missing.go`, A1971): the pack's question for that slot is asked (reason `MISSING_SLOT`), or the message is handed off when the pack has no text for it or no round is left. A spoken turn that was not heard well is asked about before anything is searched for with it (A1970).
- The version of a question's candidate set: the next one of the intent when the decision itself records the set (A1290), the recorded one otherwise. A fact that cannot be got ends in UNKNOWN and is reported as `CLARIFY_FACTS` (AMB-02).
- A reference the person chose (`RecordedChoices`, A1969): T7 lets it stand when the Record proves the choice, it is still one of the person's own candidates and it is at or above the floor. The ranking's margin does not apply to it.
- An agent's intent (BEN-39 P5b): `AdmittedIntent.Agent` is the delegation the adapter read from the stored, hashed document; the ALLOW with steps hands it to the Recorder (`RecordRequest.Agent`), so every grant is issued as the agent's (`agent_actor_test.go`).
- A resource the person named by its reference (`AdmittedIntent.NamedRef`, `named.go`, AMB-01, US-07, EC-A13): T7 asks for its owner before it asks about anything else. One that is not theirs, and one that does not exist, go to T8, which refuses both with `NOT_FOUND_OR_NOT_AUTHORIZED` after the same reads. T7 itself can only ask or hand off (REQ-TRU-002), so the refusal stays T8's. One that is theirs stands without a ranking.
- Several rounds of rulings are recorded in the source comments and in `status/TRU-02*.md`, `status/TRU-07*.md`, `status/TRU-14*.md`; many are marked interim and relayed.
- Tests: 28 test files, including whole-evaluation tests with spies (`gates_test.go`, `target_ports_test.go`) and per-step tests (`t7_t9_test.go`).
- Wired in `cmd/core/wire_trust.go` (`intake.Service{...}`).

## What is not done

- `ErrNotBuilt` still exists in `intake.go` for a step that is not wired; whether any step is unwired in production is not recorded here.
- `contradiction.go` (A1973, PUS-08): a flag that only says the message contradicts the earlier one does not stop the run when the newer version names every part: the newer version is what is decided on.
- tasks.csv shows TRU-04, TRU-06, TRU-07, TRU-10, TRU-12 In progress and TRU-14 Backlog, while the code for their steps is present; the gap is not explained in the source.

## Blockers and constraints

- Import rules in `doc.go`: only `trust/decide`, `trust/clocks`, `trust/policy`, `trust/reconcile`, `internal/contracts`, `platform/clock` and the standard library; never execution, outcome, evidence, understanding, orchestrator, a provider or a model.
- Refuse before read (REQ-TRU-002): nothing about a target is read before T7. No floats; thresholds are pack data (REQ-OPS-003).
- Every REJECT is recorded once, before it is returned, and the Recorder writes `DECISION_MADE` and `TRUST_REFUSED` for it (TRU-14, A1955). For example, a policy rule that refuses a later step of a handoff is recorded, though that step answers no turn. A later step refused before the policy is keyed by the step itself (`early_key.go`): its tenant, principal, correlation, intent, capability, facts and prior decision. A retry gives the same record. One kind is returned with no record: a first evaluation that names no turn and is refused before the policy. A request that names no intent Trust can verify has no decision to record: `Service.Refusals` writes one `TRUST_REFUSED` with the hash of the raw reference (`refusal.go`, A2156).
- `evaluation_failed.go` (A2315, OD-P-326): `HandOffFailed` records the ESCALATE `EVALUATION_FAILED` for an action whose evaluation kept failing. It checks T1 and T2, evaluates nothing else, and claims nothing: evidence, policy and freshness are null and each layer of the authority is `NOT_EVALUATED`. The caller's key makes it one decision, so asking twice gives the same ID.
- A refusal outranks the kill switch (A2381): with the switch on, T3 asks the questions of T4, T5 and T6 first. If one would refuse, the action is refused and recorded as the REJECT it is; if none would, or one cannot be read, the switch holds the write at T3.
- An UNKNOWN is recorded only when the kill switch made it (`kill_switch.go`, A2161): one `DECISION_MADE` with `WRITES_DISABLED`, no `TRUST_REFUSED`, no grant. If a record fails, the answer is UNKNOWN `INTERNAL_ERROR`. No UNKNOWN is recorded as a REJECT. `every_reject_recorded_test.go` lists every place.
- INV-14: the core holds no capability ID or pack ID. `/services/core/trust/` is protected in CODEOWNERS (Tier 1).
- Never push a test that names a `ses_` reference without running the pinned secret scan first (AGENTS.md section 15).
- Trust is deterministic, uses no model and no float for anything it decides on, and reads time only through `platform/clock` (INV-21).

## What it needs

- Adapters for every port, supplied by the composition root (`cmd/core`) and `orchestrator/portadapters`.
- Pack data for clocks, policy, thresholds and routing.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust/decide | owns the order, stop rules and decision type | [services/core/trust/decide/README.md](../decide/README.md) |
| trust/intakeadapters | T11 and T12 production adapters | [services/core/trust/intakeadapters/README.md](../intakeadapters/README.md) |
| trust/recorder | the Recorder port's production side | [services/core/trust/recorder/README.md](../recorder/README.md) |
| trust/reconcile | T10 | [services/core/trust/reconcile/README.md](../reconcile/README.md) |
| trust/policy | T11 | [services/core/trust/policy/README.md](../policy/README.md) |
| trust/clocks | T12 | [services/core/trust/clocks/README.md](../clocks/README.md) |
| cmd/core | composition root | [services/core/cmd/core](../../cmd/core) |
| orchestrator trust adapters | other port adapters | [services/core/orchestrator/portadapters/trust](../../orchestrator/portadapters/trust) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |

## How to run its tests

From `services/core/`: `go test -race ./trust/intake/` (the command in the earlier `trust/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). No database needed (ports are spied).

## Sources and gaps

- Read: the earlier README (condensed; its round-by-round ruling notes live in the status files and source comments), `doc.go`, file and test lists, importers.
- Not recorded: which of the many rulings quoted as interim have been committed.

## What an ESCALATE says of its matter (EXE-18; A2044)

`handoff_matter.go`: every recorded ESCALATE says whether its target is confirmed. It is confirmed only when T8 answered that the principal owns it, T9 read its evidence and T10 did not find the record unclear (`INSUFFICIENT_EVIDENCE`), all in the same evaluation. Then the decision carries the target's kind with the last four characters, and the sealed evidence. In every other case (an ambiguous target, no ownership answer, evidence missing, stale or unread) it carries no target, candidate or count. `handoff_matter_test.go` holds one row for each place that escalates, and fails when a new one has no row.

## The hourly limit and a handoff (TRU-11, EXE-18; A2037)

`ratedCapabilities` (`steps_t10_t12.go`): the per-principal hourly limit never applies to a step that follows an ESCALATE the Record holds, and a first evaluation is not refused because such a step's limit is used up. The Rates adapter does not count the grants of those steps either. Every other write is limited as before.
