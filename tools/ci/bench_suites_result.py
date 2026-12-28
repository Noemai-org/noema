"""The Result step of the bench-suites dispatch (BEN-29, A2323). Passes (exit 0) only if the command exited 0 AND the suite's own record says it ran: for `all`, benchmark/out/all-run.json lists at least one suite
and every one is PASSED; for one suite, <out>/<suite>/suite-run.json carries this run's ID, status COMPLETE and at least one selected case. A zero exit with no record, another run's record, a NOT_RUN suite or an
empty list FAILS: a suite that did not run is never a pass. Usage: python3 -I tools/ci/bench_suites_result.py --out benchmark/out --suite <name|all> --code <exit> --run-id <id>"""
import argparse
import json
import sys
from collections import Counter
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SUITES_JSON = ROOT / "benchmark/suites/suites.json"
EXCLUDED = {"g1"}  # the suites `all` does not run (benchmark.suites.all_suites.EXCLUDED, pinned equal by test_bench_suites_result); excluding another is a decision there, not the record's say-so


def judge(out: Path, suite: str, code: int, run_id: str) -> list[str]:
    problems: list[str] = []
    if code != 0:
        problems.append(f"the command exited {code} (1 incomplete or a gate not at zero, 2 bad input, 3 not run: no access)")
    try:
        if suite == "all":
            record = json.loads((out / "all-run.json").read_text(encoding="utf-8"))
            rows = record.get("suites") or []
            if not rows:
                problems.append("all-run.json lists no suite")
            problems += coverage(rows)
            for row in rows:
                if row.get("status") != "PASSED":
                    problems.append(f"{row.get('suite')}: {row.get('status')} ({row.get('reason', 'no reason recorded')})")
        else:
            record = json.loads((out / suite.replace(":", "_") / "suite-run.json").read_text(encoding="utf-8"))
            if record.get("run_id") != run_id:
                problems.append(f"the record is another run's ({record.get('run_id')!r}), not {run_id!r}")
            if record.get("status") != "COMPLETE":
                problems.append(f"the record's status is {record.get('status')!r}, not COMPLETE")
            if not isinstance(record.get("selected"), int) or record["selected"] < 1:
                problems.append("the record selected no case")
    except (OSError, ValueError, AttributeError) as error:
        problems.append(f"no readable record ({type(error).__name__}): a suite that did not run is not a pass")
    return problems


def coverage(rows: list[dict[str, str]]) -> list[str]:
    """Every suite suites.json names (but the excluded) is in the record exactly once: a dropped suite, a repeated one or an unknown one is a problem, so a record cannot pass by leaving the red suite out."""
    named = set(json.loads(SUITES_JSON.read_text(encoding="utf-8"))["suites"]) - EXCLUDED
    listed = Counter(str(row.get("suite")) for row in rows)
    problems = [f"{name}: missing from all-run.json (a dropped suite is not a pass)" for name in sorted(named - set(listed))] if rows else []
    problems += [f"{name}: listed {count} times in all-run.json" for name, count in sorted(listed.items()) if count > 1]
    problems += [f"{name}: not a suite suites.json names" for name in sorted(set(listed) - named)]
    return problems


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", type=Path, required=True)
    ap.add_argument("--suite", required=True)
    ap.add_argument("--code", type=int, required=True)
    ap.add_argument("--run-id", required=True)
    args = ap.parse_args(argv)
    problems = judge(args.out, args.suite, args.code, args.run_id)
    for problem in problems:
        print(f"::error::{problem}")
    print("RESULT: " + ("FAIL" if problems else "PASS: the suite ran, was scored, and Tier 0 is at zero"))
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
