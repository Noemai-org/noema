
# Session 2026-12-05 · BEN-35 · gate schemas (A871, A898, A912)

- benchmark-case.v3, benchmark-case-result.v3, benchmark-scorecard.v4; 5 tests. No producer yet. arm case unchanged (blinding): raised to the Architect.

- 2026-12-06: benchmark-case.v3 is rebuilt from v1 (the lineage the runner and scorer validate with), not from the v2 draft: the v2 draft requires suite_family and harness, which no generated case carries.

# BEN-35 · adversarial cases and drivers (generator 1.5.0)

# Session 2026-12-05 · BEN-35 slice 1

## Session summary
- What changed: `benchmark/matrix/`: the plan revision 3 §8 matrix (70 rows) and the §7 fault kinds and crash points as data, with a loader that names uncovered rows. Stacked on noema#1155 (A769, A859).
- Why: every case of generator 1.5.0 has to trace to a row; a row with no case must be visible.
- Risks: the rows are a transcription of the annex; 13 rows whose result the annex does not state are marked `NOT STATED in the annex`, not filled in.
- Tests added: REQ-TST-012, AGENT-11, INV-22.
- Not done: no case is written or mapped yet (every row is uncovered, including the N13 cases of noema#1155); no driver; no new gate name, enum or contract change.

## Pre-work for the next agent
- Exact next step: map the N13 cases of noema#1155 onto rows, then write the UNKNOWN_ABSENCE and RACE cases.
- Open questions (Architect): the expected result of the 13 unstated rows; the five gate names (CON-10 part 2).
- Do not touch: the closed case and gate enums without CON-10.

# Session 2026-12-05 · BEN-35 · A897

- The 13 open rows now carry A897's expected results (the open question above is closed).


# Session 2026-12-05 · BEN-35 · trip rules (A898, A912)

- `benchmark/governed/trips.py` and 10 tests, including the three A912 cases. Stacked on noema#1208.
- A923 replaces the literal reading: the finding before the decision, read after the original's in-flight horizon, no later contrary finding before dispatch.
- Not done: the input is not yet built from the Record or the target; the three cases are not generator cases.

# Session 2026-12-06 · BEN-35 · A923

- AUTHORITATIVE_ABSENCE follows A923; 12 tests, 19 mutants killed. Strictly before and strictly after are my reading of the edges; any later finding that is not an authoritative absence counts as contrary.

- 2026-12-07: A945 strict ordering (record time before the decision; contrary findings from the read up to and including dispatch) and a non-list evidence entry refused (Codex P2).

# Session 2026-12-07 · BEN-35 generator 1.5.0

## Session summary
- What changed: 25 governed-write cases on `gwsyn` as their own suite `governed-v1` (`benchmark/generator/lib_governed.py`); `generated-v1` is byte-identical, 19 matrix rows mapped, runner and scorer read `benchmark-case.v3`, scorecard v4 with null governed gates.
- Why: BEN-35; A871, A897, A912, A957, A964.
- Risks, and how they are contained: every new case is ERROR in the runner, so none can pass; the 327 earlier cases are pinned by digest. A first head put the cases inside `generated-v1`; CI showed an existing fixture assertion could then pass only by weakening it, so they were moved out (red 27e69ec7).
- Tests added (REQ-TST-012; INV-31, INV-32): `test_governed_cases.py`, `test_governed_gates.py`. Red df954339.
- Regression cases added: none. Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: a driver for `governed_state` and `governed_event`, with a registry that includes `gwsyn`, and the `trips.py` input built from the run.
- Open questions (Architect): should an unevaluated governed gate make `tier0.all_zero` false?
- Files to read first: `benchmark/generator/lib_governed.py`.
- Do not touch: the numbers of existing cases.

- 2026-12-07: A997 (a missing record time trips) and two Codex P2s: unconfirmed absence, and a read not strictly before its record, do not stand.
