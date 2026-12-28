#!/usr/bin/env python3
"""TST-03 (REQ-TST-002, PERD 45.2; A2323, A2326): check the invariant-to-test map and list the property tests a deep run executes.

`tools/ci/inv_map.json` has one row for each of the SoT's INV-01..INV-38 (§45; `sot.invariants` says how many) and no other. A row has a status:
  TESTED          `deep`: rapid property tests, each a real `func TestINV<nn>...(t *testing.T)` in a `_test.go` file with no build constraint, no skip, and rapid.Check/MakeCheck/Run in its code (not in a comment or a string);
                  `mutants`: ids of planted faults (the `mutants` list: a file, the one text to replace, its replacement, the test that must go red). The map is not trusted: `tools/ci/inv_mutants.py` applies each fault to the real code
                  and requires the named test to fail, and runs the same tests without it and requires them to pass (A2323).
  STATIC          `check` (a lint, a CI workflow or a script) and `proof`, a Python test that plants a violation and sees the check refuse it.
  NOT_APPLICABLE  `reason`: why the invariant cannot apply to the POC.
  GAP             `reason`, `owner`, `closes_with`: not covered yet. `gaps` exits 1 while one exists; a gap is never a pass.
`cost: db` marks a test whose world needs the database although its file does not say so (the checker also reads the file for testpg). `supporting` names other tests (not counted). Usage: check_inv_map.py check | report | deep | gaps   (`deep` prints `dir cost TestA|TestB` lines for `go test -run`, `cost` pure or db). Synthetic; reads no oracle or held-out material."""
import json
import re
import sys
from pathlib import Path
from typing import Any

STATUSES = ("TESTED", "STATIC", "NOT_APPLICABLE", "GAP")
SOT_INVARIANTS = 38  # SoT §45, v1.23: INV-01 to INV-38
PROPERTY = re.compile(r"rapid\.(Check|MakeCheck|Run)\b|\*rapid\.T\b")
SKIP = re.compile(r"\.(Skip|SkipNow|Skipf)\(")
BUILD_CONSTRAINT = re.compile(r"(?m)^\s*(//go:build|// \+build)\b")
DB_MARKERS = ("testpg", "NOEMA_TEST_DATABASE_URL")
# The status of a row is not free text (SR2 on noema#1917, finding 4): which rows may be STATIC, with which check, and which may be NOT_APPLICABLE are pinned here, so moving a row out of TESTED is a change to
# this file, which is reviewed, not to the JSON alone. A reason must say something (at least MIN_REASON characters). Rows that cover one half of their invariant must keep a `note` that says which (PARTIAL_ROWS).
PINNED_STATIC: dict[str, str] = {
    "01": "tools/lint/run.py", "14": "tools/ci/neutrality_guard.py", "22": "deploy/compose/netcheck/profiles.py", "29": "tools/lint/run.py", "30": "services/core/workflows/lapse_test.go",
}
PINNED_NOT_APPLICABLE: tuple[str, ...] = ("35",)
MIN_REASON = 80
PARTIAL_ROWS: tuple[str, ...] = ("04", "09", "11", "17", "21", "22", "24", "25", "30", "31", "36")


def _no_duplicates(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    out: dict[str, Any] = {}
    for key, value in pairs:
        if key in out:
            raise ValueError(f"duplicate key {key!r} in the map")
        out[key] = value
    return out


def load(path: Path) -> dict[str, Any]:
    doc: dict[str, Any] = json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=_no_duplicates)
    return doc


def strip_go(src: str) -> str:
    """The Go source with comments and the contents of strings, raw strings and runes blanked, so a word in them is never read as code."""
    out: list[str] = []
    i, n = 0, len(src)
    while i < n:
        c = src[i]
        if src.startswith("//", i):
            j = src.find("\n", i)
            i = n if j < 0 else j
        elif src.startswith("/*", i):
            j = src.find("*/", i + 2)
            i = n if j < 0 else j + 2
        elif c in "\"'":
            j = i + 1
            while j < n and src[j] != c and src[j] != "\n":
                j += 2 if src[j] == "\\" else 1
            out.append(c + c)
            i = j + 1
        elif c == "`":
            j = src.find("`", i + 1)
            j = n - 1 if j < 0 else j
            out.append("``" + "\n" * src.count("\n", i, j))
            i = j + 1
        else:
            out.append(c)
            i += 1
    return "".join(out)


def go_function(path: Path, name: str) -> str | None:
    """The code of `func Name(t *testing.T) {...}`, comments and strings blanked, or None when the file has no such test function."""
    if not path.name.endswith("_test.go"):
        return None
    clean = strip_go(path.read_text(encoding="utf-8", errors="replace"))
    m = re.search(rf"(?m)^func {re.escape(name)}\(\w+ \*testing\.T\) \{{", clean)
    if not m:
        return None
    end = clean.find("\n}\n", m.end())
    return clean[m.start(): len(clean) if end < 0 else end + 2]


