"""BEN-35 (REQ-TST-012): load the S1 to S44 acceptance-story map of design v4.3 section 20 (PROPOSED, docs#441) and say which stories have no case and no test.
Pure: reads one committed file. A malformed map is refused, never read as covered. SYNTHETIC."""
import json
from pathlib import Path
from typing import Any

STORIES = Path(__file__).resolve().parent / "stories_s1_s44.v1.json"
ROW_KEYS = {"id", "group", "scenario", "expected", "cases", "tests"}


class StoriesError(ValueError):
    pass


def load() -> dict[str, Any]:
    doc: dict[str, Any] = json.loads(STORIES.read_text(encoding="utf-8"))
    return doc


def _rows(doc: dict[str, Any]) -> list[dict[str, Any]]:
    rows = doc.get("rows")
    if doc.get("data_label") != "SYNTHETIC" or not isinstance(rows, list) or len(rows) != 44:
        raise StoriesError("the map must be labelled SYNTHETIC and have the 44 stories")
    seen: set[str] = set()
    for row in rows:
        if not isinstance(row, dict) or set(row) != ROW_KEYS:
            raise StoriesError("a row has exactly id, group, scenario, expected, cases and tests")
        for key in ("cases", "tests"):
            if not isinstance(row[key], list) or not all(isinstance(x, str) and x for x in row[key]):
                raise StoriesError(f"{row.get('id')!r}: {key} is a list of non-empty strings")
        if not all(isinstance(row[k], str) and row[k].strip() for k in ("id", "group", "scenario", "expected")) or row["id"] in seen:
            raise StoriesError(f"a row is blank or repeated: {row['id']!r}")
        seen.add(row["id"])
    return rows


def covered(doc: dict[str, Any]) -> list[str]:
    """Stories that name at least one case or test, in map order."""
    return [r["id"] for r in _rows(doc) if r["cases"] or r["tests"]]


def uncovered(doc: dict[str, Any]) -> list[str]:
    """Stories that name neither a case nor a test, in map order."""
    return [r["id"] for r in _rows(doc) if not (r["cases"] or r["tests"])]
