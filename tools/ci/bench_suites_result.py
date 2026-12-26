"""The Result step of the bench-suites dispatch (BEN-29, A2323). Passes (exit 0) only if the command exited 0 AND the suite's own record says it ran: for `all`, benchmark/out/all-run.json lists at least one suite
and every one is PASSED; for one suite, <out>/<suite>/suite-run.json carries this run's ID, status COMPLETE and at least one selected case. A zero exit with no record, another run's record, a NOT_RUN suite or an
empty list FAILS: a suite that did not run is never a pass. Usage: python3 -I tools/ci/bench_suites_result.py --out benchmark/out --suite <name|all> --code <exit> --run-id <id>"""
import argparse
import json
import sys
from pathlib import Path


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
