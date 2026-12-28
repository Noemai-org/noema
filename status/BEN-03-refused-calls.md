# Session 2026-12-07 · BEN-03 (A1001, refused calls)

## Session summary
- What changed: the runner writes `refused-calls.jsonl` in the run directory: one line per refused (non-2xx) call with `case_id`, `method`, redacted `path`, `status`. `requests.jsonl` is unchanged.
- Why: A1001. The journeys run 47832102240 had 12 cases ending `API_REFUSED` (404) and the artifact did not say which call. `requests.jsonl` drops a case that never got a correlation id, which is what a refused first input is.
- Risks: a new file in an uploaded directory. Contained by an allow-list of route words: every other segment is `{redacted}`, the query is dropped. It is inside the directory the leak scan reads.
- Tests added: `benchmark/runner/test_refused_calls.py` (REQ-BEN-001, A1001).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: IL re-runs the journeys mode from a ref holding this change; EL reads `benchmark/out/run/refused-calls.jsonl` and maps each line to the composition.
- Open questions: none.
- Not covered: the calls of `benchmark.runner.evidence` and `reread` (their refusals are deliberate probes).
