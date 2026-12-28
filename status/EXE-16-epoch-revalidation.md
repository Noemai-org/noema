# EXE-16 · the epoch at revalidation (defect fix)

State: In review.

| Done-when item | On `main` before this change | This change |
|---|---|---|
| E7 of a create compares the open cases with the plan's epoch (REQ-EXE-003, INV-17) | No: `epochOf` read only an int64, and the plan carries the epoch as a decimal string (A1303), so E7 compared with epoch 0 | `create` reads it with `epochParam`, as the dispatch does |
| An epoch that cannot be read is never a pass | No: it counted as epoch 0 | An error, so the grant is void with nothing spent |

# Session 2026-12-24 WAT · EXE-16 (HO)

## Session summary
- What changed (PR links): `services/core/execution/bridge/revalidate.go`, the pull request of `fix/EXE-16-epoch-revalidation`.
- Why: with a plan of epoch N > 0, an open case of epoch N was not seen at E7, and an open case of epoch 0 voided the grant wrongly. The target's own conditional create still refused the duplicate, so this lost the first line of defence, not the guard.
- Risks, and how they are contained: a create with no epoch in its plan is now void at E7; the dispatch already refused it (`MISSING_PARAMETER`) after the grant was spent.
- Tests added (REQ-EXE-003, INV-17): `TestCreateRevalidationReadsTheEpochAsThePlanCarriesIt`; red `9416cbd3a`, first failing case "an open case of the plan's epoch: {Passed:true ...}; want passed false" (`bridge_test.go:321`).
- Regression cases added: the test above.
- Hand mutants, each built and caught by it: the epoch not compared; an unreadable epoch read as 0; a found case passed.
- Boundary cases: epoch 0, equal, other, integer form, leading zero, wrong type, absent.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: review. The generic path of EXE-16 already behaves this way.
- Open questions (owner): none.
- Files to read first: `services/core/execution/bridge/dispatch.go` (`epochParam`).
- Do not touch: the golden files.
