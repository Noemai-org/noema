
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
