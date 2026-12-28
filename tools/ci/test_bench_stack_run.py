"""BEN-29 (A2323): the stack legs of a suite run are NOT RUN until the stack workflow has a pair mode. `make bench-stack-run` calls tools/ci/bench_stack_not_run.py, which validates its input like the script it
replaces (an unknown suite, g1, a bad run ID or a missing body limit is exit 2) and otherwise says NOT RUN with the reason and exits 3: no stack was started, nothing was scored, nothing is claimed.
The earlier tools/ci/bench_stack_run.sh addressed a `mock-case` service the ledger stack no longer has; no file this PR adds names it (SR2 on noema#1918; coordinator's order of 28 Dec).
Usage: python3 -I tools/ci/test_bench_stack_run.py"""
import json
import os
import re
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "tools/ci/bench_stack_not_run.py"
SUITES = json.loads((ROOT / "benchmark/suites/suites.json").read_text(encoding="utf-8"))["suites"]
REASON = "bench-stack-suite.yml has no pair mode"


def run(*args: str, body: str | None = "1048576") -> subprocess.CompletedProcess[str]:
    env = {k: v for k, v in os.environ.items() if k != "BENCH_MAX_BODY_BYTES"}
    if body is not None:
        env["BENCH_MAX_BODY_BYTES"] = body
    return subprocess.run([sys.executable, "-I", str(SCRIPT), *args], cwd=ROOT, capture_output=True, text=True, env=env, check=False)


class Refusals(unittest.TestCase):
    def test_no_arguments_an_unknown_suite_and_a_bad_run_id_are_refused_with_exit_2(self) -> None:
        for args in ((), ("us",), ("no-such-suite", "r1"), ("g1", "r1"), ("us", "bad id"), ("us", "../x"), ("us", "x" * 65), ("evil-nomode", "r1")):
            got = run(*args)
            self.assertEqual(got.returncode, 2, (args, got.stdout, got.stderr))

    def test_the_body_limit_has_no_default_and_must_be_a_plain_positive_number(self) -> None:
        self.assertEqual(run("us", "r1", body=None).returncode, 2)
        for body in ("", "0", "012", "1e6", "-5", "12 ", "9" * 17):
            self.assertEqual(run("us", "r1", body=body).returncode, 2, body)

    def test_a_refusal_prints_no_value_it_was_given(self) -> None:
        got = run("us", "r1", body="notanumber-SENTINEL")
        self.assertNotIn("SENTINEL", got.stdout + got.stderr)


class NotRun(unittest.TestCase):
    def test_every_suite_that_can_be_asked_for_is_not_run_with_the_reason_and_never_zero(self) -> None:
        for suite in SUITES:
            got = run(suite, "r1")
            self.assertEqual(got.returncode, 2 if suite == "g1" else 3, (suite, got.stdout, got.stderr))
            if suite != "g1":
                self.assertIn("NOT RUN", got.stdout + got.stderr)
                self.assertIn(REASON, got.stdout + got.stderr)

    def test_the_eight_evil_mode_suites_are_all_known(self) -> None:
        self.assertEqual(len([s for s in SUITES if s.startswith("evil-")]), 8)

    def test_it_starts_nothing_and_names_no_held_out_or_oracle_path(self) -> None:
        text = SCRIPT.read_text(encoding="utf-8")
        self.assertIsNone(re.search(r"(?i)heldout|held-out|oracle|docker|subprocess", text))


class NoRetiredService(unittest.TestCase):
    def test_the_stack_script_that_named_the_retired_service_is_gone_and_nothing_this_pr_adds_names_it(self) -> None:
        self.assertFalse((ROOT / "tools/ci/bench_stack_run.sh").exists())
        for rel in ("Makefile", ".github/workflows/bench-suites.yml", "tools/ci/bench_stack_not_run.py", "benchmark/suites/all_suites.py", "benchmark/suites/replay_twice.py"):
            self.assertNotIn("mock-case", (ROOT / rel).read_text(encoding="utf-8"), rel)
            self.assertNotIn("mock_case", (ROOT / rel).read_text(encoding="utf-8"), rel)


if __name__ == "__main__":
    unittest.main()
