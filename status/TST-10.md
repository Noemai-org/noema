# TST-10 (real ID from the Steward, A1439; it was provisional TST-08, which is C2's portability task) · the flaky whole-core compose test

State: In review (PR below). Owner: IL.

# Session 2026-12-17 17:10 WAT · TST-10 (was provisional TST-08)

## Session summary
- What changed: `services/core/cmd/core/compose_full_test.go` only. Red `d17c9de89`, green in the next commit.
- Test: `TestTheWholeCoreComposesWithEverySettingAndSeamAndReadyzReportsNoGap` (A1172; REQ-TST-001, AGENT-11, plan §12 "a flaky test is a bug").
- Reproduction: commit `54100666a` (origin/main), 4 cores, 8 busy loops (`while :; do :; done`) beside it, the test binary run 40 times at GOMAXPROCS 1 and 4 (80 runs): **5 failed** (`/readyz is 503 ... recovery: startup pass failed`), 0 in the quiet package run. No random seed in this test; the "seed" is the scheduler.
- Root cause: the test composes the whole core with the real Postgres reader of idle investigations, and the test machine has no database. The recovery startup pass (a goroutine started by `newProcess`) therefore always ends in failure. The test accepted only `startup pass not finished`, so it passed only when `/readyz` was read before that goroutine had ended: a timing assumption. Under load the goroutine finished first and `/readyz` said `startup pass failed`.
- Case that shows the cause (red): the same test with `<-p.Surfaces.Recovery.Done()` before the read, which is the loaded order made deterministic: fails every time.
- Fix: no sleep, no retry. The test gives the composition a reader that lists no idle investigations (`d.Surfaces.Recovery = &sfReader{}`, the existing seam and test double), so the pass ends by itself and successfully; it waits on the pass's own `Done()` channel and requires `/readyz` 200. The "not finished" allowance is removed.
- Same load after the fix: 120 runs, 0 failures.
- Risks: the test no longer exercises the real Postgres reader's construction path under `/readyz` (it never reached the database anyway); that belongs to the G1 stack, as the removed comment said.
- Tests added: none new; the one test is stricter. Regression case: the red commit's ordering is now the test's ordering.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads (Tier 1: `cmd/core`), then a Founder's approval. The Steward gives the real task ID; rename this file then.
- Open questions (Steward): the task ID.
- Files to read first: `services/core/cmd/core/compose_surfaces_recovery.go` (`Ready`), `compose_full_test.go`.
- Do not touch: noema#1524's branch (EL's).
