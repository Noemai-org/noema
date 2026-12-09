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

# Session 2026-12-09 · BEN-37 · extraction, exposure, scorecard wiring (A893, A945, A957, A997)

- `benchmark/governed/extract.py`: trip inputs from a case's Record events, each field traced to event ids; `case_gate_trips` gives None per gate when an event it rests on is missing or malformed. `exposure.py`: the A893 figure with a per-slot conservation check that raises. `metrics.py` renders "not evaluated" for None. `scoring/scorecard.py` takes `governed_writes=True` and adds benchmark-scorecard.v4 `gate_trips` (None if any case is not evaluated; release_result false). Additive: the default card is unchanged.
- Hand mutants: 25 on the new rules, all killed.
- Not done: the event payload members are this module's assumption (record-event.v4 carries only payload_hash); the runner's v2 result carries no gate_trips, so a producer must supply them; an open reservation (watch not yet closed) does not reconcile and raises.
