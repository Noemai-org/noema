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

A1051 adds a ratchet. The guard is blocking: every finding is counted per file and kind in a committed baseline (`neutrality_baseline.json`). A run fails when a file has more of a
kind than its baseline (a new hit), and also when it has fewer (the baseline is stale: lower it with `--write-baseline`, which refuses to raise any count). The baseline can only shrink;
`--base-baseline FILE` compares it with the merge base's copy and fails on growth. Three rules read text rather than the packs:

  term                   a term of the config (`terms`, `other_industry_terms`) in Go (comments too), Python (comments and docstrings too), a contract or a migration, test files included
  pack_namespace_literal a string literal shaped <pack>.cap., <pack>.pol. or <pack>.src. in core or model code, whatever the pack
  pack_id_compared       a pack id compared with ==, != or `case` in core or model code

NEU-11 (A1900) adds one rule with its own scope. No channel product is named in the core, the model service (A1988), the contracts, the migrations, the Trust rules or the packs:

  channel_product        a product of the config (`channel_products`) named in any text file under `channel_product_roots`, comments, data and schemas included: a lower-case name at a word
                         start, a capitalised name or the name in capitals anywhere (so camelCase and SNAKE_CASE are caught), never followed by more of the same case (so a longer word is not)

The name is allowed in test files and test data, in generated files (their contract is scanned), and in that product's own connector (a directory below a connector root whose name holds
the product's name). The tenant settings, the deployment allowlist and the simulator are outside the roots. The ratchet counts the findings like every other kind.


