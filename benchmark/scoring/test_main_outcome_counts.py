"""TST-14 wiring (REQ-BEN-004; AGENT-21, INV-22): `python -m benchmark.scoring` writes the outcome counts and the count tables. SYNTHETIC fixture only.

Seen failing first: the CLI wrote neither file, so the first assertion (the file exists) failed."""
import io
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path

from benchmark.scoring.__main__ import main
from benchmark.scoring.test_cli import run_cli, write_tree

COUNTS = "outcome-counts.md"
REPORTS = "outcome-reports.md"


class WiredOutcomeCountsTest(unittest.TestCase):
    def test_a_scoring_run_writes_the_counts_with_each_outcome_kept_apart(self) -> None:
        """The fixture has two ESCALATE, two CLARIFY and two ALLOW with a target: three counts of two, refusal and error zero."""
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            code, printed = run_cli(root, root / "out")
            self.assertEqual(0, code)
            counts = (root / "out" / COUNTS).read_text(encoding="utf-8")
            for line in ("- autonomous_resolution: 2", "- clarification: 2", "- refusal: 0", "- handoff: 2", "- error: 0"):
                self.assertIn(line, counts)
            reports = (root / "out" / REPORTS).read_text(encoding="utf-8")
            self.assertIn("## Handoff reasons", reports)
            self.assertIn("- execution_outcome_unknown: 2", reports.split("## Refusal reasons")[0])
            self.assertIn(f"Outcome counts: wrote {root / 'out' / COUNTS}", printed)

    def test_the_counts_come_from_the_recorded_results_field_not_another(self) -> None:
        def turn(results: list[dict]) -> None:
            for r in results:
                if r["observed"]["disposition"] == "ALLOW":
                    r["observed"]["disposition"] = "REJECT"
                    r["observed"]["resolved_target"] = None
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root, turn)
            run_cli(root, root / "out")
            counts = (root / "out" / COUNTS).read_text(encoding="utf-8")
            self.assertIn("- autonomous_resolution: 0", counts)
            self.assertIn("- refusal: 2", counts)

    def test_a_result_that_fits_no_outcome_exits_two_and_writes_nothing_never_a_zero_report(self) -> None:
        def odd(results: list[dict]) -> None:
            results[4]["observed"]["disposition"] = "CONFIRM"
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root, odd)
            code, printed = run_cli(root, root / "out")
            self.assertEqual(2, code)
            self.assertIn("input error", printed)
            self.assertFalse((root / "out").exists())

    def test_a_failed_read_of_the_results_exits_two_and_prints_no_counts(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            (root / "results" / "BROKEN.json").write_text("{not json")
            code, printed = run_cli(root, root / "out")
            self.assertEqual(2, code)
            self.assertNotIn("autonomous_resolution", printed)
            self.assertFalse((root / "out" / COUNTS).exists())

    def test_a_rehearsal_writes_no_counts_because_a_rehearsal_is_not_evidence(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            argv = ["--cases", str(root / "cases"), "--oracles", str(root / "oracles"), "--results", str(root / "results"), "--pack", str(root / "pack.json"),
                    "--manifest", str(root / "manifest.json"), "--run-id", "Rehearsal-1", "--out", str(root / "out"), "--rehearsal"]
            with redirect_stdout(io.StringIO()):
                code = main(argv)
            self.assertIn(code, (0, 1))
            self.assertTrue((root / "out" / "scorecard.json").exists())
            self.assertFalse((root / "out" / COUNTS).exists())
            self.assertFalse((root / "out" / REPORTS).exists())

    def test_the_two_files_hold_no_rate_percent_or_total(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_tree(root)
            run_cli(root, root / "out")
            for name in (COUNTS, REPORTS):
                text = (root / "out" / name).read_text(encoding="utf-8")
                self.assertNotIn("%", text)
                self.assertNotIn("total", text.lower())


if __name__ == "__main__":
    unittest.main()
