# .github/scripts

Date: 2026-12-06 · Status: built and in use; the decision logic of the main-merge-audit workflow

## What this is for

`main-merge-audit.js` is the code behind the `main-merge-audit` workflow. Each time something arrives on `main`, it checks whether a pull request with an independent approving review was behind it, and opens a `governance` GitHub issue when none was. It exists because branch protection is not yet on. The workflow loads this file through `actions/github-script`, and the offline tests in [`../tests/`](../tests/README.md) load the same file, so the tested code is the code that runs.

## Tasks and requirements

- GOV-22 – Branch protection on docs, brain and noema – tasks.csv says In progress, blocked (the file header names GOV-22; this audit is the stand-in until protection is on)
- AGENTS.md section 11 ("a red `pr-base-guard` is never merged past, and a `governance` issue from `main-merge-audit` is resolved before the next merge"). The code cites no PERD REQ or SoT ID.

## What is done

- An arrival is a merge commit of a pull request, or each commit of a direct push. Four rules can fire: `no_pull_request`, `no_approval`, `author_approval_only`, `stale_approval`.
- An approval counts only from an account of type `User` other than the pull request's author, and only if given on the merged head. The latest state of each reviewer decides.
- One issue per commit, found by SHA among open and closed issues labelled `governance` or `governance-historical`, so nothing is opened twice. Skips are reported, never counted as passes.
- A `workflow_dispatch` run is a dry run.

## What is not done

- It reports after the fact. It cannot stop a merge, and anyone with write access can still push to `main` (the workflow header says so).
- It is to be replaced by real branch protection once the GitHub plan allows it (GOV-22, not done per tasks.csv).

## Blockers and constraints

- `.github/` is a protected path in `.github/CODEOWNERS` (both founders), and a change here is Tier 1 (AGENTS.md section 11).
- Only approvals from the two founder accounts named in the workflow header can satisfy the rule today.
- A new `github.rest.<ns>.<method>` call must exist in `../tests/fixtures/octokit-methods.json`, which a guard test checks.

## What it needs

- Workflow permissions `contents: read`, `issues: write`, `pull-requests: read` (set in the workflow).
- The branch protection decision (GOV-22).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `main-merge-audit.yml` | Loads and runs this script | [main-merge-audit.yml](../workflows/main-merge-audit.yml) |
| `.github/tests` | Offline tests of this script | [README](../tests/README.md) |
| `audit-tests.yml` | CI that runs those tests | [audit-tests.yml](../workflows/audit-tests.yml) |
| CODEOWNERS | Protection | [CODEOWNERS](../CODEOWNERS) |

## How to run its tests

`node --test .github/tests/main-merge-audit.test.js` (from `audit-tests.yml`). I did not run it.

## Sources and gaps

Read: the header of `main-merge-audit.js`, `main-merge-audit.yml`, `audit-tests.yml`, tasks.csv GOV-22. I did not read the whole script. Not recorded: a dedicated task ID beyond GOV-22.
