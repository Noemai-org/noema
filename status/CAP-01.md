# Status · CAP-01 (Core Engineer 1) · per-capability limits, timeouts and circuit breakers

Updated 2026-11-05. Plan task CAP-01: owner C1+AG; REQ-CAP-003; Needs EXE-01 (merged); done when "An open breaker yields UNAVAILABLE evidence, never a guess".

## State: slice 1 in review (draft until CI is green at the final head and Codex is READY). CAP-01 is not Done.

## Session 2026-11-05 · CAP-01
### Session summary
- What changed (PR links): the CAP-01 pull request on `feat/CAP-01-breaker`: package `execution/breaker` (`ParamsOf`, `Breaker`, `Permit`, `RateLimiter`), README, tests.
- Why: REQ-CAP-003; contain cascading failure (ASI08); an open circuit means no dispatch.
- Risks, and how they are contained: a circuit that opens wrongly stops a capability; one that never opens lets a failing target be hammered. The numbers the descriptor does not carry (`MinSamples`, `Cooldown`) are required inputs with no default, so no threshold is invented here. The error rate is kept exact (a decimal string, `big.Rat`): no float in `execution/`.
- Tests added (REQ-CAP-003): 11 tests, one `rapid` property (plus, after Codex: durations that would overflow are refused, the limiter forgets quiet principals, state-change notifications are delivered in order and one at a time, each caller waits for its own, a failed record of a permissive change reopens the circuit): descriptor parsing and 10 kinds of bad value; the policy is required; opens exactly at the rate and not below, and not before the minimum samples; an open circuit allows nothing until the cooldown; one probe, then closed or reopened with the right transitions; outcomes outside the window do not count; a permit settles once; concurrent use under `-race`; the hourly per-principal rate. Seen failing first (the package did not exist).
- Mutations run and reverted (all caught): opens only above the rate; minimum samples ignored; cooldown ignored; window never prunes; a permit settles more than once; rate window never expires; rate off by one; no probe flag after the cooldown; a good probe reopens. (Two of my first mutation runs did not compile or did not match and counted as no result; redone.)
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

