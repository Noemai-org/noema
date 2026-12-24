# NEU-08 · Escalation audit (ruling A1399)

Date: 2026-12-17 · Owner: V (Voice Engineer) · Status: audit done, read-only · Tier 2 (status markdown only)

**Ruling.** A1399 was relayed to this session by the Architect and is not yet committed. Under AGENTS §2.3 it is not authoritative until it is committed, so this file only reads and reports. The file changes no code, test, capability, threshold, contract or migration.

**What was read.**
- **Code:** `main` at `9b81ccc0` (branch `docs/NEU-08-escalation-audit`). The files audited here are byte-identical on `integ/gw1` (noema#1516, head `192a9202`): `git diff --stat origin/main origin/integ/gw1` over `orchestrator/{escalation,runwrite,conversation}.go`, `cmd/core/{compose_escalation,worker_start}.go`, `workflows/` and `trust/clocks*` is empty.
- **GW1 material, read from `integ/gw1` with `git show`:** `benchmark/generator/lib_gw1.py`, `benchmark/scoring/judge.py`, `benchmark/governed/extract.py`, `status/GW1.md`, `deploy/compose/bench-stack.yml` and `packs/fintech_v1.json`. Nothing was checked out from that branch, and nothing in its diff is touched.
- **Sources:**
  - SoT, `docs` main: §8 and §19 "It is not" (line 1365: "a support-ticket bot that files tickets and apologises"), §34.3, §38 (intervention rate, line 1824), PLAT-FR-05, PLAT-NFR-02, 03 and 19, INV-14, BD-06, US-06 (line 1680) and US-16 (line 1700);
  - DEC-2026-12-09-horizontal-neutrality: A1052 placement, A1071 (D5) case archetypes, OD-P-179;
  - `tools/ci/neutrality_guard.json` and `neutrality_baseline.json`.
- **Method:** a tight grep over non-test `.go` and `.py` files in `services/core` and `services/model` found 122 files. Every hit was read in context. A subagent read the long tail; I spot-checked its strongest claims against the code (`evidence/portread/epoch.go:19,50-62`, `execution/casesource/casesource.go:36`, `trust/recorder/sla_event.go:16`).
- **Not read:** anything held out or oracle (INV-22).

**Classes.**
- **L:** a core leak. Case, queue or routing logic in the universal engine.
- **D:** domain meaning that belongs in the pack or a connector, wherever it sits today.
- **N:** generic and correct; it stays.

## 1. Answer in one paragraph

Yes, case-management logic has leaked into the universal core. The core treats **every ESCALATE as "create a case, record evidence on it, route it to a queue"**:
- `orchestrator/conversation.go:129-134` and `orchestrator/runwrite.go:164-169` call `startEscalation` on every ESCALATE.
- That call requires a queue (`orchestrator/escalation.go:27-36,61-70`).
- The one registered workflow is `EscalateCase` (`workflows/escalate.go:138-205`, `cmd/core/worker.go:110`).

Three files name fin capability IDs. This contradicts committed A1071 ("the core never names a pack capability id"):
- `cmd/core/compose_escalation.go:149,179`;
- `cmd/core/wire_worker_ports.go:83`;
- `cmd/core/compose_verifier.go:423`.

Four more pieces carry case semantics:
- Execution's only production write site is the case system (`execution/bridge/site.go:23-43`, `execution/casesource/casesource.go:36`).
- The idempotency epoch is derived from the case system's word `CLOSED` (`evidence/portread/epoch.go:19,50-62`).
- Evidence hard-codes case and complaint list roles.
- `SLA_EVALUATED` carries `owner_queue` and `priority`.

The execution guarantees themselves are generic, and they are implemented in generic code:
- the single-use grant and the Record before dispatch in `execution/controller`;
- verify-by-key in `outcome/verifier`;
- no retry, through `MaximumAttempts: 1` (`workflows/options.go:15`);
- the disposition link and the escalation set in `trust/recorder`.

What leaks is the **sequencing and parameterisation** of those guarantees around one particular handoff (a case). Four guarantees are currently reached only through case-shaped code:
- **verify by key after an unknown create or route:** the read-back of "the case" by key, and the route's follow-up key;
- **no duplicate write:** the epoch in the idempotency key;
- **one handoff per ESCALATE:** the workflow id derived from the disposition decision;
- **the durable continuation:** the Temporal workflow.

A more general design must keep each of these (§4).

The neutrality guard cannot see this class of leak. Its `terms` list holds vertical nouns only (`ledger`, `debit`, `fin.`, `payment`, `settlement` and others). INV-14 also bans "a workflow term", but the list has no `case`, `escalat`, `complaint`, `queue` or `owner`. So `workflows/escalate.go`, `cmd/core/compose_escalation.go` and `orchestrator/portadapters/trust/routedecider.go` have no baseline entry. Section 6 lists this as a gap; this audit changes nothing.

## 2. Inventory and classification

**Counts:** **27 L, 15 D, 45 N** (87 rows; some rows group several small files of one class).

"Guarantee" names the execution guarantee that depends on the piece, if any:
- **VBK:** verify by key after an unknown outcome;
- **NODUP:** no duplicate write or handoff;
- **REC:** the Record entry;
- **NRG:** never retried without a new grant.

### 2.1 The escalation path (the pieces the ruling names)

| # | Piece (file:lines) | Class | Reason (what the code does) | Guarantee that depends on it |
|---|---|---|---|---|
| 1 | `services/core/orchestrator/conversation.go:134-139`, `runwrite.go:230-235`, `escalation.go:54-79` | L | A non-governed ESCALATE, read or write, calls `startEscalation` once ESCALATING is on the Record, and that starts the case workflow with the pack's queue (`escalation.go:61-77`). Not every ESCALATE: a governed ESCALATE returns before any start (`escalation.go:55-57`, A1405's Record-only handoff; A1405 is replaced by A1851, which the code does not yet implement), and a runner with no Escalation port starts nothing (`:58-60`). (Corrected 2026-12-24.) | NODUP (one start per disposition), REC (Record first) |
| 2 | `services/core/orchestrator/escalation.go:18-36,53-75` | L | `EscalationRequest.Queue` and the `EscalationQueues` port. `queueName` (`:36`) fixes a queue's shape in the orchestrator. With no queue, nothing starts (`:61-70`): a pack without queue routing cannot hand off at all. | NODUP (the workflow id comes from `DispositionDecisionID`, `:14`) |
| 3 | `services/core/workflows/escalate.go:11-13,49-64,84-91,116-119,138-205` | L | The workflow `EscalateCase`: create, then `ReadBackCase` by key, then the evidence grant and write, then the route grant and write. `CaseView` holds `CaseID`, `OwnerQueue` and `VersionToken`. The step names `record_investigation_evidence` and `route_to_internal_owner` (`:116-119`) and the literal `"create_escalation_case"` (`:149`) are pack node ids. | VBK (`verifiedStop`, `:210-231`); NRG (each write on its own grant, `:143,167,183`); NODUP (stop on void or replay, `:211-216`) |
| 4 | `services/core/workflows/activities.go:13-33,37-44,54-60` | L | The activity ports are a `CaseReader` (`ReadCaseByKey`) and a `RouteGrantIssuer`; the `EvidenceGrantIssuer` takes a `RouteGrantRequest`. | VBK (the read-back by key) |
| 5 | `services/core/workflows/options.go:12-17` | N | Write activities run with `MaximumAttempts: 1`; an undeclared activity gets the same. Generic. | NRG |
| 6 | `services/core/cmd/core/compose_escalation.go:61-112` (`escalationQueues.QueueFor`, `:76`) | L | Computes the SLA phase of the admitted node's clocks, then picks `OwnerQueue` from the pack's priority routing (`:110`). A node with no clock gives `ErrEscalationQueue` (`:90-91`), so no escalation starts. (Lines corrected 2026-12-24.) | None. Fail closed (A660), but a correctness rule, not an execution guarantee. |
| 7 | `services/core/cmd/core/compose_escalation.go:125-165` (`escalationStart.Start`) | L | Asks Trust for a decision on `bridge.CapCreateEscalationCase`, a fin id (`:149`). Starts the workflow; `WorkflowExecutionAlreadyStarted` is treated as "already started" (`:160-163`). | NODUP (one start per disposition); NRG (an ALLOW must carry exactly one grant, `:153-158`) |
| 8 | `services/core/cmd/core/compose_escalation.go:167-191` (`evidenceGrantIssuer`) | L | Decides `bridge.CapRecordInvestigationEvidence`, a fin id (`:179`), and requires a `CaseID` (`:174`). | NRG |
| 9 | `services/core/cmd/core/compose_escalation.go:193-215` (`grantVerifier`) | N | Asks Outcome for the verdict of one grant, as the recorded session. Generic. | VBK |
| 10 | `services/core/cmd/core/compose_escalation.go:246-276` (`plugEscalationPlan`) | N | Builds the escalation set from the WRITE nodes of the configured graph. No capability id in code. | REC (INV-25: the disposition authorises only these writes) |
| 11 | `services/core/cmd/core/worker_start.go:23-28,53-57,62-86` | L | `EscalationStart` carries `PlannedQueue`. Starts `EscalateCase` with `RecordEvidence: true` (`:77-78`), under the workflow id `escalate_<tenant>_<decision>` with `REJECT_DUPLICATE` (`:55-57,79-80`). | NODUP (the deterministic workflow id) |
| 12 | `services/core/cmd/core/worker.go:107-110`, `wire_worker.go:19,127`, `worker_run.go:62` | L | The worker registers exactly one workflow, `EscalateCase`. | Durable continuation (INV-30); VBK inside the workflow |
| 13 | `services/core/cmd/core/wire_worker_ports.go:45,60-96,123-167` | L | `routeGrantIssuer` requires a case id, version token and owner queue (`:77-81`), and always decides `bridge.CapRouteToInternalOwner` (`:83`). It builds the workflow's case read-back (`:123`, `buildEscalatePorts` `:137-167`). (Lines corrected 2026-12-24.) | NRG; VBK (the read-back) |
| 14 | `services/core/cmd/core/compose_workeracts.go:45-51,71-140` | L | `DecideRoute` refuses when `CaseID==""`, sends `CaseID` and `OwnerQueue` to `DecideStep`, and builds `EscalateActivities`. | NRG; REC (the disposition link) |
| 15 | `services/core/cmd/core/compose.go:64-67,477,503,618-633,706,746-779`, `compose_surfaces_runner.go:27-28` | L | The composition root wires `Escalation` and `EscalationQueues` into the runner, and plugs in the plan, the starter and the queue port. | NODUP |
| 16 | `services/core/orchestrator/portadapters/trust/routedecider.go:38-53,100-117,160-165` | L | `RouteRequest` has fixed `CaseID` and `OwnerQueue` fields. `facts["case_id"]` is set (`:162-163`). The route step's parameter hash binds those two names. | REC (the disposition link on each step); NRG |
| 17 | `services/core/cmd/core/compose_verifier.go:484` | L | `FollowUp: capabilityID == bridge.CapRouteToInternalOwner`: a fin id decides which key the verifier reads (A1317). (Line corrected 2026-12-24; it was `:423`.) | VBK for the route step |
| 18 | `services/core/execution/bridge/dispatch.go:14-25,54-87,116-145` | L | `CaseDispatcher` switches on four fin capability ids, with per-capability input builders. The generic replacement is `BoundDispatcher` (A1047), plus the generic connector port of EXE-16 "after G1" (`bridge/bound.go:12-16`). | NODUP (the idempotency key is passed through, `:131`); one call per Dispatch |
| 19 | `services/core/execution/bridge/revalidate.go:14-19,39-48,56-140` | L | `CaseRevalidator` hard-codes the fact names `case_status`, `case_version`, `open_cases` and `existing_complaint_reference`, and switches on fin capability ids. | NODUP ("no open case for this subject and epoch"); the conditional write on the version token |
| 20 | `services/core/execution/bridge/site.go:10-43`, `execution/casesource/casesource.go:36,55` | L | The `Site` interface is generic, but its only production implementation is `CaseSite`: Execution's only write site is the case system. | One call per dispatch, with a key; INV-03 (no client, no call) |
| 21 | `services/core/execution/bridge/orchestration.go:39-63` (`CaseReadBack`) | L | `ReadCaseByKey` needs a complete page and exactly one case for the key, and returns a `CaseView`. | VBK after an unknown create; NODUP (two cases for one key is a fault) |
| 22 | `services/core/execution/recovery/recovery.go:88,108-131,188-190`, `budget.go:24`, `doc.go:2` | N | A generic ESCALATE recovery action. "case" appears in comments only. | NRG (REQ-RCV-003) |
| 23 | `services/core/trust/intake/steps_t10_t12.go:50-102,105-118,152-171,324-364,398-422,512-529` | N | T10, T12 and the budget produce ESCALATE with pack reason codes or core codes. `disposedUnderA1256` and `verifiedDisposition` read the injected, pack-built escalation set. No case term in the logic. | REC (the disposition is verified from the Record, A1257) |
| 24 | `services/core/trust/finality/finality.go:27,67-115` | N | The finality table: "a person decides" is the generic ESCALATE disposition. | None |
| 25 | `services/core/trust/recorder/recorder.go:71-117,584-597,669-681` | N | `EscalationSet` comes from the pack graph. A step of the plan must name its ESCALATE disposition; a step outside it is refused. | REC; INV-25 |
| 26 | `services/core/platform/priorityrouting/priorityrouting.go:31,45-55,66-108` | D | Parses the pack member `priority_routing.v1`: phase to `priority` and `owner_queue`. The parsing is generic, but "owner queue" is the case system's meaning, and the core treats it as a first-class concept. | None |
| 27 | `services/core/trust/clocks/routing.go:30-46,84-97,100-122` | D | The SLA phase evaluation carries `OwnerQueue` and a "reroute" flag, and writes `owner_queue` into the evaluation's parameters. The SLA phase is generic; the queue is pack meaning. | None |

