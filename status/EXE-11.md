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
- Do not touch: the E5 `bound` function.
