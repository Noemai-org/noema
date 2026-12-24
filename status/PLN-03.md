# PLN-03 · The planner selects a path through the graph

Plan row: every plan step is a node reached through a declared edge with satisfied preconditions. Owner C1+AG; REQ-AG-003; inputs PCK-04, PLN-01. Done when: "Property test: every emitted plan is a valid path in the graph".

State: built on `feat/PLN-03-plan-path`, not pushed; no CI run yet. Tier 1 (it touches `execution/` and `trust/`).

# Session 2026-12-23 · PLN-03 · G2

## Session summary
- What changed (PR links): no pull request yet.
  - `execution/planner/path.go` (new): `NewPath` builds a plan only when the steps are a path of the graph, and `Plan.Admissions` says which edge admitted each step.
  - The pack's roots and edges now travel from `trustpack.NodePlans` through `cmd/core/compose_planner.go` and `plangraphs` to the planner. They were dropped before.
  - `plangraphs` refuses a runnable capability that two nodes name (`ErrAmbiguousNode`).
  - `intake.PlanRequest.Continuation`: Trust says when it asks for the one next step after a verified one (A1258).
- Why: the planner walked the pack's file order and looked only for a repeated node. A step listed before the one it depends on, or a step whose dependency was not authorized, gave a plan that was not a path.
- Risks, and how they are contained:
  - A shipped plan could change its hash, and a grant would then not match. `TestThePlansOfTheShippedPacksAreUnchanged` holds nine plans to the hashes main gave at 78a91b241; the red commit shows them passing before the change.
  - A continuation is the caller's claim that the earlier step has run; the planner has no execution history. Trust sets it only in `EvaluateStep`, after its own check of the step's preconditions, and the admission says that the claim was relied on.
  - The plan source of Execution cannot read that claim from the stored inputs, so it plans a one-capability decision as a continuation. The recomputed plan must still hash to the grant's, and Trust refused a gap before any grant.
- Tests added (REQ, INV, US or EC IDs): REQ-AG-003 (with REQ-PLN-002, INV-18, A1258): `execution/planner/path_test.go`, `plangraphs/path_property_test.go`, `cmd/core/compose_planpath_test.go`, and one test each in the trust adapter's `planner_test.go` and `trustpack/nodeplans_test.go`; two assertions in `trust/intake/continuation_test.go`.
- Regression cases added: the negatives over the shipped escalation graph (a missing edge, a missing middle step, a later step alone on a first evaluation).
- Debt entries: none.
- Conflicts raised: none. One open decision, below.

## Audit

| Done-when item | What main satisfied | What this adds | What is missing |
|---|---|---|---|
| A step is a graph node reached through a declared edge | Steps came from the pack's nodes; edges were read only by `portadapters/runnable` | The planner checks roots and edges and orders the steps | Nothing |
| Its preconditions are satisfied | `runnable.go`, `runnable_test.go`; asked before the planner (A511, A1258) | The state property joins `runnable` to the planner | Nothing |
| Property test: every plan is a valid path | None | Two `rapid` properties, over graphs and over graphs with states | Nothing |
| The plan records the node and the admitting edge (REQ-AG-003, expected behaviour) | The node only | `Plan.Admissions`, outside `plan.v1` and its hash | Storing it: open decision |
| Tests: the G2 escalate path; a missing edge | None | `compose_planpath_test.go` | Nothing |

## Open decision (AGENT-02; Architect)

Where the admitting edge is stored. `plan.v1` is closed, and a new member changes the plan hash that grants and confirmations bind. Default taken: return it from the planner and store nothing. It can be worked out again from the decision's stored plan inputs and the pinned pack.

## Overlap

`git diff --name-only origin/main...origin/<branch>` for every open pull request on the audit list, against this branch's non-test files: none on the planner, `plangraphs`, `trustpack` or `cmd/core` code. `trustpack/README.md` (one line here) is touched by #1583, #1588 to #1592 and #1594 to #1597. `trust/intake/ports_t13_t15.go` and `gates_t13_t15.go` are touched by #1583, #1586, #1588 to #1597 (without #1598), #1609, #1625, #1629 and #1637. This branch adds one struct member and changes one line there, so it was cut from main; the later merge resolves any text conflict.

## QA

- Hand mutants: 32, run in a copy of the tree. 30 were caught at once. Two survived (a root with an edge into it; an edge from an undeclared node off the path); two cases were added to `TestWhatIsNotAPathIsRefused` and both are now caught.
- Empty: no step, no root, no graph, a node with no name: refused. Huge: a chain of 5,000 nodes given backwards is ordered.
- Replayed: the plan source recomputes a later step of the escalation to Trust's hash (`TestThePlanSourceRecomputesALaterStepOfTheEscalation`).
- Concurrent, a crash at each step, wrong tenant, wrong identity: not applicable; the change is a pure function with no store, no shared state and no identity. The tenant and intent checks before it are unchanged.
- Try to break it: a pack that lists a child first is planned in the right order; a cycle away from the planned steps refuses the whole graph; a first evaluation of one later step is refused, because only a continuation may say that the earlier step has run.
- No product code calls `planner.New`, which does not see the graph (`TestNoProductCodeBuildsAPlanWithoutTheGraph`).
- Not run: gitleaks, the full CI, `check_pr_trace.py` (no pull request body yet).

## Pre-work for the next agent
- Exact next step: publish the red commit, then the green; Tier 1 read.
- Open questions (owner): the open decision above (Architect). Whether a refused graph should end in ESCALATE: REQ-AG-003 says Trust receives ESCALATE input when no path satisfies the preconditions. That case is A531 and is unchanged; steps that are not a path end in UNKNOWN PLAN_INVALID, as every invalid plan does (Architect).
- Files to read first: `services/core/execution/planner/path.go`, `services/core/execution/planner/README.md`.
- Do not touch: `contracts/schemas/plan.v1.json`.
