"""BEN-12 (A1554, REQ-BEN-002): the script that runs the G2 cases starts the stack the cases need. It is read, not run."""
import re
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = (ROOT / "benchmark" / "g2_run.sh").read_text(encoding="utf-8")


class TheStack(unittest.TestCase):
    def test_the_policy_publisher_is_asked_at_the_address_it_listens_on(self) -> None:
        """A wrong port is POLICY_NOT_PUBLISHED in every policy case (US-08, US-20)."""
        overlay = (ROOT / "deploy" / "compose" / "bench-policy-publisher.yml").read_text(encoding="utf-8")
        listens = re.search(r'LISTEN_ADDR: "0\.0\.0\.0:(\d+)"', overlay)
        asked = re.search(r"--policy-publisher-url http://policy-publisher:(\d+)", SCRIPT)
        assert listens is not None and asked is not None
        self.assertEqual(asked.group(1), listens.group(1))

    def test_the_capabilities_get_a_mode_before_a_case_runs(self) -> None:
        """A capability with no mode is inactive and the core plans no write for it, so every case that needs a write would fail."""
        settings = dict(re.findall(r'^(\w+)="(NOEMA_BENCH_\w+=1(?: NOEMA_BENCH_\w+=1)*)"$', SCRIPT, re.M))
        for target in ("bench-up", "bench-down"):
            line = next(line for line in SCRIPT.splitlines() if f"|| make {target}" in line)
            for name, value in settings.items():
                line = line.replace(f"${name}", value)
            for setting in ("NOEMA_BENCH_OPS=1", "NOEMA_BENCH_MODES=1", "NOEMA_BENCH_POLICY_PUBLISHER=1"):
                self.assertIn(setting, line, target)


class TheOperator(unittest.TestCase):
    """BEN-12 (A2043): a request that waits for a person ends when an operator opens its handoff, so the run has a simulated one. No value of its settings is approved, so none has a default (AGENT-16)."""

    def test_the_stack_has_the_operators_overlay_at_the_start_and_at_the_stop(self) -> None:
        self.assertIn('-f deploy/compose/bench-gw1-handoffs.yml', SCRIPT)
        for target in ("bench-up", "bench-down"):
            line = next(line for line in SCRIPT.splitlines() if f"|| make {target}" in line)
            self.assertIn('BENCH_OVERLAY="$overlays"', line, target)

    def test_the_runner_gets_the_same_arguments_as_the_other_run_with_an_operator(self) -> None:
        self.assertIn("SUITE=gw1-v2 bash tools/ci/gw1_suite.sh runner", SCRIPT)

    def test_a_run_without_the_operators_settings_stops_before_anything_starts(self) -> None:
        whole = {"OPERATOR_TIMEOUT_S": "20", "NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS": "60", "NOEMA_OPS_OPERATOR_SKEW_SECONDS": "0"}
        for missing in whole:
            with self.subTest(missing), tempfile.TemporaryDirectory() as d:
                env = {"PATH": "/usr/bin:/bin", "BENCH_OUT": d, "BENCH_PYTHON": "false", **{k: v for k, v in whole.items() if k != missing}}
                done = subprocess.run(["sh", str(ROOT / "benchmark" / "g2_run.sh"), "rehearsal"], env=env, capture_output=True, text=True, timeout=30, check=False)
                self.assertEqual((done.returncode, list(Path(d).iterdir())), (2, []), done.stdout + done.stderr)
                self.assertIn("must be a whole number of seconds", done.stdout + done.stderr)


if __name__ == "__main__":
    unittest.main()
