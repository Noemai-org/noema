# benchmark/matrix (BEN-35, REQ-TST-012)

The adversarial matrix of plan revision 3 section 8, with the fault kinds and crash points of section 7, as data. A row lists the case ids that implement it; `matrix.uncovered` names the rows with none. A row may also carry `tests`, a list of `path::Func` or `path::Func/subtest` strings naming the Go tests that prove it (BEN-35, the CRASH_DBFAIL rows); a row with a test is covered, and `matrix.missing_tests` reports any named test whose file, function or subtest is not in the repository. The map says a test is named, never that it passed.
No row has a case yet. Run: `python -m unittest benchmark.matrix.test_governed_writes_matrix`. SYNTHETIC; no oracle or held-out material.
