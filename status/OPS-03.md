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

# Session 2026-12-26 · OPS-03 · BO1: SR2's findings on noema#1910 (A2323)

| SR2 finding | Fix | Evidence |
|---|---|---|
| 1. the tool rejected the real soak line (`clock=SYNTHETIC wall_dataset=SYNTHETIC-sandbox`) | `_synthetic()` reads `dataset=` or `wall_dataset=` and a `wall` or `SYNTHETIC` clock; `test_the_real_drill_lines_are_accepted` fills every `Logf("DRILL_RESULT ...")` format string found in the Go drill tests and feeds it to the tool | red `39c89cfb7`, green below |
| 2. a failed drill left a "complete" record | the record has `verdict` (PASS, FAIL, NOT_RUN), `failed`, `skipped`, `panic`, `package_ok`; it is written before the exit code is chosen | `test_a_failed_test_leaves_a_fail_record_not_a_complete_one` |
| 3. a crashed run read as "all 10 present" | PASS needs a `--- PASS:` for each of 11 required test prefixes, the package's final `ok`, no `FAIL`, `panic:` or `SKIP` | `test_a_crash_or_timeout_that_lost_the_tests_is_never_all_present`, `..._without_the_passing_tests_or_the_final_ok_are_not_run`, `test_a_skipped_test_is_not_run` |
| 4. `checks` red (wiring guard) | closed at `5875a32b8` | `test_safeguards_wires_every_ci_test.py` passes |
| 5. the record overstates coverage | `not_covered` lists what REQ-TST-007 asks for and the ten drills do not do; `soak_note` says the soak is 2 simulated hours | `test_a_clean_whole_run_is_a_pass_record_with_its_provenance` |
| 6. no commit, run id or date | `--commit`, `--run-id`, `--generated-at` are required and written into the record | `test_the_record_needs_its_provenance` |

Proof the check can fail (A2323): `g3-drills` now runs on a pull request that touches the tool, the workflow or the drill tests, and runs the real drill tests on PostgreSQL 17.11 in four rows. `none`: no fault, must be exit 0 and PASS.
`restore-damage`: the dump leaves out the rows of `record_event`; the restore drill must fail (exit 1, FAIL). `timeout`: a one-second test timeout (exit 1, FAIL, panic). `skip-drill`: only the restore drill runs (exit 3, NOT_RUN).
A planted row is green when the tool is red as planted; each row uploads its record. Run links are in the PR body. Not run here: the database drills (no PostgreSQL 17.11 with pgsodium in this container); the first run is CI.
