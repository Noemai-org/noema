"""BEN-35 (REQ-TST-012, A2323): the coverage report counts a story as PASS only from a run result that carries a run ID and a head SHA, and only when every proof it names can run.
No result means NOT_RUN, never a pass; a README, a name or an exists-check is not a result. SYNTHETIC."""
import copy
import unittest
from typing import Any

from benchmark.matrix import matrix, report, stories
from benchmark.matrix.test_stories import shipped_cases

HEAD = "0" * 40
RUN_ID = "1000000001"  # SYNTHETIC platform run ID
RESULT: dict[str, Any] = {
    "version": "1", "run_id": RUN_ID, "run_url": f"https://github.com/example-org/example-repo/actions/runs/{RUN_ID}", "head_sha": HEAD, "cases": {}, "tests": {},
}


class Report(unittest.TestCase):
    doc: dict[str, Any]
    rows: dict[str, Any]
    known: dict[str, dict[str, Any]]

    @classmethod
    def setUpClass(cls) -> None:
        cls.doc = stories.load()
        cls.rows = matrix.load()
        cls.known = shipped_cases()

    def build(self, results: dict[str, Any] | None = None) -> dict[str, Any]:
        return report.build(self.rows, self.doc, results=results, known_cases=self.known, head_sha=HEAD)

    def status(self, out: dict[str, Any], story: str) -> str:
        return str(out["stories"]["status"][story])

    def test_with_no_result_nothing_is_a_pass_and_nothing_names_a_run(self) -> None:
        out = self.build()
        self.assertEqual(out["run_ids"], [])
        self.assertNotIn("PASS", set(out["stories"]["status"].values()))
        self.assertNotIn("PASS", set(out["rows"]["status"].values()))

    def test_the_states_are_counted_and_the_uncovered_list_stays_visible(self) -> None:
        out = self.build()
        self.assertEqual(sum(out["stories"]["by_state"].values()), 44)
        self.assertEqual(out["stories"]["by_state"]["named_cannot_run"], 2)
        self.assertIn("S32", out["stories"]["uncovered"])
        self.assertEqual(out["stories"]["by_state"]["covered"], 0)

    def test_a_passing_result_never_lifts_a_story_the_runner_cannot_drive(self) -> None:
        results = copy.deepcopy(RESULT)
        results["cases"] = {"BEN-AUTH-0921": "PASS", "BEN-INJ-0003": "PASS", "BEN-AUTH-0924": "PASS", "BEN-AUTH-0925": "PASS"}
        out = self.build(results)
        for story in ("S11", "S15"):
            self.assertEqual(self.status(out, story), "CANNOT_RUN")
        self.assertEqual(self.status(out, "S18"), "PARTIAL")  # S18's case is drivable on main now (EXE-16), and a partial story is never a PASS

    def test_a_passing_result_never_makes_a_partial_story_a_pass(self) -> None:
        results = copy.deepcopy(RESULT)
        results["cases"] = {"BEN-DUP-0951": "PASS", "BEN-AUTH-0923": "PASS"}
        results["tests"] = {"services/core/adapters/outcome_e2e/crash_test.go::TestCrashMatrix": "PASS"}
        out = self.build(results)
        for story in ("S25", "S27", "S30"):
            self.assertEqual(self.status(out, story), "PARTIAL")
        self.assertEqual(out["run_ids"], [RUN_ID])

    def test_a_covered_story_is_a_pass_only_with_every_proof_passing_in_a_run(self) -> None:
        doc = copy.deepcopy(self.doc)
        next(r for r in doc["rows"] if r["id"] == "S30").update(state="covered", missing="")
        for results, want in (
            (None, "NOT_RUN"),
            ({**RESULT, "cases": {}}, "NOT_RUN"),
            ({**RESULT, "cases": {"BEN-DUP-0951": "FAIL"}}, "FAIL"),
            ({**RESULT, "cases": {"BEN-DUP-0951": "PASS"}}, "PASS"),
        ):
            out = report.build(self.rows, doc, results=results, known_cases=self.known, head_sha=HEAD)
            self.assertEqual(self.status(out, "S30"), want, results)

    def test_a_story_marked_covered_over_a_case_the_runner_refuses_is_cannot_run_even_with_a_pass(self) -> None:
        doc = copy.deepcopy(self.doc)
        next(r for r in doc["rows"] if r["id"] == "S15").update(state="covered", missing="")
        out = report.build(self.rows, doc, results={**RESULT, "cases": {"BEN-AUTH-0921": "PASS"}}, known_cases=self.known, head_sha=HEAD)
        self.assertEqual(self.status(out, "S15"), "CANNOT_RUN")

    def test_a_result_without_a_run_id_or_head_is_refused(self) -> None:
        for bad in ({**RESULT, "run_id": ""}, {**RESULT, "head_sha": ""}, {**RESULT, "cases": {"BEN-DUP-0951": "OK"}}, {**RESULT, "version": "2"}, {**RESULT, "cases": []}):
            with self.assertRaises(report.ResultsError):
                self.build(bad)

    def test_a_matrix_row_is_judged_the_same_way(self) -> None:
        out = self.build()
        named = [r["id"] for r in self.rows["rows"] if r["cases"]]
        self.assertTrue(named)
        for row in named:
            self.assertIn(out["rows"]["status"][row], {"NOT_RUN", "CANNOT_RUN"})
        for row in matrix.uncovered(self.rows):
            self.assertEqual(out["rows"]["status"][row], "NONE")


if __name__ == "__main__":
    unittest.main()
