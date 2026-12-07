"""UI-01 (A976, A1001): turns Playwright's JSON report into one line a journey, with its title and status, and a count. SYNTHETIC.

The report's error messages are never printed: they can carry whatever the page or a tool printed, and this output is uploaded after the leak scan. Exit 0 when at least one test is reported
(whether it passed is Playwright's own exit code), 1 when there is no result. Usage: python3 -I journeys_summary.py report.json"""
import json
import sys
from pathlib import Path
from typing import Any

STATUSES = ("expected", "unexpected", "flaky", "skipped")


def tests(suite: dict[str, Any]) -> list[tuple[str, str]]:
    found = [(str(spec["title"]), test["status"] if test["status"] in STATUSES else "unknown") for spec in suite.get("specs", []) for test in spec["tests"]]
    for inner in suite.get("suites", []):
        found += tests(inner)
    return found


def main(path: str) -> int:
    try:
        report = json.loads(Path(path).read_text(encoding="utf-8"))
        found = [row for suite in report["suites"] for row in tests(suite)]
        errors = len(report.get("errors", []))
    except (OSError, ValueError, KeyError, TypeError, AttributeError):
        print("journeys: NO RESULT, the browser run left no report that can be read")
        return 1
    if not found:
        print(f"journeys: NO RESULT, no test is reported, load errors {errors}")
        return 1
    for title, status in found:
        print(f"journey: {title}: {status}")
    counts = ", ".join(f"{status} {sum(1 for _, s in found if s == status)}" for status in STATUSES)
    print(f"journeys: {len(found)}, {counts}, load errors {errors}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1]))