def build_constrained(path: Path) -> bool:
    head = path.read_text(encoding="utf-8", errors="replace").split("\npackage ", 1)[0]
    return bool(BUILD_CONSTRAINT.search(head))


def _split(ref: str) -> tuple[str, str]:
    path, _, name = ref.partition("::")
    return path, name


def cost_of(path: Path) -> str:
    return "db" if any(m in path.read_text(encoding="utf-8", errors="replace") for m in DB_MARKERS) else "pure"


def _deep_problems(key: str, ref: str, root: Path) -> list[str]:
    path, name = _split(ref)
    f = root / path
    if not name or not name.startswith(f"TestINV{key}"):
        return [f"INV-{key}: {ref}: a deep test is named TestINV{key}... (REQ-TST-002)"]
    if not f.is_file() or not path.endswith("_test.go"):
        return [f"INV-{key}: {path} is not a _test.go file that exists"]
    if build_constrained(f):
        return [f"INV-{key}: {path} has a build constraint, so the default run never compiles it"]
    body = go_function(f, name)
    if body is None:
        return [f"INV-{key}: {name} is not a `func {name}(t *testing.T)` in {path}"]
    if SKIP.search(body):
        return [f"INV-{key}: {name} skips"]
    if not PROPERTY.search(body):
        return [f"INV-{key}: {name} is not a rapid property test (no rapid.Check, MakeCheck or Run in its code)"]
    return []


def _static_problems(key: str, row: dict[str, Any], root: Path) -> list[str]:
    out: list[str] = []
    check = str(row.get("check", ""))
    if not check or not (root / _split(check)[0]).is_file():
        out.append(f"INV-{key}: static check {check!r} does not exist")
    proof = str(row.get("proof", ""))
    path, name = _split(proof)
    f = root / path
    if not proof or not f.is_file() or not re.search(rf"(?m)^\s*def {re.escape(name)}\(", f.read_text(encoding="utf-8", errors="replace")):
        out.append(f"INV-{key}: static proof {proof!r} is not a test that exists (a check with no test that plants a violation proves nothing)")
    return out


def problems(doc: dict[str, Any], root: Path, whole: bool = True) -> list[str]:
    out: list[str] = []
    inv = doc.get("invariants")
    if doc.get("data_label") != "SYNTHETIC" or not isinstance(inv, dict):
        return ["the map must be labelled SYNTHETIC and have invariants"]
    expected = [f"{n:02d}" for n in range(1, SOT_INVARIANTS + 1)]
    if whole:
        if doc.get("sot", {}).get("invariants") != SOT_INVARIANTS:
            out.append(f"the map claims {doc.get('sot', {}).get('invariants')!r} invariants; the SoT (§45) has {SOT_INVARIANTS}")
        for key in expected:
            if key not in inv:
                out.append(f"INV-{key}: missing from the map")
        for key in inv:
            if key not in expected:
                out.append(f"INV-{key}: not one of INV-01..INV-{SOT_INVARIANTS} of the SoT")
    mutants = {m.get("id"): m for m in doc.get("mutants", [])}
    if len(mutants) != len(doc.get("mutants", [])):
        out.append("mutant ids repeat")
    for key, row in inv.items():
        if not isinstance(row, dict) or not row.get("statement"):
            out.append(f"INV-{key}: no statement")
            continue
        status = row.get("status")
        if status not in STATUSES:
            out.append(f"INV-{key}: status {status!r} is not one of {', '.join(STATUSES)}")
            continue
        for ref in row.get("supporting", []):
            path, name = _split(ref)
            if not (root / path).is_file() or (name and go_function(root / path, name) is None and path.endswith(".go")):
                out.append(f"INV-{key}: supporting {ref} does not exist")
        if status == "NOT_APPLICABLE" and not str(row.get("reason", "")).strip():
            out.append(f"INV-{key}: NOT_APPLICABLE without a reason")
        if whole and status == "NOT_APPLICABLE":
            if key not in PINNED_NOT_APPLICABLE:
                out.append(f"INV-{key}: NOT_APPLICABLE is not allowed for this invariant (only {', '.join(PINNED_NOT_APPLICABLE)}; the set is pinned in check_inv_map.py)")
            if len(str(row.get("reason", "")).strip()) < MIN_REASON:
                out.append(f"INV-{key}: the NOT_APPLICABLE reason is shorter than {MIN_REASON} characters")
        if whole and status == "STATIC":
            if key not in PINNED_STATIC:
                out.append(f"INV-{key}: STATIC is not allowed for this invariant (only {', '.join(sorted(PINNED_STATIC))}; the set is pinned in check_inv_map.py)")
            elif row.get("check") != PINNED_STATIC[key]:
                out.append(f"INV-{key}: the STATIC check is {row.get('check')!r}; the pinned check is {PINNED_STATIC[key]!r}")
        if whole and key in PARTIAL_ROWS and not str(row.get("note", "")).strip():
            out.append(f"INV-{key}: this row covers one half of its invariant and must carry a note that says which")
        if status == "GAP":
            for field in ("reason", "owner", "closes_with"):
                if not str(row.get(field, "")).strip():
                    out.append(f"INV-{key}: a GAP names its {field}")
        if status == "STATIC":
            out += _static_problems(key, row, root)
        if status == "TESTED":
            deep = row.get("deep", [])
            if not deep:
                out.append(f"INV-{key}: TESTED with no deep test")
            for ref in deep:
                out += _deep_problems(key, ref, root)
            ids = row.get("mutants", [])
            if not ids:
                out.append(f"INV-{key}: TESTED with no planted mutant: a test that no fault can turn red proves nothing (A2323)")
            for mid in ids:
                m = mutants.get(mid)
                if m is None or m.get("inv") != key or m.get("test") not in deep:
                    out.append(f"INV-{key}: mutant {mid!r} does not exist, is for another invariant, or names a test this row does not hold")
    for mid, m in mutants.items():
        f = root / str(m.get("file", ""))
        if not f.is_file() or not m.get("find") or str(m.get("find")) == str(m.get("replace")):
            out.append(f"mutant {mid}: no such file, or nothing to replace")
        elif f.read_text(encoding="utf-8", errors="replace").count(str(m["find"])) != 1:
            out.append(f"mutant {mid}: the text to replace must occur exactly once in {m['file']}")
    return out


