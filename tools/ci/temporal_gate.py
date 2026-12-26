#!/usr/bin/env python3
"""The gate of the core-temporal job (STM-04, A2164; INV-30, REQ-EXE-006).

Some tests of the core need a real Temporal server and skip without its address (NOEMA_TEST_TEMPORAL_ADDRESS). `go test` reports a skipped test as a pass, so a job that only ran it could be green with nothing
proved. This script names those tests from the sources, so a new one is run without a change here, and refuses a log in which one of them did not pass.

Usage: temporal_gate.py image            the Temporal image, with its digest, that deploy/compose/docker-compose.yml pins
       temporal_gate.py run              the -run pattern and the packages, for `go test` in services/core
       temporal_gate.py check LOG        exit 1 unless LOG (`go test -json`) shows every one of them passed, with nothing skipped or failed

What it does not see: a test that reaches the setting through a helper function in ANOTHER file. A helper in a file that names the setting is refused, so the read stays in the test itself.
"""
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CORE = ROOT / "services" / "core"
COMPOSE = ROOT / "deploy" / "compose" / "docker-compose.yml"
SETTING = "NOEMA_TEST_TEMPORAL_ADDRESS"
FUNC = re.compile(r"^func (?:\([^)]*\) )?(\w+)", re.M)
CONST = re.compile(r"\b(\w+)\s*=\s*\"" + SETTING + '"')
IMAGE = re.compile(r"^\s*image:\s*(temporalio/\S+)\s*$", re.M)
PINNED = re.compile(r"temporalio/auto-setup:[0-9.]+@sha256:[0-9a-f]{64}")


def image(compose: str) -> str:
    found: set[str] = set(IMAGE.findall(compose))
    if len(found) != 1 or not PINNED.fullmatch(next(iter(found))):
        raise ValueError("the Compose file does not name exactly one Temporal image with a digest")
    return found.pop()


def gated(core: Path) -> set[tuple[str, str]]:
    """(package directory, test) of every test function that names the setting, by its value or by the constant of its package that holds it."""
    found: set[tuple[str, str]] = set()
    for folder in sorted({p.parent for p in core.rglob("*_test.go")}):
        texts = {p: p.read_text(encoding="utf-8") for p in sorted(folder.glob("*_test.go"))}
        names = {SETTING} | {m for p in sorted(folder.glob("*.go")) for m in CONST.findall(p.read_text(encoding="utf-8"))}
        wanted = re.compile(r"\b(?:" + "|".join(sorted(names)) + r")\b")
        for path, text in texts.items():
            starts = list(FUNC.finditer(text))
            for i, m in enumerate(starts):
                body = text[m.start():starts[i + 1].start() if i + 1 < len(starts) else len(text)]
                body = body.split("\n}\n", 1)[0]  # what follows the function (a constant, a comment) is not its body
                if not wanted.search(body):
                    continue
                if not m.group(1).startswith("Test"):
                    raise ValueError(f"{path.relative_to(core)}: {m.group(1)} reads {SETTING} and is not a test: read it in the test itself, so the test can be found")
                found.add((folder.relative_to(core).as_posix(), m.group(1)))
    if not found:
        raise ValueError(f"no test under {core.name} names {SETTING}")
    return found


def problems(log: str, tests: set[tuple[str, str]]) -> list[str]:
    """`log` is the standard output of `go test -json` and nothing else (the workflow writes only that stream to the file): any other line is a problem, so a truncated or edited log never passes."""
    if not tests:
        return ["no gated test is known"]
    out: list[str] = []
    passed: set[tuple[str, str]] = set()
    folders = sorted({folder for folder, _ in tests})
    for line in log.splitlines():
        try:
            event = json.loads(line)
            action, package, test = event["Action"], event.get("Package", ""), event.get("Test", "")
        except (ValueError, KeyError, TypeError, AttributeError):
            out.append("the log holds a line that is not a go test -json event")
            continue
        folder = next((f for f in folders if package.endswith("/" + f)), package)
        if action == "pass":
            passed.add((folder, test))
        elif action in ("skip", "fail"):
            out.append(f"{folder} {test}".rstrip() + f": {action}")
    out += [f"{folder} {test}: did not pass" for folder, test in sorted(tests) if (folder, test) not in passed and f"{folder} {test}: skip" not in out]
    return list(dict.fromkeys(out))


def main(argv: list[str]) -> int:
    if argv[1:] == ["image"]:
        print(image(COMPOSE.read_text(encoding="utf-8")))
    elif argv[1:] == ["run"]:
        tests = gated(CORE)
        print("^(" + "|".join(sorted({t for _, t in tests})) + ")$", *sorted({"./" + f for f, _ in tests}))
    elif len(argv) == 3 and argv[1] == "check":
        tests = gated(CORE)
        found = problems(Path(argv[2]).read_text(encoding="utf-8"), tests)
        for item in found:
            print("temporal gate FAIL: " + item)
        if found:
            return 1
        for folder, test in sorted(tests):
            print(f"temporal gate OK: {folder} {test} passed on a real server")
    else:
        print(__doc__, file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main(sys.argv))
    except (OSError, ValueError) as exc:
        print(f"temporal gate FAIL: {exc}")
        sys.exit(1)
