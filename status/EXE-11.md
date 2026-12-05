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
