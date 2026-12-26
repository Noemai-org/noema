"""G3 "replay twice from clean" (BEN-29, REQ-BEN-004, INV-21): a named suite run twice, each leg from `make reset`, then every case diffed by `benchmark.replay --all`.
The orchestration is `run_g1` (every failure kept; not-run and bad input stop the run); this module adds the all-case replay arguments and the evidence record. SYNTHETIC."""
import json
import subprocess
import sys
from collections.abc import Callable
from pathlib import Path
from typing import Any

from benchmark.contracts import pretty_bytes
from benchmark.suites.g1 import accept_named_exclusions, reset_and_up, run_g1

EXCLUSIONS = Path(__file__).resolve().parent.parent / "replay" / "open_exclusions.json"


def replay_argv(suite_dir: str, first: Path, second: Path, out: Path) -> list[str]:
    """Every case of the suite, with only the registry-named open exclusions left out (each listed in the report)."""
    return [sys.executable, "-m", "benchmark.replay", "--suite", suite_dir, "--first", str(first), "--second", str(second), "--all", "--exclude-mutated", "--out", str(out)]


def record(name: str, run_id: str, code: int, report: dict[str, Any] | None) -> dict[str, Any]:
    """Evidence only when the run is clean (exit 0), the replay is IDENTICAL and it covered every case. Anything else says so and is not evidence."""
    verdict = report["verdict"] if report else None
    full = bool(report and report["full_coverage"])
    evidence = bool(report) and code == 0 and verdict == "IDENTICAL" and full
    ids = [report["first"]["run_id"], report["second"]["run_id"]] if report else [f"{run_id}-a", f"{run_id}-b"]
    if report is None:
        headline = f"NOT RUN: no evidence ({name}). Exit code {code}."
    else:
        cov = report["case_coverage"]
        scope = f"on {cov['covered']} of {cov['of']} cases"
        headline = f"Replay twice, {name}: {verdict} {scope}" if evidence else f"NOT EVIDENCE ({name}): replay {verdict} {scope}; exit code {code}"
    return {"suite": name, "headline": headline, "is_evidence": evidence, "exit_code": code, "replay_verdict": verdict, "full_coverage": full if report else None,
            "run_ids": ids, "commit_sha": report["commit_sha"] if report else None, "seed": report["seed"] if report else None}


def execute(args: Any, passthrough: list[str], main: Callable[[list[str]], int]) -> int:
    out = Path(args.out)
    exclusions = json.loads(EXCLUSIONS.read_text(encoding="utf-8"))["exclusions"]

    def run_leg(leg: str, leg_out: Path) -> int:
        argv = ["run", args.name, "--suite", args.suite, "--out", str(leg_out), "--run-id", f"{args.run_id}-{leg}"]
        argv += ["--commit-sha", args.commit_sha] if args.commit_sha else []
        argv += ["--reset-done"] if args.reset else []
        return accept_named_exclusions(leg_out, main(argv + ["--"] + passthrough), exclusions)

    def run_replay(first: Path, second: Path, replay_out: Path) -> int:
        return subprocess.run(replay_argv(args.suite, first, second, replay_out), check=False).returncode

    def reset() -> int:
        return reset_and_up(lambda cmd: subprocess.run(cmd, check=False).returncode)

    code = run_g1(out, run_leg, run_replay, reset if args.reset else None)
    replay_json = out / "replay" / "replay.json"
    report = json.loads(replay_json.read_text(encoding="utf-8")) if replay_json.is_file() else None
    result = record(args.name, args.run_id, code, report)
    out.mkdir(parents=True, exist_ok=True)
    (out / "replay-twice.json").write_bytes(pretty_bytes(result))
    print(result["headline"])
    return code
