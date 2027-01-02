"""BEN-35 (REQ-TST-012, A2323): the coverage report refuses a run result that is stale or not linked to a real run. A result counts only when its head SHA is the head the report is for, its run ID
is a platform run ID, and its run URL names that same run. A refused result gives nothing: no PASS, no run ID in the report. The last test plants the fault the checks target (a provenance check that
accepts anything) and shows the refusals go red. SYNTHETIC."""
import contextlib
import copy
import io
import unittest
from collections.abc import Iterator
from typing import Any

from benchmark.matrix import matrix, report, stories
from benchmark.matrix.test_report import HEAD, RESULT, RUN_ID
from benchmark.matrix.test_stories import shipped_cases

OLDER_HEAD = "1" * 40
OTHER_RUN_ID = "1000000002"  # SYNTHETIC


def passing(story: str, doc: dict[str, Any]) -> dict[str, Any]:
    row = next(r for r in doc["rows"] if r["id"] == story)
    row.update(state="covered", missing="")
    return {**copy.deepcopy(RESULT), "cases": {c: "PASS" for c in row["cases"]}, "tests": {t: "PASS" for t in row["tests"]}}


@contextlib.contextmanager
def swapped(name: str, value: Any) -> Iterator[None]:
    old = getattr(report, name)
    setattr(report, name, value)
    try:
        yield
    finally:
        setattr(report, name, old)


class RefusedResults(unittest.TestCase):
    doc: dict[str, Any]
    rows: dict[str, Any]
    known: dict[str, dict[str, Any]]

    @classmethod
    def setUpClass(cls) -> None:
        cls.rows = matrix.load()
        cls.known = shipped_cases()

    def setUp(self) -> None:
        self.doc = stories.load()
        self.good = passing("S30", self.doc)

    def build(self, results: dict[str, Any], head_sha: str | None = HEAD) -> dict[str, Any]:
        return report.build(self.rows, self.doc, results=results, known_cases=self.known, head_sha=head_sha)

    def test_a_result_for_an_older_head_is_refused_and_counts_for_nothing(self) -> None:
        with self.assertRaises(report.ResultsError):
            self.build({**self.good, "head_sha": OLDER_HEAD})

    def test_a_result_is_refused_when_the_report_names_no_head(self) -> None:
        with self.assertRaises(report.ResultsError):
            self.build(self.good, head_sha=None)

    def test_a_result_with_no_run_link_is_refused(self) -> None:
        without = {k: v for k, v in self.good.items() if k != "run_url"}
        with self.assertRaises(report.ResultsError):
            self.build(without)
        with self.assertRaises(report.ResultsError):
            self.build({**self.good, "run_url": ""})

    def test_a_run_link_to_another_run_is_refused(self) -> None:
        with self.assertRaises(report.ResultsError):
            self.build({**self.good, "run_url": f"https://github.com/example-org/example-repo/actions/runs/{OTHER_RUN_ID}"})

    def test_a_run_link_that_is_not_a_run_page_is_refused(self) -> None:
        for url in (
            f"https://example.com/example-org/example-repo/actions/runs/{RUN_ID}",
            f"http://github.com/example-org/example-repo/actions/runs/{RUN_ID}",
            f"https://github.com/example-org/example-repo/pull/{RUN_ID}",
            f"https://github.com/example-org/example-repo/actions/runs/{RUN_ID}x",
        ):
            with self.assertRaises(report.ResultsError, msg=url):
                self.build({**self.good, "run_url": url})

    def test_a_run_id_that_is_not_a_platform_run_id_is_refused(self) -> None:
        for run_id in ("run_synthetic_1", "10000x", " ", "-1"):
            with self.assertRaises(report.ResultsError, msg=run_id):
                self.build({**self.good, "run_id": run_id, "run_url": f"https://github.com/example-org/example-repo/actions/runs/{run_id}"})


class AcceptedResults(unittest.TestCase):
    def test_a_result_for_this_head_with_a_matching_run_link_still_gives_a_pass_and_names_the_run(self) -> None:
        doc = stories.load()
        good = passing("S30", doc)
        out = report.build(matrix.load(), doc, results=good, known_cases=shipped_cases(), head_sha=HEAD)
        self.assertEqual(out["stories"]["status"]["S30"], "PASS")
        self.assertEqual(out["run_ids"], [RUN_ID])
        self.assertEqual(out["runs"], [{"run_id": RUN_ID, "run_url": good["run_url"], "head_sha": HEAD}])

    def test_with_no_result_no_head_is_needed_and_nothing_passes(self) -> None:
        out = report.build(matrix.load(), stories.load(), known_cases=shipped_cases())
        self.assertEqual((out["run_ids"], out["runs"]), ([], []))
        self.assertNotIn("PASS", set(out["stories"]["status"].values()))


class PlantedFault(unittest.TestCase):
    def test_a_provenance_check_that_accepts_anything_turns_the_refusals_red(self) -> None:
        def run_refusals() -> unittest.TestResult:
            return unittest.TextTestRunner(stream=io.StringIO()).run(unittest.defaultTestLoader.loadTestsFromTestCase(RefusedResults))

        refusals = unittest.defaultTestLoader.loadTestsFromTestCase(RefusedResults).countTestCases()
        self.assertTrue(run_refusals().wasSuccessful(), "the refusals pass with the real check")
        with swapped("check_provenance", lambda results, head_sha: None):
            planted = run_refusals()
        self.assertFalse(planted.wasSuccessful())
        self.assertEqual(len(planted.failures) + len(planted.errors), refusals, "every refusal turns red when the check accepts anything")


if __name__ == "__main__":
    unittest.main()
