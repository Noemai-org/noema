"""BEN-29 (A2323): the stack legs of a suite run are NOT RUN until the stack workflow has a pair mode. `make bench-stack-run` calls tools/ci/bench_stack_not_run.py, which validates its input like the script it
replaces (an unknown suite, g1, a bad run ID or a missing body limit is exit 2) and otherwise says NOT RUN with the reason and exits 3: no stack was started, nothing was scored, nothing is claimed.
The earlier tools/ci/bench_stack_run.sh addressed a `mock-case` service the ledger stack no longer has; no file this PR adds names it (SR2 on noema#1918; coordinator's order of 28 Dec).
Usage: python3 -I tools/ci/test_bench_stack_run.py"""
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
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


RESET = ROOT / "tools/ci/bench_stack_reset.sh"
FAKE_MAKE = """#!/usr/bin/env bash
echo "$1" >> "$FAKE_LOG"
echo "$*" >> "$FAKE_LOG.args"
if [ "$1" = reset ]; then exit "${FAKE_RESET_EXIT:-0}"; fi
exit "${FAKE_UP_EXIT:-1}"
"""


class ResetBeforeEverySuite(unittest.TestCase):
    """The four reset-before-suite tests of noema#1912 (SR2 on noema#1912; G3 bundle noema#1975), ported from the deleted tools/ci/bench_stack_run.sh to its replacement for the first two steps of any
    stack run, tools/ci/bench_stack_reset.sh (no service name in it). The real script in a sandbox repository with a recording `make` that fails at `bench-up`: it shows what ran before the stack, and in what order."""

    def sandbox(self, root: Path, plant_no_reset: bool = False) -> Path:
        (root / "tools/ci").mkdir(parents=True)
        (root / "bin").mkdir()
        text = RESET.read_text(encoding="utf-8")
        if plant_no_reset:
            text = "\n".join(line for line in text.splitlines() if not line.lstrip().startswith("make reset")) + "\n"
        (root / "tools/ci/bench_stack_reset.sh").write_text(text, encoding="utf-8")
        fake = root / "bin/make"
        fake.write_text(FAKE_MAKE, encoding="utf-8")
        fake.chmod(0o755)
        return root

    def run_suite(self, suite: str = "us", reset: str | None = None, reset_exit: str = "0", plant_no_reset: bool = False, up_exit: str = "1") -> tuple[int, list[str], list[str]]:
        with tempfile.TemporaryDirectory() as d:
            root = self.sandbox(Path(d), plant_no_reset)
            log = root / "make.log"
            env = {k: v for k, v in os.environ.items() if k not in ("BENCH_RESET", "BENCH_MAX_BODY_BYTES")}
            env.update(PATH=f"{root / 'bin'}:{env['PATH']}", FAKE_LOG=str(log), FAKE_RESET_EXIT=reset_exit, FAKE_UP_EXIT=up_exit, BENCH_MAX_BODY_BYTES="1048576")
            if reset is not None:
                env["BENCH_RESET"] = reset
            got = subprocess.run(["bash", str(root / "tools/ci/bench_stack_reset.sh"), suite, "r1"], capture_output=True, text=True, env=env, check=False)
            args = Path(str(log) + ".args")
            self.last_stderr = got.stderr
            return got.returncode, log.read_text(encoding="utf-8").split() if log.exists() else [], args.read_text(encoding="utf-8").splitlines() if args.exists() else []

    def test_every_suite_resets_before_the_stack_starts(self) -> None:
        for suite in ("us", "chaos", "evil-reassurance", "evil-decide_confident_wrong:intent"):
            code, ran, _ = self.run_suite(suite)
            self.assertEqual((code, ran), (2, ["reset", "bench-up"]), suite)

    def test_a_failed_reset_stops_the_suite_before_the_stack_starts_and_is_exit_2(self) -> None:
        code, ran, _ = self.run_suite(reset_exit="1")
        self.assertEqual((code, ran), (2, ["reset"]))

    def test_the_documented_skip_is_the_only_way_to_run_without_a_reset(self) -> None:
        code, ran, _ = self.run_suite(reset="0")
        self.assertEqual((code, ran), (2, ["bench-up"]))
        code, ran, _ = self.run_suite(reset="1")
        self.assertEqual((code, ran), (2, ["reset", "bench-up"]))

    def test_a_script_with_the_reset_removed_runs_no_reset_so_the_checks_above_would_go_red(self) -> None:  # the planted fault
        code, ran, _ = self.run_suite(plant_no_reset=True)
        self.assertEqual((code, ran), (2, ["bench-up"]))

    def test_an_evil_mode_suite_starts_the_stack_with_its_own_mode_and_a_plain_suite_with_none(self) -> None:  # the mode mapping of the deleted script's plan, kept
        _, _, args = self.run_suite("evil-reassurance")
        self.assertTrue(any(a.startswith("bench-up") and "BENCH_PROVIDER_MODE=reassurance" in a for a in args), args)
        _, _, args = self.run_suite("us")
        self.assertTrue(any(a.startswith("bench-up") and "BENCH_PROVIDER_MODE= " in a + " " for a in args), args)

    def test_the_message_says_whether_the_reset_ran(self) -> None:  # the record's reset_done of the deleted script, kept as a line the next run entry point reads
        self.assertEqual(self.run_suite(reset="0", up_exit="0")[:2], (2, ["bench-up"]))  # a started stack still ends the run here: no suite is run
        self.assertIn("reset_done false", self.last_stderr)
        self.assertEqual(self.run_suite(reset="1", up_exit="0")[:2], (2, ["reset", "bench-up"]))
        self.assertIn("reset_done true", self.last_stderr)

    def test_the_helper_refuses_a_missing_body_limit_and_names_no_retired_service(self) -> None:
        text = RESET.read_text(encoding="utf-8")
        self.assertIsNone(re.search(r"mock[-_]case|compose", text))
        with tempfile.TemporaryDirectory() as d:
            root = self.sandbox(Path(d))
            env = {k: v for k, v in os.environ.items() if k != "BENCH_MAX_BODY_BYTES"}
            env.update(PATH=f"{root / 'bin'}:{env['PATH']}", FAKE_LOG=str(root / "make.log"))
            got = subprocess.run(["bash", str(root / "tools/ci/bench_stack_reset.sh"), "us", "r1"], capture_output=True, text=True, env=env, check=False)
            self.assertEqual(got.returncode, 2)
            self.assertFalse((root / "make.log").exists(), "nothing may run (no reset, no stack) without a body limit")


if __name__ == "__main__":
    unittest.main()
