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

NEU-09 (A1407, A1988) adds the workflow words (`workflow_term`). The rule, what it reads and what it leaves out are in `neutrality_workflow.py`.

A1988: a pack schema may be titled with the capability id its own pack declares for that very file. The words of that one title are not findings; the same id anywhere else is, and so is any other title.

A1189 adds two narrow mechanisms, neither of which can hide new code:

  exempt_terms  a list of {path, term, count, reason[, locked]}. It removes at most `count` findings of one term from one file: a TEST file whose words are planted on purpose (a negative test) or are real source
                paths, or (A1204) a file that cannot be edited, marked `locked`: `merged_migration` (a services/core/migrations/*.sql file, forward-only) or `published_contract` (a contracts/schemas/*.json file
                already issued). There is no whole-file exemption. Another term, or a count above the entry, in the same file is a finding. The run fails when a path is not a test file, a reason is empty, a count is not a positive integer,
                a non-test path is not locked or is not where its lock says, or the file holds fewer than `count` (the entry is stale: lower it).
  exempt_restated_members  a list of {path, member, contract, term, count, reason} (ruling of 27 Dec 2026, Interim). A NON-test source file of the core or the model service that restates a member of an
                already-published contract (contracts/schemas/<name>.json holds `member` as a property name) cannot rename it: the contract is merged and is never edited (AGENT-15, A2309). The entry removes at most `count`
                `workflow_term` findings of the one `term` (a word of the member's name) from that one file. It is not a whole-file exemption and not a general one: another word, or a count above the entry, is a finding. The
                run fails when the contract or its member is missing, the term is not a word of the member, the file does not name the member as a quoted string, the file holds fewer than `count` hits (the entry is
                stale: lower it), a reason is empty or a count is not a positive integer.
  exempt_imports  a list of {package, import, reason} (A1225, A949): the files of one package (services/core/<dir>, that directory only) may import the connector layer by that one import path. Another import path in the
                package, or the same path in another package, is a finding; an empty reason, or an entry no file of the package uses, fails the run.
  seeded_roots  {root: reason}. A root newly added to the scan is recorded in the baseline once, at today's counts: growth is allowed under it only while the old baseline holds nothing under it.
                From the next baseline on, it ratchets down like every other path.
  seeded_kinds  {kind: reason} (A1407). The same for a new kind of finding. A baseline that has recorded the kind says so (`_seeded`), so a kind whose last hit is gone can never be seeded again.

Connector directories (`connector_roots`, each subdirectory of them, rooted) and generated files are excluded; the contracts they come from are scanned.

Usage: neutrality_guard.py [--root DIR] [--config FILE] [--baseline FILE] [--write-baseline] [--base-baseline FILE | --base-ref REF]
After merging other branches: `neutrality_guard.py --write-baseline --base-ref origin/main` writes the counts of the merged tree and refuses any count above that ref's own baseline.
"""
import argparse
import ast
import json
import re
import subprocess
import sys
from dataclasses import dataclass
from functools import lru_cache
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import neutrality_workflow as workflow  # noqa: E402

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


@dataclass(frozen=True)
class TermPattern:
    pattern: re.Pattern
    words: tuple


def _term_regex(config: dict):
    parts, terms = [], list(config.get("terms", [])) + list(config.get("other_industry_terms", []))
    for term in terms:
        if term.endswith("."):
            parts.append(re.escape(term))
        elif term.isupper():
            parts.append(re.escape(term) + r"(?![A-Za-z0-9_])")
        else:
            parts.append(r"(?i:" + re.escape(term) + r")")
    return TermPattern(re.compile(r"(?<![A-Za-z0-9_])(?:" + "|".join(parts) + ")"), tuple(t.lower() for t in terms)) if parts else None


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
                text = p.read_text(encoding="utf-8", errors="replace")
                if not rx.search(text):
                    continue
                for n, line in enumerate(text.splitlines(), 1):
                    if rx.search(line):
                        out.append(Finding("channel_product", rel, n, product))
    return out


def _term_findings(text: str, rel: str, rx):
    out = []
    if rx is None:
        return out
    for m in _term_matches(text, rx):
        out.append(Finding("term", rel, text.count("\n", 0, m.start()) + 1, _term_name(m.group(0))))
    return out


def _term_matches(text: str, rx: TermPattern) -> list:
    """What rx.pattern.finditer(text) gives, found faster: the words are looked for as plain text first. A text in which lower case is not letter for letter goes to the pattern itself."""
    low = text.lower()
    if len(low) != len(text) or "\u017f" in text or "\u212a" in text:  # the two letters outside ASCII that a case-blind pattern takes for s and k
        return list(rx.pattern.finditer(text))
    starts = set()
    for word in rx.words:
        at = low.find(word)
        while at >= 0:
            starts.add(at)
            at = low.find(word, at + 1)
    return [m for m in (rx.pattern.match(text, at) for at in sorted(starts)) if m]


def _term_name(word: str) -> str:
    return word if word.isupper() else word.lower().rstrip(".")


def _title_exempt(findings: list, doc, text: str, rx, declared) -> list:
    """A1988: drop the term findings of the schema's own title, once each, when it is the capability id its pack declares for this file."""
    title = workflow.own_title(doc, declared)
    if not title or rx is None:
        return findings
    line = next((n for n, l in enumerate(text.splitlines(), 1) if json.dumps(title) in l), 0)
    kept = list(findings)
    for m in _term_matches(title, rx):
        hit = next((f for f in kept if f.line == line and f.detail == _term_name(m.group(0))), None)
        if hit is not None:
            kept.remove(hit)
    return kept


@lru_cache(maxsize=2)
def _py_nodes(text: str):
    """Every node of the syntax tree, or None when the file does not parse. The rules of one file share them, so a file is parsed and walked once."""
    try:
        return list(ast.walk(ast.parse(text)))
    except (SyntaxError, ValueError):
        return None


def _go_comparisons(text: str, pack_ids):
    """(line, id) of a pack id compared with ==, != or case."""
    out = []
    for m in re.finditer(r'(==|!=|\bcase\b)\s*"([^"\n]*)"|"([^"\n]*)"\s*(==|!=)', text):
        value = m.group(2) if m.group(2) is not None else m.group(3)
        if value in pack_ids:
            out.append((text.count("\n", 0, m.start()) + 1, value))
    return out


def _py_comparisons(text: str, pack_ids):
    out = []
    for n in _py_nodes(text) or ():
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


GO_TOKEN = re.compile(r'//[^\n]*|/\*.*?(?:\*/|\Z)|"(?P<s>(?:\\.|[^"\\\n])*)"?|`(?P<r>[^`]*)`?|\'(?:\\.|[^\'\\\n])*\'?', re.S)


