"""A1117: qualify the `gwsyn` connector against the running SYNTHETIC targets. The tier is what this run measures; no tier is written down here. Each record is printed with the CI run that made it."""
import json
import os
import unittest
from datetime import datetime, timezone

from benchmark.connector_kit import kit, native_live

RETRY_HORIZON_SECONDS = 86400  # SYNTHETIC
VALID_DAYS = 30


class TestGwsynQualification(unittest.TestCase):
    stack: native_live.Stack

    @classmethod
    def setUpClass(cls) -> None:
        missing = native_live.missing_tools()
        if missing:
            if os.environ.get("GITHUB_ACTIONS"):
                raise AssertionError(f"the qualification cannot run in CI without {missing}")
            raise unittest.SkipTest(f"needs {', '.join(missing)}")
        cls.stack = native_live.Stack()
        cls.addClassCleanup(cls.stack.stop)
        cls.stack.start()

    def test_each_bound_command_is_qualified_from_what_the_run_observes(self) -> None:
        for n, command in enumerate(native_live.COMMANDS):
            with self.subTest(command=command):
                target = native_live.GwsynTarget(self.stack, command, f"run{n}")
                result = kit.qualify(target, connector_id="gwsyn", command=command, retry_horizon_seconds=RETRY_HORIZON_SECONDS, valid_days=VALID_DAYS, now=datetime.now(timezone.utc), synthetic_target=True)
                print(f"\nQUALIFICATION SYNTHETIC run_id={os.environ.get('GITHUB_RUN_ID', 'local')} {json.dumps(result, sort_keys=True)}", flush=True)
                # These two show the harness reached the target through the connector: without them a tier would measure a broken harness, not the connector.
                self.assertEqual(result["observations"]["dedup"], "held")
                self.assertEqual(result["observations"]["read_your_writes"], "held")


if __name__ == "__main__":
    unittest.main()
