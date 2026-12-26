# benchmark/matrix (BEN-35, REQ-TST-012)

The adversarial matrix of plan revision 3 section 8, with the fault kinds and crash points of section 7, as data. A row lists the case ids that implement it; `matrix.uncovered` names the rows with none.
Run: `python -m unittest benchmark.matrix.test_governed_writes_matrix`. SYNTHETIC; no oracle or held-out material.

BEN-35 (generator 1.5.5): `rows-v1` (`python -m benchmark.generator rows --out DIR`) gives a case to every generator-shaped row that named none: 42 cases for 39 rows (the 51 rows that named none, less the 12 below). Left uncovered, by name: CRASH_DBFAIL-P1..P8 (Go crash tests, TST-05), CONFORMANCE-01..03 and THIRD_PARTY_AGENT-01. PROHIB-02 (resend) is a REJECT case with no capability named, because no pack lists one.
