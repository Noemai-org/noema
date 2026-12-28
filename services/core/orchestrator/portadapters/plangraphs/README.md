# services/core/orchestrator/portadapters/plangraphs

Date: 2026-12-23 · Status: built; composed in cmd/core (the old note said not yet composed)

## What this is for

Implements `trustport.PlanGraphs` for the Trust Planner. It reads the pack's action graph for an intent node and the admitted intent's slots, and plans only the steps that may run now. Each step parameter has one of six kinds (slot, const, map, fact, policy_param, evidence_packet); anything else is a refusal.

## Tasks and requirements

- TRU-14 – The TRUST_REFUSED Record event (A205, Q4)... – Backlog (blocked=true) per tasks.csv; code cites TRU-14 and `status/TRU-12-plangraphs.md`, `TRU-12-planner.md`.
- TRU-12 – Mode 2-compatible Trust interface kept clean – In progress per tasks.csv.
- REQ-TRU-009; INV-02, INV-18, AGENT-09.

## What is done

- `adapter.go`, `types.go`, `adapter_test.go`. Imported by `cmd/core/compose_planner.go` and `compose_trust_wiring.go`.
- The graph's declared roots and edges go to the planner whole, whichever steps are planned; the planner orders the steps and refuses what is not a path (PLN-03, REQ-AG-003). A runnable capability that two nodes name is `ErrAmbiguousNode`: which node may run is not known, so neither is planned. `path_property_test.go` proves both over random graphs and states.

## What is not done

- The old note says the composition's `Pack` implementation fills `ParamSpec` from the graph-node `params` (noema#765); not re-checked here.

## Blockers and constraints

- No industry or country term in code in `services/core` (INV-14, AGENT-04). The four powers stay separate (BD-05, AGENT-22); `trust`, `execution` and `outcome` internals are not imported across (SoT section 51, `arch-lint.yml`). Tenant and principal come only from the authenticated session (INV-12). `.github/CODEOWNERS` has no line for this folder; a PR that also touches `contracts/`, `packs/` or `AGENTS.md` is Tier 1 (AGENTS.md section 11).
- Pack data, never code (SoT section 51). Every refusal wraps `trustport.ErrPlanGraphInvalid`. `Adapter.MaxTextBytes` has no default; zero is `ErrConfig`.

## What it needs

- Pack action-graph data via `trustpack`; `runnable` results via `runnableport`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust adapters | the Planner and port definitions | [services/core/orchestrator/portadapters/trust](../trust) |
| trustpack | pack accessors | [services/core/orchestrator/portadapters/trustpack](../trustpack) |
| runnable | which steps may run | [services/core/orchestrator/portadapters/runnable](../runnable) |
| cmd/core | composition root | [services/core/cmd/core](../../../cmd/core) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test -race ./orchestrator/portadapters/plangraphs/`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: old README, `cmd/core` imports.
- The old README's line "built, not yet composed" is contradicted by `cmd/core/compose_planner.go`.

## Earlier notes (kept from earlier sessions)

Implements `trustport.PlanGraphs` (noema#751) for the Planner adapter. **Implements:** REQ-TRU-009; INV-02, INV-18, AGENT-09.

It reads the pack's action graph for an intent node through the `Pack` port (pack data, never imported as code, SoT §51) and the admitted intent's slots through the `Intents` port, and plans only the RUNNABLE steps (`PlanContext.Runnable`; the first evaluation of G1 plans only create_escalation_case). Params have six kinds, the contract of noema#765 (the Founder's text of 19 Nov 2026, interim, relayed, not yet committed): `slot` (a RESOLVED slot), `const` (a pack literal), `map` (the resolved slot's value looked up in the pack's map; a value not in it is refused, never passed through), `fact` (a named run-time fact of the `PlanContext`), `policy_param` (the winning PERMIT rule's param for the step's capability) and `evidence_packet` (the sealed packet reference, opaque). An absent fact, policy param or packet is `ErrNotPlannable`; any other kind (DEFAULT is gone), an unresolved slot, a float, a target that is not the stored intent's, or a graph or intent that is not the requested one is a refusal. Every refusal wraps `trustport.ErrPlanGraphInvalid`, which the Planner maps to `intake.ErrPlanInvalid`. Every step's `TargetRef` is the stored intent's target. Returned values are copies.

`Graph` (the `trustport.PlanGraphs` method) takes the `PlanContext` from the `PlanContexts` port; `GraphWith` takes it as an argument. Mapping from the intake's PlanRequest (a parallel lane): `Runnable` from `runnable.Runnable` (noema#782), `PolicyParams`, `Facts` and `EvidencePacket` from the same-named fields.

**Open:** the `Pack` implementation of the composition fills `ParamSpec` from noema#765's graph-node `params`. 

Tests: `go test -race ./services/core/orchestrator/portadapters/plangraphs/`.

**A440, A454 and SR conditions (interim, relayed, not yet committed):** the node's slot declaration (`PackGraph.Slots`, `SlotDecl{Kind, ResourceKind}`) is the single authority of a slot's kind (Resource, Quantity, Party, TimeRef, Reference; Enum is not a slot type; `ResourceKind` for Resource only). A slot or map param's `SlotKind` and `ResourceKind` only declare the same and must EQUAL the slot's (defence in depth after packcheck); the resolved value carries its own `Kind` and `ResourceKind`, which must equal the slot's. A slot with no valid declaration, or any difference, is `ErrSlotKind`, refused at planning and named. Every string from a slot (nested too) has no digit run over four and at most `Adapter.MaxTextBytes` bytes (`ErrFreeText`); the bound has no default and zero is `ErrConfig`.
