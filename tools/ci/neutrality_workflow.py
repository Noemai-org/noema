"""NEU-09 (A1407, A1988): the workflow-term rule of the neutrality guard (`neutrality_guard.py` runs it and counts its findings in the ratchet; INV-14; REQ-TST-011).

  workflow_term  a word of `workflow_terms` in a NAME or a STRING of the core (Go, migrations), the model service (Python) or a contract. A comment, a docstring and a contract's description are
                 prose, not names, and are not read.

How a word is found: a name is cut into its parts (ownerQueue, owner_queue, OWNER_QUEUE and "owner.queue" all give owner + queue), and a part that starts with a term is one finding. So `caseID`,
`caseread` and `escalation` are findings and `lowercase`, `enqueue` and `showcase` are not. `owner_queue` is one finding, not also a `queue`.

The keyword is never a finding, by the grammar of each language and not by a guess about the text around it: `case` is reserved in Go (switch and select) and in SQL (CASE WHEN), so a bare, unquoted
`case` there can only be the keyword; in Python it is not reserved, so the syntax tree is read, in which match/case holds no name `case` while a variable called `case` does.

The four categories of A1407: (1) prohibited words in universal code are the findings; (2) generic execution words, and the names A1859 keeps, are `workflow_allowed`, each an exact name with a
reason; (3) historical contracts stay readable: their counts are in the baseline and can only fall; (4) domain words inside packs, connectors and tests are not read (a test table is `cases`).
Generated files are not read, because the contract they come from is.
"""
import ast
import json
import re
from fnmatch import fnmatchcase
from pathlib import Path

NAME = r"[^\W\d]\w*(?:\.[^\W\d]\w*)*"
NAME_RE = re.compile(NAME)
PART_RE = re.compile(r"[A-Z]+(?![a-z])|[A-Z]?[a-z]+")
GO_RE = re.compile(r'//[^\n]*|/\*.*?(?:\*/|\Z)|"(?P<s>(?:\\.|[^"\\\n])*)"?|`(?P<r>[^`]*)`?|\'(?:\\.|[^\'\\\n])*\'?|(?P<n>' + NAME + ")", re.S)
SQL_RE = re.compile(r"--[^\n]*|/\*.*?(?:\*/|\Z)|'(?P<s>(?:''|[^'])*)'?|\"(?P<r>[^\"]*)\"?|(?P<n>" + NAME + ")", re.S)
GO_ESCAPE = re.compile(r"\\(?:x([0-9a-fA-F]{2})|u([0-9a-fA-F]{4})|U([0-9a-fA-F]{8})|([0-7]{3})|.)", re.S)
PROSE_KEYS = {"description", "$comment"}


def _unescape(value: str) -> str:
    """An interpreted Go string with its escapes read, so "\\ncase" is the word case and "\\x63ase" is too."""
    def one(m):
        code = int(m.group(1) or m.group(2) or m.group(3) or "0", 16) or int(m.group(4) or "0", 8)
        return chr(code) if 0 < code < 0x110000 else " "
    return GO_ESCAPE.sub(one, value) if "\\" in value else value


