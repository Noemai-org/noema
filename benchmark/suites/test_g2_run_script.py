"""BEN-12 (A1554, REQ-BEN-002): the script that runs the G2 cases starts the stack the cases need. It is read, not run."""
import re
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


if __name__ == "__main__":
    unittest.main()
