# Session 2026-12-25 · BEN-40, BEN-41 · IO: the suite on the bench stack, from saved recordings (A2141)

## Audit (AGENTS §3a, §3b)
| Item | What `main` has | Missing |
|---|---|---|
| Run the 327-case suite and the 74 B6 cases on the bench stack (#1620, #1627 need it) | `bench-suites.yml` runs `make bench-evil|full` on a bare runner: it brings up the host's `make reset` and `model-bench-up` stack but has no IdP token, mock-case credential or runner wiring (the G1 and GW1 workflows run the runner INSIDE the stack with them). Its runs on `main` failed (50348063036, 42366060983). `bench-g1-stack` runs five G1 cases; `bench-gw1-stack` the ten gw1-v1 cases. | A dispatch workflow that runs `python -m benchmark.suites run evil|full` inside the stack's runner on the replay model, on the synthetic clock with the lease keeper (a long run needs it, A1248). |
| Overlap | `git diff origin/main...origin/<branch>` of the open PRs that touch `.github/workflows/`: none touches `bench-stack-suite.yml` (new file); `safeguards.yml` has one word added to an existing line, the same line other IO PRs append to (merge by hand if needed). | |

## Choice
A new file, not an extra mode of `bench-g1-stack` or `bench-gw1-stack`: those two carry the G1 and GW1 evidence (their Result steps require the package, the recovery re-reads, leg B and the replay of ten or five named cases), and a third mode would have changed every one of those conditions on workflows that are evidence. The new workflow reuses their pieces unchanged: `tools/ci/gw1_synthetic_step.sh` and its keeper, `tools/ci/g1_leakscan.py` and its allow file, the same three Compose files as the G1 stack.

## No secret, no paid call (proved from the workflow's text by tools/ci/test_bench_stack_suite_workflow.py)
- Triggers: `workflow_dispatch` only. `permissions: contents: read`; no job-level permissions; `persist-credentials: false`; no Environment; no `secrets`, `vars` or token.
- Every expression: `inputs.{suite,run_id,max_body_bytes,job_timeout_minutes,suite_bound_seconds}`, `github.run_id`, `github.sha`, `steps.{run,logs,scan}.outputs.*`.
- Environment names the file uses: BENCH_MAX_BODY_BYTES, GIVEN_RUN_ID, SUITE, SUITE_BOUND, JOB_MINUTES, CGO_ENABLED, GW1_STEP_BOUND_S, GITHUB_RUN, COMMIT, CODE, RUN_ID, SCAN, COLLECTED (all from the inputs above), the runner's own GITHUB_ENV, GITHUB_OUTPUT, GITHUB_STEP_SUMMARY, GITHUB_SHA, GITHUB_RUN_ID, RUNNER_TEMP, and REAL_EPOCH and REAL_UP0 (clock readings).
- `make bench-images` and `make bench-up` run `deploy/compose/secrets_local.sh`, which makes throw-away random local files under the git-ignored `deploy/compose/secrets/`: nothing stored is read.
- The model is `deploy/compose/bench-model.yml`: `NOEMA_MODEL_PROVIDER_PROFILE: "replay"`, answers from the recordings the stack mounts read-only, holds no provider key. Only the three G1 Compose files are named; no live-compile workflow is called; nothing writes a recording.

## Not done, and why
- NOT DISPATCHED (the brief). Not run anywhere: this sandbox has no Docker, so the YAML is checked by its tests and the repo's workflow checks only.
- The replay recordings are of the G1 compile run: a case outside them is refused by the stack and scored as such. The workflow says so in its summary. Whether the 74 or 327 cases can complete on the replay model is unknown until it runs; a non-clean score fails the job honestly.
- The stack has one tenant and one pack (`ten_alpha`, `fin@1`), as the G1 stack has: cases for the `acct` pack or other tenants (as GW1 provisions) are refused at pack admission. Open question for the Benchmark Owner: whether the suites need the GW1 tenants and the Vellum targets.
- The bounds (job length, call bound) and the body limit are required inputs with no default (AGENT-16); the person who dispatches gives them.

## Pre-work for the next agent
- Exact next step: SR reads `.github/workflows/bench-stack-suite.yml`, `.github/workflows/safeguards.yml`, `tools/ci/test_bench_stack_suite_workflow.py`; then the Founder approves; then the single dispatch (IO), `suite=evil` first.
- Do not touch: the replay recordings, the G1 and GW1 workflows.
