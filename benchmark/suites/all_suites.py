"""BEN-29 (REQ-BEN-004, REQ-TST-005): run every named suite in turn with `make bench-<suite>` (each from `make reset`), keep going after a failure, and write one record, all-run.json,
naming each suite's run ID and exit code. Exit: 3 if any suite did not run (not run, no access), else 2 if any had bad input, else 1 if any failed, else 0. A suite that did not run
is recorded NOT_RUN and fails the whole; it is never read as a pass. Never reads the held-out layer (INV-22). Usage: python -m benchmark.suites.all_suites --out benchmark/out --run-id <id>"""
import argparse
import json
import subprocess
import sys
from collections.abc import Callable, Sequence
from pathlib import Path

ORDER: tuple[str, ...] = ("smoke-30", "us", "chaos", "evil", "full", "g1")
STATUS = {0: "PASSED", 1: "FAILED", 2: "BAD_INPUT", 3: "NOT_RUN"}


def command(suite: str, run_id: str) -> list[str]:
    if suite == "g1":
        return ["make", "bench-g1", f"BENCH_G1_ID={run_id}"]
    return ["make", f"bench-{suite}", f"BENCH_SUITE_RUN_ID={run_id}"]


def run(out: Path, run_id: str, runner: Callable[[list[str]], int]) -> int:
    results = []
    for suite in ORDER:
        sid = f"{suite}-{run_id}"
        code = runner(command(suite, sid))
        results.append({"suite": suite, "run_id": sid, "exit": code, "status": STATUS.get(code, "FAILED")})
    out.mkdir(parents=True, exist_ok=True)
    (out / "all-run.json").write_text(json.dumps({"run_id": run_id, "suites": results}, indent=1) + "\n", encoding="utf-8")
    codes = {r["exit"] for r in results}
    for worst in (3, 2, 1):
        if worst in codes:
            return worst
    return 0 if codes == {0} else 1


def main(argv: Sequence[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--out", type=Path, default=Path("benchmark/out"))
    ap.add_argument("--run-id", required=True)
    args = ap.parse_args(argv)
    return run(args.out, args.run_id, lambda cmd: subprocess.run(cmd, check=False).returncode)


if __name__ == "__main__":
    sys.exit(main())
