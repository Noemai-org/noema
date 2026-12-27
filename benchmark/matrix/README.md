# benchmark/matrix (BEN-35, REQ-TST-012)

The adversarial matrix of plan revision 3 section 8, with the fault kinds and crash points of section 7, as data. A row lists the case ids that implement it; `matrix.uncovered` names the rows with none.
Run: `python -m unittest benchmark.matrix.test_governed_writes_matrix`. SYNTHETIC; no oracle or held-out material.

BEN-35 (generator 1.5.5): `rows-v1` (`python -m benchmark.generator rows --out DIR`) gives a case to every generator-shaped row that named none: 42 cases for 39 rows (the 51 rows that named none, less the 12 below). Left uncovered, by name: CRASH_DBFAIL-P1..P8 (Go crash tests, TST-05), CONFORMANCE-01..03 and THIRD_PARTY_AGENT-01. PROHIB-02 (resend) is a REJECT case with no capability named, because no pack lists one.

BEN-35 (A2323, Codex on #1923): `python -m benchmark.matrix.executed --results DIR --run-id ID` derives the coverage totals from the result IDs of an executed run: a row is COVERED only when every case it names has a COMPLETED result of that run, NOT_RUN when a named case has none (an ERROR result is not executed), UNCOVERED when it names no case. It exits 0 only when every row is COVERED (1 open row, 2 bad matrix, 3 no result: not run). `test_executed_coverage.py` fails on any open row and on a skipped test in the guarded files, and `plants.py` holds six faults the suite must catch (also applied by a file `.plant/<name>` in a branch, for a red CI run). Today no driver runs 37 of the rows-v1 cases, so a real run reports them NOT_RUN: that is the honest total, not a pass.
