# PCK-09 · A1095: an unbound policy variable refuses

State: PR open.

# Session 2026-12-10 WAT · PCK-09 (A1095, IL as co-author of the acct work)

## Session summary
- What changed: `trust/policy` `Evaluate` returns `ErrCondition` and no result when a rule that applies reads a variable the caller did not give (`predicate.Program.Variables`). `intakesources.Facts` binds a variable named after a `Reference` slot to that slot's value (an enum; a status that is present must be `RESOLVED`).
- Why: A1095 and SR's NOT READY on noema#1170: with neither `new_channel_kind` nor `current_channel_kind` given, the engine answered PERMIT, because a missing variable reads as null.
- A variable that was read and is null (present in the map) evaluates as before.
- Separate from noema#1170 on purpose: A1053 bars a pull request that changes a pack from touching `services/core`.
- Tests added (INV-16): `trust/policy/unbound_test.go`, `intakesources/facts_reference_internal_test.go`. The first red commit's policy test failed on a fixture error; the second red commit shows the behaviour (PERMIT with nothing given).
- Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: merge before noema#1170, whose rule reads the new Reference-slot binding.
