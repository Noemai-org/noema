"""BEN-35 (REQ-TST-012, A2323; SR2 on noema#1909, non-blocking conditions 2 and 3): before any job writes a run result, the report refuses a result that names a case or a test the maps do not know,
and the writer refuses to take the merge commit as the head on a pull request event. A refused result gives nothing. SYNTHETIC."""
import copy
import unittest
from typing import Any

from benchmark.matrix import matrix, report, stories, write_result
from benchmark.matrix.test_report import HEAD
from benchmark.matrix.test_report_provenance import passing
from benchmark.matrix.test_stories import shipped_cases
from benchmark.matrix.test_write_result import ENV

PR_HEAD = "3" * 40
MERGE_COMMIT = "4" * 40


class UnknownNames(unittest.TestCase):
    rows: dict[str, Any]
    known: dict[str, dict[str, Any]]

    @classmethod
    def setUpClass(cls) -> None:
        cls.rows = matrix.load()
        cls.known = shipped_cases()

    def setUp(self) -> None:
        self.doc = stories.load()
        self.good = passing("S30", self.doc)

    def build(self, results: dict[str, Any]) -> dict[str, Any]:
        return report.build(self.rows, self.doc, results=results, known_cases=self.known, head_sha=HEAD)

    def test_a_result_naming_a_case_no_suite_has_is_refused(self) -> None:
        results = copy.deepcopy(self.good)
        results["cases"]["NO-SUCH-CASE-0001"] = "PASS"
        with self.assertRaises(report.ResultsError):
            self.build(results)

    def test_a_result_naming_a_test_no_map_row_names_is_refused(self) -> None:
        results = copy.deepcopy(self.good)
        results["tests"]["benchmark/matrix/test_nothing.py::NoSuchTest.test_nothing"] = "PASS"
        with self.assertRaises(report.ResultsError):
            self.build(results)

    def test_a_result_naming_only_what_the_maps_name_is_still_counted(self) -> None:
        self.assertEqual(self.build(self.good)["stories"]["status"]["S30"], "PASS")


class HeadOnAPullRequest(unittest.TestCase):
    def test_on_a_pull_request_event_without_the_pull_request_head_the_writer_refuses(self) -> None:
        env = {**ENV, "GITHUB_EVENT_NAME": "pull_request", "GITHUB_SHA": MERGE_COMMIT}
        with self.assertRaises(write_result.WriteError):
            write_result.build_result(env, {}, {})

    def test_on_a_pull_request_event_the_head_comes_from_the_pull_request_head_not_the_merge_commit(self) -> None:
        env = {**ENV, "GITHUB_EVENT_NAME": "pull_request", "GITHUB_SHA": MERGE_COMMIT, "RESULT_HEAD_SHA": PR_HEAD}
        self.assertEqual(write_result.build_result(env, {}, {})["head_sha"], PR_HEAD)

    def test_off_a_pull_request_event_the_head_is_the_checked_out_commit(self) -> None:
        env = {**ENV, "GITHUB_EVENT_NAME": "workflow_dispatch"}
        self.assertEqual(write_result.build_result(env, {}, {})["head_sha"], ENV["GITHUB_SHA"])


if __name__ == "__main__":
    unittest.main()
