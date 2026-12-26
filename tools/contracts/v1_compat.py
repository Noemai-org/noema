#!/usr/bin/env python3
"""The /v1 compatibility pin (OBS-05, P15; PERD 39.1 versioning; SoT PLAT-NFR-17; REQ-API-001; AGENT-15).

contracts/v1-public-surface.json pins what a client of /v1 can depend on: for each public contract the surface of its schema, and the public routes. This script compares the
committed schemas and the routes in the code with that pin. docs/api/v1-compatibility.md is the written promise; this is the part of it that is mechanical.

  v1_compat.py                 check: print every difference, exit 1 if any is BREAKING (the default)
  v1_compat.py --write         record the ADDITIVE differences in the pin; refuses if any difference is BREAKING
  v1_compat.py --add FILE...   add contracts to the pin (their surface is recorded now)

The surface of a contract is every path through it (a member, an item, an open member, a branch of a union, with every `$ref` followed; a choice between plain string lists is one list) and, at each path, the keywords a client can depend on:
`type`, `const`, `enum`, `required`, `additionalProperties`, `pattern`, `format`, the numeric, length and item bounds. Words (`description`, `title`, `$comment`, examples) are not part of it, and
neither is the order of keys. It follows the promise's classification:

  ADDITIVE  a new optional member, a new value of an enumeration, a new branch of a union, a new route. Passes, is reported, and is recorded by --write.
  BREAKING  a removed or renamed member, a member that becomes required or stops being required, a removed enumeration value, a changed type, pattern, bound or `additionalProperties`, a constraint
            added or removed, a removed contract, a removed route. Fails. The check cannot tell the direction of a change to a bound (tightening a request is breaking; loosening a response is too),
            so it calls any change to one BREAKING. The way forward is a new major: a new file beside the old one, which stays pinned (AGENT-15).

Pure functions over dictionaries, so the tests seed each defect in memory; the committed tree is read only by main() and the loaders.
"""
import argparse
import hashlib
import json
import re
import sys
from dataclasses import dataclass
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
GOLDEN = ROOT / "contracts" / "v1-public-surface.json"
SCHEMAS_DIR = ROOT / "contracts" / "schemas"
ID_BASE = "https://contracts.noema.invalid/"
GOLDEN_ID = "v1-public-surface.v1"
RULE = ("The surface a client of /v1 can depend on, recorded so that a breaking change fails a test. Words and key order are not part of it. ADDITIVE differences pass and are recorded "
        "by tools/contracts/v1_compat.py --write; BREAKING ones fail and are never recorded: a new major is a new file beside the old one, which stays pinned (AGENT-15, PERD 39.1, PLAT-NFR-17). "
        "docs/api/v1-compatibility.md is the written promise.")

# What a client can depend on, at one path.
SCALAR_KEYWORDS = ("type", "const", "format", "pattern", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf", "minLength", "maxLength", "minItems", "maxItems",
                   "uniqueItems", "minProperties", "maxProperties")
UNION_KEYWORDS = ("anyOf", "oneOf", "allOf")
ROUTE_SOURCES = [ROOT / "services" / "core"]
# The control plane has its own listeners (OD-P-79) and is not the public /v1 API: its routes are not part of this promise.
ROUTE_EXCLUDED = ("cmd/ops/", "cmd/policypublisher/", "cmd/brakehelper/", "cmd/tenantinit/", "cmd/migrate/", "cmd/record-verify/", "cmd/synthetic-idp/", "cmd/grantdrill/", "cmd/policypublish/")
ROUTE = re.compile(r'(?:Pattern:|\bRoute\s*=)\s*"((?:GET|POST|PUT|PATCH|DELETE) /v1/[^"\s]+)"')


class Refused(Exception):
    """--write refuses to record a breaking difference."""


@dataclass(frozen=True)
class Problem:
    kind: str  # BREAKING or ADDITIVE
    where: str
    what: str

    def __str__(self):
        return f"{self.kind}: {self.where}: {self.what}"


# ---------------------------------------------------------------- the surface of one contract


def _canon(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False)


