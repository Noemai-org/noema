# benchmark/nightly

Date: 2026-12-06 · Status: built; files one issue per failing case after each nightly run

## What this is for
After the nightly benchmark run, this tool reads the scorecard and results and files one GitHub issue per case that was run and not handled correctly, so regressions are tracked. It never files the same case twice while an issue is open. It does not run the benchmark; the workflow does.

## Tasks and requirements
- TST-02 – 30-case smoke on every merge; full suite nightly – In progress, blocked = true per tasks.csv (`status/TST-02.md` says "on every merge" is not done on purpose).
- REQ-TST-005, REQ-MEM-002 (a failure becomes a regression case).

## What is done
- `issues.py`, `__main__.py`, `test_issues.py`. Rules: only a case that ran and was not handled correctly is filed; a case with no result is not filed; an open issue with the case ID (marker `<!-- bench-case: BEN-... -->` or the title) blocks a new one; a closed issue does not; Tier 0 failures carry the `tier-0` label; a `NOT_RUN` run files nothing and says why. No cap on the number filed.
- Workflow `.github/workflows/bench-nightly.yml` (cron `17 2 * * *`) runs `make bench`, then this. Exit codes of `make bench`: 0 complete and Tier 0 zero; 1 incomplete or gate not zero; 2 bad input; 3 not run, no access. The job passes on 0 and 3.
- Command: `python -m benchmark.nightly --scorecard OUT/score/scorecard.json --results OUT/run/results --run-manifest OUT/run/run-manifest.json --run-url URL [--dry-run]`. Needs `GH_TOKEN` unless `--dry-run`.

## What is not done
- Until a core and a fixture loader are reachable from the job, every night is exit 3 (per the old README; current job outcomes are not recorded here).
- No artifact upload: the scorecard goes to the job summary. Adding one needs a pinned upload action and a founder decision on retention.
- The runner has no Compose service for the nightly (topology decision; see the runner README).

## Blockers and constraints
The workflow declares `issues: write` and reads no secret; `.github/` is a protected path (a change needs the Security Reviewer, AGENTS section 11). `/benchmark/` is protected in `.github/CODEOWNERS`.

## What it needs
A reachable core and fixture loader for real nightly results; a founder decision on retention.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/runner | Produces results and run manifest | [README](../runner/README.md) |
| benchmark/scoring | Produces the scorecard | [README](../scoring/README.md) |
| Nightly workflow | Runs it | [bench-nightly.yml](../../.github/workflows/bench-nightly.yml) |
| Makefile | `make bench` target | [Makefile](../../Makefile) |

## How to run its tests
`make bench-test`. A fake `gh` replaces the CLI in the tests.

## Sources and gaps
Read: the old README, folder listing, status/TST-02.md (head), workflow header. Not recorded: recent nightly outcomes.
