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
- **Contract:** the CIRCUIT_STATE_CHANGED payload is noema#1568 (record-event 4.6). It is merged into this branch with no rebase, so this PR waits for #1568.

## What is built (red first, each red its own commit)
| part | red | green | tests |
|---|---|---|---|
| 4: the read circuit (`evidence/layer/circuit.go`, `classify.go` `HealthOf`, `evidence/portread/circuit.go`, the reader's three reads) | `91f245eb1` ([tests (2)](https://github.com/Noemai-org/noema/actions/runs/50468536303/job/155724724916): the six new tests fail) | `86742fdad` | `layer/circuit_test.go`, `portread/circuit_test.go` |
| 5a: each change reports its 4.6 reason and window (`execution/breaker/change.go`, `move` in `breaker.go`) | `33f3de7df` | the next commit | `breaker/change_test.go` |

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
- **Part 5b, the `cmd/core` wiring.** It builds two Sets from the pack's descriptors and the limits file: the write circuits for the controller, and the read circuits for `portread` with each source's read capability. Their recorder appends CIRCUIT_STATE_CHANGED at minor 4.6 (`contracts.EventMinor`) with the Change as its payload.
- **Part 6, EC-E08 end to end.** Mock-case FaultPlans open a circuit; the evidence is UNAVAILABLE; Trust decides UNKNOWN or ESCALATE; there are no dispatches.
- The case-list reads (`ReadCases`) and the version read are not gated yet.

## Pre-work for the next agent
- **Exact next step:** part 5b red. A `cmd/core` test that composes the circuits and checks that one opened circuit appends one CIRCUIT_STATE_CHANGED whose payload validates as `CircuitStateChangedPayload`.
- **Do not touch:** the limits file's values, the descriptors' limits, and `NOEMA_READ_TIMEOUT_MS`.
