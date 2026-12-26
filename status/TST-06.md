# TST-06 · chaos subset as a required check, full matrix nightly

# Session 2026-12-26 · TST-06 · BO1 fork (A2295)

## Audit (AGENTS 3a), at `origin/main` f2bb86cd5
| done_when / part of the row | What `main` satisfies | Missing |
|---|---|---|
| Four crash points | `services/core/adapters/outcome_e2e/crash_test.go` `TestCrashMatrix`: the first four `killPoints` are the REQ-TST-008 points (before spend commits; after spend before dispatch; after dispatch before the response; target commits and the response is lost). Run today only inside the core test shards | no separate check that names them |
| One fault per proxy family | `benchmark/hostility_proxy/internal/proxy/ten06_test.go` `TestTEN06...` prints `TEN_RESULT id=TEN-06 ... families=5`; `hostility-proxy.yml` runs it, but only when the proxy changes | not run on a Trust, Execution, Outcome, Evidence or adapter change |
| Required check on merges touching Trust, Execution, Outcome, Evidence Layer, adapters | no workflow | `.github/workflows/chaos.yml`, job `chaos` |
| Under 15 minutes | n/a | `timeout-minutes: 15` on the subset job, held by a test; the measured time is read from the first CI run |
| Full chaos matrix nightly, run IDs recorded | `sec07-nightly.yml`, `record-verify-nightly.yml` are the pattern | `nightly` job: all crash points x3 and the whole proxy suite; run id in the summary and an artifact |

Not in this PR: the crash point after the verdict and seeded repeats (TST-05, another PR). The nightly runs the points that exist and will pick up new ones. "Required" is a branch-protection setting: the job named `chaos` is the check to require; this PR changes no protection (AGENTS 11).

## Session summary
- What changed: `.github/workflows/chaos.yml` (Tier 1 path), `tools/ci/test_chaos_workflow.py` (9 tests), this file.
- Why: REQ-TST-009, G3 checklist item (A2295).
- Risks: the subset adds a DB image build (~minutes) to merges in scope; the 15-minute bound is a timeout, so a slow runner fails the check rather than passing late. The crash tag is never passed to an image: a test scans every Dockerfile and deploy compose file.
- Tests added (REQ-TST-009): red `tools/ci/test_chaos_workflow.py` (7 of 9 failing, no workflow); green after the workflow. Hand mutants killed: timeout 20, pass count 3, families 4, `pull_request_target`, run-id line, cron removed, subset ungated, aggregator `if: success()`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.
- Not claimed: a CI run. The first run on this PR's head is the evidence; the nightly's first run id is recorded in the daily note after it fires or is dispatched.

## Pre-work for the next agent
- Exact next step: read the first `chaos` run on the merged head; if the subset exceeds 12 minutes, ask IL to trim, never raise the bound. After merge the Founder or IL sets `chaos` as a required check.
- Files to read first: `.github/workflows/chaos.yml`, `status/TST-05.md`.
- Do not touch: thresholds, the bound of 15, the crash-point assertions.
