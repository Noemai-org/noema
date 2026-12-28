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

# Session 2026-12-28 · EXE-18 handoff graph (IO, review findings on #1717 at head `031fa1b8c`)

| Finding | Answer |
|---|---|
| EL P2 (`compose_handoff_graph.go:36-38`): with more than one declared delivery `ActionGraph` returns one graph whose steps all carry the node id `deliver_handoff`; refuse more than one delivery, or use one node per delivery | Fixed: `ActionGraph` refuses with `errOneDelivery` unless exactly one delivery is declared (none or two or the same one twice gives no graph and an error), so a plan hash and a step index are never ambiguous. Red `TestMoreThanOneDeclaredDeliveryGivesNoGraph` (fails first at `compose_handoff_graph_test.go:163`, "two: got 2 steps and error <nil>; want no graph and an error"), then green. The existing planner and plan-source tests, run with the local pgsodium shim (not committed), pass. A pack that declares no delivery never reaches this code (`withHandoffGraph` returns the matter's own graphs). |
| EL P2 (`compose_handoff_graph.go:14`): `handoffGraphVersion` is bumped by hand and nothing fails if `handoffParams` changes without a bump | Added `TestTheHandoffParamsArePinnedToTheGraphVersion`: it pins the digest of the version and the list of parameter names and facts, so a changed list or version fails until the other and the pin are changed on purpose. It passes at once (a guard for a later change, not a red); I saw it fail with the placeholder digest, whose message names the digest to take. |
| EL: it is a draft, so NOT READY whatever the code; leaves draft after #1716 merges and the PR is retargeted (A941); HO's A2185 proof that this work is in release A or C; SR2 conditions 1 and 2 (read the two composition files; rebuild on `main`, the base chain ends at #1712) | Not fixable by IO: Ready, retarget, the rebuild and SR2's read are others' (HO, SR2). This push merges #1716's new head into this branch. |
