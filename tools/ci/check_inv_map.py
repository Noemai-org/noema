#!/usr/bin/env python3
"""TST-03 (REQ-TST-002, PERD 45.2): check the invariant-to-test map and list the property tests a deep run executes.

`tools/ci/inv_map.json` names, for each of INV-01..INV-30, the tests that prove it (`path::TestName`, or a bare path for a static check) or a stated gap. A row marked `how: static` is proved by a lint, a network or a CI check (PERD 45.2 names it so), not by a property test. The kind of a Go test is read from its own body, never from
the map: `rapid.Check`/`MakeCheck`/`Run` or a `*rapid.T` is a property test (deep mode scales it with `-rapid.checks`); `quick.Check` is a property test with a fixed count (`property-quick`, not scaled by deep mode); a name with Every or Exhaustive is exhaustive; anything else is an example. A gap is never skipped: it carries its reason.
Usage: check_inv_map.py check | report | deep   (deep prints `dir TestA|TestB` lines for `go test -run`, one per package directory). Synthetic; reads no oracle or held-out material."""
import json
import re
import sys
from pathlib import Path
from typing import Any

PROPERTY = re.compile(r"rapid\.(Check|MakeCheck|Run)\b|\*rapid\.T\b")
QUICK = re.compile(r"quick\.(Check|CheckEqual)\b")


def load(path: Path) -> dict[str, Any]:
    doc: dict[str, Any] = json.loads(path.read_text(encoding="utf-8"))
    return doc


def _body(path: Path, name: str) -> str | None:
    lines = path.read_text(encoding="utf-8", errors="replace").split("\n")
    for i, line in enumerate(lines):
        if re.match(rf"func {re.escape(name)}\(", line):
            out = [line]
            for nxt in lines[i + 1:]:
                if nxt.startswith("func "):
                    break
                out.append(nxt)
            return "\n".join(out)
    return None


def kind_of(path: Path, name: str) -> str:
    body = _body(path, name)
    if body is None:
        return "missing"
    if PROPERTY.search(body):
        return "property"
    if QUICK.search(body):
        return "property-quick"
    if "Every" in name or "Exhaustive" in name:
        return "exhaustive"
    return "example"


def _split(ref: str) -> tuple[str, str]:
    path, _, name = ref.partition("::")
    return path, name


def problems(doc: dict[str, Any], root: Path) -> list[str]:
    out: list[str] = []
    inv = doc.get("invariants")
    if doc.get("data_label") != "SYNTHETIC" or not isinstance(inv, dict):
        return ["the map must be labelled SYNTHETIC and have invariants"]
    for n in range(1, 31):
        key = f"{n:02d}"
        row = inv.get(key)
        if not isinstance(row, dict) or not row.get("statement") or not isinstance(row.get("tests"), list):
            out.append(f"INV-{key}: missing, or without a statement and a tests list")
            continue
        if not row["tests"] and not str(row.get("gap", "")).strip():
            out.append(f"INV-{key}: no test and no stated gap")
        for ref in row["tests"]:
            path, name = _split(ref)
            f = root / path
            if not f.is_file():
                out.append(f"INV-{key}: {path} does not exist")
            elif name and kind_of(f, name) == "missing":
                out.append(f"INV-{key}: {name} is not a test in {path}")
    for key in inv:
        if key not in {f"{n:02d}" for n in range(1, 31)}:
            out.append(f"INV-{key}: not one of INV-01..INV-30")
    return out


def deep_tests(doc: dict[str, Any], root: Path) -> list[tuple[str, str]]:
    found: list[tuple[str, str]] = []
    for key in sorted(doc["invariants"]):
        for ref in doc["invariants"][key]["tests"]:
            path, name = _split(ref)
            if name and path.endswith(".go") and kind_of(root / path, name) == "property" and (str(Path(path).parent), name) not in found:
                found.append((str(Path(path).parent), name))
    return found


def report(doc: dict[str, Any], root: Path) -> dict[str, Any]:
    without: list[str] = []
    kinds: dict[str, list[str]] = {}
    for key in sorted(doc["invariants"]):
        ks = []
        for ref in doc["invariants"][key]["tests"]:
            path, name = _split(ref)
            ks.append(kind_of(root / path, name) if name else "static")
        kinds[key] = ks
        if not ({"property", "property-quick"} & set(ks)) and doc["invariants"][key].get("how") != "static":
            without.append(key)
    return {"total": len(doc["invariants"]), "with_property_test": len(doc["invariants"]) - len(without), "without_property_test": without, "kinds": kinds}


def main(argv: list[str]) -> int:
    root = Path(__file__).resolve().parents[2]
    doc = load(root / "tools/ci/inv_map.json")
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
        print(f"INV with a property test: {rep['with_property_test']} of {rep['total']}; without: {', '.join('INV-' + k for k in rep['without_property_test']) or 'none'}")
        return 0
    if cmd == "deep":
        by_dir: dict[str, list[str]] = {}
        for d, n in deep_tests(doc, root):
            by_dir.setdefault(d, []).append(n)
        for d, ns in by_dir.items():
            print(f"{d} {'|'.join(ns)}")
        return 0
    print("usage: check_inv_map.py check|report|deep")
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv))
