"""The vellum profile has its own CI job (ENV-23, ENV-24, ENV-25; A861): it runs the conformance tests, brings the profile up, reaches every target from the enterprise network, runs the qualification kit's own
tests and keeps what it saw. These checks read the workflow only. Usage: python3 -I tools/ci/test_vellum_profile_workflow.py"""
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = ROOT / ".github" / "workflows" / "vellum-profile.yml"


def text() -> str:
    return WORKFLOW.read_text(encoding="utf-8") if WORKFLOW.is_file() else ""


class VellumProfileWorkflow(unittest.TestCase):
    def test_it_runs_on_a_pull_request_that_touches_the_profile_and_holds_no_secret(self) -> None:
        t = text()
        self.assertIn("  pull_request:\n    paths:\n", t)
        for path in ("deploy/compose/**", "synthetic/mock_*/**", "synthetic/test_*conformance.py", "contracts/schemas/action-connector.v1.json", ".github/workflows/vellum-profile.yml"):
            self.assertIn(f"      - '{path}'\n", t, path)
        self.assertIn("permissions:\n  contents: read\n", t)
        self.assertNotIn("secrets.", t)
        for use in re.findall(r"uses: (\S+)", t):
            self.assertRegex(use, r"@[0-9a-f]{40}$")

    def test_it_runs_each_conformance_test_and_says_when_one_target_is_not_in_the_tree(self) -> None:
        t = text()
        for needed in ("synthetic/test_vellum_conformance.py", "synthetic/test_rail_conformance.py", "synthetic/mock_record/scripts/test.sh", "benchmark/environment/test_mock_record.py"):
            self.assertIn(needed, t)
        self.assertIn("ENV-25 NOT RUN", t)

    def test_it_brings_the_profile_up_reaches_the_targets_and_checks_a_refusal(self) -> None:
        t = text()
        self.assertIn("--profile vellum", t)
        for target in ("mock-ledger:8096", "mock-customer:8099", "mock-switch:8102", "mock-destination:8105", "mock-record:8108"):
            self.assertIn(target, t)
        self.assertIn("/v1/describe", t)  # read without a credential must not answer
        self.assertIn("_tushe_net", t)

    def test_it_proves_that_no_truth_port_answers_on_the_enterprise_network(self) -> None:
        """A934: the truth listeners bind on bench_net only. A connection from tushe_net to any truth port must fail."""
        t = text()
        for target in ("mock-ledger:8097", "mock-customer:8100", "mock-switch:8103", "mock-destination:8106", "mock-record:8109"):
            self.assertIn(target, t)
        self.assertIn("nc -z", t)
        self.assertIn("truth port", t)

    def test_it_runs_the_kits_own_tests_without_calling_that_a_qualification(self) -> None:
        t = text()
        self.assertIn("benchmark.connector_kit.test_kit", t)
        self.assertIn("KIT NOT RUN AGAINST THE TARGETS", t)

    def test_what_it_saw_is_kept_even_when_it_fails_and_the_stack_is_removed(self) -> None:
        t = text()
        for needed in ("actions/upload-artifact@", "name: vellum-profile", "down -v"):
            self.assertIn(needed, t)
        self.assertGreaterEqual(t.count("if: always()"), 3)

    def test_safeguards_runs_these_checks(self) -> None:
        self.assertIn("tools/ci/test_vellum_profile_workflow.py", (ROOT / ".github" / "workflows" / "safeguards.yml").read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
