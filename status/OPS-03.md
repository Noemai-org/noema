# OPS-03 · drills

# Session 2026-12-26 · OPS-03 · BO1: drill records for G3 (A2292)

## Audit (AGENTS 3a), at origin/main
| done_when ("drill records committed with timings"; G3 "Drills done") | What `main` satisfies | Missing |
|---|---|---|
| The drills themselves | `services/core/adapters/outcome_e2e/{drills,failure_named,restore,pitr,crash}_test.go`, each logs one `DRILL_RESULT` line (ten drills); `docs/runbooks/drills.md` (PLT-12, 22 Dec, sandbox) | the incident playbook drill needs a person |
| A run that records them | they run inside `core.yml` shards, with no record of timings | a dispatchable run that collects the ten lines into one record and fails on a missing drill |
Overlap (3b): no open PR touches `tools/ci/` drill files or `.github/workflows/g3-drills.yml`.

## Session summary
- What changed: `tools/ci/drill_records.py` (+ `test_drill_records.py`, 7 tests), `.github/workflows/g3-drills.yml` (dispatch only).
- Why: G3 evidence "drill records"; a drill that did not run is NOT RUN (exit 3), never done.
- Risks: `.github/` and `tools/ci/` are Tier 1 (SR reads). The workflow has no schedule, no secret, read-only token.
- Tests: REQ-OPS-002, REQ-TST-007; red `9676e8d07`; mypy --strict clean.
- Not claimed: a run. The workflow has not been dispatched yet.

## Pre-work for the next agent
- Exact next step: dispatch `g3-drills` once the PR is on main (or from the branch), attach the run link to the G3 record.
- Do not touch: the drill tests.
