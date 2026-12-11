# BEN-37 · metrics and scorecard

# Session 2026-12-05 · BEN-37 slice 1

## Session summary
- What changed: `benchmark/governed/` (metric arithmetic, claim lines, 6 tests).
- Why: REQ-TST-013, AGENT-18; plan revision 3 section 9.
- Risks: the observation shape is this module's own; nothing produces it yet.
- Tests added: REQ-TST-013.
- Not done: extraction from reconstructions, wiring into the run-ID scorecard, the exposure figure, soak reporting. BEN-37 is not met.

## Pre-work for the next agent
- Exact next step: build observations from `reconstruction` events once the A870 event types are emitted.
- Open questions: none.
- Do not touch: the frozen scorecard contract without a change request.

# Session 2026-12-06 · BEN-37 · gate_trips (A923, SR)

- The zero lines are the five A871 gate names; each observation carries `gate_trips` (a count per gate, one trip per dispatch). The seven plan-section-9 line names are gone from this module.