def _resolve(schemas, here, ref):
    """The (file, node, pointer) a `$ref` names, or None when it is not one of the contracts."""
    target, _, pointer = ref.partition("#")
    if target.startswith(ID_BASE):
        target = target[len(ID_BASE):]
    file = target or here
    doc = schemas.get(file)
    if doc is None:
        return None
    node = doc
    for part in [p for p in pointer.split("/") if p]:
        part = part.replace("~1", "/").replace("~0", "~")
        if not isinstance(node, dict) or part not in node:
            return None
        node = node[part]
    return file, node, ref


LONG = 120  # a string longer than this (the digit-run patterns are several KB each) is pinned by its SHA-256, so the pin stays small and a change still shows


def _pinned(v):
    if isinstance(v, str) and len(v) > LONG:
        return "sha256:" + hashlib.sha256(v.encode()).hexdigest()
    return v


def _keywords(node):
    out = {}
    for k in SCALAR_KEYWORDS:
        if k in node:
            out[k] = _pinned(node[k])
    if "enum" in node:
        out["enum"] = sorted({_canon(v) for v in node["enum"]})
    if "required" in node:
        out["required"] = sorted(node["required"])
    if "additionalProperties" in node:
        ap = node["additionalProperties"]
        out["additionalProperties"] = ap if isinstance(ap, bool) else "schema"
    return out


WORDS = {"description", "title", "$comment", "examples"}


def _string_list(schemas, file, node):
    """The names of a branch that is a plain string list and nothing else (`type: string` and `enum`, by itself or behind references that add nothing), or None."""
    seen = set()
    while isinstance(node, dict) and set(node) - WORDS == {"$ref"} and (file, node["$ref"]) not in seen:
        seen.add((file, node["$ref"]))
        target = _resolve(schemas, file, node["$ref"])
        if target is None:
            return None
        file, node, _ = target
    if not isinstance(node, dict) or set(node) - WORDS != {"type", "enum"} or node["type"] != "string":
        return None
    return node["enum"]


def _joined(schemas, file, node):
    """`anyOf` between plain string lists accepts exactly the names of all of them, so it is read as that one list: a list that joins another adds names, and a name that goes is still seen.
    Any other union is left as it is and read branch by branch."""
    lists = [_string_list(schemas, file, b) for b in node.get("anyOf") or []]
    if not lists or None in lists or {"type", "enum"} & set(node):
        return node
    return {**{k: v for k, v in node.items() if k != "anyOf"}, "type": "string", "enum": [n for names in lists for n in names]}


def _walk(schemas, file, node, path, out, stack):
    """Record the surface of `node` at `path` into `out`, following every `$ref` and leaving a cycle at the point where it closes."""
    if not isinstance(node, dict):
        return
    merged = {}
    queue = [(file, node)]
    seen_here = set()
    while queue:
        f, n = queue.pop()
        n = _joined(schemas, f, n)
        if "$ref" in n:
            target = _resolve(schemas, f, n["$ref"])
            if target is None:
                merged.setdefault("$unresolved", []).append(n["$ref"])
            else:
                tf, tn, ref = target
                key = (tf, ref.partition("#")[2])
                if key in stack or key in seen_here:
                    merged["$cycle"] = sorted(set(merged.get("$cycle", [])) | {tf + "#" + key[1]})
                else:
                    seen_here.add(key)
                    queue.append((tf, tn))
        for k, v in _keywords(n).items():
            if k not in merged:
                merged[k] = v
            elif k == "enum":
                merged[k] = sorted(set(merged[k]) & set(v))  # a value must satisfy both
            elif k == "required":
                merged[k] = sorted(set(merged[k]) | set(v))
            elif merged[k] != v:
                merged.setdefault("$conflict", []).append(f"{k}={_canon(v)}")  # two different values of one keyword at one path: kept, so a change to either is seen
                merged["$conflict"].sort()
        # children
        nxt_stack = stack | seen_here
        for name, sub in sorted((n.get("properties") or {}).items()):
            _walk(schemas, f, sub, f"{path}.{name}", out, nxt_stack)
        if isinstance(n.get("additionalProperties"), dict):
            _walk(schemas, f, n["additionalProperties"], f"{path}.*", out, nxt_stack)
        for name, sub in sorted((n.get("patternProperties") or {}).items()):
            _walk(schemas, f, sub, f"{path}.~{name}", out, nxt_stack)
        if isinstance(n.get("items"), dict):
            _walk(schemas, f, n["items"], f"{path}[]", out, nxt_stack)
        for i, sub in enumerate(n.get("prefixItems") or []):
            _walk(schemas, f, sub, f"{path}[{i}]", out, nxt_stack)
        for u in UNION_KEYWORDS:
            for i, sub in enumerate(n.get(u) or []):
                _walk(schemas, f, sub, f"{path}.{u}[{i}]", out, nxt_stack)
        for k in ("if", "then", "else", "not", "contains"):
            if isinstance(n.get(k), dict):
                _walk(schemas, f, n[k], f"{path}.{k}", out, nxt_stack)
    out[path] = merged


