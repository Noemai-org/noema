# PLT-13 · the A941 check for stranded stacked merges

Owner: HO (A1979). Ruling: option A of docs `CR-2026-12-23-a941-nonmain-merge-check` (A1838); one workflow under `.github/`, read by SR3 (A2001). The task ID is proposed in docs#433 and is not in `tasks.csv` yet; the change request names no PERD requirement, so the Steward picks the one the plan needs.

# Session 2026-12-24 15:30 WAT · PLT-13

## Audit against the change request
| Item | On `main` `6b290025f` | Built here |
|---|---|---|
| A merge into a base that had already reached `main` opens one `governance` issue | nothing: `main-merge-audit` reads arrivals on `main` only, `pr-base-guard` is red on every stacked pull request | `tools/ci/stacked_merge_audit.py` `evaluate`; test `test_a_merge_into_a_base_that_had_already_reached_main_opens_one_labelled_issue` |
| No finding when the base is open, or goes on in another open pull request | nothing | `test_the_base_is_still_open`, `test_the_base_branch_goes_on_in_a_second_open_pull_request` |
| A pull request merged into `main` is ignored | nothing | the workflow's `if` and `test_the_child_was_retargeted_to_main` |
| One issue per stranded pull request | nothing | `reported`; class `Dedupe` |
| `workflow_dispatch` is a dry run | nothing | `test_no_value_of_the_event_is_written_into_a_command_and_a_dispatch_is_a_dry_run`, `test_a_dry_run_opens_nothing` |
| Read-only token plus `issues: write`, no secret | nothing | `test_it_holds_the_least_permissions_and_no_secret`; the reviewed grant is in `check_workflow_permissions.py` |

Differences from the change request, both on HO's brief: the script is Python in `tools/ci` with its tests beside it (the change request says `.github/tests/`), so its tests are wired in `safeguards.yml` like every other `tools/ci` test (`test_safeguards_wires_every_ci_test.py` requires it).

Overlap (AGENTS section 3b): `safeguards.yml` and `check_workflow_permissions.py` get one step and one entry; the other files are new.

## Red and green
- Red: `a8a046d0b`, the tests, their wiring and a stub that finds nothing.
- Green: the commit after it. Its CI is in the pull request.

## Adversarial QA
- **Hand mutants: 34 of 34 caught.** Two survived the first run (a zero pull request number, a missing token: the run failed anyway, at the network); the test now also asserts that they are refused before any request.
- **Real data, dry run on 24 Dec 2026:** noema#1163 is a finding (its base's pull request noema#1203 was merged at 02:57:35Z, the child at 03:39:02Z). noema#1579 and noema#1581, which the change request names, are not: their merge commits did reach `main`. noema#1528 was merged into `main` itself; noema#1689 is not merged.
- **Boundary cases:** the base merged before, in the same second as and after the child; the base deleted; the child retargeted; the child closed without a merge; a branch of the same name in a fork; 250 pull requests, 230 commits and 200 issues over several pages; a list that never ends; every kind of wrong answer at every step.
- **Try to break it:** the names are data (quoted in the request, cleaned in the issue, no mention possible outside backticks); the code that runs is the default branch's, not the pull request's; no event value is written into a command; an issue that comes back without its label fails the run, because the next run could not find it.

## Limits
- It reports after the fact and cannot stop a merge.
- GitHub reads the workflow file from the pull request's own branches. A stack cut before this check reached `main` does not run it until it merges `main` in. A dispatch evaluates any pull request by number.
- A base whose own pull request was merged into another stacked branch, not into `main`, is not a finding: option A names `main`. The log says so.
- A pull request from a fork gets a read-only token, so a finding there fails the run red instead of opening an issue.

## Session summary
- What changed (PR links): the pull request of branch `chore/a941-stranded-merge-check`.
- Why: A941, A1838, A2001.
- Risks, and how they are contained: a workflow that may open issues. It runs reviewed code, reads metadata only and holds no secret.
- Tests added: `tools/ci/test_stacked_merge_audit.py` (29).
- Regression cases added: noema#1163's shape (`STRANDED`).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR3 reads the pull request. After it merges, AGENTS section 11 gets one sentence naming the check (a docs pull request with its own decision record).
- Open questions (owner): the PERD requirement (the Steward).
- Files to read first: the header of `tools/ci/stacked_merge_audit.py`.
- Do not touch: the checkout `ref` of the workflow.
