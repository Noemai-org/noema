"""The crash-plant proof can run (TST-05, REQ-TST-008, A2323): every plant applies to the current tree, a marker file is the only switch, and the workflow reports the tests' own result.

A plant that no longer applies would turn "the check can fail" into a job that fails for the wrong reason, or never plants. These checks run in the required `checks` job on every pull request."""
import subprocess
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
PLANTS = ROOT / "tools/ci/plants"
WORKFLOW = ROOT / ".github/workflows/crash-plant.yml"
CHAOS_MARKER = "chaos-allow"  # TST-06's plant: chaos.yml applies it; crash-plant.yml must not take it for a crash plant
# plant name: (the one file it changes, text that shows what it plants)
EXPECTED = {
    "recover-resend": ("services/core/execution/controller/recover.go", ["c.Out.Dispatch(", '"recover-"', "c.Grants.Load(", "c.Bind.Plan(", "PrincipalID:", "TargetRef:", "SlotKey:", "ExpectedFrom:"]),
    "verdict-wrong": ("services/core/outcome/verifier/verifier.go", ["unknown(ReasonInconsistent)"]),
}


class CrashPlant(unittest.TestCase):
    def test_there_is_a_patch_for_exactly_the_expected_plants(self) -> None:
        self.assertEqual(sorted(p.stem for p in PLANTS.glob("*.patch")), sorted(EXPECTED))

    def test_every_plant_applies_to_the_current_tree_and_touches_one_file(self) -> None:
        for name, (path, texts) in EXPECTED.items():
            patch = PLANTS / f"{name}.patch"
            done = subprocess.run(["git", "apply", "--check", str(patch)], cwd=ROOT, capture_output=True, text=True)
            self.assertEqual(done.returncode, 0, f"{name}: {done.stderr}")
            text = patch.read_text(encoding="utf-8")
            files = [line for line in text.splitlines() if line.startswith("+++ ")]
            self.assertEqual(len(files), 1, name)
            self.assertIn(path, files[0], name)
            for want in texts:
                self.assertIn(want, text, f"{name}: {want}")

    def test_the_workflow_plants_by_marker_runs_each_plants_check_and_reports_the_tests_result(self) -> None:
        text = WORKFLOW.read_text(encoding="utf-8")
        self.assertNotIn("continue-on-error", text)
        self.assertNotIn("|| true", text)
        self.assertEqual(text.count('git apply "tools/ci/plants/'), 1)
        self.assertIn("ls .plant", text)
        self.assertIn("set -euo pipefail", text, "a pipe into tee hides the tests' exit code without pipefail: the job could never go red")
        self.assertIn("TestCrashMatrix|TestCrashAfterVerdictStored", text)
        for name in EXPECTED:
            self.assertIn(name + ")", text, f"no test selection for {name}")

    def test_the_verdict_plant_returns_a_wrong_verdict_the_database_accepts(self) -> None:
        """SR2 on noema#1919, condition 4: the plant must fail the test's own comparison of the verdict, not a database check on the row's shape."""
        added = [line[1:].strip() for line in (PLANTS / "verdict-wrong.patch").read_text(encoding="utf-8").splitlines() if line.startswith("+") and not line.startswith("+++")]
        self.assertEqual(added, ["return unknown(ReasonInconsistent)"])

    def test_the_workflow_takes_only_a_marker_that_names_a_crash_plant(self) -> None:
        """SR2 on noema#1919, finding 2: a chaos marker in .plant/ made this job fail with 'unknown plant', so the chaos proof could not be read on its own."""
        text = WORKFLOW.read_text(encoding="utf-8")
        scope = text[text.index("- id: scope"):text.index("- if: steps.scope.outputs.run == 'true'")]
        self.assertIn("grep -Fx -f", scope, "the marker is not filtered against the plants this job knows")
        self.assertIn("tools/ci/plants", scope)

    def test_a_marker_is_present_only_for_a_proof_run_and_names_a_plant(self) -> None:
        for marker in (ROOT / ".plant").glob("*") if (ROOT / ".plant").is_dir() else []:
            self.assertTrue(marker.name in EXPECTED or marker.name == CHAOS_MARKER, "a marker names no plant")
            self.assertIn("PLANT-ON", marker.read_text(encoding="utf-8"), "a marker without PLANT-ON in it")

    def test_the_ledger_package_carries_no_spend_hook(self) -> None:
        """Founder ruling 7 (27 Dec 2026), option B: no production change under execution/ledger for this task. Point 1 is a controller boundary."""
        for name in ("boundary.go", "retry.go", "boundary_test.go"):
            text = (ROOT / "services/core/execution/ledger" / name).read_text(encoding="utf-8")
            self.assertNotIn("PointInSpendTxBeforeCommit", text, name)
            self.assertNotIn("IN_SPEND_TX_BEFORE_COMMIT", text, name)

    def test_point_one_is_a_row_labelled_controller_boundary_and_never_in_transaction(self) -> None:
        text = (ROOT / "services/core/adapters/outcome_e2e/crash_test.go").read_text(encoding="utf-8")
        self.assertIn('name: "controller boundary: before the spend call"', text)
        self.assertNotIn("inSpendTx", text)
        self.assertNotIn("PointInSpendTxBeforeCommit", text)
        self.assertNotIn("before the spend commits", text)


if __name__ == "__main__":
    unittest.main()
