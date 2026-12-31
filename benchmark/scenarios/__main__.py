"""python -m benchmark.scenarios generate|coverage|confusion (--results or --report). The seed is an argument; nothing is read from the environment."""
import argparse
import json
import sys
from pathlib import Path

from benchmark.scenarios import confusion, coverage, driver, generate

DEFAULT_SEED = 20261020


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="benchmark.scenarios")
    sub = p.add_subparsers(dest="cmd", required=True)
    g = sub.add_parser("generate")
    g.add_argument("--seed", type=int, default=DEFAULT_SEED)
    g.add_argument("--out", required=True)
    c = sub.add_parser("coverage")
    c.add_argument("--seed", type=int, default=DEFAULT_SEED)
    k = sub.add_parser("confusion")
    k.add_argument("--scenarios", required=True, help="a directory written by generate")
    k.add_argument("--results", help="a JSON-lines file: one {scenario_id, observed | disposition | not_run} per line")
    k.add_argument("--report", action="append", default=[], help="a report.json of the scripted Mode 2 caller (ING-21); the driver reads it instead of --results")
    k.add_argument("--out", required=True)
    a = p.parse_args(argv)
    if a.cmd == "generate":
        try:
            suite = generate.build(a.seed)
        except generate.CoverageGap as e:
            print(f"coverage gap, nothing written: {e}", file=sys.stderr)
            return 1
        out = Path(a.out)
        out.mkdir(parents=True, exist_ok=True)
        for name, data in suite.files().items():
            (out / name).write_bytes(data)
        print(f"{generate.GENERATOR_NAME} {generate.GENERATOR_VERSION} seed {a.seed}: {len(suite.scenarios)} scenarios written to {a.out}")
        return 0
    if a.cmd == "coverage":
        suite = generate.build(a.seed)
        cn = coverage.counts(suite.scenarios)
        print(json.dumps({"by_outcome": cn.by_outcome, "violations": coverage.violations(suite.scenarios)}, indent=1))
        return 0
    if (a.results is None) == (not a.report):
        print("give --results or --report, one of them", file=sys.stderr)
        return 2
    root = Path(a.scenarios)
    scenarios = [json.loads(f.read_text()) for f in sorted(root.glob("BO1-*.json"))]
    if a.report:
        results = driver.results(scenarios, driver.read_reports([Path(x) for x in a.report]))
    else:
        results = [json.loads(line) for line in Path(a.results).read_text().splitlines() if line.strip()]
    try:
        rep = confusion.report(scenarios, results)
    except confusion.ResultError as e:
        print(f"unreadable results: {e}", file=sys.stderr)
        return 2
    out = Path(a.out)
    out.mkdir(parents=True, exist_ok=True)
    (out / "confusion.json").write_text(json.dumps(rep, sort_keys=True, indent=1) + "\n")
    (out / "confusion.md").write_text(confusion.markdown(rep))
    print(f"wrote {out / 'confusion.md'}; false_execute {rep['overall']['false']['false_execute']['k']} of {rep['overall']['false']['false_execute']['n']}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