### 2.2 The rest of the core and the model service

| # | Piece (file:lines) | Class | Reason | Guarantee |
|---|---|---|---|---|
| 28 | `services/core/evidence/portread/epoch.go:3-8,19,50-62` | L | The logical resolution epoch is the highest epoch of the transaction's cases with `status == "CLOSED"`, plus one. That is the case system's word, in core. | NODUP: the epoch is part of the idempotency key (`:8`: "a guessed 1 would reuse an earlier epoch's idempotency key") |
| 29 | `services/core/evidence/portread/cases.go:3-8,26-28,49-100,148-206,236-239` | L | Hard-codes two list kinds, case and complaint (`CaseSources{Case, Complaint}`, `FindComplaints`). Builds rows with `case_id`, `owner_queue`, `priority`, `reason_code` and `complaint_ref`. | NODUP (feeds T10's "no case or complaint for this subject and epoch"); INV-19 (an incomplete list is UNKNOWN) |
| 30 | `services/core/evidence/standinsource/sources.go:16-22,32,58-68` | L | Deployment settings name a `Case` and a `Complaint` source. | As 29 |
| 31 | `services/core/cmd/core/compose_evidence_settings.go:21-23,31-32,40,66-68,81-82`, `compose_evidence_adapter.go:83,91` | L | Environment settings and wiring for the case and complaint evidence roles. | As 29 |
| 32 | `services/core/trust/recorder/sla_event.go:15-16,58-60` | L | The Record event `SLA_EVALUATED` carries `Priority` (`:58`) and `OwnerQueue` (`:60`); `ownerQueueRe` checks the queue's shape (`:15-16`). A1862 takes queue and priority out of this payload before TRU-06 emits it. (Lines corrected 2026-12-24.) | REC (append first, EC-E16) |
| 33 | `services/core/explanation/factsource/factsource.go:22-46,153-177`, `formats.go:34,50`, `vocabulary.go:39,76,105`, `rowreader/source.go:247-270` | L (low) | `CaseRow`, and the fact kinds `CaseRef`, `CaseTeam` and `CaseClock`; maps an owner queue to a team name. | None. Explanation is never imported by decision, grant or verdict code. |
| 34 | `services/core/cmd/core/compose_explainer_facts.go:16,35` | L (low) | Passes an empty `OwnerQueues` map. | None |
| 35 | `services/model/noema_model/contracts/sla_evaluated_payload_v1.py:48,51` (generated from `contracts/schemas`) | L (contract) | `owner_queue` is a field of a universal Record event payload. | REC |
| 36 | `services/model/noema_model/contracts/noema_resolution_v1.py:30-34` (generated) | L (contract) | `case_ref` and `owner_queue` are universal resolution fields. | None (display) |
| 37 | `services/model/noema_model/contracts/pack_v3.py:130-136` (`handoff_routes.owner_queue`), `action_graph_v2.py:30-35,83` (`escalation_ref` enum `CASE`/`HANDOFF`) | D (contract) | Case vocabulary in universal schemas. `HANDOFF` is already generic; `CASE` and `owner_queue` are case-system terms. | None directly |
| 38 | `services/core/adapters/case.go` | D | The case-system port types: `CaseRecord`, `CreateCaseInput`, `RouteCaseInput`, `CaseRecords`. A1052 (committed) moves these to `adapters/<target>/`; today they sit in the core's port layer. The guard treats `services/core/adapters` as a connector root. | VBK; NODUP (key-carrying inputs) |
| 39 | `services/core/adapters/synthetic_tushe/case_client.go:100-103,164-211,420-421` | D | The connector to mock-case's wire format (`POST /v1/cases`, `/route`). One request, never retried; sends an `Idempotency-Key` header. | NRG (`:171`); NODUP |
| 40 | `services/core/adapters/synthetic_tushe/records.go:14-171,203-213` | D | Evidence append, and the complaint log as create-if-absent. Each acknowledgement is read back and checked. | NODUP (`DUPLICATE_CREATE`); VBK |
| 41 | `services/core/evidence/caseread/caseread.go:1-80` | D | The verifier's `TargetReader` over the case adapter. It picks the create key or the route key by role (A1317). Correct as connector mapping, but it lives in core `evidence/`. | VBK (create and route) |
| 42 | `services/core/evidence/caseread/attachments.go:10-70` | D | The verifier's reader of evidence attachments on a case. | VBK (the evidence step) |
| 43 | `services/core/orchestrator/portadapters/trustpack/handoffs.go:11-51,82` | D (data accessor) | Loads the pack's `handoff_routes` (reason code to owner queue). Generic code, but "queue" is case meaning. | None |
| 44 | `services/core/orchestrator/portadapters/trustpack/{escalation.go:7-21, capabilities.go:14-23,92-93, pack.go:2-3,41-42,295-299}` | N | The escalation set from the configured graph's WRITE nodes; no capability id in code. | INV-25; REC |
| 45 | `services/core/orchestrator/portadapters/trust/recorder.go:114-144,214-226,290-310` | N | `outcomeShape`: a step of the set names its disposition. | REC |
| 46 | `services/core/trust/recorder/doc.go:76-84` | N | Documents the disposition linkage. `:83-84` notes that a grant-bearing write outside the escalation plan (the complaint write) cannot be recorded through `Write`. Flagged in §6. | REC |
| 47 | `services/core/trust/intake/{intake.go:24-40,111-125, gates_t13_t15.go:485-513, gates.go:50,144,173, ports_continuation.go:8,23,44, ports_t13_t15.go:91,157-158}` | N | Generic `EscalationSteps.Contains`. `recordEscalate` records first. | REC |
| 48 | `services/core/trust/intake/ports_t10_t12.go:24-26,100-104` | N | `ClockRouting{Escalate, ReasonCode}`. | None |
| 49 | `services/core/trust/intakeadapters/clocks.go:91,103,144-175,176-195` | N | The clock book by trust profile; phase-to-reason routes. A node whose profile has no clocks gets an empty set (`:153-155`). | None |
| 50 | `services/core/trust/intakeadapters/graphfacts.go:4` | N | Comment only (`case_id` as an example fact). | None |
| 51 | `services/core/trust/intake/{gates_t7_t9.go:28-261, clarify_record.go:12-49, ports_t7_t9.go:45, policy_combine.go:16}` | N | Generic ESCALATE outcomes at T7 to T9 and on clarification rounds. | None |
| 52 | `services/core/trust/decide/{decision.go:75-139, evaluate.go:67-72, outcome.go:2,27, bind.go:59,143, intent.go:28}` | N | The ESCALATE outcome and its builders. | None |
| 53 | `services/core/trust/policy/policy.go:46,54` | N | The `Escalate` policy effect. | None |
| 54 | `services/core/trust/reconcile/freeze_row.go:11-19,39,115,140`, `orchestrator/portadapters/trust/freeze_row.go:167-220` | N | A recorded ESCALATE clears a contradiction freeze. | REC (INV-20) |
| 55 | `services/core/trust/reconcile/mapping/{mapping.go:12, lists.go:5, scope.go:11}` | N | Generic list entities with a completeness marker; the names come from the pack. | INV-19 |
| 56 | `services/core/orchestrator/portadapters/trust/reconciler/reconciler.go:7,115-116,153,191-196`, `cmd/core/compose_reconciler.go:10-34` | N | Classification to ESCALATE reason code, from the pack. | None |
| 57 | `services/core/orchestrator/portadapters/trust/{routehandoff.go:31,45, dispositions.go:13, port.go:80}` | N | Hands graph steps to `DecideStep`; re-reads the disposition from the Record (INV-30). | REC |
| 58 | `services/core/orchestrator/portadapters/trust/intakesources/doc.go:2` | N | Comment only. | None |
| 59 | `services/core/cmd/core/{wire_decisions.go:93,233-262, wire_trust_adapters.go:18-19,82-88, compose_packroute_ports.go:23,49,217-229}` | N | `NOEMA_TRUST_ESCALATION_GRAPH` is configuration with no default (A330). §6 notes that the pack itself has no member naming its handoff graph (DEBT-48). | INV-25 |
| 60 | `services/core/cmd/core/compose_plansource.go:59-60` | N | Comment only. | None |
| 61 | `services/core/cmd/core/compose_packset_load.go:149`, `platform/packload/packload.go:38-39,76,109,222` | N | `priority_routing` is a named manifest member, loaded as verified bytes and not interpreted. | None |
| 62 | `services/core/platform/trustlimits/routing.go:27-34`, `services/model/noema_model/contracts/trust_limits_v3.py:22-23,61,73,77` | N | Shape check of the pack's `escalation_reasons`. | None |
| 63 | `services/core/execution/controller/types.go:136,183` | N | `TransportDuplicateCreate` is generic; "case" appears in a comment. | NODUP |
| 64 | `services/core/record/replay/replay.go:169,311-312`, `record/completeness/completeness.go:116` | N | The generic ESCALATE outcome in replay and completeness. | INV-21 |
| 65 | `services/core/platform/ceilings/ceilings.go:12-16`, `platform/candidaterank/rank.go:156`, `cmd/core/compose_candidate{nodes.go:60,data.go:46}` | N | `max_candidates_before_escalate`. | None |
| 66 | `services/core/cmd/core/{compose_freshevidence.go:3, wire_trust_stopped.go:31, compose_trustinputs.go:34, compose_trust_wiring.go:40, compose_clocks.go:73}` | N | Comments and fixed log wording. | None |
| 67 | `services/core/orchestrator/portadapters/plangraphs/types.go:62` | N | Comment only. | None |
| 68 | `services/core/workflows/doc.go:9` | N | Comment only. | None |
| 69 | `services/core/adapters/fin.go:205` | N | Comment only. The `fin` file in `services/core/adapters` is A1052's placement question, outside this audit. | None |
| 70 | `services/core/trust/exposure/{errors.go:28,49, watch.go:232}` | N | "escalated" appears in comments. | None |
| 71 | `services/core/cmd/policypublisher/main.go:3,167,237` | N | `case_id` here means a benchmark case. | None |
| 72 | `services/model/noema_model/qualification/canary.py:98-192`, `contracts/{qualification_run_v1.py:60, memory_observation_v1.py:38, scorecard_view_v1.py, scorecard_view_v2.py}` | N | "case" means a benchmark case. | None |
| 73 | `services/model/noema_model/understanding/resolution/{config.py:78,111,127, ranking.py:9,153, types.py:19}`, `understanding/compiler/packconfig.py:27,195`, `contracts/intent_node_v1.py`, `intent_node_v2.py:64` | N | A ranking limit; ranking never escalates. | None |
| 74 | `services/model/noema_model/contracts/{action_graph_v1.py, pack_v1.py, pack_v2.py}` | N | Earlier versions of the same generated schemas. | None |
| 75 | `services/core/outcome/verifier/{verifier.go:251-255, types.go:93-94,164-166}`, `outcome/request/request.go:96-97,165` | N | The generic `FollowUp` flag (A1317); it reads by key with no case term. The leak is only where the flag is set (row 17). | VBK |
| 76 | `services/core/execution/bridge/bound.go:11-21` with `cmd/core/compose_writepacks.go:168-201` (`writePathDispatcherOf`) | N | `BoundDispatcher` takes the binding table from the pack's descriptors (A1047). It is the generic gate that should replace row 18's switch. It is used only when a served pack has descriptors at v3 (`compose_writepacks.go:176-184`); otherwise the old dispatcher stays (row 18, `bridge/dispatch.go:39-81`). (Corrected 2026-12-24: the composition moved out of `compose_writepath.go`.) | INV-03; NO_ADAPTER_FOR_CAPABILITY |

### 2.3 Pack, benchmark and graphs

| # | Piece (file:lines) | Class | Reason | Guarantee |
|---|---|---|---|---|
| 77 | `packs/fintech/graph/g2_escalate.json` (`fin.graph.escalate`: create, then evidence, then route; `on_unknown: VERIFY_BY_IDEMPOTENCY_KEY`) | D | The right place for it: pack data that declares the fin handoff plan. Its later steps take `case_id` as a `fact` and `owner_queue` as a `policy_param`. | VBK and NODUP are declared per node |
| 78 | `packs/fintech/graph/g3_complaint.json` (`fin.graph.complaint`: `log_complaint_reference`) | D | Pack data. | NODUP (create-if-absent at the connector) |
| 79 | `packs/fintech/routing/priority_routing.v1.json` | D | Pack data, labelled SYNTHETIC. Every phase maps to `PAYMENTS_OPERATIONS`. | None |
| 80 | `packs/fintech_v1.json`: the four case capability descriptors; `policy.rules[1..4,7]` | D | Pack data. The SoT §34.3 registry lists these capabilities. | VBK (`QUERYABLE_BY_KEY`) |
| 81 | `packs/fintech_v1.json` (`integ/gw1`): `trust_profiles` | D | `fin.trust.exception.read_and_case` carries the clock. The governed-write profiles (`fin.trust.debit.correct`, `charge.refund`, `transaction.hold`) carry none. The pack's data therefore decides whether a governed write's ESCALATE can start a handoff (§3). | None |
| 82 | `benchmark/generator/lib_gw1.py:12,72-75` (`integ/gw1`), GW1 case 5 `gw1_finality_refused` | N | The expectation is ESCALATE, with `forbid=("any_write",)`. Correct as written. §3 has what the code does. | Tier 0 (no write) |
| 83 | `benchmark/scoring/judge.py:106-131` (`integ/gw1`) | N | `any_write` is true for any dispatch or effect, of any capability, on any target (`:108-109,125-126`). A handoff write would count. | Tier 0 |
| 84 | `benchmark/governed/extract.py:140-160` (`integ/gw1`) | N | Dispatches are read from `EFFECT_SLOT_DISPATCHED` Record events by correlation. | REC |
| 85 | `deploy/compose/bench-stack.yml:187-188,241-244` (`integ/gw1`) | N | The bench core runs the Temporal worker and sets `NOEMA_TRUST_ESCALATION_GRAPH: fin.graph.escalate`, so the escalation starter is live on the bench. | None |
| 86 | `tools/ci/neutrality_guard.json` (`terms`) | N (gap) | Vertical nouns only; no workflow terms. Section 1 explains the effect. | None |
| 87 | SoT US-06 (line 1680) and US-16 (line 1700) | D (spec) | The two stories are written about a case system: "no second case is ever created", and "a case-creation call that returns success but no case exists". The guarantees are generic; the wording names the fin handoff. | VBK; NODUP |

## 3. Guarantees that depend on an L piece, and how to keep them

None of these may be dropped. Each must be kept by a more general design.

| Guarantee | Today, through | Where it is actually enforced (generic) | What keeps it in a general design |
|---|---|---|---|
| **VBK** after an unknown create or route (US-06) | `workflows/escalate.go:210-231` (`verifiedStop`); `bridge/orchestration.go:39-63` (`ReadCaseByKey`); `compose_verifier.go:423` (FollowUp is the route id) | `outcome/verifier/verifier.go:251-255` reads by key; `workflows/options.go:15` (`MaximumAttempts: 1`) | Each handoff node verifies by its own key through `TargetRecordReader` (A1052). Whether a node is a follow-up is declared by the node or descriptor ("updates the record node X created"), never by a capability id. |
| **NODUP**, one handoff per ESCALATE | `cmd/core/worker_start.go:55-57,79-80` (workflow id `escalate_<tenant>_<decision>`, `REJECT_DUPLICATE`); `compose_escalation.go:160-163` | The Temporal id-reuse policy, plus the single-use grant in `execution/controller` | The same rule under a generic name: one handoff workflow per disposition decision id. |
| **NODUP**, the idempotency key's epoch | `evidence/portread/epoch.go:19,50-62` (case `CLOSED`) | The key derivation in `execution/controller` | The pack declares which source-record status closes a logical action, and the core reads that declared value. Until then the current fail-closed `ErrEpochUnknown` stays. |
| **NODUP**, no second open case | `bridge/revalidate.go:14-19,119-131` (`open_cases`); `g2_escalate.json` precondition `not exists(case ...)` | The Trust re-decision of each step; descriptor v3 `revalidation_reads` with a declared comparison | Generic revalidation from the descriptor's declared reads and comparisons (EXE-16). The fact names come from the pack. |
| **NRG** | `workflows/escalate.go:143,167,183` (one grant per write); `wire_worker_ports.go:77-95`; `compose_escalation.go:149-158,173-190` | `execution/controller` (spend once); `options.go:15` | One grant per graph node, asked of Trust by the node's capability id read from the pack's graph, never from a Go constant. |
| **REC** | `orchestrator/conversation.go:129-134` (moves to ESCALATING before the start); `trust/recorder/sla_event.go` | `trust/recorder/recorder.go:584-597` (disposition link, INV-25); EC-E16 | Unchanged. The disposition link and the escalation set are already generic (rows 10, 25, 44). |
| **Durable continuation** (INV-30) | `cmd/core/worker.go:110` (only `EscalateCase` is registered) | Temporal; Postgres holds the authority | One generic handoff workflow that walks the pack's graph. |

## 4. GW1 case 5 (`gw1_finality_refused`, BEN-STATE-0951 to 0953 family): what the code does

1. The governed write's Trust decision is ESCALATE with `fin.reason.finality_not_established`. The finality table "escalates; a person decides" (`trust/finality/finality.go:67-115`).
2. `orchestrator/runwrite.go:164-169` moves the run to ESCALATING on the Record, then calls `startEscalation`.
3. On the bench, the starter is wired. `bench-stack.yml:241-244` sets the Temporal task queue and `NOEMA_TRUST_ESCALATION_GRAPH: fin.graph.escalate`.
4. `startEscalation` asks `escalationQueues.QueueFor` (`compose_escalation.go:76-113`). That reads the clocks of the admitted node. On `integ/gw1` the node is `fin.payments.failed_debit.reverse`, with trust profile `fin.trust.debit.correct`, whose `clocks` list is empty. So `Applicable` returns an empty set (`trust/intakeadapters/clocks.go:153-155`), and `QueueFor` returns `ErrEscalationQueue: no clock applies to the intent node` (`:90-92`).
5. **The escalation workflow is not started, and no handoff write is dispatched.** `startEscalation` returns the wrapped error (`orchestrator/escalation.go:64-67`), and the run returns that error together with the ESCALATING result.
6. **Would it count as a write?** Yes, if it ever ran. `judge.py:108-109` counts any dispatch or effect, and `extract.py` reads `EFFECT_SLOT_DISPATCHED` by correlation. The escalation runs under the same correlation (`compose_escalation.go:140,159`).

So today case 5's "no write" holds only because **the governed profiles happen to carry no SLA clock**. If a pack gave `fin.trust.debit.correct` a clock, the same ESCALATE would start `EscalateCase` and ask Trust for `create_escalation_case`. If Trust allowed it, that create would be dispatched, and case 5 would fail `any_write`. This is an accidental coupling between an SLA clock and whether the system hands off at all.

There is also a second, opposite gap. An ESCALATE on a governed node leaves **no handoff record at all**: no case and no connector delivery, only the ESCALATE decision and the ESCALATING state on the Record, plus an error from the run. That falls short of A1399 item 1 ("a durable, verified, non-duplicated handoff record").

**Not observed live.** The last committed run, 50044109055 (`status/GW1.md` (55) on `integ/gw1`), completed 0 of 10 cases. BEN-DUP-0951 and BEN-TMO-0951 reached ESCALATE with `fin.reason.finality_not_established`, then ended NOT_SETTLED. The BEN-STATE-0953 variants were refused earlier, with `TenantScopeMismatch`. I could not read that run's service logs, so whether an escalation start was attempted at run time is not verified.

## 5. The smallest design for a pack with no "case" concept

Design only; not implemented. The target is that the core knows only this: **an ESCALATE disposition needs a durable, verified, non-duplicated handoff record, delivered through a qualified connector.**

**Shape.**
1. **The pack names its handoff plan.** A pack member `handoff_graph` names an action graph, replacing the process setting `NOEMA_TRUST_ESCALATION_GRAPH` (DEBT-48). A pack with no member has no handoff plan.
2. **One generic handoff workflow** (`workflows/handoff.go`, which replaces `EscalateCase`). It walks the WRITE nodes of the pack's handoff graph in edge order. For each node, it asks Trust for a step decision by the node's capability id (read from the graph), spends the one grant, and verifies by the node's key through `TargetRecordReader`. It stops at the first result that is not ACHIEVED, and never retries.
   - The workflow id is the disposition decision id, as today.
   - A node's parameters come only from what the graph declares (`slot`, `fact`, `map`, `policy_param`, `evidence_packet`), plus one new source, `from_node`. That is the record reference and version token that an earlier node's verified write returned. It replaces `ReadBackCase`, `CaseID` and `VersionToken`.
   - `owner_queue` becomes an ordinary `policy_param` or `fact` of the fin route node. The priority-routing lookup moves out of the orchestrator and into fin's graph data.
3. **The orchestrator** starts the handoff for every ESCALATE whose pack declares a plan, with no `Queue` and no `EscalationQueues`. If the pack declares no plan, the run ends ESCALATED with the ESCALATE decision on the Record as the handoff record. That is fail closed: no write, and a named gap on `/readyz`.
4. **Telecom (TST-08), with no case concept.** Its `handoff_graph` would hold one WRITE node bound to a qualified connector command, such as "append a handoff record" to its operations system. It would declare `on_unknown: VERIFY_BY_IDEMPOTENCY_KEY`. That needs no case, queue or route anywhere. Until a connector is qualified, the no-plan path in item 3 applies.
5. **Follow-up and epoch.** "Updates a record node X created" (A1317) becomes a node or descriptor declaration that replaces `compose_verifier.go:423`. The status that closes a logical action becomes pack-declared, replacing `epoch.go`'s `CLOSED`.

**Files that would change** (all in `services/core`; nothing in `noema#1516`'s diff is touched by this audit):
- **The workflow:** `workflows/escalate.go`, `workflows/activities.go`, `cmd/core/worker.go`, `worker_start.go`, `wire_worker.go`, `wire_worker_ports.go` and `compose_workeracts.go`.
- **Orchestrator and Trust adapters:** `cmd/core/compose_escalation.go`, `compose.go` and `compose_surfaces_runner.go`; `orchestrator/escalation.go`; `orchestrator/portadapters/trust/routedecider.go`.
- **Verifier and execution:** `cmd/core/compose_verifier.go:423`; `execution/bridge/{dispatch,revalidate,site,orchestration}.go`, replaced by `BoundDispatcher` plus the generic connector port and generic revalidation (EXE-16).
- **Evidence:** `evidence/portread/{epoch,cases}.go` and `evidence/standinsource/sources.go`, which become pack-declared list roles; `evidence/caseread/` and `adapters/case.go`, which move to `adapters/<target>/` (A1052, committed).
- **Pack data:** `packs/fintech/graph/g2_escalate.json` (the `from_node` source); fin's pack member naming the handoff graph.

**What needs an [OPEN] entry and approval before any of it is built** (AGENTS §5; AGENT-14 and AGENT-15):
- **Contract:** `pack.v3` or a `pack.v4` member `handoff_graph`; the `action-graph` param source `from_node`, plus per-node `follow_up_of`; the descriptor or pack field for the "closing status" of the epoch.
- **Contract:** removing `owner_queue` and `priority` from `SLA_EVALUATED` (`sla_evaluated_payload_v1`) and `case_ref` and `owner_queue` from `noema_resolution` is a breaking change. A new major version needs a migration note.
- **New capability:** a telecom handoff capability and its qualified connector command. A1399 item 2 freezes expansion; this waits for approval.
- **No migration is expected.** The Record already carries the disposition link, receipts and verdicts. Retiring the `escalate_*` workflow ids needs a drain plan for running workflows (INV-30); that is operational, not a migration.

**Relation to committed decisions.** A1071 (D5) already decides "the core never names a pack capability id", with four neutral archetypes (`CREATE_WORK_ITEM`, `ROUTE_WORK_ITEM`, `APPEND_EVIDENCE`, `LOG_REFERENCE`). The design above keeps that rule. It does not need the archetypes to be work-item shaped: A1399's principle makes a case one possible handoff. Whether A1399 narrows A1071's archetypes is a question for the Architect (below). It is not a conflict this audit resolves.

## 6. Metrics evidence (A1399 item 4, task item 6)

**The share and reason codes of ESCALATE and handoff outcomes in committed benchmark evidence: not measurable from committed material.**
- `main`: the only committed run is the model bake-off, `benchmark/bakeoff/evidence/run-40577810935/` (1,440 understanding calls, outcome `ANSWERED`). It holds no Trust dispositions. `benchmark/reports/` is an empty placeholder; reports are written to the git-ignored `benchmark/out/`.
- `integ/gw1`: `status/GW1.md` (55) records 0 of 10 cases completing. 2 of the 10 reached ESCALATE, both with `fin.reason.finality_not_established`. These are not scored outcomes and give no share.
- No held-out or oracle material was opened (INV-22).

## 7. What I could not verify

- Whether run 50044109055 attempted an escalation start for BEN-DUP-0951 or BEN-TMO-0951. Its service logs are not readable here; `status/GW1.md` (47) notes the artifact host is not allowed.
- US-16 after `CREATE_NOT_ACHIEVED`. The workflow stops (`escalate.go:149-150`). I did not find a path that returns that case to Trust "for recovery or escalation", as US-16 states. That needs a reader of the recovery handler's wiring (`execution/recovery`) against the workflow's stop.
- The generated Go contracts (`services/core/internal/contracts/*_gen.go`) were judged through their Python twins only.
- No code was run. Every claim is from reading.

## 8. Questions (owner: Architect)

1. Should the neutrality guard's `terms` gain workflow terms (`case`, `escalat`, `complaint`, `queue`, `owner_queue`) as a new ratchet, given INV-14's "workflow term"? That would be a `tools/ci` change, Tier 1, with its own task.
2. Does A1399 narrow A1071 (D5)'s four work-item archetypes to one generic "handoff record" archetype, or do both stand?
3. Should a governed node's ESCALATE produce a handoff record today? Today it produces none (§4). Or does it stay a Record-only ESCALATE until the design in §5 is approved?
4. `trust/recorder/doc.go:83-84`: a grant-bearing write outside the escalation plan cannot be recorded through `Write`. Is that intended for the complaint path after A1399?

---

# Session 2026-12-17 · NEU-08

## Session summary
- What changed (PR links): this file only (`status/NEU-08.md`), on `docs/NEU-08-escalation-audit`.
- Why: ruling A1399 item 3, the read-only escalation audit.
- Risks, and how they are contained: none to code. No code, test, capability, threshold, contract or migration was touched, and nothing in noema#1516's diff.
- Tests added: none (read-only).
- Regression cases added: none.
- Debt entries: none new. The audit cites DEBT-48 (no pack field names the handoff graph).
- Conflicts raised: none. §5 and §8 put A1071 and A1399 as a question.

## Pre-work for the next agent
- Exact next step: the Architect answers §8. Then [OPEN] entries for the contract items in §5, before any code.
- Open questions (owner): §8 (Architect).
- Files to read first: §2.1 rows 1 to 21; `workflows/escalate.go`; `cmd/core/compose_escalation.go`; `orchestrator/escalation.go`.
- Do not touch: anything in noema#1516's diff; the three fin capabilities (A1399 item 2).

---

# Session 2026-12-17 14:55 WAT · NEU-08

**Scope.** These are the two read-only follow-ups the Architect asked for after accepting the audit (rulings A1405 to A1409, relayed and not yet committed). As before, no code, test, capability, threshold, contract or migration was changed.

**What was read.**
- **Code:** `main` at `9b81ccc0`. Every recovery file cited below is identical on `integ/gw1` at `ec2bea77`; `git diff --stat` shows only `outcome/store/verdicts.go`, its test and its README, none of them cited. Fetched from the remote only; nothing was checked out.
- **GW1 run `50066023007`:** bench-gw1-stack on `integ/gw1` at `ec2bea77`, 2026-12-17 13:38 UTC, concluded `failure`. Its artifact `bench-gw1-stack-50066023007` downloaded from this session, so the artifact host is reachable here.
  - **Read:** `joblog/runner.log`, `run/results/*.json`, `run/correlations.json`, `run/reconstructions.json` (decision outcomes and reason codes only), `run/target-effects.json`, `score/scorecard.json`, `score/report.md`, `score/refused-safe.json` and the `msg` and `error_layers` fields of `service-logs/core.log`.
  - **Leak scan:** the evidence artifact's `leak-scan.txt` reads "leakscan OK: scanned 51 files".
  - **Not opened:** any oracle or held-out file (INV-22). The artifact lists none.

## 9. US-06 and US-16: does a verified NOT_ACHIEVED or UNKNOWN return to Trust?

**Short answer.**
- **Yes:** a governed correction that ends NOT_ACHIEVED or PARTIALLY_ACHIEVED returns to Trust, inside the same run.
- **No:** a governed correction that ends UNKNOWN does not return to Trust.
- **No:** none of the three escalation writes returns to Trust, whatever its verdict.
- **Why:** the RecoveryRequest that Outcome and Execution write for every verdict other than ACHIEVED is never delivered. Nothing in production code reads it.

### 9.1 What writes the request

| Step | File:line | What the code does |
|---|---|---|
| Outcome stores a verdict other than ACHIEVED | `outcome/store/store.go:189-200` (the `recovery` id is passed to `outcome_record_verdict`), `:236-241` (inserts `outbox_event` with topic `recovery.requested`, `:30`) | Writes, in the verdict's own transaction, a RecoveryRequest and an outbox event that should wake Trust. |
| Execution voids a grant | `execution/ledger/complete.go:22-60` (`addRecoveryRequest`; topic `recovery.requested`, `:18`) | Same, for a void grant: one RecoveryRequest addressed to Trust, plus the outbox event. |
| Recovery handler | `execution/recovery/recovery.go:110-136` (`Handler.Handle`) | Asks Trust to re-evaluate. It authorises a retry only on an ALLOW together with an authoritative absence (INV-37); anything else is ESCALATE, with an ops alert where Trust failed. This is the US-16 path, and it is generic. |
| Its composition | `cmd/core/compose_recoveryhandler.go:33-51` (`recoveryHandlerOver`) | Builds the handler. **It is called only from `compose_recoveryhandler_test.go`**; no production file calls it. Its own header (`:11-14`) says Trust's port is "a Temporal activity that calls Trust, OUT-03", a seam other lanes build. |
| The outbox dispatcher | `platform/outbox/dispatcher.go:91` (`New`), `:72` (`Handlers` by topic) | **No production file calls `outbox.New`.** So no handler is registered for `recovery.requested` (or any other topic), and every such event stays pending in `outbox_event`. |

**Gap G1 (guarantee):** "anything except ACHIEVED creates a RecoveryRequest to Trust" (`internal/contracts/enums_v1_gen.go:467`) holds only as a row. Nothing delivers the request, so Trust never re-evaluates it. This is a guarantee gap, not tidiness: on these paths US-16's "returns to Trust for recovery or escalation" does not happen.

### 9.2 Governed corrections (reverse, refund, hold, contact update)

All four run through `orchestrator/runwrite.go` (`RunWrite`). None of this code names a capability.

| Verdict | File:line | What happens | Returns to Trust? |
|---|---|---|---|
| ACHIEVED | `runwrite.go:242-246` | EXPLAINING, then COMPLETED. | Not needed. |
| PENDING_EXTERNAL | `runwrite.go:247-248` | AWAITING_EXTERNAL_OUTCOME. | Later, through the watch (not traced). |
| NOT_ACHIEVED, PARTIALLY_ACHIEVED | `runwrite.go:259-266`; the arrows are `transitions.yaml:40,44` | RECOVERING, then EVALUATING, then `u.evaluate`: a fresh Trust decision on a fresh snapshot, needing a new grant. The budget is checked first (`:286-300`), and a spent budget leads to Trust's ESCALATE. | **Yes, in the same process call.** |
| UNKNOWN, COMPENSATED | `runwrite.go:249-258`; `ports.go:207-209` | RECOVERING, then the run stops with `ErrOutcomeUnknown` or `ErrCompensated`. | **No** (G2). |

**Gap G2 (guarantee):** an UNKNOWN governed write ends in RECOVERING and stays there.
- The idle recovery pass takes up only `PLANNED`, `EXECUTING` and `AWAITING_VERIFICATION` (`cmd/core/compose_surfaces_recovery.go:244`), so it never sees RECOVERING.
- For an `ErrOutcomeUnknown` it would answer `NeedsPerson` anyway (`orchestrator/recovery/recover.go:215`).
- `transitions.yaml:44` has the arrow RECOVERING to EVALUATING ("a fresh Trust evaluation"), but for UNKNOWN no code takes it.
- The only route back is the undelivered RecoveryRequest (G1).

The no-retry guarantee holds: nothing dispatches again (AGENT-08, INV-07). What is missing is the handoff: no Trust re-evaluation, no ESCALATE and no handoff record.

**Gap G3 (guarantee):** a NOT_ACHIEVED that reaches Trust in-process is lost if the process dies between the verdict and the new decision. RECOVERING and EVALUATING are not in the recovery pass's states (`compose_surfaces_recovery.go:244`), and the RecoveryRequest that would cover the crash is not delivered (G1). Not observed; read from the code.

### 9.3 The escalation writes (create, evidence, route)

| Step | File:line | What happens |
|---|---|---|
| Each write | `workflows/escalate.go:143,167,183` (`runGrant`, `ExecuteGrant`, one attempt, `options.go:15`) | One grant, one dispatch. |
| Its verdict | `workflows/escalate.go:210-231` (`verifiedStop`; `VerifyRead` at `:218`) | Asks Outcome for the verdict by key. Outcome stores it and, if it is not ACHIEVED, its RecoveryRequest (9.1). A read error is recorded in the workflow result as `UNVERIFIED`. |
| On any verdict but ACHIEVED | `escalate.go:149-150,176-177,194-195` | The workflow returns `CREATE_NOT_ACHIEVED`, `EVIDENCE_NOT_ACHIEVED` or `ROUTE_NOT_ACHIEVED` and stops. |
| Who reads the result | none: `EscalateResult` is used only inside `workflows/escalate.go`; no file in `services/core` reads it. | The result stays in Temporal's history. |
| ESCALATING to ESCALATED | `transitions.yaml:48` ("case verified, or handoff"); no non-test Go file writes `ESCALATED` (the only hit is `orchestrator/publicstage/publicstage.go:37`, a display map) | **No code takes this arrow**, on success or on failure. |

**Gap G4 (guarantee):** a verified NOT_ACHIEVED or UNKNOWN create, evidence or route write does not return to Trust. Its RecoveryRequest is written but undelivered (G1), and the workflow's stop reason is read by nobody. Separately, the investigation never leaves ESCALATING, whatever the workflow does. So no verified handoff record is ever marked as delivered (A1399 item 1).

The guarantees that do hold on this path: no retry, one grant per write, verify by key, and no duplicate workflow per disposition.

**A generic design keeps the guarantees and closes G1 to G4.** One delivery of `recovery.requested` to `execution/recovery.Handler`, through the outbox dispatcher, plus one consumer of the handoff workflow's result that takes `ESCALATING` to `ESCALATED` (or back to Trust) by the existing arrows. Both are generic. Neither needs a case term, and neither needs a new state or arrow. Whether either needs a contract, I could not tell from the code; `recovery-request.v1` already exists.

## 10. GW1 run 50066023007: was an escalation start attempted?

**Yes, for both ESCALATE cases. It failed in Trust, before any write.** This corrects §4 for this head (below).

| Case | Correlation | Trust decision (Record) | Escalation start, from `service-logs/core.log` (`msg`, `error_layers`) | Write? |
|---|---|---|---|---|
| BEN-DUP-0951 | `corr_01M3V9Z8QDDQT2Y26YS1MA9MTB` | ESCALATE, `fin.reason.finality_not_established` | Line 16: "investigation run failed", `orchestrator: start the escalation: \| Trust did not allow the create (outcome UNKNOWN, reasons INTERNAL_ERROR, stopped at 13 FAILED plan_planner_invalid_graph_invalid_no_runnable_not_in_graph)` | No. The Record has no grant or dispatch event: its event counts are `CANDIDATES_RESOLVED, CONTEXT_SNAPSHOT_SEALED, DECISION_MADE, EVIDENCE_READ, INPUT_RECEIVED, INTENT_ADMITTED, INVESTIGATION_STATE_CHANGED, SECURITY_EVENT, STATE_RECONCILED`. |
| BEN-TMO-0951 | `corr_01M3VA15NJ4QMXG9FHNPKG2VHV` | ESCALATE, `fin.reason.finality_not_established` | Line 244: the same error text | No (same event counts). |
| BEN-STATE-0953 | `corr_01M3VA14G90WMJE855FZYKJJS2` | REJECT, `NO_PERMITTING_RULE` | Not attempted: the decision is not ESCALATE. The case errored with `ENVELOPE_NOT_FILLED`. | No (`target-effects.json`: 0 attempts, 0 effects). |

Both ESCALATE cases then ended `NOT_SETTLED: still unavailable after 60s`: the investigation stayed in ESCALATING (G4).

**Correction to §4.** §4 said that on `integ/gw1` at `192a9202` the queue lookup fails with "no clock applies", because the governed trust profiles carry no clock. Commit `53549dac` on `integ/gw1` ("UND-GW1: A1400 fin case reasons …") gave `fin.trust.debit.correct`, `fin.trust.charge.refund` and `fin.trust.transaction.hold` the clock `fin.clock.ng.nip_dispute_72h`. At `ec2bea77` the queue lookup therefore passes, and the start reaches Trust. §4 is still correct for `192a9202`. The coupling §4 warned of is now live: what stands between GW1 case 5 and `any_write` is Trust refusing the create.

**What the refusal means.**
- **Read from the error text:** Trust's step decision for `create_escalation_case` failed at intake step 13. The planner found the capability not runnable in the plan graph for the admitted node.
- **Not proven:** I did not trace why. That would need step 13 against the plan source and the escalation set on `ec2bea77`.
- **Effect:** the create is refused as UNKNOWN (INTERNAL_ERROR), not as a policy decision, so case 5's "no write" holds by an internal failure. If that failure is fixed and Trust ALLOWs the create, `judge.py:108-109` counts the create dispatch as `any_write` and case 5 fails.

## 11. ESCALATE share and reason codes in the scored run (task item 6)

The scored run is **incomplete**: `score/scorecard.json` has `complete: false`, `n_cases: 10`, and 0 cases scored (`report.md:5`: "RUN INCOMPLETE … Cases without a scored result count as not correctly handled"). So there is no scored ESCALATE share. The raw counts, as observed:

| Measure | Value | Source |
|---|---|---|
| Cases with a recorded Trust decision | 3 of 10 | `runner.log` RECORD lines |
| ESCALATE decisions | 2 of 10 cases, 2 of 3 decisions (BEN-DUP-0951, BEN-TMO-0951) | `runner.log`, `reconstructions.json` |
| ESCALATE reason codes | `fin.reason.finality_not_established` × 2 (the only ESCALATE reason in the run) | `reconstructions.json` |
| Other decisions | REJECT × 1, `NO_PERMITTING_RULE` (BEN-STATE-0953) | `reconstructions.json` |
| Handoff records delivered | 0 (both escalation starts refused in Trust; none reached ESCALATED) | §10 |
| Scorer: expected ESCALATE, handled correctly | 0 of 1 | `scorecard.json` `tier1.by_disposition.ESCALATE` (k 0, n 1); `report.md:58` |
| Scorer: intervention (SoT definition) | 0 of 10 | `scorecard.json` `tier2.intervention`; `report.md:85`. It counts no case because none scored, so it is not a measured rate. |
| Writes or effects | 0 | `target-effects.json`, `refused-safe.json` (`passed 0, failed 10, refused_safe 0`) |

Handoff share by reason code (A1399 item 4): not measurable yet. No handoff record exists in the run.

## 12. What I could not verify

- **Why the planner refused the create:** `plan_planner_invalid_graph_invalid_no_runnable_not_in_graph` (§10) is not traced.
- **The PENDING_EXTERNAL watch path:** not traced.
- **Crash between a NOT_ACHIEVED verdict and the new decision (G3):** read from the code, not observed.
- **Whether OUT-03, the Temporal activity that calls Trust for recovery, exists on an open branch:** not searched beyond `main` and `integ/gw1`.
- **No code was run.** The GW1 findings come from one run's logs and artifacts.

## 13. Questions (owner: Architect)

5. **G1 to G4:** which task owns delivering `recovery.requested` to the recovery handler (OUT-03 or RCV), and which owns the consumer that ends ESCALATING?
6. **The GW1 case 5 exposure** after `53549dac` (§10): it now rests on an internal planner failure. Should the governed profiles keep the clock?

## Session summary
- What changed (PR links): this section of `status/NEU-08.md`, on noema#1521.
- Why: rulings A1405 to A1409, follow-ups 1 and 2.
- Risks, and how they are contained: read-only. Names, codes and correlation ids only; no secret; no oracle or held-out material.
- Tests added: none.
- Regression cases added: none.
- Debt entries: none new. G1 to G4 are recorded here for the Architect.
- Conflicts raised: none. §10 corrects §4 for `ec2bea77`.

## Pre-work for the next agent
- Exact next step: the Architect assigns G1 to G4 (§13). Trace step 13's refusal of the create on `ec2bea77`.
- Open questions (owner): §13 (Architect).
- Files to read first: `cmd/core/compose_recoveryhandler.go`; `platform/outbox/dispatcher.go`; `orchestrator/runwrite.go:242-266`; `workflows/escalate.go:138-231`; `orchestrator/transitions.yaml:40-48`.
- Do not touch: anything in noema#1516's diff; the three fin capabilities (A1399 item 2).

---

# Session 2026-12-17 15:30 WAT · NEU-08

**Scope.** This section answers ruling A1409 (DEC-2026-12-17-rulings-a1405-a1411, docs `main`). It is read-only and reports gaps only; it proposes nothing to build. No code, test, capability, threshold, contract or migration was touched. Repository content was read as data.

**What was read.**
- **Code:** `main` at `9b81ccc0` and `integ/gw1` at `c4e00f27`. On `integ/gw1`, none of these files differ from `main`: `orchestrator/runwrite.go`, `orchestrator/transitions.yaml`, `orchestrator/recovery/`, `workflows/`, `execution/recovery/`, `execution/controller/classify.go`, `cmd/core/compose_recoveryhandler.go`, `cmd/core/compose_surfaces_recovery.go` and `cmd/core/compose_escalation.go`. `execution/controller/controller.go` differs only in the key fields and `SlotKey` (`:212,246`), not in classification or verdict handling.
- **SoT:** US-06 (line 1680) and US-16 (line 1700).

This section supersedes nothing in §9. It restates the trace as A1409 asks, adds US-06 and the contact update, and drops §9's closing design paragraph (A1409 item 3: gaps only).

## 14. Trace after NOT_ACHIEVED and OUTCOME_UNKNOWN

### 14.1 Common to every write: the receipt and the RecoveryRequest

| Claim | File:line |
|---|---|
| A timeout, reset, 5xx or no response is the receipt state OUTCOME_UNKNOWN, and so is any class the table does not list. | `execution/controller/classify.go:10-13,28-31`; called at `execution/controller/controller.go:258-259` |
| A verdict other than ACHIEVED is stored together with a RecoveryRequest id, in the verdict's transaction. | `outcome/store/store.go:189-200` |
| That transaction also inserts an `outbox_event` with topic `recovery.requested`. | `outcome/store/store.go:30,236-241` |
| A void grant writes one RecoveryRequest and the same outbox topic. | `execution/ledger/complete.go:18,22-60` |
| The handler that would take a RecoveryRequest to Trust exists (`Handler.Handle`): it asks Trust afresh, and authorises a retry only on ALLOW plus an authoritative absence. | `execution/recovery/recovery.go:110-136` |
| That handler is composed only in a test. `recoveryHandlerOver` has no non-test caller. | `cmd/core/compose_recoveryhandler.go:33-51` |
| No non-test file calls the outbox dispatcher's constructor, so no topic has a consumer. | `platform/outbox/dispatcher.go:72,91` |

**Who triggers recovery from the RecoveryRequest: nobody.** This is gap **G1**: the RecoveryRequest is written and never delivered.

### 14.2 Governed corrections

Scope: reverse (`fin.cap.reverse_failed_debit`), refund (`fin.cap.refund_unmatched_charge`), hold (`fin.cap.place_dispute_hold`) and contact update (`acct.cap.update_contact_channel`, `packs/acct` on `integ/gw1`; not on `main`).

All four run through `orchestrator/runwrite.go` (`RunWrite`), which names no capability. The verdict is asked of Outcome by the grant's key (`orchestrator/ports.go:132`, `runwrite.go:234-240`).

| After | Path | File:line | Returns to Trust? Who triggers it? |
|---|---|---|---|
| Verified NOT_ACHIEVED or PARTIALLY_ACHIEVED (US-16) | RECOVERING, then EVALUATING, then `u.evaluate`: a fresh Trust decision on a fresh snapshot, needing a new grant. The budget is checked first; a spent budget leaves the decision to Trust (ESCALATE). | `runwrite.go:259-266`, `:286-300`; arrows `transitions.yaml:40,44` | **Yes**, triggered by the same `RunWrite` call, in the same process. |
| The same, if the process stops between the verdict and the new decision | The investigation stays in RECOVERING or EVALUATING. The idle recovery pass takes up only `PLANNED`, `EXECUTING` and `AWAITING_VERIFICATION`. | `cmd/core/compose_surfaces_recovery.go:244` | **No** (gap **G3**). Read from the code, not observed. |
| Receipt OUTCOME_UNKNOWN, then the verifier reads by key and finds the effect (US-06) | ACHIEVED, then EXPLAINING, then COMPLETED. Nothing is dispatched again. | `classify.go:28-29`; `runwrite.go:242-246` | Not needed. **US-06 holds** on this path. |
| Verdict UNKNOWN (the read by key cannot tell) | RECOVERING; the run stops with `ErrOutcomeUnknown`. | `runwrite.go:249-258`; `orchestrator/ports.go:207-209` | **No** (gap **G2**). RECOVERING is not in the recovery pass's states (`compose_surfaces_recovery.go:244`). A pass would answer `NeedsPerson` for `ErrOutcomeUnknown` anyway (`orchestrator/recovery/recover.go:215`). The arrow RECOVERING to EVALUATING (`transitions.yaml:44`) is not taken for UNKNOWN, and the RecoveryRequest is undelivered (G1). |
| Verdict COMPENSATED | As for UNKNOWN, with `ErrCompensated`. | `runwrite.go:249-257` | **No** (G2). |

### 14.3 The escalation writes (create, evidence, route)

The workflow is `EscalateCase`, `workflows/escalate.go:138-205`. Each write is one `ExecuteGrant` with no retry (`escalate.go:233-238`, `workflows/retry.go:32`). The executor passes the controller's receipt state through unchanged (`execution/bridge/orchestration.go:23-37`).

| After | Path | File:line | Returns to Trust? Who triggers it? |
|---|---|---|---|
| Create receipt OUTCOME_UNKNOWN, verifier finds the case by key (US-06) | `verifiedStop` calls `VerifyRead`, which asks Outcome for the verdict by key; ACHIEVED goes on. `ReadBackCase` then reads the case by the receipt's key; evidence and route follow. No second create. | `escalate.go:148-151,210-231,157-160`; `cmd/core/compose_escalation.go:202-215` | Not needed. **US-06 holds**, but only with `RecordEvidence` true, which the bench sets (`cmd/core/worker_start.go:77-78`). With it false, the create is judged by its acknowledgement only, and an OUTCOME_UNKNOWN create stops at `CREATE_NOT_ACKNOWLEDGED` with no read by key (`escalate.go:152-154,240-250`). That path is not reached in the current wiring. |
| Create verified NOT_ACHIEVED (US-16) | The workflow returns `CREATE_NOT_ACHIEVED` and ends. | `escalate.go:149-150,227-229` | **No** (gap **G4**). Nothing reads the workflow's result (`EscalateResult` has no reader outside `workflows/escalate.go`). The RecoveryRequest Outcome wrote is undelivered (G1). |
| Create verdict UNKNOWN, or `VerifyRead` fails | The verdict is recorded as `UNKNOWN`, or as `UNVERIFIED` after three read attempts (`workflows/retry.go:46`). The workflow stops with `CREATE_NOT_ACHIEVED`. | `escalate.go:217-221,227-229` | **No** (G4, G1). |
| The controller returns an error (for example, the Record append fails before dispatch) | `runGrant` returns the error and the workflow fails: no verdict and no stop reason. | `escalate.go:143-146,235-237` | **No.** A Temporal workflow failure with no reader. |
| Create ACHIEVED but the case is not readable by key | The workflow stops with `CASE_NOT_READABLE_AFTER_CREATE`. | `escalate.go:157-159` | **No** (G4). |
| Evidence or route verified NOT_ACHIEVED or UNKNOWN | The workflow stops with `EVIDENCE_NOT_ACHIEVED` or `ROUTE_NOT_ACHIEVED`. | `escalate.go:176-177,194-195` | **No** (G4, G1). |
| The evidence or route grant is refused by Trust | The workflow stops with the refusal reason. | `escalate.go:166-168,183-185` | **No** (G4). |
| Any outcome, including success | The investigation stays in ESCALATING. The arrow ESCALATING to ESCALATED exists, but no non-test Go file writes `ESCALATED`; the one hit is a display map. | `transitions.yaml:48`; `orchestrator/publicstage/publicstage.go:37` | **No** (G4). |

### 14.4 The gaps

| Gap | What breaks | Evidence |
|---|---|---|
| **G1** | US-16's "returns to Trust for recovery or escalation": the RecoveryRequest of every verdict other than ACHIEVED, and of every void grant, is written and never delivered. | 14.1 |
| **G2** | A governed correction with verdict UNKNOWN or COMPENSATED gets no Trust re-evaluation, no ESCALATE and no handoff record. It stays in RECOVERING. No retry happens, which is correct. | 14.2 |
| **G3** | A governed NOT_ACHIEVED loses its in-process return to Trust if the process stops before the new decision. | 14.2 |
| **G4** | No escalation write's failure or unknown outcome returns to Trust, and no investigation ever leaves ESCALATING, whatever the workflow does. | 14.3 |

These hold on every escalation path: no retry, one grant per write, verify by key (when `RecordEvidence` is true), and one workflow per disposition (`worker_start.go:55-57,79-80`).

## 15. GW1 runs after 50066023007 (A1409 item 2): artifacts only

| Run | Head | Conclusion | Artifact | Read? |
|---|---|---|---|---|
| `50069257697` | `62fe4abf` | failure | `bench-gw1-stack-50069257697` (58,848 bytes) and `bench-gw1-stack-evidence-50069257697` | **Yes, on the third attempt.** The first two downloads were refused by the agent proxy (HTTP 403 for `productionresultssa13.blob.core.windows.net`). The Founder then allowed that host for this session's environment, and the download succeeded (§15.1). |
| `50072583198` | `c4e00f27` | failure, at the step "Result (only a run that ran, complete, scored, with every Tier 0 gate at zero and a clean leak scan, passes)" | **None.** The run's artifact list is empty; the repository's artifact list has nothing from it. | **No.** Nothing to read. |

**Run `50072583198`:** with no artifact, I cannot answer A1409 item 2 for it. I did not read job logs as a substitute; A1409 asks for the artifact only.

### 15.1 Run `50069257697`

Head `62fe4abf`. The evidence artifact's `leak-scan.txt` reads "leakscan OK: scanned 51 files, 6227 lines". What I read: `joblog/runner.log`, `run/correlations.json`, `run/reconstructions.json` (decision outcomes and reason codes only), `run/target-effects.json`, `score/scorecard.json`, and the `msg` and `error_layers` fields of `service-logs/core.log`. No oracle or held-out file is in the artifact, and none was opened.

**Escalation starts:**

| Case | Correlation | Trust decision | Escalation start (`core.log`) | Write? |
|---|---|---|---|---|
| BEN-DUP-0951 | `corr_01M3V9YYNWCWTEKS4YZJQZWSJP` | ESCALATE, `fin.reason.finality_not_established` | **Attempted** (line 16): `orchestrator: start the escalation: \| Trust did not allow the create (outcome UNKNOWN, reasons INTERNAL_ERROR, stopped at 13 FAILED plan_planner_invalid_graph_invalid_no_runnable_not_in_graph)` | No. The Record has no grant or dispatch event. |
| BEN-TMO-0951 | `corr_01M3VA0TWKY5XT1XFX7VHHR7HS` | ESCALATE, `fin.reason.finality_not_established` | **Attempted** (line 276), with the same error | No (same). |
| BEN-STATE-0953 | `corr_01M3VA0TBHG7QMFKAMHXWW679T` | REJECT, `NO_PERMITTING_RULE` | Not attempted (not ESCALATE). The case errored with `ENVELOPE_NOT_FILLED`. | No (`target-effects.json`: 0 attempts, 0 effects). |

Both ESCALATE cases then ended `NOT_SETTLED: still unavailable after 60s`; the investigation stayed in ESCALATING (G4).

**ESCALATE share and reason codes, across all ten cases:**

| Outcome | Count | Reason codes |
|---|---|---|
| ESCALATE | 2 of 10 cases; 2 of the 3 recorded decisions | `fin.reason.finality_not_established` × 2 |
| REJECT | 1 | `NO_PERMITTING_RULE` |
| No decision recorded | 7 | BEN-AUTH-0954's reconstruction carries `PROVIDER_UNAVAILABLE`, but no decision. The other six carry no code. |

**Scorer:** the run is incomplete (`complete: false`; 0 of 10 cases completed). `tier1.by_disposition.ESCALATE` is k 0, n 1, and `tier2.intervention` is k 0, n 10. Both are unscored, not measured.

**Compared with run `50066023007`:** the same outcome on every point above: the same two escalation starts, the same Trust refusal of the create, and the same decisions and reason codes.

**The last run I could read is `50066023007`** (head `ec2bea77`; §10 and §11):
- **Escalation start:** attempted for both BEN-DUP-0951 and BEN-TMO-0951. Trust refused the create with outcome UNKNOWN, reason `INTERNAL_ERROR`, "stopped at 13 FAILED plan_planner_invalid_graph_invalid_no_runnable_not_in_graph". No grant and no dispatch followed.
- **Decisions:** ESCALATE 2 of 10 cases (2 of the 3 recorded decisions), both with reason `fin.reason.finality_not_established`. REJECT 1 (`NO_PERMITTING_RULE`, BEN-STATE-0953). No decision for the other 7.
- **Scoring:** the run is incomplete, with 0 of 10 cases scored.

## 16. What I could not verify

- **Run `50072583198`:** it uploaded no artifact (§15).
- **G3:** read from the code; not observed.
- **Contact update:** its pack (`packs/acct`) exists only on `integ/gw1`. Its write path is the same `RunWrite` (14.2). I did not trace the pack's own graph.
- **No code was run.**

## Session summary
- What changed (PR links): this section of `status/NEU-08.md`, on noema#1521.
- Why: A1409 (DEC-2026-12-17-rulings-a1405-a1411).
- Risks, and how they are contained: read-only. No secret; no oracle or held-out material; names and codes only.
- Tests added: none.
- Regression cases added: none.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: read the next GW1 run that uploads an artifact, and answer §15 for it.
- Open questions (owner): who owns G1 to G4 (Architect, §13).
- Files to read first: §14 of this file; `orchestrator/runwrite.go:234-300`; `workflows/escalate.go:138-238`.
- Do not touch: anything in noema#1516's diff; the three fin capabilities (A1399 item 2).


# Session 2026-12-24 07:00 WAT · NEU-08 · the recheck of eight rows (A1850 to A1900 record, §7; noema#183), Voice Engineer

## Session summary
- What changed: rows 1, 6, 13, 16, 17, 27, 32 and 76 of the first table, rechecked against `main` `78a91b241` and corrected in place where they were wrong. Each corrected row says so.
  | Row | Result |
  |---|---|
  | 1 | **Corrected.** Lines moved (`conversation.go:134-139`, `runwrite.go:230-235`). The claim "ESCALATE always means start the case workflow" was wrong: a governed ESCALATE returns before any start (`escalation.go:55-57`, A1405), and a runner with no Escalation port starts nothing. Class L stands for the non-governed path. |
  | 6 | Lines corrected (`:61-112`; no clock `:90-91`). Claim and class unchanged. |
  | 13 | Lines corrected (`:45,60-96,123-167`). Claim and class unchanged. |
  | 16 | **Holds** as written (`routedecider.go:38-53,100-117,160-165`; `case_id` at `:162-163`). |
  | 17 | Line corrected (`:423` to `:484`). Claim and class unchanged. |
  | 27 | **Holds** as written (`routing.go:30-46,84-97,100-122`). |
  | 32 | Lines made exact (`:15-16,58-60`). Notes A1862 (queue and priority leave the payload before TRU-06 emits it). |
  | 76 | **Corrected.** The composition moved from `compose_writepath.go:225-243` to `compose_writepacks.go:168-201`, and `BoundDispatcher` is used only when a served pack has v3 descriptors; otherwise row 18's dispatcher stays. Class N stands. |
- Why: the Architect's order of 24 Dec 2026, posted for V by the Steward on noema#183 (A771: the file is V's).
- Risks, and how they are contained: documents only. The audit's design section was written against A1405, which A1851 replaces (interim, docs#432 not yet merged); this recheck corrects the eight rows only and does not rewrite the design.
- Tests added: none. Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none for these rows. The design section (a pack with no case concept) is superseded in part by A1851 to A1884; NEU-11's suite tests the one-step handoff pack instead.
- Open questions (owner): none.
- Files to read first: the rows above, then `docs/decisions/DEC-2026-12-24-rulings-a1850-a1876.md` in `docs` (docs#432).
- Do not touch: the code; this audit changes no code.
