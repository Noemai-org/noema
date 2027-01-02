"""The smallest executor of the hidden layer (A2329, A2331): it hands a generated suite to the public runner (`python -m benchmark.runner --suite DIR --out DIR`) with the stack arguments an operator committed to a file,
one argument per line, and says one fixed word. It never returns, prints or logs what the runner printed: that output names scenarios.

`NOT_EVALUATED` means nothing answered (no argument file, or the runner's own exit 3, "not run, no access"); it is never turned into a score. `RAN` means the runner finished (exit 0, or 1 for an incomplete run: scoring decides
what that is worth). `REFUSED` means an argument names the held-out set or the oracle (INV-22, A2328). `FAILED` is anything else. A composed stack with a canary build behind these arguments does not exist yet (status/G3-hidden.md, OPEN).
SYNTHETIC."""
import os
import re
import subprocess
import sys
from pathlib import Path
from typing import Callable

from benchmark.hidden.canary_build import child_env

NEVER_OPENED = re.compile(r"(?i)oracle|held[-_ ]?out")
Runner = Callable[[list[str]], tuple[int, str]]
TIMEOUT_SECONDS = 6 * 60 * 60  # an upper bound so a hung runner is a failure, not a hang; not a safety threshold


def subprocess_runner(command: list[str]) -> tuple[int, str]:
    try:
        done = subprocess.run(command, capture_output=True, text=True, timeout=TIMEOUT_SECONDS, env=child_env(dict(os.environ)), check=False)  # the Founder's seed is never in the child's environment (INV-22)
    except (OSError, subprocess.TimeoutExpired):
        return 2, ""
    return done.returncode, done.stdout + done.stderr


def run_scenarios(suite_dir: Path, out_dir: Path, args_file: Path | None, runner: Runner = subprocess_runner) -> str:
    if args_file is None or not args_file.is_file():
        return "NOT_EVALUATED"
    stack_args = [line.strip() for line in args_file.read_text(encoding="utf-8").splitlines() if line.strip()]
    if any(NEVER_OPENED.search(arg) for arg in stack_args):
        return "REFUSED"
    code, _ = runner([sys.executable, "-m", "benchmark.runner", "--suite", str(suite_dir), "--out", str(out_dir), *stack_args])  # the output is dropped on purpose
    return {0: "RAN", 1: "RAN", 3: "NOT_EVALUATED"}.get(code, "FAILED")
