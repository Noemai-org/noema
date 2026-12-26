"""BEN-35: load the governed-writes adversarial matrix and say which rows have no case yet. Pure: reads one committed file. SYNTHETIC."""
import json
import re
from pathlib import Path
from typing import Any

MATRIX = Path(__file__).resolve().parent / "governed_writes.v1.json"
ROW_KEYS = {"id", "family", "scenario", "expected", "cases"}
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
        if not isinstance(row, dict) or not ROW_KEYS <= set(row) <= ROW_KEYS | {"tests"} or not isinstance(row["cases"], list) or not all(isinstance(c, str) and c for c in row["cases"]):
            raise MatrixError("a row has exactly id, family, scenario, expected and a list of case ids, and may add a list of tests")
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


def missing_tests(doc: dict[str, Any], root: Path = ROOT) -> list[tuple[str, str]]:
    """(row id, name) for each named test whose file, function or subtest is not there. The subtest must appear as a quoted string in the file."""
    out: list[tuple[str, str]] = []
    for row in _rows(doc):
        for name in row.get("tests", []):
            path, _, rest = name.partition("::")
            func, _, sub = rest.partition("/")
            file = root / path
            text = file.read_text(encoding="utf-8") if file.is_file() else ""
            if not text or not re.search(rf"^func {re.escape(func)}\(", text, re.M) or (sub and f'"{sub}"' not in text):
                out.append((row["id"], name))
    return out
