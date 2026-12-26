"""BEN-29 (A2323): tools/ci/bench_stack_run.sh is the one way a suite runs through the bench stack (the stand-in loader, the bench and proxy credentials and the five IdP flags that `make bench-up` writes).
`--check` validates and prints what it would run, and starts nothing. Every refusal below is real (the real script, nothing stubbed); a run of the stack itself is a dispatch of bench-suites.yml.
Usage: python3 -I tools/ci/test_bench_stack_run.py"""
import json
import os
import re
import subprocess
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


if __name__ == "__main__":
    unittest.main()
