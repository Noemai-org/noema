# Session 2026-12-05 07:20 WAT · TRU-17

## Session summary
- What changed (PR noema#1184, stacked on noema#1176): slice 1 of TRU-17, `trust/finality.Decide`, the decision table over the lattice, finality and the exposure meter (pure function), with its tests.
- Why: REQ-TRU-014 (INV-32, INV-31); A859 and A860 put TRU-17 at Mon 7 Dec.
- Risks, and how they are contained: nothing composes the package yet; fails closed everywhere (unknown state, undeclared finality, unreadable or mismatched meter, a window not yet passed, an overflow); no Founder value in code.
- Tests added (REQ-TRU-014; INV-32, INV-31): 17 tests including a property test over every state, finality, time, meter and remedy; 15 of 15 hand mutants killed (one survivor was a redundant check and was removed).
- Regression cases added: elapsed time alone; the window's exact end; the envelope's exact edge; an overflowing sum; an unreadable or other-currency or overfull meter; a revocable declaration with no window.
- Debt entries: none. Conflicts raised: none; one reading said in the PR (INSUFFICIENT_EVIDENCE waits).

## Pre-work for the next agent
- Exact next step: `0052_exposure_meter.sql` (per-tenant row, read and updated in the spend transaction, never cached), the `EXPOSURE_RECORDED` event, the pack envelope field once CON-10 lands `pack.v2`, then the wiring in `trust/decide`, then CONFIRM with the approval packet hash inside the binding hash (CON-12).
- Open questions (Founders): FD-18 envelope values; whether INSUFFICIENT_EVIDENCE should wait or escalate.
- Files to read first: `trust/finality/README.md`, `trust/lattice/README.md`.
- Do not touch: `trust/lattice` (TRU-16, #1176).
