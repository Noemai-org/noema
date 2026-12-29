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

## Addendum, same day: workflow_call and a pair mode for bench-stack-suite.yml (A2404)
- `on:` is now `workflow_dispatch` and `workflow_call` with the same inputs plus `twice` (boolean, default false). A call takes the three limits as required inputs with no default; no `secrets` block; `permissions: contents: read` and the replay model are unchanged. The old assertions "dispatched by hand only" and "never workflow_call" are replaced by the ruling's (callable, same inputs, nothing else starts it, no other workflow is called); the secret, permission, expression, compose-file and pin assertions are unchanged except `inputs.twice` on the allow list.
- Pair: the `run` step is leg `<id>-a` under `replay-twice/a`; step `legb` keeps leg a's service logs, brings the stack down with its volumes, resets and starts it again (`reset_and_up`, as G1's leg B), qualifies the writes again and runs the same suite as `<id>-b` under `replay-twice/b`; step `pair` runs `tools/ci/bench_stack_pair_record.py`, which replays the two with `benchmark.replay --all` over leg a's own selection and writes `replay-twice.json` with `record()` of `benchmark.suites.replay_twice`. The Result step fails the job unless the pair is evidence. The pair record, both legs and both logs are scanned and uploaded only after a clean scan.
- Hand mutants (each caught): the pair script returning 0 for a non-evidence pair (2 failures); the Result step not gating on the pair (caught after the test was tightened to assert the gate line itself).
- NOT RUN: the workflow itself (no Docker here). A pair dispatch `suite: evil, twice: true` is the proof; it needs the Founder's three limits (A2400). `bench-suites.yml`'s `twice` input still says its stack legs are NOT RUN; changing it to call this workflow is a follow-up in a separate PR, not here (it is the bundle's file).
