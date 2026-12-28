"""BEN-35 (REQ-TST-012, A2323; SR2 on noema#1909): the report says whether any job writes a run result. While none does, it says plainly that it is NOT coverage:
it names what could be proven, not what was. A job that calls write_result must be named, and the claim must then change. SYNTHETIC."""
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.matrix import matrix, report, stories
from benchmark.matrix.test_stories import shipped_cases

HEAD = "0" * 40


def tree(files: dict[str, str]) -> Path:
    root = Path(tempfile.mkdtemp())
    for name, text in files.items():
        path = root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")
    return root


class Wiring(unittest.TestCase):
    def test_a_tree_where_no_job_calls_the_writer_has_no_wired_job(self) -> None:
        root = tree({".github/workflows/a.yml": "jobs:\n  t:\n    steps:\n      - run: echo hi\n", "Makefile": "x:\n\techo hi\n"})
        self.assertEqual([], report.jobs_that_write_a_result(root))

    def test_a_workflow_that_calls_the_writer_is_named(self) -> None:
        root = tree({".github/workflows/m.yml": "jobs:\n  t:\n    steps:\n      - run: python3 -I -m benchmark.matrix.write_result --out r.json\n"})
        self.assertEqual([".github/workflows/m.yml"], report.jobs_that_write_a_result(root))

    def test_a_make_target_that_calls_the_writer_is_named(self) -> None:
        root = tree({"Makefile": "m:\n\tpython3 -I -m benchmark.matrix.write_result --out r.json\n"})
        self.assertEqual(["Makefile"], report.jobs_that_write_a_result(root))

    def test_a_name_in_a_comment_or_a_doc_is_not_a_job(self) -> None:
        root = tree({".github/workflows/a.yml": "# benchmark.matrix.write_result is not run here\njobs: {}\n", "docs/x.md": "benchmark.matrix.write_result"})
        self.assertEqual([], report.jobs_that_write_a_result(root))

    def test_the_report_says_it_is_not_coverage_when_no_job_writes_a_result(self) -> None:
        out: dict[str, Any] = report.build(matrix.load(), stories.load(), known_cases=shipped_cases(), head_sha=HEAD, wired=[])
        self.assertFalse(out["coverage"]["is_coverage"])
        self.assertEqual([], out["coverage"]["jobs"])
        self.assertIn("NOT COVERAGE", out["coverage"]["note"])

    def test_the_report_names_the_job_when_one_writes_a_result(self) -> None:
        out: dict[str, Any] = report.build(matrix.load(), stories.load(), known_cases=shipped_cases(), head_sha=HEAD, wired=[".github/workflows/m.yml"])
        self.assertEqual([".github/workflows/m.yml"], out["coverage"]["jobs"])
        self.assertNotIn("NOT COVERAGE", out["coverage"]["note"])

    def test_the_shipped_tree_wires_no_job_so_the_shipped_report_says_not_coverage(self) -> None:
        # Planted-fault pair: wiring write_result into a workflow turns this red until the note is true and the tree is updated.
        out = report.build(matrix.load(), stories.load(), known_cases=shipped_cases(), head_sha=HEAD)
        self.assertEqual(out["coverage"]["is_coverage"], bool(report.jobs_that_write_a_result()))


if __name__ == "__main__":
    unittest.main()
