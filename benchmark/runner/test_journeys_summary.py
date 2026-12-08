"""UI-01 (A976, A1001, A1032): what leaves the runner is each journey's title and status and, for a failure, the step's name and Playwright's error message, both through the mandatory redactor. SYNTHETIC."""
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from typing import Any

SCRIPT = Path(__file__).resolve().parent / "journeys_summary.py"
MESSAGE = "\x1b[31mTimeout 60000ms exceeded\x1b[39m for account 1234567890\nCall log:\n  - waiting for getByText('Checking')"


def summary(report: object) -> subprocess.CompletedProcess[str]:
    with tempfile.TemporaryDirectory() as where:
        path = Path(where) / "report.json"
        if report is not None:
            path.write_text(report if isinstance(report, str) else json.dumps(report), encoding="utf-8")
        return subprocess.run([sys.executable, "-I", str(SCRIPT), str(path)], capture_output=True, text=True, encoding="utf-8", check=False)


def spec(title: str, status: str, result: dict[str, Any] | None = None) -> dict[str, Any]:
    return {"title": title, "tests": [{"status": status, "results": [result or {"status": "passed"}]}]}


def report(*specs: dict[str, Any], errors: tuple[dict[str, str], ...] = ()) -> dict[str, Any]:
    return {"suites": [{"title": "journeys.spec.mjs", "specs": [], "suites": [{"title": "group", "specs": list(specs)}]}], "errors": list(errors)}


class Summary(unittest.TestCase):
    def test_each_journey_is_named_with_its_status(self) -> None:
        got = summary(report(spec("J1 happy path", "expected"), spec("J8 later", "skipped")))
        self.assertEqual(0, got.returncode, got.stdout + got.stderr)
        self.assertEqual(["journey: J1 happy path: expected", "journey: J8 later: skipped", "journeys: 2, expected 1, unexpected 0, flaky 0, skipped 1, load errors 0"], got.stdout.splitlines())

    def test_a_failure_gives_the_step_and_the_redacted_error_message(self) -> None:
        failed = {"status": "failed", "error": {"message": MESSAGE, "stack": "at /home/runner/secret-path"}, "stdout": [{"text": "page said 99999999"}],
                  "steps": [{"title": "open the session", "steps": []}, {"title": "read the answer", "error": {}, "steps": [{"title": "wait for the stage of 7777777", "error": {}}]}]}
        got = summary(report(spec("J5 webhook", "unexpected", failed)))
        self.assertEqual(0, got.returncode, got.stdout + got.stderr)
        self.assertEqual(["journey: J5 webhook: unexpected",
                          "failure: J5 webhook · step: wait for the stage of ***7777",
                          "  | Timeout *0000ms exceeded for account ******7890",
                          "  | Call log:",
                          "  |   - waiting for getByText('Checking')",
                          "journeys: 1, expected 0, unexpected 1, flaky 0, skipped 0, load errors 0"], got.stdout.splitlines())
        for never in ("secret-path", "99999999", "1234567890", "\x1b"):
            self.assertNotIn(never, got.stdout + got.stderr)

    def test_a_failure_with_no_named_step_says_so_and_a_long_message_is_cut(self) -> None:
        got = summary(report(spec("J1", "unexpected", {"status": "timedOut", "errors": [{"message": "x\n" * 500}]})))
        lines = got.stdout.splitlines()
        self.assertEqual("failure: J1 · step: none named", lines[1])
        self.assertLessEqual(len(lines), 45)
        self.assertIn("  | [cut]", lines)

    def test_a_report_with_no_test_or_none_at_all_is_no_result(self) -> None:
        none_of_these: tuple[object, ...] = (None, "not json", {"suites": []}, [])
        for given in none_of_these:
            got = summary(given)
            self.assertEqual(1, got.returncode, repr(given))
            self.assertIn("NO RESULT", got.stdout, repr(given))

    def test_a_spec_that_did_not_load_gives_its_message_redacted(self) -> None:
        got = summary({"suites": [], "errors": [{"message": "Cannot find module /home/runner/1234567"}]})
        self.assertEqual(1, got.returncode, got.stdout)
        self.assertIn("  | Cannot find module /home/runner/***4567", got.stdout.splitlines())
        self.assertNotIn("1234567", got.stdout + got.stderr)


if __name__ == "__main__":
    unittest.main()
