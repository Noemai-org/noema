"""The trigger of the core-frozen-diff workflow (A2404, A1177; REQ-TST-011). This reads the workflow text; it does not run it."""
import re
import unittest
from pathlib import Path

WORKFLOW = Path(__file__).resolve().parents[2] / ".github" / "workflows" / "core-frozen-diff.yml"


class Trigger(unittest.TestCase):
    def setUp(self) -> None:
        self.text = WORKFLOW.read_text(encoding="utf-8")

    def types(self) -> set[str]:
        found = re.search(r"(?m)^  pull_request:\n    types: \[([^\]]*)\]$", self.text)
        self.assertIsNotNone(found, "the pull_request trigger names no types")
        return {t.strip() for t in found.group(1).split(",")}

    def test_a_retarget_runs_the_check_again_on_the_new_base(self) -> None:
        # A retarget is an `edited` event; without it the check keeps its result from the old base (noema#1608: 1803 files from a stale base).
        self.assertIn("edited", self.types())

    def test_the_default_events_are_kept(self) -> None:
        self.assertTrue({"opened", "synchronize", "reopened"} <= self.types())

    def test_the_scope_step_still_reads_the_live_base(self) -> None:
        self.assertIn("BASE_REF: ${{ github.base_ref }}", self.text)
        self.assertIn('--base-branch "origin/$BASE_REF"', self.text)


if __name__ == "__main__":
    unittest.main()
