"""UI-01 (A976, A1001, A1032): turns Playwright's JSON report into one line a journey, with its title and status, a block for each failure, and a count. SYNTHETIC.

A failure's block is the failing step's name and Playwright's error message, both through the mandatory redactor (REQ-SEC-003) and cut to a bound; the workflow's leak scan reads the result
before anything is uploaded. Nothing else of the report is printed: no stack, attachment or page output. Exit 0 when at least one test is reported (whether it passed is Playwright's own exit
code), 1 when there is no result. Usage: python3 -I journeys_summary.py report.json"""
import json
import re
import sys
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[2]
sys.path.append(str(ROOT / "services" / "model"))

from noema_model.platform.masking import load_limits_file  # noqa: E402
from noema_model.platform.redaction import Redactor  # noqa: E402

STATUSES = ("expected", "unexpected", "flaky", "skipped")
LINES, CHARS = 40, 2000
ANSI = re.compile(r"\x1b\[[0-9;?]*[A-Za-z]")


def clean(redactor: Redactor, text: str) -> str:
    """Colour codes and other control characters first, so they cannot split a digit run; then the redactor; a cut only after it."""
    plain = "".join(c for c in ANSI.sub("", text) if c == "\n" or c.isprintable())
    masked: str = redactor.mask_account_numbers(plain)  # typed here: the benchmark's type check does not see the model package
    return masked


def block(redactor: Redactor, title: str, step: str, message: str) -> list[str]:
    body = clean(redactor, message)
    lines = body[:CHARS].split("\n")
    if len(body) > CHARS or len(lines) > LINES:
        lines = lines[:LINES] + ["[cut]"]
    return [f"failure: {title} · step: {clean(redactor, step).replace(chr(10), ' ')}"] + [f"  | {line}" for line in lines]


def failing_step(steps: list[dict[str, Any]]) -> str | None:
    """The deepest step that carries an error."""
    for step in steps:
        if "error" in step:
            return failing_step(step.get("steps", [])) or str(step["title"])
    return None


def failure(redactor: Redactor, title: str, results: list[dict[str, Any]]) -> list[str]:
    for result in reversed(results):
        error = result.get("error") or next(iter(result.get("errors") or []), None)
        if error:
            return block(redactor, title, failing_step(result.get("steps", [])) or "none named", str(error.get("message", "")))
    return []


def tests(suite: dict[str, Any]) -> list[tuple[str, str, list[dict[str, Any]]]]:
    found = [(str(spec["title"]), test["status"] if test["status"] in STATUSES else "unknown", test.get("results", [])) for spec in suite.get("specs", []) for test in spec["tests"]]
    for inner in suite.get("suites", []):
        found += tests(inner)
    return found


def main(path: str) -> int:
    redactor = Redactor.from_limits(load_limits_file(ROOT / "packs" / "fintech" / "limits" / "masking_limits.json"))
    try:
        report = json.loads(Path(path).read_text(encoding="utf-8"))
        found = [row for suite in report["suites"] for row in tests(suite)]
        load_errors = report.get("errors", [])
        lines = [line for error in load_errors for line in block(redactor, "load", "none named", str(error.get("message", "")))]
        for title, status, results in found:
            lines.append(f"journey: {title}: {status}")
            if status in ("unexpected", "flaky"):
                lines += failure(redactor, title, results)
    except (OSError, ValueError, KeyError, TypeError, AttributeError):
        print("journeys: NO RESULT, the browser run left no report that can be read")
        return 1
    for line in lines:
        print(line)
    if not found:
        print(f"journeys: NO RESULT, no test is reported, load errors {len(load_errors)}")
        return 1
    counts = ", ".join(f"{status} {sum(1 for _, s, _ in found if s == status)}" for status in STATUSES)
    print(f"journeys: {len(found)}, {counts}, load errors {len(load_errors)}")
    return 0


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8")  # type: ignore[union-attr]
    raise SystemExit(main(sys.argv[1]))
