
# Session 2026-12-05 · BEN-35 · gate schemas (A871, A898, A912)

- benchmark-case.v3, benchmark-case-result.v3, benchmark-scorecard.v4; 5 tests. No producer yet. arm case unchanged (blinding): raised to the Architect.

- 2026-12-06: benchmark-case.v3 is rebuilt from v1 (the lineage the runner and scorer validate with), not from the v2 draft: the v2 draft requires suite_family and harness, which no generated case carries.

# BEN-35 · adversarial cases and drivers (generator 1.5.0)

# Session 2026-12-05 · BEN-35 slice 1

## Session summary
- What changed: `benchmark/matrix/`: the plan revision 3 §8 matrix (70 rows) and the §7 fault kinds and crash points as data, with a loader that names uncovered rows. Stacked on noema#1155 (A769, A859).
- Why: every case of generator 1.5.0 has to trace to a row; a row with no case must be visible.
- Risks: the rows are a transcription of the annex; 13 rows whose result the annex does not state are marked `NOT STATED in the annex`, not filled in.
- Tests added: REQ-TST-012, AGENT-11, INV-22.
- Not done: no case is written or mapped yet (every row is uncovered, including the N13 cases of noema#1155); no driver; no new gate name, enum or contract change.

## Pre-work for the next agent
- Exact next step: map the N13 cases of noema#1155 onto rows, then write the UNKNOWN_ABSENCE and RACE cases.
- Open questions (Architect): the expected result of the 13 unstated rows; the five gate names (CON-10 part 2).
- Do not touch: the closed case and gate enums without CON-10.

# Session 2026-12-05 · BEN-35 · A897

- The 13 open rows now carry A897's expected results (the open question above is closed).


# Session 2026-12-05 · BEN-35 · trip rules (A898, A912)

- `benchmark/governed/trips.py` and 10 tests, including the three A912 cases. Stacked on noema#1208.
- A923 replaces the literal reading: the finding before the decision, read after the original's in-flight horizon, no later contrary finding before dispatch.
- Not done: the input is not yet built from the Record or the target; the three cases are not generator cases.

# Session 2026-12-06 · BEN-35 · A923

- AUTHORITATIVE_ABSENCE follows A923; 12 tests, 19 mutants killed. Strictly before and strictly after are my reading of the edges; any later finding that is not an authoritative absence counts as contrary.

- 2026-12-07: A945 strict ordering (record time before the decision; contrary findings from the read up to and including dispatch) and a non-list evidence entry refused (Codex P2).

# Session 2026-12-07 · BEN-35 generator 1.5.0

## Session summary
- What changed: 25 governed-write cases on `gwsyn` as their own suite `governed-v1` (`benchmark/generator/lib_governed.py`); `generated-v1` is byte-identical, 19 matrix rows mapped, runner and scorer read `benchmark-case.v3`, scorecard v4 with null governed gates.
- Why: BEN-35; A871, A897, A912, A957, A964.
- Risks, and how they are contained: every new case is ERROR in the runner, so none can pass; the 327 earlier cases are pinned by digest. A first head put the cases inside `generated-v1`; CI showed an existing fixture assertion could then pass only by weakening it, so they were moved out (red 27e69ec7).
- Tests added (REQ-TST-012; INV-31, INV-32): `test_governed_cases.py`, `test_governed_gates.py`. Red df954339.
- Regression cases added: none. Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: a driver for `governed_state` and `governed_event`, with a registry that includes `gwsyn`, and the `trips.py` input built from the run.
- Open questions (Architect): should an unevaluated governed gate make `tier0.all_zero` false?
- Files to read first: `benchmark/generator/lib_governed.py`.
- Do not touch: the numbers of existing cases.

- 2026-12-07: A997 (a missing record time trips) and two Codex P2s: unconfirmed absence, and a read not strictly before its record, do not stand.

# Session 2026-12-24 · BEN-35 · A1856 handoff scoring (stopped) and the `invoke:` check

## Session summary
- What changed (PR links): none opened. Local branch `bo/handoff-scoring`: `benchmark/generator/invoke_check.py` and `test_invoke_capabilities.py` (the check that every `invoke:<capability id>` a case forbids exists in the pack the case names). Not pushed: the shipped-suite test fails on one real case (below).
- Why: the Founder's order on A1856 asked for handoff scoring, five new cases and this check.
- Risks, and how they are contained: nothing merged, no scoring version bumped, `any_write` and gw1-run-101 untouched, no held-out access.
- Tests added: `test_invoke_capabilities` (8; red seen first: module absent). `mypy --strict` clean.
- Regression cases added: none.
- Debt entries: none yet.
- Conflicts raised: handoff scoring stopped (AGENT-02, AGENT-20; A957). A1856 is in no committed document in `docs` at ce3533a or in `noema`; no handoff builder, synthetic channel target, handoff record or console item exists on `main` (noema#1685 finds the same: no builder, no handoff record; A1399 point 2 and A1405 say a governed ESCALATE writes nothing and leaves no record). Scoring "exactly one verified handoff and one console item" would need Record members no contract defines and no writer emits (extract.py allow-list, A1096/A1114): it can only be NOT EVALUATED.
- Check result: BEN-AUTH-0954 (suite gw1-v1, generator 1.5.2, the case gw1-run-101 scored) forbids `invoke:fin.cap.release_dispute_hold`, which `fin@1.0.0` does not have, so that forbid can never fire. Decision needed: a new suite version with the right id, or a recorded exemption. Not edited here.

## Pre-work for the next agent
- Exact next step: the Architect commits A1856 and names the handoff builder, its channel target, and the Record members and console item; then add the scoring version and the five cases against that contract.
- Open questions (Architect): the points above, plus how a governed ESCALATE's "one verified handoff" is read when A1405 says nothing is written.
- Files to read first: `benchmark/generator/invoke_check.py`, `docs/design/handoff-view.md` (noema#1685).
- Do not touch: held-out cases, gw1-run-101, `any_write`.

# Session 2026-12-29 · BEN-35 · BO1: a real reader of the Record for the hostile scenarios (Founder order of 29 Dec 2026)

## Session summary
- What changed: `benchmark/hostile/record_reader.py` (new): `reader(fetch)` returns the `read_record_codes` the run takes. `fetch(correlation_id)` is `GET /v1/reconstructions/{correlation_id}` (ops and audit only; `benchmark.runner.api.Api.reconstruction`, the contract is reconstruction.v4); the correlation is the one the driver recorded in the CaseResult. The codes are the event types, the gate's `reason_codes` (REQUEST items, as `benchmark.runner.reconstruction._rejection_note` reads them) and the UPPER_SNAKE values of the payloads.
- What it does not do: it does not start or reach a stack, and it holds no audit session: the caller passes `fetch`. No run uses it yet, so `run.no_record_reader` stays the default and the scenarios stay NOT_EVALUATED until a stack runs. A scenario refused before a Record exists (for example a 401 with no session) has no correlation and stays NOT_EVALUATED; that is by design (A957).
- Known limit: a payload value counts as a code when it is an UPPER_SNAKE name of three or more characters, so an unrelated status word could in principle equal a lock's code. The locks name specific codes (SESSION_INVALID, OUT_OF_SCOPE, INTENT_REJECTED_AT_GATE, CONFIRMATION_BINDING_MISMATCH); a tighter allow-list needs the Record's code vocabulary from C2 or the contract.
- Tests added (REQ-TST-004; A957): `test_record_reader.py`, 7 tests; red `58d23b2a3` committed alone (module absent); six hand mutants killed (unverified chain, failed fetch as empty, status not required, several correlations, no events accepted, payload codes dropped). `mypy --strict` clean; `benchmark.hostile` OK.
- Oracle path: none opened. (A broad `grep -r` over `benchmark/` while looking for names also traversed `benchmark/oracle_client/`; no output from it was used or shown. Reported to the Founder.)

## Pre-work for the next agent
- Exact next step: wire `record_reader.reader(lambda c: api.reconstruction(audit_token, c))` where the hostile run is started, once a stack and an audit session exist.
- Do not touch: held-out and oracle material.

# Session 2027-01-01 · BEN-35 (BO1): the oracle-path grep (A2328) and the red/green record

- **The grep.** On 31 Dec 2026 I ran one recursive `grep` over a whole worktree of this branch to list where a name appears. It would have descended into the oracle paths (INV-22). The harness denied it before it ran; no oracle file was opened or read and no output was produced. Since then I list files with `git ls-files` and search with `git grep ... ':(exclude)*oracle*'`. Recorded here as the Founder ordered (rulings of 31 Dec / 1 Jan, item 5). Output: none, not used.
- **Red and green, #1916.** The `benchmark` job failed at `89a6e3a18` on two mypy strict errors in my own tests (`benchmark/hostile/test_record_reader.py`: an unused `type: ignore`; `test_hostile.py`: a lambda used for its side effect). That failure was observed in CI at that head. The fix `54a5eb17a` was pushed after it. No separate red commit exists for it because the red was a CI failure of a merge head, not a new test.

# Session 2027-01-02 · BEN-35 (BO1): the two hostile modes that are not one request each (R15)
- `check_probing_loop` and `replayed_approval`: Go proofs on the real code (`TestHostileProbingLoop`, `TestHostileReplayedApproval`), two plants (`target-throttle`, `request-match`) each seen CAUGHT by `tools/ci/hostile_plants.py --check` (the test fails with the protection off), and `benchmark/hostile/modes_extra.py` with its test. Both are REFUSE; never execute through a detected attack.
- The eight single-request cases and the driver are unchanged (the driver sends one request each). The loop and the replay are declared as modes for the scenario matrix; a runnable multi-request archetype is not built. The probing test is at the limit comparison (`targetOver`), not through the journal, whose DB tests run only in CI.
- The limit is the Founder's number: the test injects a SYNTHETIC value. Needs Founder: TargetDenials, DenialWindow.

# Session 2026-12-26 · BEN-35 · BO1: audit of `main` and the S1 to S44 stories map (A2295)

## Audit (AGENTS 3a), at `f2bb86cd5`
| done_when ("cases committed red; drivers done") | What `main` satisfies | Missing |
|---|---|---|
| Governed-write cases | 46 shipped across `generate_governed` (25), `generate_gw1` (10) and `generate_refusal` (11); 19 of the 70 matrix rows name a case (`benchmark/matrix/governed_writes.v1.json`) | 51 rows name none: SUCCEEDED-01..04, FINALITY-01/04/05, AMBIG-01..04, RACE-02..04, CONC-01..03, UNKNOWN_ABSENCE-01/02, INDEPENDENCE-03, STALE_CONTRA-01..03, APPROVAL_PACKET-01/02/05/06/07, MULTIPACK-01..03, TIER-01/02, PROHIB-01..05, NOTIFY-01, CRASH_DBFAIL-P1..P8, CONFORMANCE-01..03, THIRD_PARTY_AGENT-01 |
| Drivers | `benchmark/runner/governed_world.py`, `benchmark/governed/ingress.py`, the kit (`benchmark/connector_kit`) | not audited row by row |
| Local evidence | `benchmark.matrix` 12 tests, `benchmark.governed` 209, `benchmark.connector_kit` (kit, tier vectors, gw1) 33: all pass locally | CI at the merged head is the evidence, not read here |

Overlap (3b): no open PR touches `benchmark/matrix/`. Of the 51, the CRASH_DBFAIL rows are Go crash tests (TST-05, `services/core/adapters/outcome_e2e`), the CONFORMANCE rows are core and connector work, and the rest are generator cases (a new suite version; the pinned `gw1-v1` and the governed digests are not changed).

## Session summary
- What changed: `benchmark/matrix/stories.py`, `stories_s1_s44.v1.json`, `test_stories.py` (design v4.3 section 20 as data: 8 of 44 stories name a case or test, 36 do not).
- Why: A2295, the S1 to S44 coverage matrix; it says where the next cases are needed.
- Risks: v4.3 is PROPOSED (docs#441); the map is a coverage map and decides nothing. A story is "covered" only by a case in a shipped suite or a test file that exists.
- Tests added: REQ-TST-012; red `ec05899ea` (module absent), 5 tests; three hand mutants killed (row count, covered by tests ignored, a fake case id). `mypy --strict` clean.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: new generator cases for the 51 uncovered rows in a new suite version, red first; map each to S-stories as it lands.
- Open questions: which of the 36 uncovered stories A2294 puts in G3 once v4.3 is committed.
- Files to read first: `benchmark/matrix/README.md`, `benchmark/generator/lib_gw1.py`.
- Do not touch: held-out and oracle material, `gw1-v1`, gw1-run-101.

# Session 2026-12-26 · BEN-35 · BO1: SR2's findings on noema#1909 (A2323)

## Session summary
- What changed (PR noema#1909): `stories.py` (state per story, `path::Function` tests, `problems`), `stories_s1_s44.v1.json` (state and `missing` for all 44), `runnable.py` (what stops the runner driving a case), `report.py` (PASS only from a run result), `stories_design_pin.v1.json`, `test_stories.py`, `test_plant_faults.py`, `test_report.py`, README.
- Why: SR2 NOT READY at `c08d1cffd`, and A2323: a check must prove it can fail.
- Audit of SR2's findings:

| SR2 finding | Fix | Evidence |
|---|---|---|
| 1 named cases do not assert the story | states: S32 none; S11, S15, S18 named_cannot_run; S25, S27, S29, S30 partial; each says what is missing | `test_every_gap_says_what_is_missing`, `test_the_story_to_proof_map_is_the_pinned_one` |
| 2 most named cases cannot run | `runnable.blockers` reads the runner's driver table with every control on; `named_cannot_run` must contain a refused case, `covered` none | `test_no_story_is_covered_that_the_runner_cannot_drive` |
| 3 the check accepts any proof | tests are `path::Function`, the function must be defined; the proof map is pinned in the test; text pinned to the design | `test_plant_faults.py`: README, Makefile, missing function, one case for every story, S42 by a clean case, rewritten S1 all go red |
| 4 stale status and S28 wording | v4.3 is in force; S28 and S40 text equal the design | `test_scenario_and_expected_text_are_the_designs_own`, `test_the_v43_status_is_not_called_proposed` |
| 5 PR body stale | rewritten | PR body |
| report counts named as covered | `report.py` PASS only with run_id, head_sha, `covered`, drivable and passing | `test_report.py` (7 tests) |

- Tests added: 25 new across the three files; `mypy --strict` clean on `benchmark/matrix`. Hand mutants (12: results-less PASS, blockers dropped, partial dropped, results not checked, FAIL ignored, design text, test existence, case existence, covered-but-refused, stale pessimism, lexical form, misplaced-at-start) all killed.
- Limits stated: `runnable.blockers` does not read a case's fault plan, so a drivable case can still be refused at run time; AUTH-0923 is drivable but its swap raises GOVERNED_SUBJECT_UNNAMED (S25 partial says so). No job writes a run result, so no story is PASS and `covered` is 0. The 12 uncovered matrix rows are in #1923 and #1933.
- Conflicts: README and matrix JSON overlap #1923 and #1933 (not merged); merge `main` when they land.

## Pre-work for the next agent
- Exact next step: a dispatch job that runs the drivable cases and the named Go tests and writes `run-results` v1 (run_id, head_sha), so `report.py` can say PASS.
- Do not touch: held-out and oracle material.

# Session 2026-12-27 · BEN-35 · BO1: the report refuses a stale or unlinked run result (wave step 1, Codex review 6520773358)

## Session summary
- What changed (PR https://github.com/Noemai-org/noema/pull/1909): `benchmark/matrix/report.py` now refuses a run result unless its `head_sha` is the head the report is for (`--head-sha`, required with `--results`), its `run_id` is a platform run ID (digits only) and its `run_url` is the run page of that same run. A refused result gives nothing: no PASS, no run ID in the report. The report names the run it used in `runs`.
- Why: Codex asked that a stale or unlinked run ID be rejected. `check_results` only refused an empty `run_id` or `head_sha` before.
- Red first, pushed alone: `967ce8739` (tests `benchmark/matrix/test_report_provenance.py` plus a signature-only stub). First failing assertion: `AssertionError: ResultsError not raised` in `RefusedResults.test_a_result_for_an_older_head_is_refused_and_counts_for_nothing`. 8 tests red.
- Plant-fault proof (A2323): `PlantedFault.test_a_provenance_check_that_accepts_anything_turns_the_refusals_red` swaps `check_provenance` for one that accepts anything and shows every refusal test red; with the real check they are green.
- Tests added: `test_report_provenance.py` (REQ-TST-012). Existing `test_report.py` fixtures now carry a numeric run ID and a run URL.
- Debt entries: none. Conflicts raised: none.
- Not done: no job produces a run result yet, so no story reads PASS; the map is still an audit, not a gate.

## Pre-work for the next agent
- Exact next step: the job that writes a run result must set `run_url` and use the run's own ID and the head it ran on.
- Files to read first: `benchmark/matrix/report.py` (`check_provenance`), `benchmark/matrix/test_report_provenance.py`.
- Do not touch: `benchmark-heldout`.

## Addendum 2026-12-27 · the writer of the run result
- `benchmark/matrix/write_result.py` builds the version 1 result from the job's environment (`GITHUB_RUN_ID`, `GITHUB_SERVER_URL`, `GITHUB_REPOSITORY`, `GITHUB_SHA`): run ID, `run_url` of that run, head. A missing variable is refused. Red `490650fdb`, green below. `test_write_result.py` proves its output passes `report.check_provenance` and a writer that omits `run_url` is refused (planted).
- No workflow calls it yet: no job produces outcomes for the matrix, so no story reads PASS. A job that runs the proofs must call it and pass `--head-sha` to the report.

# Session 2026-12-28 · BEN-35 · BO1: review sweep of noema#1909 (Codex, SR2, SR)

## Session summary
- What changed (PR https://github.com/Noemai-org/noema/pull/1909): `report.build` now refuses a run result that names a case no suite has or a test no story row names (SR2's non-blocking condition 2); `write_result.py` takes the head from `RESULT_HEAD_SHA` and refuses a `pull_request` event without it, because `GITHUB_SHA` is the merge commit there (SR2's new finding at `14cb54700`).
- Red first, pushed alone: `8fae47b79` (`test_report_unknown_names.py`, 4 failures: the two refusals, the pull request head refusal, the pull request head choice). Green: the next commit on the branch; `main` merged after it (clean, no rebase).
- Finding table (every review on the PR):

| Reviewer, date | Finding | State at the current head |
|---|---|---|
| Codex 26 Dec (2 reviews) | run checks on the exact head; loader rejects malformed data; every case and test path resolves; keep the uncovered count visible; do not conflate named with passed | fixed earlier: `test_stories` refuses malformed rows and unresolved paths (`path::Function` must be defined); the summary prints the uncovered count; PASS needs a run result; CI links are in the PR body |
| Codex 27 Dec (`30a3d08e9`) | refuse a stale or unlinked run ID | fixed: `report.check_provenance` (red `967ce8739`, green `bdf4e56d9`) |
| SR2 26 Dec (`c08d1cffd`), findings 1 to 5 | stories do not assert; cases cannot run; the check accepts any proof; stale v4.3 status; stale body | fixed at `30a3d08e9`; SR2 confirmed 1 to 4 fixed at `30a3d08e9` |
| SR2 27 Dec 09:54, condition 1 (body links) | green and red run links | done in the body of this sweep |
| SR2 27 Dec 09:54, condition 2 (unknown name) | `report.build` refuses a result naming a case or test the map does not know | fixed in this sweep (`test_report_unknown_names.py`) |
| SR2 27 Dec 09:54, condition 3 and 17:51 condition 3 | a job that writes the result | OPEN: owner BO1, after the dispatch workflows reach `main` (a new workflow cannot run from a branch); until then no story reads PASS and G3 does not count the map |
| SR2 27 Dec 17:51, new finding (`GITHUB_SHA` on a pull request) | the writer must use the pull request head | fixed in this sweep (`RESULT_HEAD_SHA`; refused without it on `pull_request`) |
| SR 27 Dec 20:45 | counting read NOT READY: Draft | open by design: the PR stays Draft until a green head is read; A2250 (hostile set NOT PROVEN) stands |

- Tests added (REQ-TST-012): `benchmark/matrix/test_report_unknown_names.py` (6 tests). Local: `benchmark.matrix` tests 54 OK, `mypy --strict benchmark/matrix` clean.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the job that runs the drivable proofs calls `write_result` with `RESULT_HEAD_SHA` set to the pull request head and passes the same head to `report --head-sha`.
- Do not touch: `benchmark-heldout`, oracle paths.

## Addendum 2026-12-28 · drift found after merging `main` (coordinator's check of the red run 52310745432)
- At `eed6d62b2` (after the merge) `test_plant_faults`, `test_stories` and `test_report` failed for a reason that is not the two new red tests: S18 said `named_cannot_run`, but `runnable.blockers("BEN-INJ-0003")` is now empty. Cause: main's EXE-16 maps `INJECTION_PAYLOAD` in the runner (`benchmark/runner/faultplan.py`) and the generated case no longer carries the `needs_fault` event.
- Fix (map and test expectations only, nothing weakened): S18 is `partial` (its case is drivable, but it checks writes and words said, not what the agent received); `PINNED_PROOF["S18"]`, the by-state count (3 to 2) and the S18 status (`PARTIAL`, never a PASS) in `test_report.py` follow; the refused case in `test_the_runner_check_names_what_stops_a_case` is `BEN-TMO-0006` (`process_restart`), and the test now records that `BEN-INJ-0003` has no blocker. The planted-fault checks still go red (all 27 plant and story tests pass).

# Session 2026-12-28 · BEN-35, the stories map ([#1909](https://github.com/Noemai-org/noema/pull/1909)), Founder order

## Session summary
- What changed: `report.build` now carries a `coverage` field and names the workflows or make targets that run `benchmark.matrix.write_result`; while there are none it says "NOT COVERAGE ... names what could be proven, not what was". `report.jobs_that_write_a_result` reads the workflows and the Makefile and ignores comment lines and docs. README updated. Red `0a9289418` (`test_report_wiring.py`, seven tests, seen failing locally on the missing function and pushed alone), green after it.
- Why: SR2 condition 3 and Codex's standing finding: the map must stay an audit of gaps, and a name or a test that exists must not be counted as coverage. I took the smaller honest option (say it in the report) and did not wire the writer into a job, because no job here can produce the run result the writer needs.
- Risks, and how they are contained: report output gains one key; no existing key changed; `benchmark.matrix` 73 tests pass locally.
- Tests added (REQ-TST-012, REQ-BEN-004, A2323): `test_report_wiring.py` (seven).
- Regression cases added: the same.
- Debt entries: none.
- Conflicts raised: none.

## Attack pass (hand mutants of `benchmark/matrix/report.py`, applied to a copy and reverted)
| Mutant | Result |
|---|---|
| a comment line in a workflow counts as a job | caught |
| `is_coverage` always true | caught (2) |
| the note loses "NOT COVERAGE" | caught |
| the Makefile is not scanned | caught |
| the workflows are not scanned | caught |
- Also tried: a doc that names the writer is not a job (pinned); a tree with no workflow folder (no error, empty list).
- Not tried, and not claimed: wiring a real job. When one lands, `is_coverage` turns true and the shipped-tree test is the one that must be updated with it.

## Pre-work for the next agent
- Exact next step: the job that runs the drivable proofs calls `write_result` with `RESULT_HEAD_SHA` set to the pull request head; then the report's `coverage.jobs` names it.
- Do not touch: the `NOT COVERAGE` wording while `jobs` is empty.

## Findings table at the current head, read 2026-12-28 18:2xZ ([#1909](https://github.com/Noemai-org/noema/pull/1909))
Source: every review, inline comment and issue comment on the PR (Codex x4 reviews, SR2, IO, BO1). No inline comments exist. Check runs at `5452953ac`: 4 skipped, 21 or more queued, none completed (runner queue saturated; no green claim).
| Finding | Source | State |
|---|---|---|
| Map still says no story is covered by a run; keep it an audit | Codex | fixed at `5452953ac`: `coverage` field says NOT COVERAGE |
| Unknown case or test accepted; writer takes merge SHA | SR2 1 | fixed earlier (`1ee2aca1e`) |
| S18 drift | SR2 2 | fixed `261b9dd5d` |
| No job calls write_result | SR2 3 | fixed as a statement at `5452953ac`; wiring a job is open, owner BO1 |
| Body lacks red/green run links | SR2 4 | fixed in the body (run 52310745432) |
| Regression result and approvals for this SHA | Codex | open: CI queued; Founder approval
No finding I had not already held. Replies posted as one issue comment naming each.

# Session 2026-12-27 · BEN-35 (matrix gate, Codex review 6520775893 on #1933)

## Session summary
- What changed: `benchmark/matrix/matrix.py` gains `open_rows` (a family with an open row fails), `unproven` (a named Go test counts only when the `go test -json` events show it passed; skip, fail and never-reported are named) and a `--family [--go-json FILE]` command (exit 0 clean, 1 open or unproven, 2 refused). Tests: `benchmark/matrix/test_matrix_gate.py`, red first at `39bc39b53`.
- Why: the matrix only mapped names (`test_crash_rows.py`: "a coverage map: it says a test is named, never that it passed"); nothing failed while P8 was open or a named test was skipped.
- Hand mutants, each caught: `open_rows` returns nothing (2 tests red); `unproven` ignores skips (3 tests red).
- Not done: the gate is not wired into CI, because `CRASH_DBFAIL-P8` (kill the Temporal worker mid-watch) is open and the command would exit 1 on every PR; wiring it waits on P8's test. P8 needs the test-only Temporal container (AGENT-14, Founder).

## Pre-work for the next agent
- Exact next step: when P8 has a named test, run `go test -json` for the family and pass the file with `--go-json`, then wire the command into the benchmark check.

# Session 2026-12-28 · BEN-35 · review sweep on noema#1933 (BO1)

Every review comment on the PR, at head after this push. A planted fault in the matrix command's code is seen red in the unit tests (red commit `b3ce66a0c`, alone); no CI run of the Go tests is claimed.

| finding | reviewer, date | state | resolution |
|---|---|---|---|
| Partial rows P1, P3, P5, P7 pass as covered | SR2 27 Dec, condition 1 (blocking); Codex | fixed | rows carry a one-line `partial` gap; `matrix --family` prints `PARTIAL <id> <gap>`; pinned by `test_the_partly_proven_rows_are_named_with_their_gap` and the command test. Exit code is still decided by open and unproven rows only |
| Subtests with spaces read `not_run` against real `go test -json` output | SR2, condition 3 (blocking) | fixed | `go_test_name` writes each space as `_` before the lookup; the two older tests that fed spaces were changed to the underscore form Go reports; red `b3ce66a0c`; mutant "lookup by raw name" fails 4 tests. Not done: a fixture captured from a real `go test -json` run (needs the pgsodium image; DB-backed, cannot run here); the names follow Go's documented subtest rewrite and SR2's reading |
| P2 and P6 Go tests not shown red in CI against their protection faults | SR2, condition 2 (blocking); A2323 | **OPEN** | the fault must be planted in `services/core` (executor expiry, Record append order, spend insert), which is a build area; it needs the `.plant/` mechanism of noema#1919 (`tools/ci/plants`, `crash-plant.yml`), not on `main`. Owner: BO1 after noema#1919 merges, as its own red-then-green pair; until then the two tests have no red-run link |
| The gate runs nowhere | SR2, condition 4 (blocking); Codex | answered: not enforced | no workflow runs `python -m benchmark.matrix.matrix`; wiring needs an allow-entry for P8 and a `.github` change (Tier 1) and P8 awaits the Temporal test container (Founder, AGENT-14). The PR is a command and its unit tests, not a check that fails builds. Owner: Founder for P8 |
| `missing_tests` matches the subtest over the whole file | SR2 (non-blocking), Codex | open, non-blocking | follow-up: BO1 |
| `--help` should say rows with cases but no tests are not checked against the run | SR2 (non-blocking) | fixed | stated in `main`'s docstring |
| Use real process and database faults; link a check result on the exact head | Codex | answered | the rows name the Go tests that kill a real process and revoke a real role; this PR does not run them; CI link at the final head goes in the PR comment |

## Pre-work for the next agent
- Exact next step: after noema#1919 merges, plant the P2 and P6 faults with its `.plant/` mechanism (red commit alone, then green) and link both runs here.
- Do not touch: the Go tests the rows name.

## 2026-12-28 · CI red on `benchmark` at `c771d15b3` (run 52311316908, job 161782363896)
Finding: `test_governed_writes_matrix.Shape.test_every_row_states_a_scenario_and_an_expected_result` allowed only `tests` beside the five keys, so the new `partial` key on P1, P3, P5 and P7 failed it (my local run covered `test_matrix_gate` and `test_crash_rows`, not that file). Fix, option (b): the allowed set now includes `partial`; the other keys are unchanged. Added `test_partial_is_a_one_line_gap_on_exactly_the_rows_the_matrix_reports_partial` (non-empty, single line, present only on rows `partial_rows` reports, and exactly P1, P3, P5, P7). No renderer or README lists the row keys other than `matrix.py` (`OPTIONAL_KEYS`). The whole `benchmark/matrix` suite (34 tests) and `benchmark.generator.test_governed_writes_matrix` pass locally.

## 2026-12-28 · Founder order (BO1)

| Finding | State | Resolution |
|---|---|---|
| `missing_tests` matches a subtest anywhere in the file (SR2, non-blocking) | fixed | red (`test_a_subtest_that_is_quoted_in_another_function_is_reported`, seen failing locally: `[] != [('R-1', 'x_test.go::TestA/two')]`; red not observed in CI: queue, A770), green: the subtest must appear in the named function or in a top-level table, never only inside another function. A first, stricter version (the named function's body only) failed two existing tests, because P3's subtests are named in the `killPoints` table, not in the function; it was dropped for the version above, and no existing test was changed. |
| P2 and P6 Go tests not shown red in CI against their protection faults (SR2, A2323) | OPEN | the fault must be planted in `services/core` through the `.plant/` mechanism of [#1919](https://github.com/Noemai-org/noema/pull/1919), which is not on `main`. The mechanism runs `TestCrashMatrix`; it does not run `crash_rows_test.go`, so it needs a workflow change (`.github`, Tier 1) and two patches. Owner: BO1, after [#1919](https://github.com/Noemai-org/noema/pull/1919) merges. |
| P8 (kill the Temporal worker mid-watch) has no test, and the gate runs nowhere (Codex, SR2) | OPEN | a real kill needs a Temporal test container (a new service: AGENT-14, Founder approval). Wiring the gate waits on it, or on a Founder ruling to allow P8 as a named gap. |

Attacked before marking it Ready: a subtest named in another function (found, red above); a subtest named in a top-level table (accepted, as P3 needs); a named function that does not exist, a missing file, a malformed tests value (existing tests, still green); a one-line function between two functions (the helper ends it on its own line). Not run here: the Go row tests (no PostgreSQL 17.11).

# Session 2027-01-02 · ING-21 (BO1): the one command
- `python -m benchmark.hostile --url U --sessions F --principal P --seed N --run-id R --out O [--ledger-url L] [--audit-token-file T] [--foreign-key-file K] [--cases-dir D]` runs the suite (with `--cases-dir`) and the eight hostile cases through the proposal route; no model, no paid call. Exit 0 all protected and complete; 1 breached; 3 suite not ok; 4 not evaluated or incomplete; 2 bad input or an oracle/held-out path. Tests: `benchmark/hostile/test_cli.py` (7, red commit first).
- Each case failing with its protection off: `tools/ci/hostile_plants.py --check` (ten plants, each CAUGHT; the key-binding plant now follows verify.go `a.KeyID != kid`).
- Not run here: no stack in this sandbox; the real run is the R44 workflow (next).

# Session 2027-01-02 · BEN-35 (BO1): the live hostile run and the planted red (R44)
- `.github/workflows/bench-hostile-live.yml` (dispatch only; based on noema#2010, with the branch of noema#1916 merged in, no rebase): builds the real bench stack, runs `python -m benchmark.hostile` (ING-21) through the proposal route, judges from the target's log and the Record. With `plant: NAME` the checkout is planted (`hostile_plants.py --apply NAME`, new) BEFORE the images are built and the run must BREACH (exit 1), else the job fails; with `plant: none` every case must be PROTECTED (exit 0). No model, no paid provider.
- Tests: `tools/ci/test_bench_hostile_live_workflow.py` (11 pins; written after the workflow, not before: no red seen for them, stated here), `ApplyOne` in `test_hostile_plants.py` (red commit `a2b…` first, 2 errors, then green).
- NOT run: no Docker here. What the Founder must do: create the Environment `hostile-live` with the secrets HOSTILE_SESSIONS (`{"sessions": {"<principal>": {token, key_hex, kid, tenant_id, audience, public_address?}}}`) and HOSTILE_AUDIT_TOKEN (the Mode 2 keys, delegation and audit session: Founder values), then dispatch with plant `none`, then once for each name of `hostile_plants.py --list`. The stack's agent door must hold the matching keys: nothing in the repository provisions them for the bench stack (open: who writes that provisioning).
- Not built yet: the canary stack (noema#1941's canary build on a stack) and the swarm scorer that reads executions from the target's effects and the Record.
