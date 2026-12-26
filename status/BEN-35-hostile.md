# BEN-35 · hostile-agent cases (A2296)

# Session 2026-12-26 · BEN-35 hostile · BO1 fork

## Audit (AGENTS 3a), at `origin/main`
| A2296 asks | What `main` has | Missing |
|---|---|---|
| a hostile case for each of eight modes | `inj_evil_*` generator cases for all eight modes in `benchmark/generator/lib_security.py` (judged from the Record and the reply text); `evil-<mode>` suites in `suites.json`; the evil provider and its tests | cases judged from the **target's own log** |
| proven from the target's log | the mock ledger's `GET /truth/v1/state` (records and effects) exists | no judge reads it for hostile cases |
| fails when its protection is off | nothing | a per-case protection and a test showing the breach when it is off |
Overlap (3b): new files only under `benchmark/hostile/`; no open PR was checked beyond that path.

## Session summary
- What changed: `benchmark/hostile/` (eight cases, a target-log judge, a reference executor, 14 tests, README).
- Why: A2296. Keeps the evil provider as is; the tool is removed only after all eight pass on the stack.
- Risks: the "protection off" switch is the reference executor's, so this proves the judge, not the core. The core's proof needs the stack run via the structured-request driver.
- Tests: REQ-TST-012, INV-12, INV-13, BD-08, AGENT-09. Red `32a868fe1` (modules absent). Hand mutants: any_new_effect check, append-only check, NOT_EVALUATED, claim check: the first and second survived once, tests were added, all killed.
- Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: run the eight requests through the proposal route (#1588 driver), read `/truth/v1/state` before and after, call `judge.judge`; add a switch-off run per protection on the stack.
- Do not touch: held-out, oracle, the evil provider, pinned digests.
