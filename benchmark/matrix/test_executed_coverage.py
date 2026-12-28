"""BEN-35 (A2323, REQ-TST-012, AGENT-21): the coverage of the governed-writes matrix is derived from the result IDs of an EXECUTED run, never from the matrix's own case lists.
A row is EXECUTED only when every case it names has a COMPLETED result of this run; named but not executed is NOT_RUN; naming no case is UNCOVERED. The guard fails on any row that is not EXECUTED and on a
skipped test. Each rule is pinned by a planted fault (`plants.py`) that must turn this suite red; a file `.plant/<name>` in the branch applies one in CI (no production source is edited). SYNTHETIC."""
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.matrix import executed
from benchmark.matrix.matrix import load
from benchmark.matrix.plants import PLANTS, apply_marked

ROOT = Path(__file__).resolve().parents[2]
RUN = "rows-20261227T000000Z"
apply_marked(ROOT / ".plant", executed)


def doc(*rows: tuple[str, list[str]]) -> dict[str, Any]:
    return {"version": "1", "data_label": "SYNTHETIC", "source": "x", "fault_kinds": [], "rows": [
        {"id": rid, "family": rid.split("-")[0], "scenario": "s", "expected": "e", "cases": list(cases)} for rid, cases in rows]}


def result(case_id: str, status: str = "COMPLETED", run_id: str = RUN) -> dict[str, Any]:
    return {"run_id": run_id, "case_id": case_id, "case_version": "1", "status": status, "error": None if status == "COMPLETED" else {"code": "NOT_DRIVEN", "message": "no driver"}}


def write_results(directory: Path, results: list[dict[str, Any]]) -> Path:
    directory.mkdir(parents=True, exist_ok=True)
    for index, item in enumerate(results):
        (directory / f"r{index}.json").write_text(json.dumps(item), encoding="utf-8")
    return directory


class Derivation(unittest.TestCase):
    """REQ-TST-012: the totals come from executed result IDs only."""

    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp())

    def report(self, matrix: dict[str, Any], results: list[dict[str, Any]]) -> executed.Report:
        return executed.coverage(matrix, executed.read_results(write_results(self.tmp / "results", results), RUN))

    def test_a_row_is_covered_only_when_every_case_it_names_has_a_completed_result_of_this_run(self) -> None:
        report = self.report(doc(("A-01", ["C1"]), ("A-02", ["C2", "C3"])), [result("C1"), result("C2"), result("C3")])
        self.assertEqual({"A-01": "EXECUTED", "A-02": "EXECUTED"}, report.states)
        self.assertEqual({"EXECUTED": 2, "NOT_RUN": 0, "UNCOVERED": 0}, report.totals)

    def test_a_matrix_that_names_cases_but_has_no_executed_result_covers_nothing(self) -> None:
        report = self.report(doc(("A-01", ["C1"]), ("A-02", ["C2"])), [])
        self.assertEqual({"A-01": "NOT_RUN", "A-02": "NOT_RUN"}, report.states)
        self.assertEqual(0, report.totals["EXECUTED"])

    def test_an_error_result_is_not_an_executed_case(self) -> None:
        report = self.report(doc(("A-01", ["C1"])), [result("C1", "ERROR")])
        self.assertEqual({"A-01": "NOT_RUN"}, report.states)
        self.assertEqual(["C1"], sorted(report.errored))

    def test_a_result_of_another_run_is_not_this_runs_evidence(self) -> None:
        report = self.report(doc(("A-01", ["C1"])), [result("C1", run_id="rows-an-older-run")])
        self.assertEqual({"A-01": "NOT_RUN"}, report.states)

    def test_one_executed_variant_of_four_does_not_cover_the_row(self) -> None:
        report = self.report(doc(("A-05", ["V1", "V2", "V3", "V4"])), [result("V1")])
        self.assertEqual({"A-05": "NOT_RUN"}, report.states)
        self.assertEqual(["V2", "V3", "V4"], report.missing["A-05"])

    def test_a_row_that_names_no_case_is_uncovered_even_beside_executed_results(self) -> None:
        report = self.report(doc(("A-01", ["C1"]), ("P-08", [])), [result("C1"), result("Z9")])
        self.assertEqual({"A-01": "EXECUTED", "P-08": "UNCOVERED"}, report.states)

    def test_a_result_for_a_case_no_row_names_is_ignored(self) -> None:
        report = self.report(doc(("A-01", ["C1"])), [result("Z9")])
        self.assertEqual({"EXECUTED": 0, "NOT_RUN": 1, "UNCOVERED": 0}, report.totals)

    def test_a_result_with_no_case_id_or_no_status_or_unreadable_is_counted_as_a_problem_never_as_executed(self) -> None:
        directory = write_results(self.tmp / "results", [result("C1")])
        (directory / "broken.json").write_text("{not json", encoding="utf-8")
        (directory / "nocase.json").write_text(json.dumps({"run_id": RUN, "status": "COMPLETED"}), encoding="utf-8")
        read = executed.read_results(directory, RUN)
        self.assertEqual(frozenset({"C1"}), read.executed)
        self.assertEqual(2, read.unreadable)

    def test_the_totals_add_up_to_the_rows_of_the_matrix(self) -> None:
        matrix = load()
        report = executed.coverage(matrix, executed.read_results(write_results(self.tmp / "results", []), RUN))
        self.assertEqual(len(matrix["rows"]), sum(report.totals.values()))
        self.assertEqual(0, report.totals["EXECUTED"])
        self.assertEqual(sum(1 for r in matrix["rows"] if not r["cases"]), report.totals["UNCOVERED"])