def _go_literals(text: str):
    """(line, value) of every string literal outside comments."""
    return [(text.count("\n", 0, m.start()) + 1, m.group(m.lastgroup)) for m in GO_TOKEN.finditer(text) if m.lastgroup]


def _docstrings(nodes: list) -> set:
    return {id(n.body[0].value) for n in nodes if isinstance(n, (ast.Module, ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)) and n.body and isinstance(n.body[0], ast.Expr)
            and isinstance(n.body[0].value, ast.Constant) and isinstance(n.body[0].value.value, str)}


def _py_literals(text: str):
    nodes = _py_nodes(text) or []
    docstrings = _docstrings(nodes)
    return [(n.lineno, n.value) for n in nodes if isinstance(n, ast.Constant) and isinstance(n.value, str) and id(n) not in docstrings]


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
    restated = {(e["path"], e["term"]): e["count"] for e in config.get("exempt_restated_members", []) if not _restated_problems(root, e, None)}
    kept = []
    for f in findings:
        key = (f.path, f.detail)
        if f.kind == "term" and budget.get(key, 0) > 0:
            budget[key] -= 1
            continue
        if f.kind == "workflow_term" and restated.get(key, 0) > 0:
            restated[key] -= 1
            continue
        kept.append(f)
    return kept


def _valid_entry(e: dict) -> bool:
    return _exemptable(e) and isinstance(e.get("term"), str) and isinstance(e.get("count"), int) and not isinstance(e["count"], bool) and e["count"] > 0


def exemption_problems(root: Path, config: dict) -> list:
    """Why `exempt_terms` is wrong: `exempt_files` is still present (A1204 replaced it), a path that is neither a test file nor a locked file, an empty reason, a bad count, or an entry above what the file holds (stale)."""
    problems, raw = list(workflow.Rule(config).problems), None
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
    for e in config.get("exempt_restated_members", []):
        if raw is None:
            raw = _raw_scan(root, config)
        problems += _restated_problems(root, e, raw)
    return problems


def _property_names(node) -> set:
    """Every property name of a JSON Schema document: the keys of each `properties` object, at any depth."""
    names = set()
    if isinstance(node, dict):
        props = node.get("properties")
        if isinstance(props, dict):
            names.update(k for k in props if isinstance(k, str))
        for v in node.values():
            names |= _property_names(v)
    elif isinstance(node, list):
        for v in node:
            names |= _property_names(v)
    return names


