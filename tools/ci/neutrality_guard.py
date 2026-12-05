#!/usr/bin/env python3
"""Neutrality guards that test behaviour (PCK-07; REQ-TST-011; INV-14; A850, A860). Report-only first, blocking by a switch in the config.

INV-14: neither deployable, nor the contracts, nor the migrations may hold a domain enum, a pack-id literal or a classification set; domain connectors are reached through generic ports; packs are data.
The guard keeps NO list of domain words. Its vocabulary is read from the packs of the tree it scans (every pack id and every namespaced identifier a pack file holds), so a pack with other names is
guarded the same way, and a word that no pack uses is never a finding. A finding is a behaviour of the code, not a spelling:

  pack_id_literal     a string literal in non-test code (Go, Python) equal to a pack id or a pack identifier
  classification_set  three or more different pack identifiers in one literal (a set, a map or a list)
  domain_enum         an `enum` of a contract, or an `IN (...)` list of a migration, holding two or more pack identifiers
  forbidden_import    a Go file outside the composition and the connector layer imports a connector-layer package (the layer and its allowed importers are in the config)
  pack_code           an executable file inside `packs/` (packs are data; `packs/tests` holds their tests)

Comments, docstrings, tests, `testdata` and generated files are not code. The mode is a switch in the config (`blocking`, A877): false prints and exits 0, true makes a finding exit 1. The pull request that fixes
the last finding turns it on; no date does. In either mode the run fails when the packs cannot be read. The zero-diff check (a pack-only change shows no diff under `services/`) is `core_frozen_diff.py` (TST-07), not this file.

Usage: neutrality_guard.py [--root DIR] [--config FILE]
"""
import argparse
import ast
import json
import re
import sys
from dataclasses import dataclass
from pathlib import Path

ID_RE = re.compile(r"^[a-z][a-z0-9]*(\.[a-z0-9_]+)+$")
CODE_SUFFIXES = {".py", ".go", ".js", ".ts", ".sh", ".bash", ".rb", ".java", ".rs", ".wasm", ".exe", ".so", ".dll", ".pl", ".ps1"}
GROUP_LINES = 8
GROUP_MIN = 3


@dataclass(frozen=True)
class Finding:
    kind: str
    path: str
    line: int
    detail: str


@dataclass(frozen=True)
class Vocabulary:
    ids: frozenset
    pack_ids: frozenset

    def has(self, value: str) -> bool:
        return value in self.ids or value in self.pack_ids


def _strings(node):
    if isinstance(node, str):
        yield node
    elif isinstance(node, dict):
        for k, v in node.items():
            yield from _strings(k)
            yield from _strings(v)
    elif isinstance(node, list):
        for v in node:
            yield from _strings(v)


def _pack_files(root: Path):
    base = root / "packs"
    if not base.is_dir():
        return
    for p in sorted(base.rglob("*.json")):
        rel = p.relative_to(base).parts
        if rel[0] in ("schemas", "tests"):
            continue
        yield p


class PacksUnreadable(Exception):
    """The vocabulary comes from the packs: without them the guards would find nothing and pass."""


def vocabulary(root: Path) -> Vocabulary:
    docs = []
    for p in _pack_files(root):
        try:
            docs.append(json.loads(p.read_text(encoding="utf-8")))
        except (OSError, ValueError) as e:
            raise PacksUnreadable(f"{p.relative_to(root).as_posix()} cannot be read ({type(e).__name__})") from e
    if not docs:
        raise PacksUnreadable("no pack file under packs/")
    pack_ids = set()

    def walk(d):
        if isinstance(d, dict):
            for k, v in d.items():
                if k == "pack_id" and isinstance(v, str):
                    pack_ids.add(v)
                walk(v)
        elif isinstance(d, list):
            for v in d:
                walk(v)

    for d in docs:
        walk(d)
    if not pack_ids:
        raise PacksUnreadable("no pack file names a pack_id")
    ids = {s for d in docs for s in _strings(d) if ID_RE.match(s) and s.split(".", 1)[0] in pack_ids}
    return Vocabulary(frozenset(ids), frozenset(pack_ids))


def _is_code_path(rel: str) -> bool:
    parts = rel.split("/")
    name = parts[-1]
    if "testdata" in parts or "tests" in parts or name.endswith("_test.go") or name.endswith("_gen.go") or name.startswith("test_") or name.endswith("_test.py"):
        return False
    return True


def _go_literals(text: str):
    """(line, value) of every string literal outside comments."""
    out, i, line, n = [], 0, 1, len(text)
    while i < n:
        c = text[i]
        if c == "\n":
            line += 1
            i += 1
        elif text.startswith("//", i):
            while i < n and text[i] != "\n":
                i += 1
        elif text.startswith("/*", i):
            j = text.find("*/", i + 2)
            j = n if j < 0 else j + 2
            line += text.count("\n", i, j)
            i = j
        elif c == '"':
            j, start = i + 1, line
            while j < n and text[j] != '"' and text[j] != "\n":
                j += 2 if text[j] == "\\" else 1
            out.append((start, text[i + 1:j]))
            i = j + 1
        elif c == "`":
            j = text.find("`", i + 1)
            j = n if j < 0 else j
            out.append((line, text[i + 1:j]))
            line += text.count("\n", i, j)
            i = j + 1
        elif c == "'":
            j = i + 1
            while j < n and text[j] != "'" and text[j] != "\n":
                j += 2 if text[j] == "\\" else 1
            i = j + 1
        else:
            i += 1
    return out


