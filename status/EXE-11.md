# Session 2026-12-05 05:20 WAT · EXE-11

## Session summary
- What changed (PR noema#1172): the controller copies the plan step's params after E7 and hashes the copy against the grant's `params_hash` before the spend; the copy is what is dispatched. A mismatch voids the grant as `BINDING_MISMATCH` with nothing spent or sent (`controller.go`: `boundParams`, `cloneValue`).
- Why: N4 (plan v1.35). E5 checked the stored step once, then the same map went to E7 (a revalidator) and on to the dispatcher, so a change between E5 and E9 was dispatched.
- Risks, and how they are contained: a params type the copy cannot represent fails closed (mismatch); a nil params map stays nil so its hash is as at E5; the whole controller suite (property, simulation and crash tests) passes.
- Tests added (REQ-EXE-004 per the plan row; INV-03, INV-17): `action_bound_dispatch_test.go`, four tests (three red first). Hand mutants: 4 run, 4 killed.
- Regression cases added: the three attack tests.
- Debt entries: none. Conflicts raised: none; one ambiguity said in the PR body ("outbound mutation" read as the params object that leaves, not the adapter's mapped body); the plan row's REQ trace (REQ-EXE-004 is conditional writes) is for the Steward.

## Pre-work for the next agent
- Exact next step: if the Architect means the adapter's mapped body, that is a separate check at the bridge (`execution/bridge`), against a hash the plan would have to carry.
- Files to read first: `services/core/execution/controller/controller.go` (E5, E7, the N4 block).
- Do not touch: the E5 `bound` function; it still checks the stored step.

# Session 2026-12-19 · EXE-11 (A1534)

## Session summary
- What changed: `execution/controller/action_bound_mapped_body_test.go`, three tests. They add an assertion on the body that leaves the system (the connector's mapped form of the params, `binding.Table.Resolve`) beside the existing params-object assertion, so there is no gap between the two: a clean run, an in-flight change to the held map just before the write, and a change after the grant check (no body leaves at all). No product code changed.
- Why: A1534. The params-object tests (`action_bound_dispatch_test.go`) show what leaves the controller; the adapter's mapped body is what leaves the system.
- Risks: test only. The mapped-body expectation is renamed by hand from the plan's params (not by `Resolve`), so the assertion is not the code under test.
- Tests added (INV-03, INV-17): the three above.
- Written after the code: yes. They pass on `main` as it is, so there is no red to show. Instead, three hand mutants were run and all killed: (1) send the held map instead of the copy (`step.Params = sent` removed): `TestAnInFlightChangeNeverReachesTheMappedBody` fails; (2) the copy's hash check disabled: `TestAChangeAfterTheGrantCheckLeavesNoMappedBodyAtAll` fails; (3) a shallow copy (the map shared): `TestAnInFlightChangeNeverReachesTheMappedBody` fails.
- Debt entries: none. Conflicts raised: none.

## QA before the report (A1477)
- (a) hand mutants: 3 run, 3 killed (above). (b) boundary and fault cases: in-flight change, an added parameter, a changed parameter before the write. (c) try-to-break pass: an added key `extra` in flight does not reach the mapped body (the body is exactly the three mapped names). (d) `git diff --stat`: one test file and this status file. (e) gitleaks clean. (f) CI at the head: see the PR. (g) `check_pr_trace.py` passes.

## Pre-work for the next agent
- Exact next step: none for this task unless the Architect wants the check at the generic connector port (EXE-16, after G1), where the table's mapping replaces the per-capability switch.
- Files to read first: `execution/controller/controller.go` (N4 block, `boundParams`), `execution/binding/binding.go` (`Resolve`).
---

# Session 2026-12-18 · EXE-11 · audit of main (C1; A1477 rule 1)

## Audit table

Task row: REQ per the plan row (REQ-EXE-004; the PR body of noema#1172 notes the trace is for the Steward); done when "A payload changed after the grant is refused before dispatch, shown by an explicit attack test seen failing first; the Record carries the refusal". Main read at `ae9161e2a`. DB-backed tests do not run in this container (no pgsodium); CI at the merge head of noema#1172 (`619ae5313`) is their run evidence.

| done_when item | What main already satisfies | Missing |
|---|---|---|
| A payload changed after the grant is refused before dispatch | noema#1172 (merged): `execution/controller/controller.go:196-202` (`sent, ok := boundParams(g, step.Params)`; on a mismatch `c.void(ctx, g, VoidBindingMismatch)`), `boundParams` at `:325` (deep copy, hash compared with `g.ParamsHash`); the copy is what is dispatched. The earlier E5 check (plan, capability and parameters binding) is at `:118-125`. | none |
| Shown by an explicit attack test, seen failing first | `execution/controller/action_bound_dispatch_test.go:48` (`TestParamsChangedAfterTheGrantAreRefusedBeforeDispatch`: the grant is void, no spend, no dispatch), `:74` (an added param is refused too), `:83` (what is dispatched is not the map another component holds), `:98` (a clean run dispatches params that hash to the grant's hash). Three of the four were red first, per the session of 2026-12-05 above. | none |
| The Record carries the refusal | A refusal is a `GRANT_VOIDED` event with reason `BINDING_MISMATCH` (reason listed in `record/chain/types.go:76`). DB-backed: `execution/ledger/ledger_test.go:309-322` (void, one `grant_spend`, recovery request) and `:516-522` (the event is on the chain with that reason); the table test at `:435`. `execution/controller/collision_test.go:29` is the same void on the E5 path. | none |

Conclusion: EXE-11 is complete on main for the params object that leaves the controller. No code is built in this task.

## One open reading, for the Steward or the Architect (not mine to decide)

"Outbound mutation" is read in noema#1172 as the params object that leaves the controller. On `integ/gw1` (noema#1516) the connector bridge maps those params into the target's body after the controller's hash check (`execution/bridge/connector_dispatch.go`, `binding.Table.Resolve`; `binding/binding.go:100-113`, `ErrValueHash`, `bridge/bound.go:32`), so a mutation of the mapped body between the controller and the wire is not covered by the grant's `params_hash`. If the Architect means the mapped body, that is a separate check at the bridge against a hash the plan would have to carry (change request, plan §19). I built nothing for it: it would be a contract change on a path that #1516 owns.

## BEN-33 (the product side of "payload changed after the grant")

The case needs IL's runner driver `payload` (`benchmark/generator/lib_n13.py`) to mutate the plan step after the grant; the product refusal is the block above. Not done: the runner driver (IL's).

## Overlap with #1516 (A1477 rule 2)

`git diff origin/main...origin/integ/gw1 -- services/core/execution/controller/controller.go` changes the key fields (`SubjectRef`, `:212`) and adds `SlotKey` to the dispatch request (`:246`); the N4 block at `:193-199` is untouched. `bridge/*` and `binding/*` are changed there. I edit none of them, so this task is cut from `origin/main` and not stacked.

## Not done
Nothing the done_when names. The runner driver and the open reading above.

## Pre-work for the next agent
- Exact next step: the Steward sets the board row; the Architect rules on the open reading.
- Do not touch: the E5 `bound` function.
