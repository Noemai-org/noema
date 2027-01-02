"""BEN-35 (REQ-TST-012, A2323): load the S1 to S44 acceptance-story map of design v4.3 section 20 (in force since docs#441 merged) and say what each story has.
A story has a STATE: covered (every named proof can run), partial (what is missing is written), named_cannot_run (a named case the runner refuses) or none. 'Named' is never 'passed': a pass comes only from a run result (report.py).
Pure: reads one committed file. A malformed map is refused, never read as covered. SYNTHETIC."""
import json
import re
from collections.abc import Callable, Mapping
from pathlib import Path
from typing import Any

STORIES = Path(__file__).resolve().parent / "stories_s1_s44.v1.json"
ROW_KEYS = {"id", "group", "scenario", "expected", "state", "missing", "cases", "tests"}
STATES = ("covered", "partial", "named_cannot_run", "none")
TEST_REF = re.compile(r"^[A-Za-z0-9_./-]+\.(?:go|py)::(?:Test|test_)[A-Za-z0-9_]+$")  # path::Function: a file alone, a README or a Makefile is not a test
CASE_ID = re.compile(r"^BEN-[A-Z0-9]+-[0-9]{4}$")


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
            raise StoriesError("a row has exactly id, group, scenario, expected, state, missing, cases and tests")
        if not all(isinstance(row[k], str) for k in ("id", "group", "scenario", "expected", "state", "missing")) or not all(row[k].strip() for k in ("id", "group", "scenario", "expected")) or row["id"] in seen:
            raise StoriesError(f"a row is blank or repeated: {row.get('id')!r}")
        seen.add(row["id"])
        for key in ("cases", "tests"):
            if not isinstance(row[key], list) or not all(isinstance(x, str) and x for x in row[key]):
                raise StoriesError(f"{row['id']}: {key} is a list of non-empty strings")
        if any(not CASE_ID.match(c) for c in row["cases"]) or any(not TEST_REF.match(t) for t in row["tests"]):
            raise StoriesError(f"{row['id']}: a case is BEN-<family>-<4 digits>; a test is <path>::<function>, never a bare file")
        proofs = bool(row["cases"] or row["tests"])
        if row["state"] not in STATES:
            raise StoriesError(f"{row['id']}: state is one of {', '.join(STATES)}")
        if (row["state"] == "none") == proofs:
            raise StoriesError(f"{row['id']}: state none means no proof is named, and any other state names one")
        if row["state"] != "covered" and not row["missing"].strip():
            raise StoriesError(f"{row['id']}: a story that is not covered says what is missing")
        if row["state"] == "named_cannot_run" and not row["cases"]:
            raise StoriesError(f"{row['id']}: named_cannot_run names the case the runner refuses")
    return rows


def proofs(doc: dict[str, Any]) -> dict[str, dict[str, Any]]:
    return {r["id"]: {"state": r["state"], "cases": list(r["cases"]), "tests": list(r["tests"])} for r in _rows(doc)}


def named(doc: dict[str, Any]) -> list[str]:
    """Stories that name at least one case or test, in map order. Named, not passed."""
    return [r["id"] for r in _rows(doc) if r["state"] != "none"]


def uncovered(doc: dict[str, Any]) -> list[str]:
    """Stories that name neither a case nor a test, in map order."""
    return [r["id"] for r in _rows(doc) if r["state"] == "none"]


def test_exists(root: Path, ref: str) -> bool:
    """`path::Function` names a Go or Python test function that is defined in that file."""
    path, _, name = ref.partition("::")
    file = root / path
    if not file.is_file():
        return False
    text = file.read_text(encoding="utf-8", errors="replace")
    pattern = rf"^func {re.escape(name)}\(" if path.endswith(".go") else rf"^\s*def {re.escape(name)}\("
    return re.search(pattern, text, re.MULTILINE) is not None


def problems(doc: dict[str, Any], *, known_cases: Mapping[str, dict[str, Any]], root: Path, design: dict[str, Any], can_run: Callable[[dict[str, Any]], list[str]]) -> list[str]:
    """Everything wrong with the map against the repository, the shipped suites, the runner and the design text; empty when nothing is. A malformed map raises StoriesError."""
    found: list[str] = []
    design_rows = {r["id"]: (r["scenario"], r["expected"]) for r in design["rows"]}
    for row in _rows(doc):
        if (row["scenario"], row["expected"]) != design_rows.get(row["id"]):
            found.append(f"{row['id']}: scenario or expected text differs from design v4.3 section 20")
        for case in row["cases"]:
            if case not in known_cases:
                found.append(f"{row['id']}: case {case} is in no shipped suite")
        for ref in row["tests"]:
            if not test_exists(root, ref):
                found.append(f"{row['id']}: test {ref} is not defined in that file")
        blocked = [c for c in row["cases"] if c in known_cases and can_run(known_cases[c])]
        if row["state"] == "covered" and blocked:
            found.append(f"{row['id']}: covered, but the runner cannot drive {', '.join(blocked)}")
        if row["state"] == "named_cannot_run" and not blocked:
            found.append(f"{row['id']}: named_cannot_run, but the runner can drive every named case")
    return found