def _py_literals(text: str):
    try:
        tree = ast.parse(text)
    except SyntaxError:
        return []
    docstrings = set()
    for node in ast.walk(tree):
        if isinstance(node, (ast.Module, ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)) and node.body and isinstance(node.body[0], ast.Expr) \
                and isinstance(node.body[0].value, ast.Constant) and isinstance(node.body[0].value.value, str):
            docstrings.add(id(node.body[0].value))
    return [(n.lineno, n.value) for n in ast.walk(tree) if isinstance(n, ast.Constant) and isinstance(n.value, str) and id(n) not in docstrings]


def _group(found, rel: str, vocab: Vocabulary):
    """Pack identifiers within GROUP_LINES lines of each other, GROUP_MIN or more different ones, are one classification set; any other one is a literal."""
    hits = sorted((ln, v) for ln, v in found if vocab.has(v))
    out, i = [], 0
    while i < len(hits):
        j = i
        while j + 1 < len(hits) and hits[j + 1][0] - hits[i][0] <= GROUP_LINES:
            j += 1
        distinct = {v for _, v in hits[i:j + 1]}
        if len(distinct) >= GROUP_MIN:
            out.append(Finding("classification_set", rel, hits[i][0], f"{len(distinct)} pack identifiers in one literal"))
            i = j + 1
        else:
            out.append(Finding("pack_id_literal", rel, hits[i][0], "a pack identifier in code"))
            i += 1
    return out


def _walk_files(root: Path, bases, suffix):
    for b in bases:
        base = root / b
        if base.is_dir():
            for p in sorted(base.rglob(f"*{suffix}")):
                yield p, p.relative_to(root).as_posix()


GO_IMPORT = re.compile(r'"([^"\n]+)"')


def _go_imports(text: str):
    out = []
    for m in re.finditer(r"(?m)^\s*import\s+(?:\w+\s+)?\"([^\"\n]+)\"|^\s*import\s*\((.*?)^\s*\)", text, re.S):
        if m.group(1):
            out.append(m.group(1))
        else:
            out += GO_IMPORT.findall(m.group(2))
    return out


def scan(root: Path, config: dict) -> list:
    vocab = vocabulary(root)
    findings = []
    layer = [l.strip("/") for l in config.get("l3_layer", [])]
    allowed = tuple(a.strip("/") for a in config.get("l3_may_be_imported_from", []))
    for p, rel in _walk_files(root, config.get("go_roots", []), ".go"):
        if not _is_code_path(rel):
            continue
        text = p.read_text(encoding="utf-8", errors="replace")
        findings += _group(_go_literals(text), rel, vocab)
        if not rel.startswith(allowed):
            for imp in _go_imports(text):
                if any(f"/{l}/" in imp or imp.endswith(f"/{l}") for l in layer):
                    findings.append(Finding("forbidden_import", rel, 1, f"imports the connector layer ({imp.rsplit('/', 1)[-1]})"))
    for p, rel in _walk_files(root, config.get("py_roots", []), ".py"):
        if _is_code_path(rel):
            findings += _group(_py_literals(p.read_text(encoding="utf-8", errors="replace")), rel, vocab)
    for p, rel in _walk_files(root, config.get("schema_roots", []), ".json"):
        try:
            doc = json.loads(p.read_text(encoding="utf-8"))
        except ValueError:
            continue

        def walk(d):
            if isinstance(d, dict):
                for k, v in d.items():
                    if k == "enum" and isinstance(v, list) and sum(1 for x in v if isinstance(x, str) and vocab.has(x)) >= 2:
                        findings.append(Finding("domain_enum", rel, 1, "an enum of pack identifiers"))
                    elif k == "const" and isinstance(v, str) and vocab.has(v):
                        findings.append(Finding("pack_id_literal", rel, 1, "a constant that is a pack identifier"))
                    walk(v)
            elif isinstance(d, list):
                for v in d:
                    walk(v)

        walk(doc)
    for p, rel in _walk_files(root, config.get("sql_roots", []), ".sql"):
        for m in re.finditer(r"\bIN\s*\(([^)]*)\)", p.read_text(encoding="utf-8", errors="replace"), re.I):
            if sum(1 for s in re.findall(r"'([^']*)'", m.group(1)) if vocab.has(s)) >= 2:
                findings.append(Finding("domain_enum", rel, 1, "an IN list of pack identifiers"))
    packs = root / "packs"
    if packs.is_dir():
        for p in sorted(packs.rglob("*")):
            rel = p.relative_to(root).as_posix()
            if p.is_file() and p.suffix.lower() in CODE_SUFFIXES and not rel.startswith("packs/tests/"):
                findings.append(Finding("pack_code", rel, 1, "an executable file in a pack"))
    return sorted(findings, key=lambda f: (f.kind, f.path, f.line))


def mode(config: dict) -> str:
    switch = config.get("blocking")
    if not isinstance(switch, bool):
        raise ValueError("the config's `blocking` must be true or false")
    return "blocking" if switch else "report-only"


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[2])
    ap.add_argument("--config", type=Path)
    args = ap.parse_args(argv)
    config = json.loads((args.config or args.root / "tools" / "ci" / "neutrality_guard.json").read_text(encoding="utf-8"))
    m = mode(config)
    try:
        found = scan(args.root, config)
    except PacksUnreadable as e:
        print(f"neutrality-guard FAIL: {e}; the guard cannot judge the tree (mode {m})")
        return 1
    counts = {}
    for f in found:
        counts[f.kind] = counts.get(f.kind, 0) + 1
    print(f"neutrality-guard: mode {m}; {len(found)} findings {json.dumps(counts, sort_keys=True)}")
    for f in found:
        print(f"  {f.kind}: {f.path}:{f.line}: {f.detail}")
    if found and m == "blocking":
        print("neutrality-guard FAIL: a blocking guard has findings (INV-14)")
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