def deep_tests(doc: dict[str, Any], root: Path) -> list[tuple[str, str, str]]:
    found: list[tuple[str, str, str]] = []
    for key in sorted(doc["invariants"]):
        row = doc["invariants"][key]
        if row.get("status") != "TESTED":
            continue
        for ref in row["deep"]:
            path, name = _split(ref)
            item = (str(Path(path).parent), name, "db" if row.get("cost") == "db" else cost_of(root / path))
            if item not in found:
                found.append(item)
    return found


def report(doc: dict[str, Any], root: Path) -> dict[str, Any]:
    by_status: dict[str, int] = {s: 0 for s in STATUSES}
    for row in doc["invariants"].values():
        by_status[row["status"]] += 1
    return {"total": len(doc["invariants"]), "by_status": by_status,
            "gaps": sorted(k for k, r in doc["invariants"].items() if r["status"] == "GAP"),
            "not_applicable": sorted(k for k, r in doc["invariants"].items() if r["status"] == "NOT_APPLICABLE"),
            "partial": sorted(k for k, r in doc["invariants"].items() if r["status"] == "TESTED" and str(r.get("note", "")).strip())}


def gaps_exit(doc: dict[str, Any]) -> int:
    return 1 if any(r.get("status") == "GAP" for r in doc["invariants"].values()) else 0


def main(argv: list[str]) -> int:
    root = Path(__file__).resolve().parents[2]
    try:
        doc = load(root / "tools/ci/inv_map.json")
    except ValueError as err:
        print(f"inv-map FAIL: {err}")
        return 1
    cmd = argv[1] if len(argv) > 1 else "check"
    bad = problems(doc, root)
    if cmd == "check":
        for p in bad:
            print("inv-map FAIL: " + p)
        print("inv-map OK" if not bad else f"inv-map FAIL: {len(bad)} problem(s)")
        return 1 if bad else 0
    if bad:
        print("\n".join(bad))
        return 1
    if cmd == "report":
        rep = report(doc, root)
        s = rep["by_status"]
        print(f"INV-01..INV-{rep['total']:02d}: TESTED {s['TESTED']}, STATIC {s['STATIC']}, NOT_APPLICABLE {s['NOT_APPLICABLE']}, GAP {s['GAP']}")
        for k in rep["not_applicable"]:
            print(f"  INV-{k} not applicable: {doc['invariants'][k]['reason']}")
        for k in rep["partial"]:
            print(f"  INV-{k} TESTED, PARTIAL: {doc['invariants'][k]['note']}")
        for k in rep["gaps"]:
            row = doc["invariants"][k]
            print(f"  INV-{k} GAP (owner {row['owner']}): {row['reason']}")
        return 0
    if cmd == "deep":
        by_dir: dict[tuple[str, str], list[str]] = {}
        for d, n, cost in deep_tests(doc, root):
            by_dir.setdefault((d, cost), []).append(n)
        for (d, cost), ns in by_dir.items():
            print(f"{d} {cost} {'|'.join(ns)}")
        return 0
    if cmd == "gaps":
        code = gaps_exit(doc)
        print("no gap" if code == 0 else "GAP: " + ", ".join("INV-" + k for k in report(doc, root)["gaps"]))
        return code
    print("usage: check_inv_map.py check|report|deep|gaps")
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv))
