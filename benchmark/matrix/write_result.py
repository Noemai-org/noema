"""BEN-35 (REQ-TST-012, A2323): write the run result (version 1) that `report.py --results` reads, from the job's own environment: the platform run ID, the run URL of that run and the head the job ran on.
Nothing is filled in: a missing variable is refused, so a result never claims a run it cannot link. Outcomes are PASS or FAIL only. SYNTHETIC.
Usage: python3 -I -m benchmark.matrix.write_result --out run-result.json [--outcomes outcomes.json]   (outcomes.json: {"cases": {name: PASS|FAIL}, "tests": {name: PASS|FAIL}})"""
import argparse
import json
import os
from pathlib import Path
from typing import Any

REQUIRED = ("GITHUB_RUN_ID", "GITHUB_SERVER_URL", "GITHUB_REPOSITORY", "GITHUB_SHA")


class WriteError(ValueError):
    pass


def build_result(env: dict[str, str], cases: dict[str, str], tests: dict[str, str]) -> dict[str, Any]:
    missing = [name for name in REQUIRED if not env.get(name, "").strip()]
    if missing:
        raise WriteError(f"the run result needs {', '.join(missing)} from the job's environment")
    for group in (cases, tests):
        if any(value not in ("PASS", "FAIL") for value in group.values()):
            raise WriteError("an outcome is PASS or FAIL")
    head = env.get("RESULT_HEAD_SHA", "").strip()
    if not head and env.get("GITHUB_EVENT_NAME") == "pull_request":
        raise WriteError("on a pull request event the head is the pull request's head: set RESULT_HEAD_SHA (GITHUB_SHA is the merge commit)")
    run_id = env["GITHUB_RUN_ID"]
    return {
        "version": "1", "run_id": run_id, "run_url": f"{env['GITHUB_SERVER_URL']}/{env['GITHUB_REPOSITORY']}/actions/runs/{run_id}",
        "head_sha": head or env["GITHUB_SHA"], "cases": cases, "tests": tests,
    }


def main() -> None:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--out", type=Path, required=True)
    ap.add_argument("--outcomes", type=Path)
    args = ap.parse_args()
    outcomes = json.loads(args.outcomes.read_text(encoding="utf-8")) if args.outcomes else {}
    result = build_result(dict(os.environ), outcomes.get("cases", {}), outcomes.get("tests", {}))
    args.out.write_text(json.dumps(result, indent=1) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
