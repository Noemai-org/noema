# Session 2026-12-24 · EXE-18 (a delivery can be planned for every kind of matter)

## Audit and overlap
| Item | On `main` | Built here |
|---|---|---|
| Trust plans a step from the graph of the matter's own intent node | Yes, and only from it | Unchanged for every other step |
| A handoff can be planned when that graph does not list it, or when there is no graph | No: "the pack has no action graph for the intent node" | Yes, for a declared delivery alone |
| The handoff's closed parameter list (A1854, A1884) | No | Six parameters, each from one of Trust's own facts |

## Session summary
- What changed: `cmd/core/compose_handoff_graph.go` (new), and its use in the Planner's and the plan source's composition.
- Why: found while building the delivery. Without this, only the kinds of matter whose graph lists the handoff could be handed over; the others are the ones that need it most.
- Risks, and how they are contained: Trust and Execution form the plan through the same function, so the plan's hash agrees. A request that names the delivery beside another capability goes to the matter's own graph and is refused as before. Whether a delivery may happen is still decided by the verified ESCALATE, the policy, the budget and the registry.
- Alternative refused: a copy of the step in every graph of every pack. It would change files a manifest pins, and a kind of matter with no graph would still have none.
- Tests added (REQ-TRU-010, REQ-EXE-001; INV-02, INV-14, AGENT-09): `cmd/core/compose_handoff_graph_test.go`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Red, run locally: two tests failed for the missing behaviour.
- Hand mutants: seven. In the first run two survived, both in the choice of the graph: the tests saw a refusal but not which graph gave it. `TestOnlyARequestForTheDeliveryAloneIsAnsweredFromTheHandoffsGraph` was added, and all seven are now killed.
- Boundary cases: each of the six facts missing, an extra fact from the caller, a node with no graph, a read, a pack that declares nothing, the delivery named twice.

## Pre-work for the next agent
- Exact next step: the delivery itself (`feat/EXE-18-handoff-delivery`).
- `handoffGraphVersion` is in the plan's hash. A change of the parameters needs a new version.