def _restated_problems(root: Path, e: dict, raw) -> list:
    """Why one `exempt_restated_members` entry is wrong; `raw` is the unexempted findings (None: judge the entry's form and its contract only, which is what the scan needs)."""
    label = f"{e.get('path')} / {e.get('member')} / {e.get('term')}"
    out = []
    path, member, contract, term = e.get("path"), e.get("member"), e.get("contract"), e.get("term")
    if not all(isinstance(v, str) and v for v in (path, member, contract, term)):
        return [f"exempt_restated_members {label}: a path, a member, a contract and a term are required"]
    if is_test_file(path) or not path.startswith(("services/core/", "services/model/")) or not path.endswith((".go", ".py")) or path.startswith("services/core/migrations/"):
        out.append(f"exempt_restated_members {label}: the path must be a non-test .go or .py file of services/core or services/model (a test file or a locked file has its own exemption)")
    if not (contract.startswith("contracts/schemas/") and contract.endswith(".json") and "/" not in contract[len("contracts/schemas/"):]):
        out.append(f"exempt_restated_members {label}: the contract must be a file directly in contracts/schemas/")
    else:
        try:
            doc = json.loads((root / contract).read_text(encoding="utf-8"))
        except (OSError, ValueError):
            doc = None
        if doc is None or member not in _property_names(doc):
            out.append(f"exempt_restated_members {label}: {contract} does not hold the property {member}")
    if term.lower() not in [w for w in member.lower().split("_") if w]:
        out.append(f"exempt_restated_members {label}: the term must be a word of the member's name")
    if not isinstance(e.get("reason"), str) or not e["reason"].strip():
        out.append(f"exempt_restated_members {label}: a written reason is required")
    if not isinstance(e.get("count"), int) or isinstance(e.get("count"), bool) or e["count"] <= 0:
        out.append(f"exempt_restated_members {label}: count must be a positive integer")
        return out
    if not out:
        try:
            text = (root / path).read_text(encoding="utf-8", errors="replace")
        except OSError:
            text = ""
        if text.count(f'"{member}"') + text.count(f"`{member}`") < 1:
            out.append(f"exempt_restated_members {label}: the file does not name the member as a quoted string, so it is not a restatement of it")
    if raw is not None and not out:
        have = sum(1 for f in raw if f.kind == "workflow_term" and f.path == path and f.detail == term)
        if have < e["count"]:
            out.append(f"exempt_restated_members {label}: stale, the file holds {have} and the entry exempts {e['count']}; lower it")
    return out


def _import_exempt(config: dict, rel: str, imp: str) -> bool:
    """A1225: `exempt_imports` {package, import, reason}: this file is directly in the package and the import is exactly the entry's path."""
    return any(isinstance(e.get("package"), str) and isinstance(e.get("import"), str) and isinstance(e.get("reason"), str) and e["reason"].strip()
               and rel.rsplit("/", 1)[0] == e["package"].strip("/") and imp == e["import"] for e in config.get("exempt_imports", []))


def _reads_workflow(rel: str, config: dict, words) -> bool:
    return bool(words.terms) and _is_code_path(rel) and not _is_generated(rel) and not _in_connector(rel, config) and not words.skips(rel)


def _workflow_findings(rel: str, hits: list) -> list:
    return [Finding("workflow_term", rel, line, term) for line, term in hits]


def _raw_scan(root: Path, config: dict) -> list:
    vocab = vocabulary(root)
    findings = []
    layer = [l.strip("/") for l in config.get("l3_layer", [])]
    allowed = tuple(a.strip("/") for a in config.get("l3_may_be_imported_from", []))
    rx = _term_regex(config)
    words = workflow.Rule(config)
    for p, rel in _walk_files(root, config.get("go_roots", []), ".go"):
        text = p.read_text(encoding="utf-8", errors="replace")
        if _reads_workflow(rel, config, words):
            findings += _workflow_findings(rel, words.go(text))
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
        if _reads_workflow(rel, config, words):
            nodes = _py_nodes(text)
            findings += [Finding("unreadable_code", rel, 1, "Python that does not parse")] if nodes is None else _workflow_findings(rel, words.python(nodes, _docstrings(nodes)))
        if not _is_generated(rel) and not _in_connector(rel, config):
            findings += _term_findings(text, rel, rx)
            if _is_code_path(rel):
                findings += [Finding("pack_namespace_literal", rel, ln, "a <pack>.cap., .pol. or .src. literal") for ln, v in _py_literals(text) if NAMESPACE_LITERAL.match(v) and not vocab.has(v)]
                findings += [Finding("pack_id_compared", rel, ln, "a pack id compared in model code") for ln, _ in _py_comparisons(text, vocab.pack_ids)]
        if _is_code_path(rel):
            findings += _group(_py_literals(text), rel, vocab)
    declared = workflow.declared_titles(root, _pack_files(root))
    for p, rel in _walk_files(root, config.get("schema_roots", []), ".json"):
        text = p.read_text(encoding="utf-8", errors="replace")
        hits = _term_findings(text, rel, rx)
        try:
            doc = json.loads(p.read_text(encoding="utf-8"))
        except ValueError:
            findings += hits
            continue
        findings += _title_exempt(hits, doc, text, rx, declared.get(rel, ()))
        if not rel.startswith("packs/") and _reads_workflow(rel, config, words):  # a pack's schema holds the pack's own words (A1407, category 4)
            findings += _workflow_findings(rel, words.contract(doc))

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
        if _reads_workflow(rel, config, words):
            findings += _workflow_findings(rel, words.sql(p.read_text(encoding="utf-8", errors="replace")))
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
        key = f"{f.kind}:{f.detail}" if f.kind in ("term", "workflow_term") else f.kind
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