A1189 adds two narrow mechanisms, neither of which can hide new code:

  exempt_terms  a list of {path, term, count, reason[, locked]}. It removes at most `count` findings of one term from one file: a TEST file whose words are planted on purpose (a negative test) or are real source
                paths, or (A1204) a file that cannot be edited, marked `locked`: `merged_migration` (a services/core/migrations/*.sql file, forward-only) or `published_contract` (a contracts/schemas/*.json file
                already issued). There is no whole-file exemption. Another term, or a count above the entry, in the same file is a finding. The run fails when a path is not a test file, a reason is empty, a count is not a positive integer,
                a non-test path is not locked or is not where its lock says, or the file holds fewer than `count` (the entry is stale: lower it).
  exempt_imports  a list of {package, import, reason} (A1225, A949): the files of one package (services/core/<dir>, that directory only) may import the connector layer by that one import path. Another import path in the
                package, or the same path in another package, is a finding; an empty reason, or an entry no file of the package uses, fails the run.
  seeded_roots  {root: reason}. A root newly added to the scan is recorded in the baseline once, at today's counts: growth is allowed under it only while the old baseline holds nothing under it.
                From the next baseline on, it ratchets down like every other path.

Connector directories (`connector_roots`, each subdirectory of them, rooted) and generated files are excluded; the contracts they come from are scanned.

Usage: neutrality_guard.py [--root DIR] [--config FILE] [--baseline FILE] [--write-baseline] [--base-baseline FILE]
"""
import argparse
import ast
import io
import json
import re
import sys
import tokenize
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


NAMESPACE_LITERAL = re.compile(r"^[A-Za-z][A-Za-z0-9_-]*\.(cap|pol|src)\.[A-Za-z0-9_.-]+$")
GENERATED_DIRS = ("services/model/noema_model/contracts/",)


def _is_generated(rel: str) -> bool:
    return rel.endswith("_gen.go") or rel.startswith(GENERATED_DIRS)


def _in_connector(rel: str, config: dict) -> bool:
    """Excluded by rooted path: services/core/adapters/<target>/..., not a file of the port layer and not any other folder named adapters."""
    for root in config.get("connector_roots", []):
        root = root.strip("/") + "/"
        if rel.startswith(root) and "/" in rel[len(root):]:
            return True
    return False


def _term_regex(config: dict):
    parts = []
    for term in list(config.get("terms", [])) + list(config.get("other_industry_terms", [])):
        if term.endswith("."):
            parts.append(r"(?<![A-Za-z0-9_])" + re.escape(term))
        elif term.isupper():
            parts.append(r"(?<![A-Za-z0-9_])" + re.escape(term) + r"(?![A-Za-z0-9_])")
        else:
            parts.append(r"(?<![A-Za-z0-9_])(?i:" + re.escape(term) + r")")
    return re.compile("|".join(parts)) if parts else None


CHANNEL_SUFFIXES = {".go", ".py", ".sql", ".json", ".yaml", ".yml", ".md", ".txt", ".ts", ".tsx", ".js", ".toml", ".sh"}


def _channel_regex(product: str):
    """A1900: the product's name as a word: lower case at a word start, capitalised or in capitals anywhere; never followed by a letter of the same case, so a longer word is not a hit."""
    low, cap, up = product.lower(), product[:1].upper() + product[1:].lower(), product.upper()
    return re.compile(r"(?<![A-Za-z0-9])" + re.escape(low) + r"(?![a-z])|" + re.escape(cap) + r"(?![a-z])|" + re.escape(up) + r"(?![A-Z])")


def _own_connector(rel: str, product: str, config: dict) -> bool:
    """True for a file below a connector root, in a directory whose name holds the product's name: that product's own connector (A1900)."""
    for root in config.get("connector_roots", []):
        root = root.strip("/") + "/"
        rest = rel[len(root):] if rel.startswith(root) else ""
        if "/" in rest and product.lower() in rest.split("/", 1)[0].lower():
            return True
    return False


def _channel_findings(root: Path, config: dict) -> list:
    out = []
    for product in config.get("channel_products", []):
        rx = _channel_regex(product)
        for b in config.get("channel_product_roots", []):
            base = root / b
            if not base.is_dir():
                continue
            for p in sorted(base.rglob("*")):
                rel = p.relative_to(root).as_posix()
                if not p.is_file() or p.suffix.lower() not in CHANNEL_SUFFIXES or not _is_code_path(rel) or _is_generated(rel) or _own_connector(rel, product, config):
                    continue
                for n, line in enumerate(p.read_text(encoding="utf-8", errors="replace").splitlines(), 1):
                    if rx.search(line):
                        out.append(Finding("channel_product", rel, n, product))
    return out


def _term_findings(text: str, rel: str, rx):
    out = []
    if rx is None:
        return out
    for n, line in enumerate(text.splitlines(), 1):
        for m in rx.finditer(line):
            out.append(Finding("term", rel, n, m.group(0).lower().rstrip(".") if not m.group(0).isupper() else m.group(0)))
    return out


def _go_comparisons(text: str, pack_ids):
    """(line, id) of a pack id compared with ==, != or case."""
    out = []
    for m in re.finditer(r'(==|!=|\bcase\b)\s*"([^"\n]*)"|"([^"\n]*)"\s*(==|!=)', text):
        value = m.group(2) if m.group(2) is not None else m.group(3)
        if value in pack_ids:
            out.append((text.count("\n", 0, m.start()) + 1, value))
    return out


def _py_comparisons(text: str, pack_ids):
    try:
        tree = ast.parse(text)
    except SyntaxError:
        return []
    out = []
    for n in ast.walk(tree):
        if isinstance(n, ast.Compare) and any(isinstance(o, (ast.Eq, ast.NotEq)) for o in n.ops):
            for part in [n.left, *n.comparators]:
                if isinstance(part, ast.Constant) and isinstance(part.value, str) and part.value in pack_ids:
                    out.append((n.lineno, part.value))
    return out


def _is_code_path(rel: str) -> bool:
    parts = rel.split("/")
    name = parts[-1]
    if "testdata" in parts or "tests" in parts or name.endswith("_test.go") or name.endswith("_gen.go") or name.startswith("test_") or name.endswith("_test.py"):
        return False
    return True


def is_test_file(rel: str) -> bool:
    name = rel.rsplit("/", 1)[-1]
    return name.endswith("_test.go") or name.endswith("_test.py") or (name.startswith("test_") and name.endswith(".py"))


LOCKED_PLACES = {"merged_migration": ("services/core/migrations/", ".sql"), "published_contract": ("contracts/schemas/", ".json")}


def _locked_ok(path: str, locked) -> bool:
    place = LOCKED_PLACES.get(locked) if isinstance(locked, str) else None
    return place is not None and path.startswith(place[0]) and path.endswith(place[1]) and "/" not in path[len(place[0]):]


def _exemptable(e: dict) -> bool:
    return isinstance(e.get("path"), str) and (is_test_file(e["path"]) or _locked_ok(e["path"], e.get("locked")))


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
    """The findings after the exemptions of the config (A1189, A1204): `exempt_terms` by file, term and count; a test file, or a file that cannot be edited (`locked`)."""
    findings = _raw_scan(root, config)
    budget = {(e["path"], e["term"]): e["count"] for e in config.get("exempt_terms", []) if _valid_entry(e)}
    kept = []
    for f in findings:
        key = (f.path, f.detail)
        if f.kind == "term" and budget.get(key, 0) > 0:
            budget[key] -= 1
            continue
        kept.append(f)
    return kept


def _valid_entry(e: dict) -> bool:
    return _exemptable(e) and isinstance(e.get("term"), str) and isinstance(e.get("count"), int) and not isinstance(e["count"], bool) and e["count"] > 0


def exemption_problems(root: Path, config: dict) -> list:
    """Why `exempt_terms` is wrong: `exempt_files` is still present (A1204 replaced it), a path that is neither a test file nor a locked file, an empty reason, a bad count, or an entry above what the file holds (stale)."""
    problems, raw = [], None
    if "exempt_files" in config:
        problems.append("exempt_files is gone (A1204): list the file's terms and counts in exempt_terms, with `locked` for a merged migration or a published contract")
    for e in config.get("exempt_imports", []):
        label = f"{e.get('package')} / {e.get('import')}"
        if not (isinstance(e.get("package"), str) and isinstance(e.get("import"), str)) or not isinstance(e.get("reason"), str) or not e["reason"].strip():
            problems.append(f"exempt_imports {label}: a package, an import path and a written reason are required")
            continue
        used = False
        for p, rel in _walk_files(root, config.get("go_roots", []), ".go"):
            if rel.rsplit("/", 1)[0] == e["package"].strip("/") and _is_code_path(rel) and e["import"] in _go_imports(p.read_text(encoding="utf-8", errors="replace")):
                used = True
                break
        if not used:
            problems.append(f"exempt_imports {label}: stale, no file of the package imports it; remove the entry")
    for e in config.get("exempt_terms", []):
        label = f"{e.get('path')} / {e.get('term')}"
        if not _exemptable(e):
            problems.append(f"exempt_terms {label}: not a test file and not a file that cannot be edited (`locked` is merged_migration under services/core/migrations/ or published_contract under contracts/schemas/)")
            continue
        if not isinstance(e.get("reason"), str) or not e["reason"].strip():
            problems.append(f"exempt_terms {label}: a written reason is required")
        if not isinstance(e.get("count"), int) or isinstance(e.get("count"), bool) or e["count"] <= 0:
            problems.append(f"exempt_terms {label}: count must be a positive integer")
            continue
        if raw is None:
            raw = _raw_scan(root, config)
        have = sum(1 for f in raw if f.kind == "term" and f.path == e["path"] and f.detail == e.get("term"))
        if have < e["count"]:
            problems.append(f"exempt_terms {label}: stale, the file holds {have} and the entry exempts {e['count']}; lower it")
    return problems


def _import_exempt(config: dict, rel: str, imp: str) -> bool:
    """A1225: `exempt_imports` {package, import, reason}: this file is directly in the package and the import is exactly the entry's path."""
    return any(isinstance(e.get("package"), str) and isinstance(e.get("import"), str) and isinstance(e.get("reason"), str) and e["reason"].strip()
               and rel.rsplit("/", 1)[0] == e["package"].strip("/") and imp == e["import"] for e in config.get("exempt_imports", []))


def _raw_scan(root: Path, config: dict) -> list:
    vocab = vocabulary(root)
    findings = []
    layer = [l.strip("/") for l in config.get("l3_layer", [])]
    allowed = tuple(a.strip("/") for a in config.get("l3_may_be_imported_from", []))
    rx = _term_regex(config)
    for p, rel in _walk_files(root, config.get("go_roots", []), ".go"):
        text = p.read_text(encoding="utf-8", errors="replace")
        if not _is_generated(rel) and not _in_connector(rel, config):
            findings += _term_findings(text, rel, rx)
            if _is_code_path(rel):  # tests are code for the term rule (A1050, through the baseline) but not for the behaviour rules, which stay as PCK-07 defined them
                findings += [Finding("pack_namespace_literal", rel, ln, "a <pack>.cap., .pol. or .src. literal") for ln, v in _go_literals(text) if NAMESPACE_LITERAL.match(v) and not vocab.has(v)]
                findings += [Finding("pack_id_compared", rel, ln, "a pack id compared in core code") for ln, _ in _go_comparisons(text, vocab.pack_ids)]
        if not _is_code_path(rel):
            continue
        findings += _group(_go_literals(text), rel, vocab)
        if not rel.startswith(allowed):
            for imp in _go_imports(text):
                if any(f"/{l}/" in imp or imp.endswith(f"/{l}") for l in layer):
                    if _import_exempt(config, rel, imp):
                        continue
                    findings.append(Finding("forbidden_import", rel, 1, f"imports the connector layer ({imp.rsplit('/', 1)[-1]})"))
    for p, rel in _walk_files(root, config.get("py_roots", []), ".py"):
        text = p.read_text(encoding="utf-8", errors="replace")
        if not _is_generated(rel) and not _in_connector(rel, config):
            findings += _term_findings(text, rel, rx)
            if _is_code_path(rel):
                findings += [Finding("pack_namespace_literal", rel, ln, "a <pack>.cap., .pol. or .src. literal") for ln, v in _py_literals(text) if NAMESPACE_LITERAL.match(v) and not vocab.has(v)]
                findings += [Finding("pack_id_compared", rel, ln, "a pack id compared in model code") for ln, _ in _py_comparisons(text, vocab.pack_ids)]
        if _is_code_path(rel):
            findings += _group(_py_literals(text), rel, vocab)
    for p, rel in _walk_files(root, config.get("schema_roots", []), ".json"):
        findings += _term_findings(p.read_text(encoding="utf-8", errors="replace"), rel, rx)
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
        findings += _term_findings(p.read_text(encoding="utf-8", errors="replace"), rel, rx)
        for m in re.finditer(r"\bIN\s*\(([^)]*)\)", p.read_text(encoding="utf-8", errors="replace"), re.I):
            if sum(1 for s in re.findall(r"'([^']*)'", m.group(1)) if vocab.has(s)) >= 2:
                findings.append(Finding("domain_enum", rel, 1, "an IN list of pack identifiers"))
    findings += _channel_findings(root, config)
    packs = root / "packs"
    if packs.is_dir():
        for p in sorted(packs.rglob("*")):
            rel = p.relative_to(root).as_posix()
            if p.is_file() and p.suffix.lower() in CODE_SUFFIXES and not rel.startswith("packs/tests/"):
                findings.append(Finding("pack_code", rel, 1, "an executable file in a pack"))
    return sorted(findings, key=lambda f: (f.kind, f.path, f.line))


def baseline_of(findings) -> dict:
    """{path: {"kind:detail": count}}, the shape of the committed baseline. Lines are not kept: an edit that moves a hit must not move the baseline."""
    out: dict = {}
    for f in findings:
        key = f.kind if f.kind != "term" else f"term:{f.detail}"
        out.setdefault(f.path, {})
        out[f.path][key] = out[f.path].get(key, 0) + 1
    return {p: dict(sorted(v.items())) for p, v in sorted(out.items())}


def ratchet(now: dict, baseline: dict):
    """(new, stale): a count above its baseline (or a file or kind the baseline does not hold) is new; a count below it is stale, so the baseline must be lowered."""
    new, stale = [], []
    for path in sorted(set(now) | set(baseline)):
        for key in sorted(set(now.get(path, {})) | set(baseline.get(path, {}))):
            have, allowed = now.get(path, {}).get(key, 0), baseline.get(path, {}).get(key, 0)
            if have > allowed:
                new.append(f"{path}: {key} {have} > baseline {allowed}")
            elif have < allowed:
                stale.append(f"{path}: {key} {have} < baseline {allowed}")
    return new, stale


def _seeding(path: str, old: dict, seeded) -> bool:
    """True when `path` is under a seeded root that the old baseline holds nothing under: the one time a root is recorded at today's counts (A1189)."""
    for root in seeded or {}:
        prefix = root.strip("/") + "/"
        if path.startswith(prefix):
            return not any(p.startswith(prefix) for p in old)
    return False


def growth(candidate: dict, old: dict, seeded=None) -> list:
    """What makes `candidate` larger than `old`: the baseline can only shrink, except that a seeded root is recorded once."""
    return [f"{path}: {key} {n} > {old.get(path, {}).get(key, 0)}" for path, kinds in sorted(candidate.items()) if not _seeding(path, old, seeded)
            for key, n in sorted(kinds.items()) if n > old.get(path, {}).get(key, 0)]


def mode(config: dict) -> str:
    switch = config.get("blocking")
    if not isinstance(switch, bool):
        raise ValueError("the config's `blocking` must be true or false")
    return "blocking" if switch else "report-only"


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[2])
    ap.add_argument("--config", type=Path)
    ap.add_argument("--baseline", type=Path)
    ap.add_argument("--write-baseline", action="store_true")
    ap.add_argument("--base-baseline", type=Path, help="the merge base's baseline: the committed one may not exceed it")
    args = ap.parse_args(argv)
    config = json.loads((args.config or args.root / "tools" / "ci" / "neutrality_guard.json").read_text(encoding="utf-8"))
    baseline_path = args.baseline or args.root / "tools" / "ci" / "neutrality_baseline.json"
    m = mode(config)
    try:
        found = scan(args.root, config)
    except PacksUnreadable as e:
        print(f"neutrality-guard FAIL: {e}; the guard cannot judge the tree (mode {m})")
        return 1
    problems = exemption_problems(args.root, config)
    for pr in problems:
        print(f"neutrality-guard FAIL: {pr}")
    now = baseline_of(found)
    counts = {}
    for f in found:
        counts[f.kind] = counts.get(f.kind, 0) + 1
    for e in config.get("exempt_terms", []):
        print(f"neutrality-guard: {e.get('count')} x '{e.get('term')}' exempt in {e.get('path')}{' (' + e['locked'] + ')' if e.get('locked') else ''}: {e.get('reason')}")
    print(f"neutrality-guard: mode {m}; {len(found)} findings {json.dumps(counts, sort_keys=True)}")
    old = json.loads(baseline_path.read_text(encoding="utf-8")) if baseline_path.is_file() else {}
    if args.write_baseline and problems:
        return 1
    if args.write_baseline:
        if baseline_path.is_file() and (grew := growth(now, old, config.get("seeded_roots"))):
            print("neutrality-guard FAIL: the baseline can only shrink; these counts are above it:")
            print("\n".join("  " + g for g in grew[:50]))
            return 1
        baseline_path.write_text(json.dumps(now, indent=1, sort_keys=True) + "\n", encoding="utf-8")
        print(f"neutrality-guard: baseline written, {sum(sum(v.values()) for v in now.values())} hits in {len(now)} files")
        return 0
    rc = 1 if problems else 0
    if args.base_baseline is not None and args.base_baseline.is_file():
        base = json.loads(args.base_baseline.read_text(encoding="utf-8"))
        if grew := growth(old, base):
            print("neutrality-guard FAIL: the committed baseline is above the merge base's; it can only shrink:")
            print("\n".join("  " + g for g in grew[:50]))
            rc = 1
    if m == "blocking":
        new, stale = ratchet(now, old)
        for n in new[:100]:
            print(f"  NEW {n}")
        for s in stale[:100]:
            print(f"  STALE {s}")
        if new:
            print(f"neutrality-guard FAIL: {len(new)} counts above the baseline (INV-14, A1051)")
            rc = 1
        if stale:
            print(f"neutrality-guard FAIL: {len(stale)} counts below the baseline: run `python3 -I tools/ci/neutrality_guard.py --write-baseline` and commit it (it can only shrink)")
            rc = 1
        return rc
    for f in found[:200]:
        print(f"  {f.kind}: {f.path}:{f.line}: {f.detail}")
    return rc


if __name__ == "__main__":
    sys.exit(main())
