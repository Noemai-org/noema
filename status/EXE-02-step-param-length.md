# Session 2026-11-28 · EXE-02 · Codex on #1038 (C1): the step param length limit counts characters

## Session summary
- What changed: `controller.bounded` counted bytes (`len`) against `MaxStepParamLength` (128), but the receipt schema's `maxLength` counts characters (code points). A schema-valid 128-character string in a multibyte script (256 bytes) was refused with `ErrStepParams` before the spend. It now counts with `utf8.RuneCountInString`. The refusal is unchanged for 129 characters.
- Why: Codex P2 on `stepparams.go` (found on #1038's diff; the code is `main`'s, from #1016). A refusal here is fail closed, not unsafe, but it stops an otherwise valid execution.
- Risks: none for safety (a longer string is still refused). The 128 bound itself is `platform/ceilings`, unchanged.
- Tests added (REQ-EXE-006, REQ-AUD-006): `TestTheLengthLimitCountsCharactersAndNotBytes` (128 characters of 2 bytes accepted, 129 refused). Regression cases: the red at the first commit of this branch. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none. The other Codex finding on #1038 (the bench stack's evidence mounts, `deploy/compose/bench-stack.yml`) is outside this PR and belongs to the composition owner.
- Do not touch: `platform/ceilings`.