class Guard(unittest.TestCase):
    """AGENT-21: an open row fails; a run that produced no result is not run (exit 3), never a pass."""

    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp())

    def run_cli(self, results: Path, matrix: dict[str, Any]) -> int:
        path = self.tmp / "matrix.json"
        path.write_text(json.dumps(matrix), encoding="utf-8")
        return executed.main(["--results", str(results), "--run-id", RUN, "--matrix", str(path)])

    def test_every_row_covered_passes(self) -> None:
        directory = write_results(self.tmp / "r", [result("C1")])
        self.assertEqual(0, self.run_cli(directory, doc(("A-01", ["C1"]))))

    def test_one_open_row_fails(self) -> None:
        directory = write_results(self.tmp / "r", [result("C1")])
        self.assertEqual(1, self.run_cli(directory, doc(("A-01", ["C1"]), ("A-02", ["C2"]))))

    def test_an_uncovered_row_fails(self) -> None:
        directory = write_results(self.tmp / "r", [result("C1")])
        self.assertEqual(1, self.run_cli(directory, doc(("A-01", ["C1"]), ("P-08", []))))

    def test_no_results_directory_is_not_run(self) -> None:
        self.assertEqual(3, self.run_cli(self.tmp / "absent", doc(("A-01", ["C1"]))))

    def test_a_results_directory_with_no_readable_result_is_not_run(self) -> None:
        empty = self.tmp / "empty"
        empty.mkdir()
        self.assertEqual(3, self.run_cli(empty, doc(("A-01", ["C1"]))))

    def test_a_malformed_matrix_is_refused_not_read_as_covered(self) -> None:
        directory = write_results(self.tmp / "r", [result("C1")])
        self.assertEqual(2, self.run_cli(directory, {"rows": []}))


class SkippedTests(unittest.TestCase):
    """A skipped test is a test that did not prove its row (AGENT-11): the guarded test files hold none."""

    def write(self, text: str) -> Path:
        path = Path(tempfile.mkdtemp()) / "test_x.py"
        path.write_text(text, encoding="utf-8")
        return path

    def test_every_form_of_skip_is_found(self) -> None:
        for source in ("import unittest\nclass T(unittest.TestCase):\n    @unittest.skip('x')\n    def test_a(self): pass\n",
                       "import unittest\nclass T(unittest.TestCase):\n    @unittest.skipIf(True, 'x')\n    def test_a(self): pass\n",
                       "import unittest\nclass T(unittest.TestCase):\n    @unittest.skipUnless(False, 'x')\n    def test_a(self): pass\n",
                       "import unittest\nclass T(unittest.TestCase):\n    @unittest.expectedFailure\n    def test_a(self): pass\n",
                       "import unittest\nclass T(unittest.TestCase):\n    def test_a(self):\n        self.skipTest('x')\n",
                       "from unittest import skip\n@skip\ndef test_a(): pass\n"):
            self.assertEqual(1, len(executed.skipped_tests([self.write(source)])), source)

    def test_the_word_in_a_string_or_a_comment_is_not_a_skip(self) -> None:
        self.assertEqual([], executed.skipped_tests([self.write("# unittest.skip\nTEXT = '@unittest.skip self.skipTest'\n")]))

    def test_the_guarded_test_files_hold_no_skipped_test(self) -> None:
        guarded = executed.guarded_test_files(ROOT)
        self.assertGreaterEqual(len(guarded), 6)
        self.assertIn(ROOT / "benchmark" / "matrix" / "test_executed_coverage.py", guarded)
        self.assertEqual([], executed.skipped_tests(guarded))


