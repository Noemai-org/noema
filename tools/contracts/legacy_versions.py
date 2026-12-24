"""Legacy schema versions (NEU-06; ruling A1384, A1398; AGENT-15; INV-14; A1383).

contracts/legacy-versions.json marks every superseded version of a schema as legacy: "no new schema, record or code may depend on it". It is a marker, not a retirement: a
legacy version stays published and several are still bound by code (contracts/LEGACY.md). The marker changes no schema file.

problems() returns the defects of one registry against the schema files, the references between them and the migration note. The checks:
  - every version below the latest of its name is in `legacy`, or in `not_legacy` with a reason (so a new version forces the old one to be marked or excused);
  - a marker names an existing file, a later version of the same name as `superseded_by`, and a reason; the latest version is never legacy;
  - a schema that is not itself legacy references a legacy version only where `allowed_references` records it today, and the record only shrinks;
  - contracts/LEGACY.md names every legacy file.
Only schema-level `$ref`s are counted; the generated Go, Python and TypeScript bindings are not ratcheted here.
"""
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
SCHEMA_DIRS = ("contracts/schemas", "packs/schemas")
REGISTRY = ROOT / "contracts" / "legacy-versions.json"
NOTE = ROOT / "contracts" / "LEGACY.md"
VERSIONED = re.compile(r"^(?P<name>.+)\.v(?P<major>\d+)\.json$")


def _split(path):
    directory, _, base = path.rpartition("/")
    m = VERSIONED.match(base)
    return (directory, m.group("name"), int(m.group("major"))) if m else None


def _base(path):
    return path.rpartition("/")[2]


def references(doc):
    """The schema file names a document points at with `$ref` (the part before `#`)."""
    found = set()
    stack = [doc]
    while stack:
        node = stack.pop()
        if isinstance(node, dict):
            for key, value in node.items():
                if key == "$ref" and isinstance(value, str) and value.split("#")[0]:
                    found.add(_base(value.split("#")[0]))
                else:
                    stack.append(value)
        elif isinstance(node, list):
            stack.extend(node)
    return found


def problems(files, registry, refs, note):
    out = []
    legacy, excused, allowed = registry.get("legacy", {}), registry.get("not_legacy", {}), registry.get("allowed_references", {})
    parts = {f: _split(f) for f in files}
    latest = {}
    for f, p in parts.items():
        if p and p[2] > latest.get(p[:2], 0):
            latest[p[:2]] = p[2]
    for f in sorted(legacy):
        entry, p = legacy[f], parts.get(f)
        if not p:
            out.append(f"{f}: no such schema file")
            continue
        if p[2] == latest[p[:2]]:
            out.append(f"{f}: the latest version of its name cannot be legacy")
        succ = entry.get("superseded_by", "")
        sp = parts.get(succ)
        if not sp or sp[:2] != p[:2] or sp[2] <= p[2]:
            out.append(f"{f}: superseded_by {succ!r} is not a later version of the same name")
        if not str(entry.get("reason", "")).strip():
            out.append(f"{f}: a reason is required")
        if f in excused:
            out.append(f"{f}: both legacy and not_legacy")
    for f in sorted(excused):
        p = parts.get(f)
        if not p:
            out.append(f"{f}: no such schema file")
        elif p[2] == latest[p[:2]]:
            out.append(f"{f}: not_legacy names a version that is not superseded")
        if not str(excused[f]).strip():
            out.append(f"{f}: not_legacy needs a reason")
    for f in sorted(parts):
        p = parts[f]
        if p and p[2] < latest[p[:2]] and f not in legacy and f not in excused:
            out.append(f"{f}: superseded by a later version, neither marked legacy nor excused in not_legacy")
    legacy_bases = {_base(f) for f in legacy}
    for referrer in sorted(refs):
        if referrer in legacy:
            continue
        for target in sorted(refs[referrer] & legacy_bases):
            if target not in {_base(a) for a in allowed.get(referrer, [])}:
                out.append(f"{referrer}: new reference to legacy {target} (A1383: no new schema may depend on a legacy version)")
    for referrer in sorted(allowed):
        for target in sorted(allowed[referrer]):
            if _base(target) not in legacy_bases:
                out.append(f"{referrer}: allowed_references lists {_base(target)}, which is not a legacy version")
            elif _base(target) not in refs.get(referrer, set()) or referrer in legacy:
                out.append(f"{referrer}: allowed_references lists {_base(target)} but the schema no longer references it; remove the entry (the list only shrinks)")
    for f in sorted(legacy):
        if _base(f) not in note:
            out.append(f"contracts/LEGACY.md does not name {_base(f)}")
    return out


def load():
    """(files, registry, refs, note) of the committed tree."""
    files, refs = [], {}
    for directory in SCHEMA_DIRS:
        for path in sorted((ROOT / directory).glob("*.json")):
            if VERSIONED.match(path.name):
                rel = f"{directory}/{path.name}"
                files.append(rel)
                refs[rel] = references(json.loads(path.read_text(encoding="utf-8")))
    return files, json.loads(REGISTRY.read_text(encoding="utf-8")), refs, NOTE.read_text(encoding="utf-8")
