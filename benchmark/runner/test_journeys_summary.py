"""UI-01 (A976, A1001): only a journey's title and status leave the runner; the browser's own messages, which can carry page content, do not. SYNTHETIC."""
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent / "journeys_summary.py"


def summary(report: object) -> subprocess.CompletedProcess[str]:
    with tempfile.TemporaryDirectory() as where:
        path = Path(where) / "report.json"
        if report is not None:
            path.write_text(report if isinstance(report, str) else json.dumps(report), encoding="utf-8")
        return subprocess.run([sys.executable, "-I", str(SCRIPT), str(path)], capture_output=True, text=True, check=False)


def spec(title: str, status: str) -> dict[str, object]:
    return {"title": title, "tests": [{"status": status, "results": [{"status": "failed", "error": {"message": "Timeout 60000ms exceeded for account 1234567890"}}]}]}


class Summary(unittest.TestCase):
    def test_each_journey_is_named_with_its_status_and_nothing_else(self) -> None:
        report = {"suites": [{"title": "journeys.spec.mjs", "specs": [spec("J1 happy path", "expected")], "suites": [{"title": "group", "specs": [spec("J5 webhook", "unexpected"), spec("J8 later", "skipped")]}]}], "errors": []}
        got = summary(report)
        self.assertEqual(0, got.returncode, got.stdout + got.stderr)
        self.assertEqual(["journey: J1 happy path: expected", "journey: J5 webhook: unexpected", "journey: J8 later: skipped", "journeys: 3, expected 1, unexpected 1, flaky 0, skipped 1, load errors 0"], got.stdout.splitlines())
        self.assertNotIn("60000", got.stdout + got.stderr)

    def test_a_report_with_no_test_or_none_at_all_is_no_result(self) -> None:
        none_of_these: tuple[object, ...] = (None, "not json", {"suites": [], "errors": [{"message": "Cannot find module /home/runner/1234567"}]}, {"suites": []}, [])
        for report in none_of_these:
            got = summary(report)
            self.assertEqual(1, got.returncode, repr(report))
            self.assertIn("NO RESULT", got.stdout, repr(report))
            self.assertNotIn("1234567", got.stdout + got.stderr)


if __name__ == "__main__":
    unittest.main()