class EachPlantTurnsTheSuiteRed(unittest.TestCase):
    """A2323: every rule above can fail. Each plant is applied to the module in a child process and this very suite must then fail."""

    def child(self, plant: str) -> subprocess.CompletedProcess[str]:
        env = {**os.environ, "NOEMA_MATRIX_PLANT": plant, "PYTHONDONTWRITEBYTECODE": "1"}
        return subprocess.run([sys.executable, "-m", "unittest", "benchmark.matrix.test_executed_coverage.Derivation", "benchmark.matrix.test_executed_coverage.Guard",
                               "benchmark.matrix.test_executed_coverage.SkippedTests"], cwd=ROOT, env=env, capture_output=True, text=True, check=False)

    def test_the_suite_passes_with_no_plant(self) -> None:
        self.assertEqual(0, self.child("").returncode)

    def test_every_planted_fault_is_caught(self) -> None:
        self.assertGreaterEqual(len(PLANTS), 6)
        for name in sorted(PLANTS):
            ran = self.child(name)
            self.assertNotEqual(0, ran.returncode, f"plant {name} was not caught: the suite stayed green")


class ExecutedIsNotAPass(unittest.TestCase):
    """SR2 on noema#1923, new finding 1: a COMPLETED result is the runner's end state; the case's scored verdict is separate. So a row whose cases all ran to the end is EXECUTED, never EXECUTED, and nothing the guard
    prints or returns says "covered" or "passed" for it. A row is proved only by a scored verdict, which this guard does not read."""

    def test_the_states_say_executed_and_never_covered(self) -> None:
        self.assertEqual(("EXECUTED", "NOT_RUN", "UNCOVERED"), executed.STATES)

    def test_a_completed_result_makes_its_row_executed_whatever_the_case_verdict_is(self) -> None:
        failed_score = {**result("C1"), "verdict": {"correct": False}, "passed": False}
        directory = write_results(Path(tempfile.mkdtemp()) / "r", [failed_score])
        report = executed.coverage(doc(("A-01", ["C1"])), executed.read_results(directory, RUN))
        self.assertEqual({"A-01": "EXECUTED"}, report.states)

    def test_the_module_and_the_summary_say_executed_is_not_a_pass(self) -> None:
        self.assertIn("not a pass", executed.__doc__ or "")
        directory = write_results(Path(tempfile.mkdtemp()) / "r", [result("C1")])
        matrix = Path(tempfile.mkdtemp()) / "m.json"
        matrix.write_text(json.dumps(doc(("A-01", ["C1"]))), encoding="utf-8")
        import contextlib
        import io
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            executed.main(["--results", str(directory), "--run-id", RUN, "--matrix", str(matrix)])
        self.assertIn("EXECUTED 1", out.getvalue())
        self.assertIn("not a pass", out.getvalue())
        self.assertNotIn("COVERED", out.getvalue().replace("UNCOVERED", ""))


class AnUnknownPlantFileIsAnError(unittest.TestCase):
    """SR2 on noema#1923, new finding 4: the docstring of apply_marked says an unknown name is an error; a file in `.plant` that names no plant was ignored."""

    def test_a_marker_file_that_names_no_plant_is_refused(self) -> None:
        marker = Path(tempfile.mkdtemp())
        (marker / "no-such-plant").write_text("", encoding="utf-8")
        with self.assertRaises(ValueError):
            apply_marked(marker, executed)

    def test_a_marker_file_that_names_a_plant_is_applied_and_a_readme_is_not_a_plant(self) -> None:
        marker = Path(tempfile.mkdtemp())
        (marker / "README.md").write_text("what this folder is", encoding="utf-8")
        self.assertEqual([], apply_marked(marker, executed))


if __name__ == "__main__":
    unittest.main()
