"""BEN-29 and BEN-35 (REQ-TST-012, A2323; SR2 on noema#1923, conditions 2 and 4 and two non-blocking notes): defects found in review, each a test that failed before its fix.
1. A suite name with a colon (`evil-decide_confident_wrong:intent`) made a run ID the stack runner refuses (letters, digits, dot, dash and underscore only), so the two such suites could never run under `all`.
2. The dispatch workflow built a run ID from the suite name without removing the colon and had no Go toolchain for the stack's IdP.
3. A row was called COVERED when its cases only COMPLETED; completing is not passing, so the state is named EXECUTED.
4. An unknown `.plant/<name>` marker was ignored, where the plant module's own text says it is an error.
SYNTHETIC (AGENT-25). No oracle or held-out material is read."""
import re
import tempfile
import unittest
from pathlib import Path

from benchmark.matrix import executed
from benchmark.matrix.plants import apply_marked
from benchmark.suites import all_suites

ROOT = Path(__file__).resolve().parents[2]
RUN_ID_OK = re.compile(r"^[A-Za-z0-9_.-]{1,64}$")  # the same rule as tools/ci/bench_stack_run.sh
WORKFLOW = (ROOT / ".github/workflows/bench-suites.yml").read_text(encoding="utf-8")


class RunIds(unittest.TestCase):
    def test_every_run_id_all_hands_the_stack_runner_is_one_it_accepts(self) -> None:
        seen: list[str] = []

        def runner(cmd: list[str]) -> int:
            seen.append(next(a.split("=", 1)[1] for a in cmd if a.startswith("BENCH_STACK_RUN_ID=")))
            return 0

        with tempfile.TemporaryDirectory() as d:
            all_suites.run(Path(d), "all-gh123456", runner)
        self.assertEqual(len(seen), len(all_suites.ORDER))
        for run_id in seen:
            self.assertRegex(run_id, RUN_ID_OK)

    def test_the_dispatch_workflow_default_run_id_has_no_colon(self) -> None:
        line = next(l for l in WORKFLOW.splitlines() if 'run_id="${GIVEN_RUN_ID:-' in l)
        self.assertNotIn("$SUITE-gh", line)
        self.assertIn("//:/_", line)


class Toolchain(unittest.TestCase):
    def test_the_dispatch_job_sets_up_go_before_the_bench_step(self) -> None:
        self.assertIn("actions/setup-go@", WORKFLOW)
        self.assertLess(WORKFLOW.index("actions/setup-go@"), WORKFLOW.index("- id: bench"))


class StateName(unittest.TestCase):
    def test_a_row_whose_cases_completed_is_executed_not_covered(self) -> None:
        self.assertEqual(executed.STATES, ("EXECUTED", "NOT_RUN", "UNCOVERED"))
        doc = {"version": "1", "data_label": "SYNTHETIC", "source": "x", "fault_kinds": [], "rows": [{"id": "A-01", "family": "A", "scenario": "s", "expected": "e", "cases": ["C1"]}]}
        read = executed.Read(frozenset({"C1"}))
        self.assertEqual(executed.coverage(doc, read).states, {"A-01": "EXECUTED"})

    def test_the_text_says_a_completed_case_is_not_a_passed_case(self) -> None:
        text = (ROOT / "benchmark/matrix/README.md").read_text(encoding="utf-8")
        self.assertIn("completed is not passed", text.lower())


class Markers(unittest.TestCase):
    def test_an_unknown_plant_marker_is_an_error_not_ignored(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            (Path(d) / "no-such-plant").write_text("", encoding="utf-8")
            with self.assertRaises(ValueError):
                apply_marked(Path(d), executed)


if __name__ == "__main__":
    unittest.main()
