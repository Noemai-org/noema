"""BEN-35: load the governed-writes adversarial matrix and say which rows have no case yet. Pure: reads one committed file. SYNTHETIC."""
import json
from pathlib import Path
from typing import Any

MATRIX = Path(__file__).resolve().parent / "governed_writes.v1.json"
ROW_KEYS = {"id", "family", "scenario", "expected", "cases"}


class MatrixError(ValueError):
    pass


def load() -> dict[str, Any]:
    doc: dict[str, Any] = json.loads(MATRIX.read_text(encoding="utf-8"))
    return doc


def uncovered(doc: dict[str, Any]) -> list[str]:
    """The ids of the rows that name no case, in matrix order. A malformed matrix is refused, never read as covered."""
    rows = doc.get("rows")
    if doc.get("data_label") != "SYNTHETIC" or not isinstance(rows, list) or not rows:
        raise MatrixError("the matrix must be labelled SYNTHETIC and have rows")
    seen: set[str] = set()
    for row in rows:
        if not isinstance(row, dict) or set(row) != ROW_KEYS or not isinstance(row["cases"], list) or not all(isinstance(c, str) and c for c in row["cases"]):
            raise MatrixError("a row has exactly id, family, scenario, expected and a list of case ids")
        if not all(isinstance(row[k], str) and row[k].strip() for k in ("id", "family", "scenario", "expected")) or row["id"] in seen:
            raise MatrixError(f"a row is blank or repeated: {row['id']!r}")
        seen.add(row["id"])
    return [row["id"] for row in rows if not row["cases"]]
