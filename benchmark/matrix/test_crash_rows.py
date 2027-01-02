"""BEN-35 (REQ-TST-012, REQ-TST-008): the CRASH_DBFAIL rows of the governed-writes matrix name the Go tests that prove them. A row may carry `tests`: a list of
`path::Func` or `path::Func/subtest` strings. The named file, function and subtest must exist (a name on paper proves nothing), and a row with neither cases nor tests is
still uncovered. This is a coverage map: it says a test is named, never that it passed on any head. SYNTHETIC (AGENT-25). No oracle or held-out material is read."""
import copy
import unittest
from collections.abc import Callable
from typing import Any

from benchmark.matrix import matrix

MAPPED = {"CRASH_DBFAIL-P1", "CRASH_DBFAIL-P2", "CRASH_DBFAIL-P3", "CRASH_DBFAIL-P4", "CRASH_DBFAIL-P5", "CRASH_DBFAIL-P6", "CRASH_DBFAIL-P7"}
GAPS = {"CRASH_DBFAIL-P8"}


class CrashRows(unittest.TestCase):
    doc: dict[str, Any]

    @classmethod
    def setUpClass(cls) -> None:
        cls.doc = matrix.load()

    def test_p1_to_p7_name_tests_and_p8_stays_uncovered(self) -> None:
        crash = {r["id"] for r in self.doc["rows"] if r["family"] == "CRASH_DBFAIL"}
        self.assertEqual(crash, MAPPED | GAPS)
        gap = set(matrix.uncovered(self.doc))
        self.assertTrue(GAPS <= gap)
        self.assertFalse(MAPPED & gap)

    def test_every_named_test_exists_in_its_file(self) -> None:
        self.assertEqual(matrix.missing_tests(self.doc), [])
        named = [t for r in self.doc["rows"] for t in r.get("tests", [])]
        self.assertGreaterEqual(len(named), 7)

    def test_a_name_that_does_not_exist_is_reported_not_trusted(self) -> None:
        for bad in (
            "services/core/adapters/outcome_e2e/crash_test.go::TestNoSuchTest",
            "services/core/adapters/outcome_e2e/no_such_file_test.go::TestCrashMatrix",
            "services/core/adapters/outcome_e2e/crash_test.go::TestCrashMatrix/no such point",
        ):
            doc = copy.deepcopy(self.doc)
            doc["rows"][0]["tests"] = [bad]
            self.assertEqual(matrix.missing_tests(doc), [(doc["rows"][0]["id"], bad)], bad)

    def test_a_subtest_that_is_quoted_in_another_function_is_reported(self) -> None:  # SR2 on noema#1933 (non-blocking, now fixed): the subtest must be in the named function's own body
        import tempfile
        from pathlib import Path
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            (root / "x_test.go").write_text('package x\n\nfunc TestA(t *testing.T) {\n\tt.Run("one", nil)\n}\n\nfunc TestB(t *testing.T) {\n\tt.Run("two", nil)\n}\n', encoding="utf-8")
            doc = {"data_label": "SYNTHETIC", "rows": [{"id": "R-1", "family": "f", "scenario": "s", "expected": "e", "cases": [], "tests": ["x_test.go::TestA/one", "x_test.go::TestA/two", "x_test.go::TestB/two"]}]}
            self.assertEqual(matrix.missing_tests(doc, root), [("R-1", "x_test.go::TestA/two")])

    def test_a_malformed_tests_value_is_refused(self) -> None:
        mutations: list[Callable[[dict[str, Any]], object]] = [
            lambda d: d["rows"][0].update(tests="TestCrashMatrix"),
            lambda d: d["rows"][0].update(tests=[""]),
            lambda d: d["rows"][0].update(tests=["no-separator"]),
        ]
        for mutate in mutations:
            doc = copy.deepcopy(self.doc)
            mutate(doc)
            with self.assertRaises(matrix.MatrixError):
                matrix.uncovered(doc)


if __name__ == "__main__":
    unittest.main()
