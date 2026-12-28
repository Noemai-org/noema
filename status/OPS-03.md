# OPS-03 · drills

# Session 2026-12-26 · OPS-03 · BO1: drill records for G3 (A2292)

## Audit (AGENTS 3a), at origin/main
| done_when ("drill records committed with timings"; G3 "Drills done") | What `main` satisfies | Missing |
|---|---|---|
| The drills themselves | `services/core/adapters/outcome_e2e/{drills,failure_named,restore,pitr,crash}_test.go`, each logs one `DRILL_RESULT` line (ten drills); `docs/runbooks/drills.md` (PLT-12, 22 Dec, sandbox) | the incident playbook drill needs a person |
| A run that records them | they run inside `core.yml` shards, with no record of timings | a dispatchable run that collects the ten lines into one record and fails on a missing drill |
Overlap (3b): no open PR touches `tools/ci/` drill files or `.github/workflows/g3-drills.yml`.

## Session summary
- What changed: `tools/ci/drill_records.py` (+ `test_drill_records.py`, 18 tests after the review sweep of 28 Dec), `.github/workflows/g3-drills.yml` (dispatch, and a pull request that touches the tool, the workflow or the drill tests; since SR2's findings).
- Why: G3 evidence "drill records"; a drill that did not run is NOT RUN (exit 3), never done.
- Risks: `.github/` and `tools/ci/` are Tier 1 (SR reads). The workflow has no schedule, no secret, read-only token.
- Tests: REQ-OPS-002, REQ-TST-007; red `9676e8d07`; mypy --strict clean.
- Not claimed: a dispatched run or an RTO. The four `drills` rows run on the pull request (sandbox timings, not an RTO); a real `workflow_dispatch` needs the workflow on `main`.

## Pre-work for the next agent
- Exact next step: dispatch `g3-drills` once the PR is on `main` (a new workflow cannot be dispatched from a branch), attach the run link to the G3 record.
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

# Session 2026-12-28 · OPS-03 · BO1: review sweep of noema#1910 (Codex, SR2, SR)

| Reviewer, date | Finding | State at the current head |
|---|---|---|
| SR2 26 Dec, findings 1 to 6 | real soak line rejected; failed drill left a complete record; crash read as all present; wiring guard red; coverage overstated; no provenance | fixed; SR2 confirmed all six at `2eeb2608e` |
| Codex 27 Dec 00:36 | parser misclassifies truncated or reordered output; tie every drill to the same commit, run and database; treat missing, malformed, skipped, timed-out and crashed as failure | covered by the record's `verdict`, `failed`, `skipped`, `panic`, `package_ok`, the 11 required `--- PASS:` lines, and `--commit/--run-id/--generated-at`; CI planted rows (`restore-damage`, `timeout`, `skip-drill`) prove each; the drills share one `go test` run so one run and one database |
| Codex 27 Dec 10:46 | no RTO claims; real dispatch with immutable run links; missing, crashed and skipped distinguished | the record says "sandbox timings, not an RTO (D-19)"; NOT_RUN is exit 3, FAIL exit 1; OPEN: a real dispatch needs the workflow on `main`; the incident playbook drill needs a person |
| SR2 27 Dec 17:51, condition 1 | `core` green at the head; body shows the red run and four green jobs | body updated in this sweep; `core` green at `fa3f1c97f` (37 success) |
| SR2 condition 2 | a test for a skipped extra test of a required prefix (the surviving mutant) | added: `test_a_skipped_extra_test_of_a_required_prefix_is_not_run_though_every_required_test_passed` and `test_dropping_skipped_from_the_not_run_rule_turns_that_check_red` (the behaviour was already correct, so there was no red to see; the mutant is shown red by the second test) |
| SR2 condition 3 | stale lines in this file | corrected in this sweep (test count, workflow triggers, dispatch wording) |
| SR 27 Dec 20:45 | counting read NOT READY: Draft | open by design; Tier 1 (`.github/`, `tools/ci/`): SR reads again at the counting head |

Not done: a real dispatch; the incident playbook drill (a person); an RTO.

## 2026-12-28 · Founder order (BO1): attack pass and the two open items

| Item | State | Evidence |
|---|---|---|
| A drill line with a negative timing was recorded as PASS (found attacking the tool with a hand-made log: `recovery_ms=-5` gave exit 0) | fixed | red `fcbbc1a92` (`test_a_negative_timing_is_refused_never_recorded`, seen failing locally: `DrillError not raised`; red not observed in CI: queue, A770), green in the next commit (`build` refuses a negative `*_ms`; `test_drill_records` 19 and `test_ci_capacity_gates` OK locally) |
| A real `workflow_dispatch` of `g3-drills` with immutable run links | OPEN, blocked | GitHub dispatches only a workflow that is on the default branch; this one is new. Owner: BO1, the first step after merge. It needs no new limit or time value: the dispatch has no inputs |
| The incident-playbook drill | OPEN, blocked | `docs/runbooks/drills.md` makes it a drill a person performs on the runbook; no agent can run it, and no result is claimed. Owner: the operator (a person); the Founder names who |
| An RTO | NOT CLAIMED | the timings are a synthetic sandbox's (D-19); the record says so |

Attacked: a duplicated drill name (the missing one is reported, NOT_RUN, exit 3); an empty log (NOT_RUN); a failure after the final `ok` (FAIL, exit 1); a skipped extra test of a required prefix (NOT_RUN, existing test); a negative timing (found, fixed above). Not found by this pass and left as is: a duplicate drill line when no drill is missing is listed twice in the record.
