"""The stack legs of a suite run are NOT RUN (BEN-29; SR2 on noema#1918). `make bench-stack-run` calls this.
The one working way to run a suite in the bench stack is bench-stack-suite.yml, which has no pair mode and cannot be called from another workflow, so a stack pair does not exist yet. This validates its input as the
earlier stack script did (exit 2 for an unknown suite, g1, a bad run ID or a missing or malformed body limit) and otherwise says NOT RUN with the reason and exits 3. It starts nothing, scores nothing and writes no record.
Usage: BENCH_MAX_BODY_BYTES=<n> python3 -I tools/ci/bench_stack_not_run.py <suite> <run_id>"""
import json
import os
import re
import sys
from pathlib import Path

SUITES = Path(__file__).resolve().parents[2] / "benchmark" / "suites" / "suites.json"
REASON = "bench-stack-suite.yml has no pair mode and cannot be called from another workflow (owner: EXE-16 / IL: workflow_call, a wider suite choice, a pair mode)"


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print("usage: bench_stack_not_run.py <suite> <run_id>", file=sys.stderr)
        return 2
    suite, run_id = argv
    known = json.loads(SUITES.read_text(encoding="utf-8"))["suites"]
    if suite not in known or suite == "g1":
        print("bench_stack_not_run: not a suite this runs through the stack", file=sys.stderr)
        return 2
    if not re.fullmatch(r"[A-Za-z0-9_.-]{1,64}", run_id):
        print("bench_stack_not_run: run_id may hold only letters, digits, dot, dash and underscore, at most 64", file=sys.stderr)
        return 2
    if not re.fullmatch(r"[1-9][0-9]{0,15}", os.environ.get("BENCH_MAX_BODY_BYTES", "")):
        print("bench_stack_not_run: BENCH_MAX_BODY_BYTES is required (no default; a positive whole number without a leading zero)", file=sys.stderr)
        return 2
    print(f"NOT RUN: {suite} was not run in the bench stack: {REASON}. Nothing was started or scored.")
    return 3


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
