"""The crash-plant proof can run (TST-05, REQ-TST-008, A2323): the plant applies to the current tree, the marker is the only switch, and the workflow reports the tests' own result.

A plant that no longer applies would turn "the check can fail" into a job that fails for the wrong reason, or never plants. These checks run in the required `checks` job on every pull request."""
import subprocess
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
PATCH = ROOT / "tools/ci/plants/blind-resend.patch"
WORKFLOW = ROOT / ".github/workflows/crash-plant.yml"


class CrashPlant(unittest.TestCase):
    def test_the_plant_applies_to_the_current_controller(self) -> None:
        done = subprocess.run(["git", "apply", "--check", str(PATCH)], cwd=ROOT, capture_output=True, text=True)
        self.assertEqual(done.returncode, 0, done.stderr)

    def test_the_plant_sends_a_second_create_under_a_new_key_and_touches_one_file(self) -> None:
        text = PATCH.read_text(encoding="utf-8")
        files = [line for line in text.splitlines() if line.startswith("+++ ")]
        self.assertEqual(len(files), 1)
        self.assertIn("services/core/execution/controller/controller.go", files[0])
        self.assertIn("c.Out.Dispatch(", text)
        self.assertIn('"retry-"', text)

    def test_only_the_marker_switches_the_plant_and_the_job_reports_the_tests_result(self) -> None:
        text = WORKFLOW.read_text(encoding="utf-8")
        self.assertIn(".plant/crash-blind-resend", text)
        self.assertIn("git apply tools/ci/plants/blind-resend.patch", text)
        self.assertNotIn("continue-on-error", text)
        self.assertNotIn("|| true", text)
        self.assertIn("TestCrashMatrix|TestCrashAfterVerdictStored", text)
        self.assertEqual(text.count("git apply tools/ci/plants/blind-resend.patch"), 1)

    def test_the_marker_is_absent_unless_a_proof_run_is_in_progress(self) -> None:
        marker = ROOT / ".plant/crash-blind-resend"
        self.assertFalse(marker.exists() and "PLANT-ON" not in marker.read_text(encoding="utf-8"), "a marker without PLANT-ON in it")


if __name__ == "__main__":
    unittest.main()
