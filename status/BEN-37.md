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

# Session 2026-12-10 WAT · BEN-37 (BO): A1111, A1112, A1119

## Session summary
- What changed (noema#1461): main merged. INSUFFICIENT_EVIDENCE is refused safe, never a pass (A1111). The scorecard CLI reports each connector command's tier as the kit measured it and judges the writes above it (A1112). noema#1390 writes the kit's result file.
- Why: A1111, A1112, A1119.
- Probe red (A1119): not a test. The Fineract Gradle build got HTTP 429 from repo.maven.apache.org; the offline tests in that job passed. regression-link red: `gh api` got HTTP 504. No file of either was edited.
- Risks, and how they are contained: more cases now count as not handled (any that end INSUFFICIENT_EVIDENCE). Nothing is loosened.
- Tests added: `benchmark.scoring.test_refused_safe`, `benchmark.governed.test_tier`, `test_metrics.RefusedSafe`. Regression cases: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when a contract defines (or C2 confirms) the payload member that says a tier refused a write, add it to `benchmark/governed/tier.py` `TIER_REFUSAL_PAYLOAD` with its citation.
- Open questions (owner): which member that is (C2, noema#1474 and A1114).
- Files to read first: `benchmark/governed/tier.py`, `services/core/execution/controller/tiergate.go`.
- Do not touch: the vellum probe or its workflow (A1119).
