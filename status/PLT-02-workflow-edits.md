# Session 2026-12-29 · PLT-02 · IL (A2404, A2381 item 4)

## Session summary
- What changed: `.github/workflows/bench-g1-stack.yml` gets a `journeys` mode; `.github/workflows/core-frozen-diff.yml` runs on `edited` (a retarget); one new test file `tools/ci/test_core_frozen_diff_workflow.py`. The branch of noema#1358 (the journeys tests, `journeys_summary.py`) is merged in, so that PR is carried here.
- Why: noema#1358 had the red for the journeys mode and no workflow change; noema#1608 showed that a retarget does not re-run core-frozen-diff (the run read `BASE_REF` of the old base and listed 1803 files).
- Journeys mode: `BENCH_OVERLAY` is the real-core overlay instead of the reconstruction viewer; the stack starts with `BENCH_COMPOSE` given on the make command line (ui/journeys/README.md step 3); the runner gets the manifest's cases and the frontend's synthetic webhook bodies; the J1 to J8 browser run follows fresh tokens and keeps its raw output in `$RUNNER_TEMP`; the record-access file is not scanned; the Result passes only when the cases ran and the browser passed, and says it is not evidence for G1.
- Risks: a real-stack run is not made here (no Docker). The `edited` trigger re-runs on every title or body edit; a job-level skip would show a skipped run over an earlier red, so none is used.
- Tests added: noema#1358's `test_g1_journeys_mode` (7) now pass; `test_core_frozen_diff_workflow` (3; REQ-TST-011). Red seen locally: 7 and 2 failures. Red not observed in CI: queue (A770).
- Regression cases added: none beyond the tests. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: `workflow_call` and a pair mode for `bench-stack-suite.yml` (A2404), then the oracle mount check (BEN-38.md row "Symlinks and alternate mounts to the oracle", owner IL).
- Do not touch: the branch of noema#1975 and noema#1358 (merged in, not edited).