def surface(schemas, name):
    out = {}
    _walk(schemas, name, schemas[name], "$", out, frozenset())
    return dict(sorted(out.items()))


# ---------------------------------------------------------------- comparing


def _diff_node(name, path, g, c, ps):
    where = f"{name} {path}"
    for k, gv in g.items():
        if k not in c:
            ps.append(Problem("BREAKING", where, f"`{k}` was removed (it was {_show(gv)})"))
        elif k == "enum":
            lost = sorted(set(gv) - set(c[k]))
            gained = sorted(set(c[k]) - set(gv))
            if lost:
                ps.append(Problem("BREAKING", where, f"enumeration value(s) removed: {', '.join(lost)}"))
            if gained:
                ps.append(Problem("ADDITIVE", where, f"enumeration value(s) added: {', '.join(gained)}"))
        elif c[k] != gv:
            ps.append(Problem("BREAKING", where, f"`{k}` changed from {_show(gv)} to {_show(c[k])}"))
    for k in c:
        if k not in g:
            ps.append(Problem("BREAKING", where, f"`{k}` was added (a new constraint: {_show(c[k])})"))


def _show(v):
    text = json.dumps(v, ensure_ascii=False)
    return text if len(text) <= 80 else text[:77] + "..."


def compare_contract(name, pinned, current):
    ps = []
    for path, g in pinned.items():
        if path not in current:
            ps.append(Problem("BREAKING", f"{name} {path}", "the member, item or branch was removed or renamed"))
            continue
        _diff_node(name, path, g, current[path], ps)
    for path in current:
        if path not in pinned:
            ps.append(Problem("ADDITIVE", f"{name} {path}", "added"))
    return ps


def problems(golden, schemas, code_routes):
    """Every difference between the pin and the committed schemas and routes."""
    ps = []
    for name, pinned in golden["contracts"].items():
        if name not in schemas:
            ps.append(Problem("BREAKING", name, "the contract file is gone (a /v1 contract is never removed without a new major and the deprecation rule)"))
            continue
        ps.extend(compare_contract(name, pinned, surface(schemas, name)))
    pinned_routes = set(golden["routes"])
    for r in sorted(pinned_routes - set(code_routes)):
        ps.append(Problem("BREAKING", r, "the route is no longer served (removed or renamed)"))
    for r in sorted(set(code_routes) - pinned_routes):
        ps.append(Problem("ADDITIVE", r, "a new route; record it with --write"))
    for r, c in sorted(golden["routes"].items()):
        for member in ("request", "response"):
            v = c.get(member, [])
            for n in ([v] if isinstance(v, str) else v):
                if n not in golden["contracts"]:
                    ps.append(Problem("BREAKING", r, f"names {n}, which is not a pinned contract"))
    return ps


def failing(ps):
    return [p for p in ps if p.kind == "BREAKING"]


# ---------------------------------------------------------------- the pin


def build_golden(schemas, names, routes):
    return {"id": GOLDEN_ID, "rule": RULE, "routes": {r: dict(sorted(c.items())) for r, c in sorted(routes.items())},
            "contracts": {n: surface(schemas, n) for n in sorted(names)}}


