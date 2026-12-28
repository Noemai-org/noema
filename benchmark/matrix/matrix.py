"""BEN-35: load the governed-writes adversarial matrix and say which rows have no case yet. Pure: reads one committed file. SYNTHETIC."""
import argparse
import json
import re
import sys
from pathlib import Path
from typing import Any

MATRIX = Path(__file__).resolve().parent / "governed_writes.v1.json"
ROW_KEYS = {"id", "family", "scenario", "expected", "cases"}
OPTIONAL_KEYS = {"tests", "partial"}
ROOT = Path(__file__).resolve().parents[2]


class MatrixError(ValueError):
    pass


def load() -> dict[str, Any]:
    doc: dict[str, Any] = json.loads(MATRIX.read_text(encoding="utf-8"))
    return doc


def _rows(doc: dict[str, Any]) -> list[dict[str, Any]]:
    rows = doc.get("rows")
    if doc.get("data_label") != "SYNTHETIC" or not isinstance(rows, list) or not rows:
        raise MatrixError("the matrix must be labelled SYNTHETIC and have rows")
    seen: set[str] = set()
    for row in rows:
        if not isinstance(row, dict) or not ROW_KEYS <= set(row) <= ROW_KEYS | OPTIONAL_KEYS or not isinstance(row["cases"], list) or not all(isinstance(c, str) and c for c in row["cases"]):
            raise MatrixError("a row has exactly id, family, scenario, expected and a list of case ids, and may add a list of tests and a one-line gap (partial)")
        if "partial" in row and not (isinstance(row["partial"], str) and row["partial"].strip()):
            raise MatrixError(f"{row.get('id')!r}: partial is a non-blank one-line gap")
        tests = row.get("tests", [])
        if not isinstance(tests, list) or not all(isinstance(t, str) and "::" in t and all(t.split("::", 1)) for t in tests):
            raise MatrixError(f"{row.get('id')!r}: tests is a list of 'path::Func' or 'path::Func/subtest' strings")
        if not all(isinstance(row[k], str) and row[k].strip() for k in ("id", "family", "scenario", "expected")) or row["id"] in seen:
            raise MatrixError(f"a row is blank or repeated: {row['id']!r}")
        seen.add(row["id"])
    return list(rows)


def uncovered(doc: dict[str, Any]) -> list[str]:
    """The ids of the rows that name no case and no test, in matrix order. A malformed matrix is refused, never read as covered."""
    return [row["id"] for row in _rows(doc) if not row["cases"] and not row.get("tests")]


def _without_other_functions(text: str, keep: str) -> str:
    """The Go source with the body of every top-level function except `keep` removed (a function runs from its `func` line to the next line that is a lone `}`), so a subtest name that appears only inside another test function does not count."""
    kept: list[str] = []
    skipping = False
    for line in text.split("\n"):
        if not skipping and line.startswith("func ") and not line.startswith(f"func {keep}("):
            skipping = not line.rstrip().endswith("}")  # a one-line function ends on its own line
            continue
        if skipping:
            skipping = line != "}"
            continue
        kept.append(line)
    return "\n".join(kept)


def missing_tests(doc: dict[str, Any], root: Path = ROOT) -> list[tuple[str, str]]:
    """(row id, name) for each named test whose file, function or subtest is not there. The subtest must appear as a quoted string in the named function or in the file's top-level tables, never only inside another function."""
    out: list[tuple[str, str]] = []
    for row in _rows(doc):
        for name in row.get("tests", []):
            path, _, rest = name.partition("::")
            func, _, sub = rest.partition("/")
            file = root / path
            text = file.read_text(encoding="utf-8") if file.is_file() else ""
            if not text or not re.search(rf"^func {re.escape(func)}\(", text, re.M) or (sub and f'"{sub}"' not in _without_other_functions(text, func)):
                out.append((row["id"], name))
    return out


def partial_rows(doc: dict[str, Any]) -> list[tuple[str, str]]:
    """(row id, gap) for each row whose named tests prove only part of the scenario. A partly proven row passes the gate as named and is reported, never read as fully covered."""
    return [(row["id"], row["partial"]) for row in _rows(doc) if "partial" in row]


def go_test_name(name: str) -> str:
    """The name `go test -json` reports for a subtest: each space is written as an underscore."""
    return name.replace(" ", "_")


def open_rows(doc: dict[str, Any], family: str) -> list[str]:
    """The ids of the rows of one family that name no case and no test. A family with no rows is refused, never read as covered."""
    rows = [row for row in _rows(doc) if row["family"] == family]
    if not rows:
        raise MatrixError(f"no row belongs to the family {family!r}")
    return [row["id"] for row in rows if not row["cases"] and not row.get("tests")]


def unproven(doc: dict[str, Any], go_json_lines: list[str]) -> list[tuple[str, str, str]]:
    """(row id, name, reason) for each named test the `go test -json` events do not show as passed. reason is fail, skip or not_run (never reported).
    A skip or a fail anywhere in the run wins over a pass; lines that are not events are ignored."""
    seen: dict[str, set[str]] = {}
    for line in go_json_lines:
        try:
            event = json.loads(line)
        except ValueError:
            continue
        if isinstance(event, dict) and isinstance(event.get("Test"), str) and event.get("Action") in {"pass", "fail", "skip"}:
            seen.setdefault(event["Test"], set()).add(event["Action"])
    out: list[tuple[str, str, str]] = []
    for row in _rows(doc):
        for name in row.get("tests", []):
            actions = seen.get(go_test_name(name.partition("::")[2]), set())
            reason = "fail" if "fail" in actions else "skip" if "skip" in actions else "" if "pass" in actions else "not_run"
            if reason:
                out.append((row["id"], name, reason))
    return out


def main(argv: list[str]) -> int:
    """Exit 0 when the family has no open row (and, with --go-json, every named test passed), 1 when it has, 2 when the matrix or the family is refused.
    PARTIAL lines name the rows whose tests prove only part of the scenario; they do not change the exit code. Rows with cases but no tests are checked for being named, not against the run."""
    parser = argparse.ArgumentParser(prog="benchmark.matrix.matrix")
    parser.add_argument("--family", required=True)
    parser.add_argument("--go-json", help="a `go test -json` output file; each named test of the family must show as passed")
    args = parser.parse_args(argv)
    try:
        doc = load()
        found = open_rows(doc, args.family)
        bad: list[tuple[str, str, str]] = []
        family_ids = {row["id"] for row in _rows(doc) if row["family"] == args.family}
        if args.go_json:
            lines = Path(args.go_json).read_text(encoding="utf-8").splitlines()
            bad = [item for item in unproven(doc, lines) if item[0] in family_ids]
    except (MatrixError, OSError) as err:
        print(f"matrix gate refused: {err}")
        return 2
    for row_id in found:
        print(f"OPEN {row_id}")
    for row_id, gap in partial_rows(doc):
        if row_id in family_ids:
            print(f"PARTIAL {row_id} {gap}")
    for row_id, name, reason in bad:
        print(f"UNPROVEN {row_id} {reason} {name}")
    return 1 if found or bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