class Rule:
    """The rule built from the guard's config. `problems` says what is wrong with the config; the guard fails on any."""

    def __init__(self, config: dict):
        self.terms = config.get("workflow_terms", [])
        self.problems = []
        self._not = set(config.get("workflow_not_terms", []))
        self._allowed, self._skip = [], []
        for e in config.get("workflow_allowed", []):
            if self._reasoned(e, "workflow_allowed", "name"):
                self._allowed.append(e["name"].split("."))
        for e in config.get("workflow_skip", []):
            if self._reasoned(e, "workflow_skip", "path"):
                self._skip.append(e["path"])
        self._phrases = sorted((t.split("_") for t in self.terms), key=len, reverse=True)
        self._quick = re.compile("|".join(re.escape(p[-1]) for p in self._phrases), re.I) if self.terms else None

    def _reasoned(self, e, where: str, key: str) -> bool:
        ok = isinstance(e, dict) and all(isinstance(e.get(k), str) and e[k].strip() for k in (key, "reason"))
        if not ok:
            self.problems.append(f"{where}: an entry needs a `{key}` and a written `reason`")
        return ok

    def skips(self, rel: str) -> bool:
        return any(fnmatchcase(rel, p) for p in self._skip)

    def _allowed_parts(self, parts: list) -> set:
        """The indexes of the dotted name that an allowed name covers: a one-part name covers that part anywhere, a dotted one only the start of the name."""
        out = set()
        for allowed in self._allowed:
            if len(allowed) == 1:
                out |= {i for i, p in enumerate(parts) if fnmatchcase(p, allowed[0])}
            elif len(parts) >= len(allowed) and all(fnmatchcase(p, a) for p, a in zip(parts, allowed)):
                out |= set(range(len(allowed)))
        return out

    def words(self, name: str) -> list:
        """The terms a dotted name holds."""
        parts = name.split(".")
        free, out = self._allowed_parts(parts), []
        words = [w.lower() for i, p in enumerate(parts) if i not in free for w in PART_RE.findall(p)]
        i = 0
        while i < len(words):
            for phrase in self._phrases:
                got = words[i:i + len(phrase)]
                if got[:-1] == phrase[:-1] and len(got) == len(phrase) and got[-1].startswith(phrase[-1]) and got[-1] not in self._not:
                    out.append("_".join(phrase))
                    i += len(phrase) - 1
                    break
            i += 1
        return out

    def _text(self, line: int, value: str) -> list:
        """(line, term) of every name inside a string."""
        if not self._quick.search(value):
            return []
        return [(line + value.count("\n", 0, m.start()), t) for m in NAME_RE.finditer(value) for t in self.words(m.group())]

    def _tokens(self, text: str, rx, keyword, unescape) -> list:
        out = []
        for m in rx.finditer(text):
            kind = m.lastgroup
            if kind is None or not self._quick.search(m.group()):
                continue
            line = text.count("\n", 0, m.start()) + 1
            if kind == "n":
                out += [] if keyword(m.group()) else [(line, t) for t in self.words(m.group())]
            else:
                out += self._text(line, unescape(m.group(kind)) if kind == "s" else m.group(kind))
        return out

    def go(self, text: str) -> list:
        return self._tokens(text, GO_RE, lambda n: n == "case", _unescape)

    def sql(self, text: str) -> list:
        return self._tokens(text, SQL_RE, lambda n: n.lower() == "case", lambda s: s)

    def python(self, nodes: list, docstrings: set) -> list:
        """Every name and string of the syntax tree. Python keeps a name in a `str` field, or a list of them, whatever the node; only a Constant holds a string."""
        out = []
        for node in nodes:
            line = getattr(node, "lineno", 1)
            if isinstance(node, ast.Constant):
                if isinstance(node.value, str) and id(node) not in docstrings:
                    out += self._text(line, node.value)
                continue
            for _, value in ast.iter_fields(node):
                for name in value if isinstance(value, list) else [value]:
                    if isinstance(name, str) and self._quick.search(name):
                        out += [(line, t) for t in self.words(name)]
        return out

    def contract(self, doc) -> list:
        """Every key and string value of a contract but its prose. The line is not known, so it is 1."""
        out = []
        if isinstance(doc, dict):
            for k, v in doc.items():
                if isinstance(v, str) and k in PROSE_KEYS:
                    continue
                out += self._text(1, k) + self.contract(v)
        elif isinstance(doc, list):
            for v in doc:
                out += self.contract(v)
        elif isinstance(doc, str):
            out = self._text(1, doc)
        return [(1, t) for _, t in out]


def declared_titles(root: Path, pack_files) -> dict:
    """{schema file: the capability ids that pack declares for it}. A1988: a pack schema may be titled with its own capability's id: the pack that declares the capability is the one that names this file as
    the capability's `input_schema`, and the id is in that pack's own namespace."""
    out: dict = {}
    for p in pack_files:
        doc = json.loads(p.read_text(encoding="utf-8"))
        if not isinstance(doc, dict) or not isinstance(doc.get("pack_id"), str) or not isinstance(doc.get("capabilities"), list):
            continue
        for c in doc["capabilities"]:
            cid, path = (c.get("capability_id"), c.get("input_schema")) if isinstance(c, dict) else (None, None)
            if isinstance(cid, str) and isinstance(path, str) and cid.startswith(doc["pack_id"] + "."):
                out.setdefault("packs/" + path, set()).add(cid)
    return out


def own_title(doc, declared) -> str:
    """The schema's title when it is exactly the id its pack declares for this file; otherwise the empty string."""
    title = doc.get("title") if isinstance(doc, dict) else None
    return title if isinstance(title, str) and title in declared else ""