def rewrite(golden, schemas, code_routes):
    """The pin with the additive differences recorded. Refuses when any difference is breaking."""
    ps = problems(golden, schemas, code_routes)
    bad = failing(ps)
    if bad:
        raise Refused("; ".join(str(p) for p in bad[:5]) + (f" ... and {len(bad) - 5} more" if len(bad) > 5 else ""))
    routes = dict(golden["routes"])
    for r in code_routes:
        routes.setdefault(r, {})
    return build_golden(schemas, list(golden["contracts"]), routes)


def _line(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False)


def dumps(golden):
    """Canonical text: one line for each path, so the file is small and a diff shows one path at a time. It is plain JSON."""
    head = {k: v for k, v in golden.items() if k not in ("contracts", "routes")}
    lines = ["{", f' "id": {_line(head["id"])},', f' "rule": {_line(head["rule"])},', ' "routes": {']
    routes = sorted(golden["routes"].items())
    lines += [f"  {_line(r)}: {_line(c)}" + ("," if i < len(routes) - 1 else "") for i, (r, c) in enumerate(routes)]
    lines += [" },", ' "contracts": {']
    names = sorted(golden["contracts"])
    for ni, n in enumerate(names):
        lines.append(f"  {_line(n)}: {{")
        paths = sorted(golden["contracts"][n].items())
        lines += [f"   {_line(p)}: {_line(v)}" + ("," if i < len(paths) - 1 else "") for i, (p, v) in enumerate(paths)]
        lines.append("  }" + ("," if ni < len(names) - 1 else ""))
    lines += [" }", "}"]
    return "\n".join(lines) + "\n"


# ---------------------------------------------------------------- the committed tree


def load_schemas():
    out = {}
    for p in sorted(SCHEMAS_DIR.glob("*.json")):
        out[p.name] = json.loads(p.read_text())
    return out


def load_golden():
    return json.loads(GOLDEN.read_text())


def routes_in_code():
    """Every public route the code registers: `Pattern: "METHOD /v1/..."` of an edge route and the `Route = "..."` of a route's own package. Tests and the control plane are not read."""
    found = set()
    for base in ROUTE_SOURCES:
        for p in sorted(base.rglob("*.go")):
            rel = p.relative_to(base).as_posix()
            if rel.endswith("_test.go") or rel.startswith(ROUTE_EXCLUDED):
                continue
            found.update(ROUTE.findall(p.read_text()))
    return found


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--write", action="store_true", help="record the additive differences")
    ap.add_argument("--add", nargs="+", metavar="FILE", help="add contracts (file names under contracts/schemas) to the pin")
    a = ap.parse_args(argv)
    schemas, code = load_schemas(), routes_in_code()
    if a.add:
        for n in a.add:
            if n not in schemas:
                print(f"v1_compat: no such contract {n}", file=sys.stderr)
                return 2
        golden = load_golden() if GOLDEN.exists() else {"id": GOLDEN_ID, "rule": RULE, "routes": {r: {} for r in sorted(code)}, "contracts": {}}
        golden = build_golden(schemas, sorted(set(golden["contracts"]) | set(a.add)), golden["routes"])
        GOLDEN.write_text(dumps(golden))
        print(f"v1_compat: pinned {len(golden['contracts'])} contracts")
        return 0
    golden = load_golden()
    ps = problems(golden, schemas, code)
    for p in ps:
        print(p)
    if a.write:
        try:
            GOLDEN.write_text(dumps(rewrite(golden, schemas, code)))
        except Refused as e:
            print(f"v1_compat: refused to record a breaking change: {e}", file=sys.stderr)
            return 1
        print(f"v1_compat: recorded {len(ps)} additive difference(s)")
        return 0
    if failing(ps):
        print(f"v1_compat: {len(failing(ps))} BREAKING difference(s): a new major is a new file beside the old one (AGENT-15; docs/api/v1-compatibility.md)", file=sys.stderr)
        return 1
    if ps:
        print(f"v1_compat: {len(ps)} additive difference(s) not yet recorded: run tools/contracts/v1_compat.py --write", file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
