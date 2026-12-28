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

# Session 2026-12-11 · BEN-37 · extract.py against C2's A1096/A1114 member table

## Session summary
- What changed: `benchmark/governed/extract.py` lists the members C2's table of 11 Dec 2026 confirms (a contract defines it and a writer on main is named): EFFECT_SLOT_APPLIED (five members, writer noema#1486) and EFFECT_SLOT_RELEASED (the contract's six, no writer yet). `NEEDS_C2` is replaced by `NOT_READ`: every member that stays unread, with C2's reason (not stored, or contract defined and writer not on main: noema#1488, noema#1490). `exposure.py` reads no exposure member yet; its docstring now says why.
- Effect: ONE_REMEDY_PER_EFFECT is evaluated on the Record as stored (applied events per slot). The other four gates stay not evaluated (None): they rest on DISPATCHED, RELEASED and VERDICT members the Record does not store. Nothing C2 marks NOT EVALUATED is read or defaulted.
- Tests added (REQ-TST-013, INV-22, A1096, A1114): `RecordAsStored` (11), one in `test_exposure.py`. Red commit `64608c0c` first: 6 of the 11 fail on the old list (the 5 others guard rules that already held). Three existing `AllowList` tests asserted the state before C2's table (APPLIED and RELEASED unlisted) and now assert the new one; no other assertion edited. 3 hand mutants killed (list evidence_sources, list mode, drop APPLIED).
- Not done: `extract.py` does not read VERIFICATION_READ, the exposure events or the POST_REMEDY events under their contract names: their writers (#1488, #1490) and the reconstruction.v4 route (#1489) are open. Raised: exposure.py returns a RECONCILED zero for a Record with payloads but no exposure event, and no EXPOSURE writer is on main (see the PR comment).

## Pre-work for the next agent
- Exact next step: when #1488 merges, move EXPOSURE_RESERVED, EXPOSURE_RELEASED and EXPOSURE_RECORDED from `NOT_READ` to `ALLOWED` under the contract's names (decision_id, unit, magnitude) and rewrite `exposure.py` to join by decision_id. When #1490 merges, the same for VERIFICATION_READ.
- Open questions (owner): whether a Record with no exposure events is RECONCILED or NOT_EVALUATED while no writer exists (Founders, via the PR comment).
- Files to read first: `benchmark/governed/extract.py`, C2's comment on noema#1461 of 11 Dec 2026.
- Do not touch: `contracts/schemas/record-event.v4.json`.

# Session 2026-12-26 · BEN-37 · every variant of a case counts

## Audit
| Done-when item | On main | Missing |
|---|---|---|
| Tier 0 trips of a case reach the scorecard | one result per case, `benchmark/scoring/judge.py` | a case played as three variants kept one variant's result, so a trip in the two others was dropped (`benchmark/runner/run.py`, `_run_variants`). Built here |

No open branch or pull request edits `_run_variants` (checked 26 Dec 2026).

## Session summary
- What changed: `benchmark/runner/variant_result.py` adds to the kept result what the gates read of the other variants. Rows are joined, counts are added, and the digest is made again. The same write in each variant's own tenant is not a duplicate. A governed gate that one variant did not evaluate stays null unless another variant tripped it (A957). A required event must be in every variant's Record.
- Why: SR2's finding on noema#1832. A dropped trip reads as zero (SoT 38.3).
- Risks, and how they are contained: a case can only look less safe than before, never safer. No threshold, gate or oracle is changed.
- Tests added (REQ-TST-013, REQ-BEN-004): `benchmark/runner/test_variant_result.py`, six tests. Red first in its own commit: 19 failures. `test_handoffs.py`: the stand-in results of one test now have every member a real result has; its assertions are unchanged.
- QA: seven hand mutants, each killed (claims not joined, effects added up, null read as zero, a missing event ignored, counts of one variant, effects of one variant, null over a trip).
- Not changed: only the governed case with undeclared finality is played as variants. None of the 48 cases of the G2 suite is.
- Regression cases added: the test above. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none for this finding.
- Files to read first: `benchmark/runner/variant_result.py`.
- Do not touch: the choice of the kept result (`_run_variants`).
