#!/usr/bin/env python3
"""The one gate a component workflow asks before it does heavy work (A2207, A2208 items 2 to 4; PLT-02; REQ-TST-005).

Prints `run=true` or `run=false` (and writes it to $GITHUB_OUTPUT when set). A pull request gets `run=false` only when EVERY changed file is documentation by the rule of docs_only.py
(a `.md` file or a status note; never a `.md` under contracts/, packs/, tools/, .github/, deploy/ or benchmark/fault_plans/, never AGENTS.md or CLAUDE.md), or when no changed file matches the
component's regular expression. Every other case is `run=true`: a push to main, a dispatch, a schedule, an empty or unreadable change list, and any non-documentation file that matches.

The skip is at job level: the workflow always starts, this step answers, and every later step reads `steps.changed.outputs.run`. A skipped step reports success, so the head stays green and
the check is never pending; a workflow-level `paths:` filter would leave a required check pending (A2208 item 3).

Usage: changed_gate.py <event-name> <base-sha> <regex>   (the head is the checked-out HEAD; needs a checkout with fetch-depth 0). The regex is a Python regular expression searched in each path."""
import os
import re
import subprocess
import sys
from collections.abc import Sequence
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import docs_only  # noqa: E402


def decide(event: str, files: Sequence[str], pattern: str) -> bool:
    """True if the component's heavy work must run."""
    if event != "pull_request":
        return True
    cleaned = [f.strip() for f in files]
    if not cleaned or any(not f for f in cleaned):
        return True
    if not docs_only.heavy_needed(cleaned):
        return False
    rx = re.compile(pattern)
    return any(rx.search(f) for f in cleaned)


def main(argv: Sequence[str]) -> int:
    if len(argv) != 4:
        print(__doc__, file=sys.stderr)
        return 2
    event, base, pattern = argv[1], argv[2], argv[3]
    try:
        re.compile(pattern)
    except re.error as exc:
        print(f"the regular expression is not valid: {exc}", file=sys.stderr)
        return 2
    files: list[str] = []
    if event == "pull_request" and base:
        out = subprocess.run(["git", "diff", "--name-only", "--no-renames", base, "HEAD"], capture_output=True, text=True)
        if out.returncode == 0:
            files = out.stdout.splitlines()
    run = "true" if decide(event, files, pattern) else "false"
    print(f"changed files: {len(files)}; run: {run}")
    target = os.environ.get("GITHUB_OUTPUT")
    if target:
        with open(target, "a", encoding="utf-8") as handle:
            handle.write(f"run={run}\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