### Pre-work for the next agent
- Exact next step: slice 2, wire a `Breaker` per tenant and capability into the Execution Controller before E8 (an open circuit gives UNAVAILABLE evidence and an ESCALATE input to Trust), record `CIRCUIT_STATE_CHANGED` in `onChange`, and EC-E08.
- Open questions (owner): the values of `MinSamples` and `Cooldown` (Architect; REC proposal: 4 and the descriptor's window, but that is a policy number); where the policy lives (`platform/config` is empty).
- Files to read first: `services/core/execution/breaker/README.md`.
- Do not touch: noema#94, noema#90 (held, DEBT-01).

- Known gap, stated: the `b.gen == tk.gen` guard in the fail-closed undo is defence in depth that no test can reach, because nothing can change the state while a HALF_OPEN or CLOSED notification is pending (the mutation that removes it survives).

## Session 2026-11-06 · CAP-01 slice 2a (limits as pack data)
### Session summary
- What changed (PR links): the CAP-01 slice 2a pull request on `feat/CAP-01-limits` (STACKED on noema#182): new contract `execution-limits.v1.json`, the pack data `packs/fintech/limits/execution_limits.json`, and package `execution/limits` (`Load`).
- Why: Architect ruling A3 (docs#117): `MinSamples` 20, `Cooldown` 30 s on the injected clock, one half-open probe; dispatch budget 2 per `tenant_id`+`correlation_id`+`capability`+`target_ref`. The values are pack data (AGENT-16), so the pack needed a place for them.
- Risks, and how they are contained: the location is my choice (A3 says "pack data" and names no schema). I added a new contract file rather than editing `pack.v1` or `capability-descriptor.v1`, both closed with `additionalProperties: false`, so no existing contract changes meaning and no pack changes. Both Founders approve the new file (AGENT-15). If they prefer the values inside `pack.v1`, that is a v2 bump.
- Tests added (REQ-CAP-003, REQ-RCV-003): the pack file carries the A3 values; the values come from the document and not from code; 17 refusal cases; the loaded policy builds a breaker. Mutations run and reverted (both caught): the key-order check removed; the one-probe check removed.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

### Pre-work for the next agent
- Exact next step: slice 2b, build one `Breaker` per tenant and capability in the Execution Controller before E8 from `limits.Load` and each descriptor's `ParamsOf`; an open circuit gives UNAVAILABLE evidence; record CIRCUIT_STATE_CHANGED through the `Notify` hook.
- Open questions (owner): the DISPATCH_ATTEMPTED budget counter is RCV-02 (a separate pull request that reads `Limits.DispatchBudget`).
- Files to read first: `services/core/execution/limits/README.md`, `services/core/execution/breaker/README.md`.
- Do not touch: noema#94, noema#90 (held, DEBT-01).


# Session 2026-12-18 17:39 WAT · CAP-01 · audit (A1477 rule 1), Voice Engineer

Done when: "An open breaker yields UNAVAILABLE evidence, never a guess" (REQ-CAP-003; acceptance "With the circuit open, dispatches SHALL be 0"; EC-E08). Read against `origin/main` `ae9161e2a` and `integ/gw1` `2ce21b3b8`. Merged: #182 (`execution/breaker`), #195 (`execution-limits.v1.json`, the pack's limits file, `execution/limits`), #239 (probe-storm property).

## Audit
| item | what origin/main satisfies (evidence) | what is missing |
|---|---|---|
| Breaker parameters read from descriptor `limits` (error_rate, window_s, timeout_ms, rate) | `breaker.ParamsOf` `services/core/execution/breaker/breaker.go:30`; tests `breaker_test.go` (10 bad-value kinds, exact decimal, no float) — #182 | `ParamsOf` takes `contracts.CapabilityDescriptorV2Limits`; the fin pack is `schema_version 3.0` (descriptor v3, `CapabilityDescriptorV3Limits`). A v3→params read is needed (no conversion exists). |
| Policy numbers the descriptor lacks (MinSamples, Cooldown, probes) as pack data, no code default | `limits.Load` `execution/limits/limits.go:64`; `packs/fintech/limits/execution_limits.json` (20 / 30 s / 1), pinned in `packs/fintech/manifest.v3.json:59`; `limits_test.go` 17 refusals — #195 | Nothing loads it in production: `execution/limits` has **no non-test importer** (`git grep` for `execution/limits"` hits only its own test). Not per tenant (one file per pack). |
| Breaker state machine (CLOSED/OPEN/HALF_OPEN, one probe, cooldown on injected clock) | `breaker.go:111 New`, `:152 Allow` returns `*OpenError` while open; `probe_storm_test.go` (rapid) — #182, #239 | — (library complete) |
| **Open breaker ⇒ UNAVAILABLE evidence (done_when)** | `layer.ReadCircuitOpen` → `UNAVAILABLE` in `evidence/layer/status.go:18,55`; tests `status_test.go:49`, `builder_test.go:175` | **Nothing produces `ReadCircuitOpen`.** `layer.ClassifyError` (`evidence/layer/classify.go:15-45`) has no circuit case; a `*breaker.OpenError` reaching it would classify as MALFORMED → UNKNOWN, not UNAVAILABLE. No read path (portread, entityread, candidates) consults a breaker. Evidence may not import `execution` (`evidence/doc.go`), so the breaker cannot be called from evidence directly. **Done_when not observed.** |
| Open circuit ⇒ dispatches = 0 (acceptance; EC-E08) | Controller E6 comment says "kill switch off and circuit closed" (`execution/controller/controller.go:147`; port doc `ports.go:44`) | `ledger.WritesEnabled` (`execution/ledger/ledger.go:170`) reads **only** `tenant.kill_switch`. No breaker per tenant+capability anywhere in the dispatch path; `WritesEnabled(ctx, tenantID)` has no capability argument. No test with an open circuit asserting 0 dispatches. |
| Decision returns UNKNOWN or ESCALATE (handoff) with circuit open | Indirect: UNAVAILABLE evidence already drives Trust's evidence gate to UNKNOWN/ESCALATE (existing Trust behaviour) | No end-to-end test: open circuit → UNAVAILABLE item → Trust UNKNOWN/ESCALATE, no grant, no DISPATCH_ATTEMPTED. |
| `CIRCUIT_STATE_CHANGED` recorded | Event type in `record-event.v1..v5` enum, `record/chain/types.go:61`, `contracts/record-event-versions.json:103` (schema_version 3.0, **no payload schema named**) ; breaker has a `Notify` hook (`breaker.go:83`) | No caller records it. Payload shape for the event is not defined in `/contracts` (no `payload` entry) — check before writing one; adding a payload schema is AGENT-15 (contract change), possibly a stop. |
| `timeout_ms` from the descriptor | Writes: `compose_plansource_build.go:53` reads `d.Limits.TimeoutMs` (refuses ≤0), `controller.go:251` `context.WithTimeout(step.TimeoutMS)`; tests `compose_plansource_facts_test.go:59-78` | Reads use the env setting `NOEMA_READ_TIMEOUT_MS`, not the descriptor's `timeout_ms` (e.g. `compose_evidence_adapter.go:67`). Whether read timeouts must come from the read capability's descriptor is a reading question (see Ambiguities). No test found asserting the dispatch deadline equals the descriptor value (only that the fact is carried). |
| Per-principal rate from descriptor | Trust T11 rate gate (REQ-TRU-012, TRU-11): `trust/intake/steps_t10_t12.go:492`, `orchestrator/portadapters/trust/rates.go:40`; `registry.RatePerPrincipalPerHour` `execution/registry/registry.go:165` | Owned by TRU-11, not CAP-01; `breaker.RateLimiter` is unused (duplicate of the Trust gate). Do not build a second rate gate. |
| Values per pack **and tenant** | Per pack (descriptor + limits file) | Per-tenant keying of breakers absent (state must be keyed tenant+capability so one tenant's failures never open another's circuit). |


**Verdict: not done.** The library and the pack data are merged; nothing wires them. `execution/limits` has no non-test importer on main or `integ/gw1`; `evidence/layer/classify.go` has no circuit case, so nothing produces `ReadCircuitOpen`; `ledger.WritesEnabled` reads the kill switch only.

## Overlap with #1516
`execution/controller/{controller,ports}.go`, `execution/bridge/*` (gw1 adds `connector_dispatch.go`, a second dispatch path the gate must cover), `evidence/portread/reader.go` and `cmd/core/*` overlap. `execution/breaker`, `execution/limits` and `evidence/layer` do not. This branch stacks on `integ/gw1`; new behaviour goes in new files and the `cmd/core` wiring is one small final commit.

## Build plan (no value is changed: the A3 numbers and the descriptor limits are pack data, AGENT-16)
1. `execution/breaker/v3.go`: `ParamsOfV3` for descriptor v3 limits, the same refusals as `ParamsOf`.
2. `execution/breaker/set.go`: one breaker per (tenant, capability), built from the descriptor and the limits file; an unknown capability is refused (no default); state changes go to a recorder before they take effect (fail closed).
3. The dispatch gate at E6 (before revalidation and spend), covering both dispatch paths: an open circuit voids the grant, so 0 dispatches, no GRANT_SPENT and no DISPATCH_ATTEMPTED.
4. The read side: a typed circuit marker classified as `ReadCircuitOpen` (UNAVAILABLE), and a read decorator over an interface the evidence side defines (evidence never imports execution).
5. An end-to-end EC-E08 test with faults from mock-case FaultPlans (AGENT-12).
6. `cmd/core` wiring last.

## Stops (A1477 rule 8): decisions needed before the parts they touch
1. **Read breaker scope** (Architect): the descriptor limits are per capability; reads go through evidence sources. Safer reading proposed: one breaker per (tenant, read capability). Parts 4 and 5 wait for it.
2. **Read timeouts** (Architect): reads use `NOEMA_READ_TIMEOUT_MS`, not the descriptor's `timeout_ms`. Changing a runtime bound is AGENT-16-adjacent: not changed here.
3. **`CIRCUIT_STATE_CHANGED` payload** (Architect, CON): the event type is in the enum but `contracts/record-event-versions.json` names no payload schema. Writing one is a contract change (AGENT-15). Part 2's recorder waits for it; until then a state change that cannot be recorded keeps the breaker closed to new traffic (fail closed).
4. **In-memory breaker state** (Architect): a restart closes every circuit. The breaker is protection, not a fact (Postgres stays the only authoritative store); stated here, to be confirmed.

## Session summary
- What changed (PR links): this section.
- Why: A1477 rule 1.
- Risks, and how they are contained: none yet; no code.
- Tests added: none yet. Regression cases added: none. Debt entries: none. Conflicts raised: none; four decisions above.

## Pre-work for the next agent
- Exact next step: part 1, red first (`execution/breaker/v3_test.go`: every non-prohibited descriptor of the pack parses; the bad-value cases refuse).
- Open questions (owner): stops 1 to 4 (Architect).
- Files to read first: `execution/breaker/breaker.go:30`, `execution/limits/limits.go:64`, `evidence/layer/classify.go`, `execution/controller/controller.go:147`.
- Do not touch: `packs/fintech/limits/execution_limits.json` values; descriptor limits.

# Session 2026-12-18 17:50 WAT · CAP-01 · parts 1 to 3 (Voice Engineer)

## What is built (red first, each red its own commit)
| part | red | green | tests |
|---|---|---|---|
| 1 `ParamsOfV3` (`execution/breaker/v3.go`) | `8be5b5153` | `859fde1c0` | `v3_test.go`: the v2 refusals in v3; a decoded v3 object reads like v2 |
| 2 `Set`, one circuit per tenant and capability (`execution/breaker/set.go`) | `85d2e1fa2` | `646cc39cd` | `set_test.go`: tenant and capability isolation; no circuit for an unknown capability or no tenant (`ErrNoCircuit`, never a default); every input required; an unrecordable OPEN to HALF_OPEN keeps it OPEN; the descriptor timeout |
| 3 the E6 gate (`execution/controller/circuit.go`, 6 lines in `controller.go`) and `Permit.Release` (`execution/breaker/release.go`) | `3572517fa` | the next commit | `circuit_test.go`: an open circuit voids at E6 with WRITES_DISABLED, no revalidation, no GRANT_SPENT, no DISPATCH_ATTEMPTED, no dispatch, one RecoveryRequest; no circuit also voids; settlement by `Classify` (unknown is a failure, failed-terminal is given back, a response is healthy); a void after E6 gives the call back; over the real `Set`, two dropped requests open the circuit and the third grant dispatches nothing. `release_test.go` |

The gate sits in the controller, so both dispatchers (the case dispatcher and #1516's `ConnectorDispatcher`) are covered. `Circuits` nil means no gate: the `cmd/core` wiring sets it (part 6).

## Adversarial QA so far
| mutant | result |
|---|---|
| v3: timeout from the window; the rate defaulted; the error rate defaulted | caught (3 of 3) |
| Set: one circuit shared by tenants; a default circuit for an unknown capability; no tenant allowed; changes unrecorded; no recorder accepted | caught (5 of 5) |
| gate: an open circuit ignored; never settled; never released; an unknown outcome counted healthy; Release a no-op | caught (5 of 5) |

A static guard refused my first settlement (it named the transport classes; only `classify.go` may decide what silence means); the settlement now reads `Classify`.

## Still stopped (decisions in the 17:39 section)
Part 4 (the read side) waits for the read-breaker scope; part 6 (the `cmd/core` wiring) needs the `CIRCUIT_STATE_CHANGED` payload, because the Set requires a recorder and nothing may record an event with no named payload (AGENT-15). Part 5 (EC-E08 end to end) follows 4 and 6.

# Session 2026-12-19 10:25 WAT · CAP-01 · parts 4 and 5a after rulings A1548 (Voice Engineer)

## Rulings applied (A1548)
- **Read breaker scope:** one circuit per (tenant, read capability), the same shape as the write side.
- **Read timeout:** `NOEMA_READ_TIMEOUT_MS` is unchanged (AGENT-16), and the circuit counts timeouts.
- **State:**
  - The breaker's state is held in memory; Postgres stays the only authority (INV-30).
  - **After a restart, every circuit starts as the write side's does today: CLOSED, with an empty window.**
  - Every change the circuit made before the restart is on the Record, once part 5b is wired.
- **Contract:** the CIRCUIT_STATE_CHANGED payload is noema#1568 (record-event 4.8). It is merged into this branch with no rebase, so this PR waits for #1568.

## What is built (red first, each red its own commit)
| part | red | green | tests |
|---|---|---|---|
| 4: the read circuit (`evidence/layer/circuit.go`, `classify.go` `HealthOf`, `evidence/portread/circuit.go`, the reader's three reads) | `91f245eb1` ([tests (2)](https://github.com/Noemai-org/noema/actions/runs/50468536303/job/155724724916): the six new tests fail) | `86742fdad` | `layer/circuit_test.go`, `portread/circuit_test.go` |
| 5a: each change reports its 4.8 reason and window (`execution/breaker/change.go`, `move` in `breaker.go`) | `33f3de7df` | the next commit | `breaker/change_test.go` |

**Part 4, in short:**
- Each of the reader's three reads asks the circuit of its source's `ReadCapability` for the session's tenant.
- A refusal makes no call. That covers an open circuit, a probe in flight, and no circuit at all (fail closed). The result is `layer.ErrCircuitOpen`, which is CIRCUIT_OPEN: UNAVAILABLE evidence with no bytes.
- `layer.HealthOf`, next to `ClassifyError`, settles each read that was made:

  | The read | Counts as |
  |---|---|
  | an answer | healthy |
  | an answer that says unavailable | a failure |
  | a timeout, a 5xx, a 429, an unreadable answer, an unforeseen error | a failure |
  | not found, a refused credential | healthy |
  | our own invalid request, or a read never made | not counted |

- The evidence side defines its own port, so it never imports execution.

## Adversarial QA
| mutant | result |
|---|---|
| part 4: a refused read classed MALFORMED; a timeout counted healthy; an unavailable answer healthy; an invalid request counted; refusals ignored (fail open); another tenant's circuit asked; the second read never settled; a source with no read capability accepted | caught (8 of 8) |
| part 4: settling twice allowed | equivalent (no path settles twice) |
| part 5a: the counts swapped; the wrong undo reason; the wrong probe count; the Set ignores its reporter | caught (4 of 4) |

## Not done
- **Part 5b, the `cmd/core` wiring.** It builds two Sets from the pack's descriptors and the limits file: the write circuits for the controller, and the read circuits for `portread` with each source's read capability. Their recorder appends CIRCUIT_STATE_CHANGED at minor 4.8 (`contracts.EventMinor`) with the Change as its payload.
- **Part 6, EC-E08 end to end.** Mock-case FaultPlans open a circuit; the evidence is UNAVAILABLE; Trust decides UNKNOWN or ESCALATE; there are no dispatches.
- The case-list reads (`ReadCases`) and the version read are not gated yet.

## Pre-work for the next agent
- **Exact next step:** part 5b red. A `cmd/core` test that composes the circuits and checks that one opened circuit appends one CIRCUIT_STATE_CHANGED whose payload validates as `CircuitStateChangedPayload`.
- **Do not touch:** the limits file's values, the descriptors' limits, and `NOEMA_READ_TIMEOUT_MS`.

# Session 2026-12-19 12:00 WAT · CAP-01 · parts 5b and 6 after rulings A1578 to A1580 (Voice Engineer)

## Session summary
- What changed (PR links): [noema#1548](https://github.com/Noemai-org/noema/pull/1548). The current `integ/gw1` is merged in (A1579, no rebase), and so is the [noema#1568](https://github.com/Noemai-org/noema/pull/1568) branch. Then parts 5b and 6 are built, each red first:

  | part | red | green |
  |---|---|---|
  | 5b: the service wiring and the recorder | `fa74cbb91` ([tests (2)](https://github.com/Noemai-org/noema/actions/runs/50482296213/job/155767430033): the six new tests fail) | `eb74aa00a` |
  | 6: EC-E08 end to end | `564183aa4` | `eb74aa00a` (one green for both) |

  After the green, the record writer guard `TestEveryWriterPutsTheVersionOfTheTable` refused a SchemaVersion read at run time ([tests (1)](https://github.com/Noemai-org/noema/actions/runs/50484701305/job/155774181670)). `b89a794b5` makes the minor a constant, which the guard holds to the table. No behaviour changed. At the final head `b89a794b5` every check is green except `pr-base-guard`, which is red while the PR is stacked.

- Why: A1580 (build 5b and 6 now, stacked on #1568's branch; faults from mock-case FaultPlans only). A1578 accepts the payload without `tenant_id`.
- What is built:
  - `cmd/core/compose_circuits.go`:
    - `circuitLimitsOf` reads the served packs' descriptor limits (`ParamsOfV3`) and the one breaker policy of their execution-limits files (`limits.Load`).
    - No pack, no descriptor at v3, or no execution-limits file: no circuit, as before.
    - Two different policies are refused; neither is chosen (AGENT-16).
    - `circuitRecorder` appends CIRCUIT_STATE_CHANGED at the 4.8 minor, a constant the writer guard holds to the contract's table. It writes in the tenant's own transaction over the tenant's own login and commits.
    - Each change has its own correlation ID, which is also its `object_ref`. The Record's append guard refuses an `object_ref` derived from a payload value, so it is minted, as a key announcement's is.
  - The write side (`execution_side.go`, `compose_writepath.go`):
    - One Set gates every tenant's Controller at E6.
    - Its changes are written as core-execution, bounded by `NOEMA_EXECUTION_EXECUTE_TIMEOUT_MS`.
    - The production worker uses these Controllers (`compose_workeracts.go`). `buildEscalatePorts` builds its own Controller but has no production caller, so it is left as it is.
  - The read side (`compose_evidence_settings.go`, `compose_evidence_adapter.go`, `compose.go`, `standinsource`):
    - The pack says which read capability reads a source: `evidence_sources[].read_capability` (A1949; the schema member is in noema#1746). The three roles' sources name one each, all or none. Until 24 Dec 2026 three settings named them; they are deleted.
    - With none, the reads consult no circuit. A timeout or an outage is still UNAVAILABLE or UNKNOWN evidence.
    - A named capability that has no limits is a gap naming the pack's member, never a default circuit.
    - Changes are written as core-evidence over the tenant's evidence login, bounded by `NOEMA_EVIDENCE_RECORD_TIMEOUT_MS`.
  - Part 6 (`cmd/core/cap01_ec_e08_test.go`), real throughout: the database, the case target's own binary, `buildExecutionSide`, the circuits from the real pack, and `casesource`. A stand-in plays Trust.
    - The target's FaultPlan answers every create_case 503 before it commits.
    - Each of the pack's MinSamples grants is dispatched once and is OUTCOME_UNKNOWN.
    - The Record then holds exactly one CIRCUIT_STATE_CHANGED: core-execution, 4.8, CLOSED to OPEN, ERROR_RATE_REACHED, with the window's counts.
    - The next grant is voided at E6 with WRITES_DISABLED, with its GRANT_VOIDED after the circuit's event. It gets one RecoveryRequest row; its delivery is not claimed (A1433). It has no GRANT_SPENT and no DISPATCH_ATTEMPTED.
    - The target received exactly MinSamples revalidation reads and faulted creates. Nothing reached it for the refused grant, nothing was committed, and it holds no case.
- Risks, and how they are contained:
  - The state is in memory: after a restart every circuit starts CLOSED with an empty window. The Record holds every change made before the restart (A1548, INV-30).
  - The recorder runs in its own transaction, outside the Controller's. No Controller transaction is open at E6 or at the settlement.
- Tests added (REQ, INV, US or EC IDs): `cmd/core/cap01_circuits_test.go` (six tests, REQ-CAP-003, INV-11, INV-30, AGENT-16); `cmd/core/cap01_ec_e08_test.go` (EC-E08, TM-18, INV-03, INV-07, AGENT-08, AGENT-12).
- Regression cases added: none (no defect found).
- Debt entries: none.
- Conflicts raised: none.

## Adversarial QA (parts 5b and 6)
| mutant | result |
|---|---|
| a default policy instead of the file's; two different policies accepted; one writer identity for both sides; no minor; from and to swapped; no gate on the Controllers; an unknown read capability accepted; some but not all read settings accepted; the roles' read capabilities crossed; a refusal turned into a permit; the record never committed | caught (11 of 11) |

## Not done
- The case-list reads (`ReadCases`) and the version read are not gated: they wait until after GW1 (A1580).
- The held-node read (`entityread`, the GW1 connector path) is not gated. It is not `portread`; I name it for the Architect.
- The shipped pack names no read capability yet, so its reads consult no circuit. The value is proposed in noema#1780 for a Founder.
- A1581: this test, like RCV-04's, gives Execution the target's runtime token. I made no change.

## Pre-work for the next agent
- Exact next step: when #1516 and #1568 have merged, retarget this PR and re-run CI. Then SR reads it (Tier 1).
- Open questions (owner):
  - Architect: should the held-node read be gated before or after GW1?
- Files to read first: `cmd/core/compose_circuits.go`, `cmd/core/cap01_ec_e08_test.go`.
- Do not touch: the limits file's values, the descriptors' limits, `NOEMA_READ_TIMEOUT_MS`.

# Session 2026-12-24 16:40 WAT · CAP-01 (the read side end to end, the start-up line, the review conditions of noema#1548)

## Session summary
- What changed: `evidence/layer/builder.go` (an item that is no fact, with no event time, is effective at its read), `cmd/core/compose_circuits_report.go` and its two calls (a start-up warning), the README of `execution/breaker`.
- Why: the "done when" asks that an open breaker gives UNAVAILABLE evidence and never a guess. Run end to end, it gave an error.
- **Bug found.** A read that failed, was refused by an open circuit or timed out has no event time. The item was stored with the zero time, the Reconciler and Trust's own reader both refuse a zero time, so the whole evaluation stopped with an error: no UNAVAILABLE snapshot was sealed. The unit tests of each part passed, because each used an item with a time. The same fault is on `main`.
- Risks, and how they are contained: a KNOWN item with no event time is not given one and is still refused. The read's own time is given only to items whose status keeps them out of every rule.
- Tests added (REQ-CAP-003, REQ-CTX-002, INV-19, EC-E08): `TestCAP01AnOpenReadCircuitGivesUnavailableEvidenceAndNoGuessedState` (real PostgreSQL, the composed read adapters, the pack's own limits, a source that drops the connection), `TestAnItemThatIsNoFactCarriesTheTimeOfTheReadWhenNoEventTimeIsKnown`, `TestCAP01TheWritePathSaysAtStartUpThatNoCircuitGuardsItsWritesAndWhy`, `TestCAP01EachReasonForNoCircuitIsNamed`.
- Regression cases added: the first two tests. Debt entries: none. Conflicts raised: none.

## Audit
| done_when item | Evidence | Missing |
|---|---|---|
| An open breaker gives UNAVAILABLE evidence, never a guess: reads | `TestCAP01AnOpenReadCircuitGives...`: after the policy's own minimum the circuits open, the source is not dialled again, the three items are UNAVAILABLE with the class CIRCUIT_OPEN, and the snapshot is INSUFFICIENT_EVIDENCE | the case reads, the read of a target's version and the reads of held nodes have no circuit |
| The same: writes | `cap01_ec_e08_test.go`: the grant is voided and nothing is dispatched | the benchmark case |
| Limits from descriptor data | `circuitLimitsOf` reads the served packs; none is chosen in code | nothing |
| `CIRCUIT_STATE_CHANGED` | written once for each change by the side that guards (the read test counts three OPEN events of `core-evidence`) | nothing |

## Review conditions of noema#1548
1. A void reason of its own for an open circuit: on the stacked branch `feat/CAP-01-void-reason`, because `CIRCUIT_OPEN` needs record-event minor 4.14 (noema#1745).
2. A visible start-up line: done.
3. The state is per process, starts CLOSED and is lost at a restart: written in `execution/breaker/README.md`. The operator's runbook is in the `docs` repository (`docs/runbooks/`): its text is still to be written there.
4. Order: after noema#1570 (merged) and noema#1568.

## QA
- Red: `142938e96`: `cap01_read_unavailable_test.go:133: read: readseal: classify: no effective time: reconciler: the evidence items cannot be classified`; `no_event_time_test.go:40`; `compose_circuits_report_test.go:34` and `:70`.
- Hand mutants, 6 of 6 killed: the read time not given; a KNOWN item given a time (both by the layer test); the write side says nothing; one of two packs without limits not seen; the line always speaks; an empty pack set quiet (by the two start-up tests).
- `main` (6b290025f) merged in. One conflict, `evidence/layer/classify.go`: `main`'s classification over `platform/sourceread` is kept, with this card's CIRCUIT_OPEN class in front, and `HealthOf` reads the same port. A test helper follows the reader's new wrapper; no assertion changed. All of `cmd/core`, `evidence/...`, `execution/breaker` and `execution/controller` pass.
- Not run: CI; a restart with two processes; the benchmark.

## Pre-work for the next agent
- Exact next step: merge noema#1745, then the stacked branch.
- Files to read first: `cmd/core/cap01_read_unavailable_test.go`, `cmd/core/compose_circuits_report.go`.
- Do not touch: the packs' limits.

# Session 2026-12-24 17:10 WAT · CAP-01 (a void reason of its own for an open circuit)

## Session summary
- What changed: branch `feat/CAP-01-void-reason`, stacked on noema#1548 with noema#1745 (record-event minor 4.14) merged in. `execution/controller`: a write its circuit refuses voids the grant with `CIRCUIT_OPEN`.
- Why: condition 1 of the review of noema#1548. `WRITES_DISABLED` says a person turned writing off; an open circuit says the target is failing. An operator must not read one as the other.
- `WRITES_DISABLED` stays for the switch (asked first, so it is the reason when both hold) and for a capability that has no circuit or a gate that cannot answer: no circuit is open then.
- Risks, and how they are contained: only the reason changes. Nothing is dispatched, spent or written in either case, and Trust gets the RecoveryRequest as before. No stored constraint lists the reasons; no migration.
- Tests (REQ-CAP-003, EC-E08): `TestAnOpenCircuitVoidsTheGrantAtE6AndNothingIsDispatched`, `TestTheSwitchAndTheCircuitVoidForTheirOwnReason`, `TestAGateThatHasNoCircuitForTheCapabilityAlsoVoids`, and the reason in the Record and in `recovery_request` in `TestCAP01ECE08TheCaseSystemIsDown...` (PostgreSQL). Three assertions that named `WRITES_DISABLED` for an open circuit now name `CIRCUIT_OPEN`: the rule changed, no check was loosened.
- Regression cases, debt, conflicts: none.

## QA
- Red: `6860e1940`: `circuit_test.go:59: outcome {Void:WRITES_DISABLED ...}, <nil>; want the grant voided at E6 (CIRCUIT_OPEN)`; `cap01_ec_e08_test.go:304`, `:307`, `:310`.
- Hand mutants, killed: the reason of the switch for an open circuit; `CIRCUIT_OPEN` for a missing circuit; the call allowed when the gate errs.
- Not run: CI.

## Pre-work for the next agent
- Exact next step: merge noema#1745 and noema#1548 first.
- Do not touch: the contract files; they come from noema#1745.
# Session 2026-12-25 · CAP-01 · G2 (noema#1548: SR2's conditions 4 to 7)

## Session summary
- What changed (PR noema#1548): `evidence/portread/circuit.go` and `reader.go`, `execution/controller/circuit.go` and one line of `controller.go`; the README of `execution/breaker`. Red `c42bc301b` (conditions 4 to 6); `4bf723862` and `3d8443cf5` (condition 7; the first one's composed test failed on its own set-up, the second corrects it).

| Condition | State before | What this adds |
|---|---|---|
| 4: a test for `if pm.gen != b.gen` | the line was right and had no test | `TestACallAllowedBeforeAChangeAndSettledAfterItChangesNothing`: late failures neither lengthen the cooldown nor open a recovered circuit |
| 5: a call the caller cancels | counted as a failure of the source | given back, on reads and on dispatches. The receipt of such a dispatch is still OUTCOME_UNKNOWN (INV-07). A call that met its own timeout, or the caller's own deadline, still counts (A1548) |
| 6: a panic in a read adapter | the probe slot stayed taken. `release.go` frees a slot, but only the write side called it on every way out; `probe_storm_test.go` does not cover a panic | the read side gives its call back when it unwinds. The write side already did: a test now holds it |
| 7: a visible gap when no circuit is configured | done for missing limits (`compose_circuits_report.go`), but a pack that names no read capability left its reads without a circuit and nothing said so. The void reason is on `feat/CAP-01-void-reason` (noema#1745 first) | a start-up warning with `part=evidence_sources_read_capability`. The operator's runbook belongs in the `docs` repository and is not written |

- Risks, and how they are contained: a user who cancels every call hides failures from the circuit, but only that user's own calls, and only one probe is in flight at a time. No limit, window, cooldown or timeout changed.
- Tests added (REQ-CAP-003; INV-07, INV-13): `TestACallAllowedBeforeAChangeAndSettledAfterItChangesNothing`, `TestAReadTheCallerCancelsDoesNotCountAgainstTheSource`, `TestAReadThatPanicsGivesItsCallBack`, `TestADispatchTheCallerCancelsDoesNotCountAgainstTheTarget`, `TestADispatchThatPanicsGivesItsCallBack`, `TestCAP01TheComposedReadsSayThatThePackNamesNoReadCapability`, and two checks in `TestCAP01TheStandInReaderIsGuardedByTheNamedReadCapabilities`. Regression cases added: the same. Debt entries: none. Conflicts raised: none.
- QA: 15 hand mutants, each killed by a named test. One survived first (any ended context taken for a hang-up on the write side); the test of the step's own timeout now waits for it.

## Pre-work for the next agent
- Exact next step: where reads go through the generic source port (`evidence/portread/transaction.go`), the same two lines are needed there: the deferred give-back before the first call to the source, and the call's own context passed to `settle`.
- Files to read first: `evidence/portread/circuit.go`.
- Do not touch: the packs' limits.

# Session 2026-12-25 15:02 WAT · CAP-01 · G2 · EL's findings on noema#1548

## Session summary
- What changed (noema#1830): a broken execution-limits file is refused, not read in part (`4aa132783`, `9b00dc696`).
- Why: EL's adversarial review of 25 Dec 2026.
- Tests: each red was its own commit, seen failing first, locally. Hand mutants were caught.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1830.
- Files to read first: the green commit above.

# Session 2026-12-28 · CAP-01 · fold into main (HO)

## Session summary
- What changed (PR links): [noema#1548](https://github.com/Noemai-org/noema/pull/1548) now carries one file against `main`: `cmd/core/cap01_circuits_broken_limits_test.go`. Its code change is dropped: `main`'s `circuitLimitsOf` already refuses an execution-limits file that does not load (SR's finding).
- Why: the test is the regression case for EL's finding 3 and `main` lacked it.
- Risks, and how they are contained: none in code (test only). Retargeted from the merged base of [noema#1568](https://github.com/Noemai-org/noema/pull/1568) to `main` (A941).
- Tests added (REQ-CAP-001; INV-07): `TestCAP01ABrokenExecutionLimitsFileIsRefusedNotSkipped`, `TestCAP01ABrokenExecutionLimitsFileIsRefusedAndAnotherKindIsNot`.
- Attack (AGENTS section 12): hand mutant on `main`'s code, the load error turned into `continue` (the skip): both tests go red; restored, both pass. Wrong-kind file: the second test shows a limits file of another kind is still skipped. The check is on the file's name and content, not the pack.
- Regression cases added: the two tests above.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: merge this PR.
- Open questions (owner): none.
- Files to read first: `services/core/cmd/core/compose_circuits.go`.
- Do not touch: `compose_circuits.go` in this PR (it is `main`'s).
