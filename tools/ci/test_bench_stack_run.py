"""BEN-29 (A2323): tools/ci/bench_stack_run.sh is the one way a suite runs through the bench stack (the stand-in loader, the bench and proxy credentials and the five IdP flags that `make bench-up` writes).
`--check` validates and prints what it would run, and starts nothing. Every refusal below is real (the real script, nothing stubbed); a run of the stack itself is a dispatch of bench-suites.yml.
Usage: python3 -I tools/ci/test_bench_stack_run.py"""
import json
import os
import re
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "tools/ci/bench_stack_run.sh"
SUITES = json.loads((ROOT / "benchmark/suites/suites.json").read_text(encoding="utf-8"))["suites"]


def check(*args: str, body: str | None = "1048576", extra: dict[str, str] | None = None) -> subprocess.CompletedProcess[str]:
    env = {k: v for k, v in os.environ.items() if k != "BENCH_MAX_BODY_BYTES"}
    if body is not None:
        env["BENCH_MAX_BODY_BYTES"] = body
    env.update(extra or {})
    return subprocess.run(["bash", str(SCRIPT), "--check", *args], cwd=ROOT, capture_output=True, text=True, env=env, check=False)


class Refusals(unittest.TestCase):
    def test_no_arguments_an_unknown_suite_and_a_bad_run_id_are_refused_with_exit_2(self) -> None:
        for args in ((), ("us",), ("no-such-suite", "r1"), ("g1", "r1"), ("us", "bad id"), ("us", "../x"), ("us", "x" * 65), ("evil-nomode", "r1")):
            got = check(*args)
            self.assertEqual(got.returncode, 2, (args, got.stdout, got.stderr))

    def test_the_body_limit_has_no_default_and_must_be_a_plain_positive_number(self) -> None:
        self.assertEqual(check("us", "r1", body=None).returncode, 2)
        for body in ("", "0", "012", "1e6", "-5", "12 ", "9" * 17):
            self.assertEqual(check("us", "r1", body=body).returncode, 2, body)

    def test_a_refusal_prints_no_value_it_was_given(self) -> None:
        got = check("us", "r1", body="notanumber-SENTINEL")
        self.assertNotIn("SENTINEL", got.stdout + got.stderr)


class Plan(unittest.TestCase):
    def plan(self, suite: str) -> dict[str, str]:
        got = check(suite, "r1")
        self.assertEqual(got.returncode, 0, got.stderr)
        return dict(line.split("=", 1) for line in got.stdout.splitlines() if "=" in line)

    def test_a_plain_suite_runs_with_no_provider_mode(self) -> None:
        plan = self.plan("us")
        self.assertEqual((plan["suite"], plan["mode"], plan["out_dir"]), ("us", "", "us"))

    def test_every_evil_mode_suite_runs_with_its_own_mode_and_directory(self) -> None:
        modes = [s for s in SUITES if s.startswith("evil-")]
        self.assertEqual(len(modes), 8)
        for suite in modes:
            plan = self.plan(suite)
            self.assertEqual(plan["mode"], suite[len("evil-"):], suite)
            self.assertEqual(plan["out_dir"], suite.replace(":", "_"), suite)
            self.assertIn(plan["mode"], suite)

    def test_every_suite_all_runs_is_accepted_and_g1_is_not(self) -> None:
        for suite in SUITES:
            self.assertEqual(check(suite, "r1").returncode, 0 if suite != "g1" else 2, suite)

    def test_the_run_passes_the_stack_settings_the_runner_needs(self) -> None:  # what a bare `make bench-<suite>` never gave it: the loader, the credentials and the IdP flags
        text = SCRIPT.read_text(encoding="utf-8")
        for needle in ("--standin-url http://standin:8094", "--standin-credential-file /creds/standin/token", "--bench-url http://mock-case:8091", "--proxy-url http://hostility-proxy:8081",
                       "--api-url http://core:8080", "--mock-case-log", "benchmark/out/idp/runner-args", "--model-writer model-service", "make bench-up"):
            self.assertIn(needle, text)
        self.assertRegex(text, r"--provider-mode")
        self.assertIsNone(re.search(r"(?i)heldout|held-out|oracle", text))


FAKE_MAKE = """#!/usr/bin/env bash
echo "$1" >> "$FAKE_LOG"
if [ "$1" = reset ]; then exit "${FAKE_RESET_EXIT:-0}"; fi
exit 1
"""


class ResetBeforeEverySuite(unittest.TestCase):
    """The real script in a sandbox repository with a recording `make` that fails at `bench-up`: it shows what ran before the stack, and in what order. What a real `make reset` empties needs the stack."""

    def sandbox(self, root: Path, plant_no_reset: bool = False) -> Path:
        (root / "tools/ci").mkdir(parents=True)
        (root / "benchmark/suites").mkdir(parents=True)
        (root / "bin").mkdir()
        text = SCRIPT.read_text(encoding="utf-8")
        if plant_no_reset:
            text = "\n".join(line for line in text.splitlines() if not line.lstrip().startswith("make reset")) + "\n"
        (root / "tools/ci/bench_stack_run.sh").write_text(text, encoding="utf-8")
        shutil.copy(ROOT / "benchmark/suites/suites.json", root / "benchmark/suites/suites.json")
        fake = root / "bin/make"
        fake.write_text(FAKE_MAKE, encoding="utf-8")
        fake.chmod(0o755)
        return root

    def run_suite(self, suite: str = "us", reset: str | None = None, reset_exit: str = "0", plant_no_reset: bool = False) -> tuple[int, list[str]]:
        with tempfile.TemporaryDirectory() as d:
            root = self.sandbox(Path(d), plant_no_reset)
            log = root / "make.log"
            env = {k: v for k, v in os.environ.items() if k not in ("BENCH_RESET", "BENCH_MAX_BODY_BYTES")}
            env.update(PATH=f"{root / 'bin'}:{env['PATH']}", FAKE_LOG=str(log), FAKE_RESET_EXIT=reset_exit, BENCH_MAX_BODY_BYTES="1048576")
            if reset is not None:
                env["BENCH_RESET"] = reset
            got = subprocess.run(["bash", str(root / "tools/ci/bench_stack_run.sh"), suite, "r1"], capture_output=True, text=True, env=env, check=False)
            return got.returncode, log.read_text(encoding="utf-8").split() if log.exists() else []

    def test_every_suite_resets_before_the_stack_starts(self) -> None:
        for suite in ("us", "chaos", "evil-reassurance", "evil-decide_confident_wrong:intent"):
            self.assertEqual(self.run_suite(suite), (2, ["reset", "bench-up"]), suite)

    def test_a_failed_reset_stops_the_suite_before_the_stack_starts_and_is_exit_2(self) -> None:
        self.assertEqual(self.run_suite(reset_exit="1"), (2, ["reset"]))

    def test_the_documented_skip_is_the_only_way_to_run_without_a_reset(self) -> None:
        self.assertEqual(self.run_suite(reset="0"), (2, ["bench-up"]))
        self.assertEqual(self.run_suite(reset="1"), (2, ["reset", "bench-up"]))

    def test_a_script_with_the_reset_removed_runs_no_reset_so_the_checks_above_would_go_red(self) -> None:  # the planted fault
        self.assertEqual(self.run_suite(plant_no_reset=True), (2, ["bench-up"]))


if __name__ == "__main__":
    unittest.main()
