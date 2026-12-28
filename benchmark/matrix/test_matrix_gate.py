"""BEN-35 (REQ-TST-012, REQ-TST-008, A2323): the matrix gate. A family with an open row FAILS the gate, and a named test counts only when the Go test run reports it
passed: a skip, a failure or a test that never reported is named, never read as covered. SYNTHETIC (AGENT-25). No oracle or held-out material is read."""
import copy
import json
import subprocess
import sys
import unittest
from typing import Any

from benchmark.matrix import matrix

CRASH = "CRASH_DBFAIL"
NAMED = "services/core/adapters/outcome_e2e/failure_named_test.go::TestADatabaseFailureBeforeTheSpendDispatchesNothingAndTheGrantRunsOnceWhenTheDatabaseIsBack"
FUNC = "TestADatabaseFailureBeforeTheSpendDispatchesNothingAndTheGrantRunsOnceWhenTheDatabaseIsBack"


def events(*pairs: tuple[str, str]) -> list[str]:
    return [json.dumps({"Action": action, "Test": test, "Package": "p"}) for action, test in pairs]


def doc_with(tests: list[str]) -> dict[str, Any]:
    return {"data_label": "SYNTHETIC", "rows": [{"id": "R-1", "family": CRASH, "scenario": "s", "expected": "e", "cases": [], "tests": tests}]}


class MatrixGate(unittest.TestCase):
    doc: dict[str, Any]

    @classmethod
    def setUpClass(cls) -> None:
        cls.doc = matrix.load()

    def test_a_family_with_an_open_row_fails_the_gate(self) -> None:
        self.assertEqual(matrix.open_rows(self.doc, CRASH), ["CRASH_DBFAIL-P8"])

    def test_a_family_with_every_row_named_passes_the_gate(self) -> None:
        doc = copy.deepcopy(self.doc)
        for row in doc["rows"]:
            if row["family"] == CRASH and not row["cases"] and not row.get("tests"):
                row["tests"] = [NAMED]
        self.assertEqual(matrix.open_rows(doc, CRASH), [])

    def test_an_unknown_family_is_refused_not_read_as_covered(self) -> None:
        with self.assertRaises(matrix.MatrixError):
            matrix.open_rows(self.doc, "NO_SUCH_FAMILY")

    def test_the_command_exits_1_while_a_row_is_open_and_2_for_an_unknown_family(self) -> None:
        run = subprocess.run([sys.executable, "-m", "benchmark.matrix.matrix", "--family", CRASH], capture_output=True, text=True, cwd=matrix.ROOT)
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        self.assertIn("CRASH_DBFAIL-P8", run.stdout)
        bad = subprocess.run([sys.executable, "-m", "benchmark.matrix.matrix", "--family", "NO_SUCH_FAMILY"], capture_output=True, text=True, cwd=matrix.ROOT)
        self.assertEqual(bad.returncode, 2)

    def test_a_named_test_that_passed_is_proven(self) -> None:
        self.assertEqual(matrix.unproven(doc_with([NAMED]), events(("run", FUNC), ("pass", FUNC))), [])

    def test_a_named_test_that_was_skipped_is_not_proven(self) -> None:
        self.assertEqual(matrix.unproven(doc_with([NAMED]), events(("run", FUNC), ("skip", FUNC))), [("R-1", NAMED, "skip")])

    def test_a_named_test_that_failed_is_not_proven(self) -> None:
        self.assertEqual(matrix.unproven(doc_with([NAMED]), events(("run", FUNC), ("fail", FUNC))), [("R-1", NAMED, "fail")])

    def test_a_named_test_that_never_reported_is_not_evaluated(self) -> None:
        self.assertEqual(matrix.unproven(doc_with([NAMED]), []), [("R-1", NAMED, "not_run")])
        self.assertEqual(matrix.unproven(doc_with([NAMED]), events(("pass", "TestSomethingElse"))), [("R-1", NAMED, "not_run")])

    def test_a_subtest_is_proven_only_by_its_own_pass(self) -> None:
        name = "services/core/adapters/outcome_e2e/crash_test.go::TestCrashMatrix/before the spend"
        got = matrix.unproven(doc_with([name]), events(("pass", "TestCrashMatrix"), ("skip", "TestCrashMatrix/before the spend")))
        self.assertEqual(got, [("R-1", name, "skip")])
        ok = matrix.unproven(doc_with([name]), events(("pass", "TestCrashMatrix/before the spend")))
        self.assertEqual(ok, [])

    def test_a_pass_after_a_skip_in_the_same_run_does_not_hide_the_skip(self) -> None:
        got = matrix.unproven(doc_with([NAMED]), events(("skip", FUNC), ("pass", FUNC)))
        self.assertEqual(got, [("R-1", NAMED, "skip")])

    def test_a_line_that_is_not_json_is_ignored_and_a_malformed_event_is_not_a_pass(self) -> None:
        lines = ["ok  \tpackage 1.0s", json.dumps({"Action": "pass"}), "{not json"]
        self.assertEqual(matrix.unproven(doc_with([NAMED]), lines), [("R-1", NAMED, "not_run")])


class GoNamesAndPartialRows(unittest.TestCase):
    """SR2 on noema#1933 (new finding 1, condition 1): the events of `go test -json` carry a subtest's name with each space written as an underscore, and a partly proven row is named, never read as covered."""
    SUB = "services/core/adapters/outcome_e2e/crash_test.go::TestCrashMatrix/after the spend commits and before dispatch"
    GO_NAME = "TestCrashMatrix/after_the_spend_commits_and_before_dispatch"

    def test_a_subtest_named_with_spaces_is_proven_by_the_underscore_name_go_reports(self) -> None:
        self.assertEqual(matrix.unproven(doc_with([self.SUB]), events(("pass", self.GO_NAME))), [])

    def test_a_skipped_subtest_is_found_under_the_underscore_name(self) -> None:
        self.assertEqual(matrix.unproven(doc_with([self.SUB]), events(("skip", self.GO_NAME))), [("R-1", self.SUB, "skip")])

    def test_every_subtest_the_crash_family_names_is_proven_by_its_go_name(self) -> None:
        doc = matrix.load()
        lines = []
        for row in doc["rows"]:
            for name in row.get("tests", []):
                lines += events(("pass", name.partition("::")[2].replace(" ", "_")))
        self.assertEqual(matrix.unproven(doc, lines), [])

    def test_the_partly_proven_rows_are_named_with_their_gap(self) -> None:
        got = dict(matrix.partial_rows(matrix.load()))
        self.assertEqual(set(got), {"CRASH_DBFAIL-P1", "CRASH_DBFAIL-P3", "CRASH_DBFAIL-P5", "CRASH_DBFAIL-P7"})
        self.assertTrue(all(gap.strip() for gap in got.values()))

    def test_the_command_prints_each_partial_row_and_still_exits_by_open_rows_only(self) -> None:
        run = subprocess.run([sys.executable, "-m", "benchmark.matrix.matrix", "--family", CRASH], capture_output=True, text=True, cwd=matrix.ROOT)
        for row_id in ("P1", "P3", "P5", "P7"):
            self.assertIn(f"PARTIAL CRASH_DBFAIL-{row_id} ", run.stdout)
        self.assertEqual(run.returncode, 1)

    def test_a_blank_gap_is_refused(self) -> None:
        doc = doc_with([NAMED])
        doc["rows"][0]["partial"] = "  "
        with self.assertRaises(matrix.MatrixError):
            matrix.partial_rows(doc)


if __name__ == "__main__":
    unittest.main()
