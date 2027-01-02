"""BEN-35 (A2323, REQ-TST-012, AGENT-21): matrix coverage derived from the result IDs of an EXECUTED run, never from the matrix's own case lists.
A row is EXECUTED only when every case it names has a COMPLETED result carrying this run's ID. EXECUTED is not a pass: COMPLETED is the runner's end state, the case's scored verdict is separate and this guard does not read it, so a row can be EXECUTED while its case fails the scorer. Only a scored verdict proves a row. A row that names cases none of which (or only some of which) completed is NOT_RUN (an ERROR result is not an
executed case). A row that names no case is UNCOVERED. The guard exits 0 only when every row is EXECUTED (not a pass), 1 when one is open, 2 for a malformed matrix, 3 when no readable result exists (not run, never a pass).
Reads one results directory and the matrix; no network, no oracle, no held-out layer (INV-22). SYNTHETIC.
Usage: python -m benchmark.matrix.executed --results DIR --run-id ID [--matrix FILE]"""
import argparse
import ast
import json
import sys
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

from benchmark.matrix.matrix import MATRIX, MatrixError, uncovered

STATES = ("EXECUTED", "NOT_RUN", "UNCOVERED")
SKIP_NAMES = {"skip", "skipIf", "skipUnless", "expectedFailure", "skipTest"}


@dataclass(frozen=True)
class Read:
    executed: frozenset[str]
    errored: dict[str, str] = field(default_factory=dict)
    unreadable: int = 0
    seen: int = 0


@dataclass
class Report:
    states: dict[str, str]
    totals: dict[str, int]
    missing: dict[str, list[str]]
    errored: dict[str, str]


def read_results(results: Path, run_id: str) -> Read:
    """The cases of `run_id` that COMPLETED. Unreadable files and results with no case ID or no status are counted, never taken as executed; results of another run are ignored."""
    executed: set[str] = set()
    errored: dict[str, str] = {}
    unreadable = seen = 0
    for path in sorted(results.glob("*.json")) if results.is_dir() else []:
        try:
            item = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            unreadable += 1
            continue
        if not isinstance(item, dict) or not isinstance(item.get("case_id"), str) or not isinstance(item.get("status"), str):
            unreadable += 1
            continue
        if run_id and item.get("run_id") != run_id:
            continue
        seen += 1
        if item["status"] == "COMPLETED":
            executed.add(item["case_id"])
        else:
            errored[item["case_id"]] = item["status"]
    return Read(frozenset(executed), errored, unreadable, seen)


def coverage(doc: dict[str, Any], read: Read) -> Report:
    uncovered(doc)  # a malformed matrix is refused here, never read as covered
    states: dict[str, str] = {}
    missing: dict[str, list[str]] = {}
    for row in doc["rows"]:
        cases: list[str] = row["cases"]
        if not cases:
            states[row["id"]] = "UNCOVERED"
            continue
        absent = [c for c in cases if c not in read.executed]
        states[row["id"]] = "EXECUTED" if not absent else "NOT_RUN"
        if absent:
            missing[row["id"]] = absent
    totals = {k: sum(1 for v in states.values() if v == k) for k in STATES}
    named = {c for row in doc["rows"] for c in row["cases"]}
    return Report(states, totals, missing, {c: s for c, s in read.errored.items() if c in named})


def skipped_tests(paths: list[Path]) -> list[str]:
    """Every skipped test in the given files, found in the syntax tree (a word in a string or a comment is not a skip): decorators and calls of skip, skipIf, skipUnless, expectedFailure and skipTest."""
    found: dict[tuple[str, int], str] = {}
    for path in paths:
        tree = ast.parse(path.read_text(encoding="utf-8"), filename=str(path))
        for node in ast.walk(tree):
            if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                for deco in node.decorator_list:
                    target = deco.func if isinstance(deco, ast.Call) else deco
                    name = target.attr if isinstance(target, ast.Attribute) else target.id if isinstance(target, ast.Name) else None
                    if name in SKIP_NAMES:
                        found[(str(path), deco.lineno)] = f"{path}:{deco.lineno} @{name}"
            elif isinstance(node, ast.Call) and isinstance(node.func, ast.Attribute) and node.func.attr in SKIP_NAMES:
                found.setdefault((str(path), node.lineno), f"{path}:{node.lineno} .{node.func.attr}()")
    return [found[k] for k in sorted(found)]


def guarded_test_files(root: Path) -> list[Path]:
    """The test files that prove the matrix rows and their coverage: the matrix, rows-v1, governed-v1 and the suite that registers rows-v1. (test_all_suites.py proves the dispatch, not a row, and holds one skipUnless on `make` being installed.)"""
    names = [root / "benchmark" / "matrix", root / "benchmark" / "generator", root / "benchmark" / "suites"]
    wanted = ("test_executed_coverage.py", "test_governed_writes_matrix.py", "test_rows_cases.py", "test_rows_inert.py", "test_governed_cases.py", "test_rows_suite.py")
    return sorted(p for d in names for p in d.glob("test_*.py") if p.name in wanted)


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--results", type=Path, required=True)
    ap.add_argument("--run-id", required=True)
    ap.add_argument("--matrix", type=Path, default=MATRIX)
    args = ap.parse_args(argv)
    try:
        doc = json.loads(args.matrix.read_text(encoding="utf-8"))
        read = read_results(args.results, args.run_id)
        if read.seen == 0:
            print(f"NOT RUN: no readable result of run {args.run_id} in {args.results}; nothing is covered by a run that did not happen ({read.unreadable} unreadable)")
            return 3
        report = coverage(doc, read)
    except (MatrixError, OSError, ValueError, KeyError, TypeError) as error:
        print(f"::error::the matrix is unusable: {error}")
        return 2
    for rid, state in report.states.items():
        if state != "EXECUTED":
            print(f"{state}: {rid}" + (f" (no result: {', '.join(report.missing[rid])})" if rid in report.missing else ""))
    print(f"coverage from executed results of {args.run_id}: " + ", ".join(f"{k} {report.totals[k]}" for k in STATES) + f" of {len(report.states)} rows (EXECUTED means the cases ran to the end: not a pass, no verdict was read); {len(report.errored)} named cases ended in a status other than COMPLETED")
    return 0 if report.totals["NOT_RUN"] == 0 and report.totals["UNCOVERED"] == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
