#!/usr/bin/env python3
"""TST-03 (A2323): prove that each invariant's property test can fail.

`tools/ci/inv_map.json` lists, for each TESTED invariant, planted faults (`mutants`): a file of the real code, the one text to replace and its replacement. For each fault this applies it, runs the named test, and requires
the test to FAIL (a failed assertion of that test, not a build error), then puts the file back. `--unmutated` runs every deep test with no fault and requires it to pass: the green side of the same proof.
Production code is never edited in git: a fault lives only in the working tree of the job, for the length of one `go test`, and is restored afterwards (and the file is refused if it already has a change).
Usage: inv_mutants.py run [--only ID] [--checks N] [--skip-db]    inv_mutants.py unmutated [--checks N] [--skip-db]
`--skip-db` is for a laptop with no database: the tests that need one are reported SKIPPED-LOCALLY and never counted as proved. CI never passes it. Synthetic; reads no oracle or held-out material."""
import argparse
import re
import subprocess
import sys
from pathlib import Path
from typing import Any

sys.path.insert(0, str(Path(__file__).resolve().parent))
import check_inv_map as cim  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]


DB_TESTS: set[str] = set()  # tests the map marks cost: db
DB_CHECKS = 500  # a test that opens a database for each case runs at most this many cases (the deep default of 10000 would run for hours); set by --db-checks


def go_test(pkg: str, name: str, checks: int, db: bool = False) -> tuple[int, str]:
    cmd = ["go", "test", "-count=1", "-timeout", "20m", f"./{Path(pkg).relative_to('services/core')}", "-run", f"^{name}$", "-v", f"-rapid.checks={min(checks, DB_CHECKS) if db else checks}", "-rapid.nofailfile"]
    p = subprocess.run(cmd, cwd=ROOT / "services/core", capture_output=True, text=True)
    return p.returncode, p.stdout + p.stderr


def first_failure(out: str) -> str:
    for line in out.splitlines():
        s = line.strip()
        if s.startswith(("--- FAIL", "panic:")) or re.search(r"_test\.go:\d+:", s):
            return s[:200]
    return "(no assertion line)"


def dirty(path: Path) -> bool:
    return bool(subprocess.run(["git", "status", "--porcelain", "--", str(path)], cwd=ROOT, capture_output=True, text=True).stdout.strip())


def run_mutant(m: dict[str, Any], checks: int, skip_db: bool) -> tuple[str, str]:
    path = ROOT / m["file"]
    pkg, name = str(Path(m["test"].split("::")[0]).parent), m["test"].split("::")[1]
    if skip_db and (cim.cost_of(ROOT / m["test"].split("::")[0]) == "db" or m["test"] in DB_TESTS):
        return "SKIPPED-LOCALLY", "needs the database"
    if dirty(path):
        return "REFUSED", f"{m['file']} already has a change"
    original = path.read_text(encoding="utf-8")
    if original.count(m["find"]) != 1:
        return "BAD-MUTANT", "the text to replace does not occur exactly once"
    try:
        path.write_text(original.replace(m["find"], m["replace"], 1), encoding="utf-8")
        rc, out = go_test(pkg, name, checks, cim.cost_of(ROOT / m["test"].split("::")[0]) == "db" or m["test"] in DB_TESTS)
    finally:
        path.write_text(original, encoding="utf-8")
    if rc == 0:
        return "SURVIVED", "the test stayed green with the fault planted"
    if f"--- FAIL: {name}" not in out:
        return "NO-RED", "the run failed without failing the named test (a build error?): " + first_failure(out)
    return "RED", first_failure(out)


def mark_db(doc: dict[str, Any]) -> None:
    for row in doc["invariants"].values():
        if row.get("cost") == "db":
            DB_TESTS.update(row.get("deep", []))


def cmd_run(args: argparse.Namespace) -> int:
    doc = cim.load(ROOT / "tools/ci/inv_map.json")
    mark_db(doc)
    bad = 0
    for m in doc["mutants"]:
        if args.only and m["id"] != args.only:
            continue
        state, detail = run_mutant(m, args.checks, args.skip_db)
        print(f"{state:16} INV-{m['inv']} {m['id']}: {m['test'].split('::')[1]} | {detail}", flush=True)
        if state not in ("RED", "SKIPPED-LOCALLY"):
            bad += 1
    print("mutants: every planted fault turned its test red" if not bad else f"mutants: {bad} did not turn their test red")
    return 1 if bad else 0


def cmd_unmutated(args: argparse.Namespace) -> int:
    doc = cim.load(ROOT / "tools/ci/inv_map.json")
    bad = 0
    for d, name, cost in cim.deep_tests(doc, ROOT):
        if args.skip_db and cost == "db":
            print(f"SKIPPED-LOCALLY  {d} {name}")
            continue
        rc, out = go_test(d, name, args.checks, cost == "db")
        ok = rc == 0 and f"--- PASS: {name}" in out
        print(f"{'GREEN' if ok else 'NOT-GREEN':16} {d} {name}", flush=True)
        if not ok:
            bad += 1
            print("    " + first_failure(out))
    print("unmutated: every deep test is green" if not bad else f"unmutated: {bad} not green")
    return 1 if bad else 0


def main() -> int:
    ap = argparse.ArgumentParser()
    sub = ap.add_subparsers(dest="cmd", required=True)
    for name in ("run", "unmutated"):
        p = sub.add_parser(name)
        p.add_argument("--checks", type=int, default=100)
        p.add_argument("--skip-db", action="store_true")
        p.add_argument("--db-checks", type=int, default=500)
        if name == "run":
            p.add_argument("--only")
    args = ap.parse_args()
    global DB_CHECKS
    DB_CHECKS = args.db_checks
    if args.checks < 100:
        ap.error("--checks below 100 proves nothing: a run of fewer cases would let a fault survive")
    return cmd_run(args) if args.cmd == "run" else cmd_unmutated(args)


if __name__ == "__main__":
    sys.exit(main())