def growth(candidate: dict, old: dict, seeded=None, new_kinds=frozenset()) -> list:
    """What makes `candidate` larger than `old`: the baseline can only shrink, except that a seeded root, or a kind the old baseline has not recorded (`new_kinds`), is recorded once."""
    return [f"{path}: {key} {n} > {old.get(path, {}).get(key, 0)}" for path, kinds in sorted(candidate.items()) if not _seeding(path, old, seeded)
            for key, n in sorted(kinds.items()) if n > old.get(path, {}).get(key, 0) and key.split(":", 1)[0] not in new_kinds]


SEEDED = "_seeded"


def parse_baseline(text: str):
    """(counts, the kinds it has recorded). The kinds stand under a key that is no path, so a kind that has come down to nothing is still known to have been seeded."""
    doc = json.loads(text)
    return doc, frozenset(doc.pop(SEEDED, {}))


def _base_text(args):
    """The base's baseline, or None when the base has none. A ref that cannot be read is an error: a comparison that did not happen must not pass."""
    if args.base_ref:
        listed = subprocess.run(["git", "-C", str(args.root), "ls-tree", "--name-only", args.base_ref, "--", BASELINE_PATH], capture_output=True, text=True, check=True)
        if not listed.stdout.strip():
            return None
        return subprocess.run(["git", "-C", str(args.root), "show", f"{args.base_ref}:{BASELINE_PATH}"], capture_output=True, text=True, check=True).stdout
    if args.base_baseline is not None and args.base_baseline.is_file():
        return args.base_baseline.read_text(encoding="utf-8")
    return None


BASELINE_PATH = "tools/ci/neutrality_baseline.json"


def mode(config: dict) -> str:
    switch = config.get("blocking")
    if not isinstance(switch, bool):
        raise ValueError("the config's `blocking` must be true or false")
    return "blocking" if switch else "report-only"


def _write(path: Path, now: dict, base_text, config: dict, kinds, against_base: bool) -> int:
    """Write the baseline of the tree. It is compared with the base when one is named, and otherwise with the file it replaces; no count may be above it."""
    if against_base and base_text is None:
        print("neutrality-guard FAIL: the base has no baseline to compare with; nothing written")
        return 1
    text = base_text if against_base else (path.read_text(encoding="utf-8") if path.is_file() else None)
    if text is not None:
        old, recorded = parse_baseline(text)
        if grew := growth(now, old, config.get("seeded_roots"), kinds - recorded):
            print("neutrality-guard FAIL: the baseline can only shrink; these counts are above it:")
            print("\n".join("  " + g for g in grew[:50]))
            return 1
    out = {**now, SEEDED: {k: 1 for k in sorted(kinds)}} if kinds else now
    path.write_text(json.dumps(out, indent=1, sort_keys=True) + "\n", encoding="utf-8")
    print(f"neutrality-guard: baseline written, {sum(sum(v.values()) for v in now.values())} hits in {len(now)} files")
    return 0


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[2])
    ap.add_argument("--config", type=Path)
    ap.add_argument("--baseline", type=Path)
    ap.add_argument("--write-baseline", action="store_true")
    base = ap.add_mutually_exclusive_group()
    base.add_argument("--base-baseline", type=Path, help="the merge base's baseline: the committed one may not exceed it")
    base.add_argument("--base-ref", help="the same, read from git at this ref (origin/main)")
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
    kinds = frozenset(config.get("seeded_kinds", {}))
    base_text = _base_text(args)
    if args.write_baseline:
        if problems:
            return 1
        return _write(baseline_path, now, base_text, config, kinds, bool(args.base_ref or args.base_baseline))
    old, recorded = parse_baseline(baseline_path.read_text(encoding="utf-8")) if baseline_path.is_file() else ({}, frozenset())
    rc = 1 if problems else 0
    if missing := sorted(kinds - recorded) if m == "blocking" else []:
        print(f"neutrality-guard FAIL: the baseline does not say it has recorded {', '.join(missing)}: write it with --write-baseline")
        rc = 1
    if base_text is not None:
        base, base_recorded = parse_baseline(base_text)
        if base_recorded - recorded:
            print(f"neutrality-guard FAIL: the committed baseline no longer says that {', '.join(sorted(base_recorded - recorded))} was recorded; a kind is seeded once")
            rc = 1
        if grew := growth(old, base, new_kinds=kinds - base_recorded):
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
