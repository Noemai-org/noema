#!/usr/bin/env python3
"""core-frozen-diff (TST-07; REQ-TST-011; INV-14; A850, A860). A protected path: a Founder approves a change to this file.

The core is frozen when a pack is added: a pack-only change shows zero diff under `services/`, and the conformance run of a pack (the `tel` run, B's, in CI only) leaves the core byte-identical.
This tool is the CI side of that. It hashes the frozen roots (the core and the contracts) into a snapshot, and verifies a later tree against it, naming every file that was added, changed or removed:

  core_frozen_diff.py snapshot [--root DIR] --out FILE      write the snapshot (the digest, and the hash of every file)
  core_frozen_diff.py verify   [--root DIR] --before FILE   exit 0 when the frozen roots are byte-identical to the snapshot, 1 and the files that differ when not, 2 when the snapshot cannot be read
  core_frozen_diff.py pack-only --base REF [--head REF]     exit 0 and say so when every file the change touches is under `packs/`, `status/` or `docs/` (such a change must show zero diff under `services/`)

A missing or unreadable snapshot is a failure (exit 2), never a pass. Caches and compiled files are not the core. Standard library only.
"""
import argparse
import hashlib
import json
import posixpath
import subprocess
import sys
from pathlib import Path

FROZEN_ROOTS = ["services", "contracts"]
SKIP_DIRS = {"__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".git", "node_modules"}
SKIP_SUFFIXES = {".pyc", ".pyo"}
PACK_ONLY_PREFIXES = ("packs/", "status/", "docs/")


def snapshot(root: Path, roots=None) -> dict:
    roots = list(FROZEN_ROOTS if roots is None else roots)
    files = {}
    for r in roots:
        base = root / r
        if not base.is_dir():
            continue
        for p in sorted(base.rglob("*")):
            rel = p.relative_to(root).as_posix()
            if not p.is_file() or p.is_symlink() or SKIP_DIRS & set(p.relative_to(root).parts) or p.suffix in SKIP_SUFFIXES:
                continue
            files[rel] = hashlib.sha256(p.read_bytes()).hexdigest()
    h = hashlib.sha256()
    for rel in sorted(files):
        h.update(rel.encode("utf-8") + b"\0" + files[rel].encode("ascii") + b"\n")
    return {"roots": roots, "digest": "sha256:" + h.hexdigest(), "files": dict(sorted(files.items()))}


def differences(before: dict, after: dict) -> list:
    out = []
    for rel in sorted(set(before["files"]) | set(after["files"])):
        if rel not in before["files"]:
            out.append(f"{rel} (added)")
        elif rel not in after["files"]:
            out.append(f"{rel} (removed)")
        elif before["files"][rel] != after["files"][rel]:
            out.append(f"{rel} (changed)")
    return out


PACK_ROOT = "packs/"
PACK_SCHEMAS = "packs/schemas/"  # a contract, not pack data (A1148)
PACK_TESTS = "packs/tests/"  # a contract test, not pack data (A1177)
CONNECTOR_BASE = "services/core/adapters/"
PROTECTED_PREFIXES = ("services/core/", "services/model/", "contracts/schemas/", PACK_SCHEMAS)
CORE_MODULE = "github.com/Noemai-org/noema/services/core"
EXEMPTIONS_FILE = "tools/ci/core_frozen_exemptions.json"


def _is_connector_file(path: str) -> bool:
    """A file inside `services/core/adapters/<target>/` (a directory); one directly in `adapters/` is the core's port layer."""
    return path.startswith(CONNECTOR_BASE) and "/" in path[len(CONNECTOR_BASE):]


def _harness_name(path: str):
    """The `<name>_e2e` directory under adapters that holds the path, or None."""
    if not _is_connector_file(path):
        return None
    name = path[len(CONNECTOR_BASE):].split("/")[0]
    return name if name.endswith("_e2e") else None


def scope_violations(changed, harnesses=frozenset()) -> list:
    """A1053: when a change adds or changes a pack or a connector, the files it touches in the core, the model service or the contract schemas (the connector's own directory is not among them).
    A1148: a pack schema is one of the contract schemas, not a pack; a directory named in `harnesses` is a test harness, not a connector. A1177: a pack test is not a pack."""
    paths = [posixpath.normpath(c) for c in changed]

    def connector(p: str) -> bool:
        return _is_connector_file(p) and _harness_name(p) not in harnesses

    if not any((p.startswith(PACK_ROOT) and not p.startswith((PACK_SCHEMAS, PACK_TESTS))) or connector(p) for p in paths):
        return []
    return sorted(p for p in paths if p.startswith(PROTECTED_PREFIXES) and not connector(p))


def _git(root: Path, *args: str) -> subprocess.CompletedProcess:
    return subprocess.run(["git", "-C", str(root), *args], capture_output=True, text=True, encoding="utf-8", errors="surrogateescape")


def is_test_harness(root: Path, name: str, head: str, base: str) -> bool:
    """A1169: an `_e2e` directory is a test harness only if every file in it is a `_test.go` file and nothing outside tests imports it. Read at the head, or at the base when the change
    removes the directory. Anything that cannot be read leaves it a connector."""
    directory = CONNECTOR_BASE + name + "/"
    for ref in (head, base):
        listed = _git(root, "ls-tree", "-r", "-z", "--name-only", ref, "--", directory)
        if listed.returncode != 0:
            return False
        files = [f for f in listed.stdout.split("\0") if f]
        if files:
            break
    if not files or not all(f.endswith("_test.go") for f in files):
        return False
    imported = f'"{CORE_MODULE}/adapters/{name}["/]'
    found = _git(root, "grep", "-l", "-E", imported, head, "--", "*.go", ":(exclude)*_test.go")
    return found.returncode == 1  # 1: no match. 0: imported; anything else: the search failed


def load_exemptions(root: Path, base: str) -> dict:
    """The exemptions of the BASE branch, never of the change's own head (A1169). No file there means none; a file that cannot be understood raises ValueError."""
    listed = _git(root, "ls-tree", "--name-only", base, "--", EXEMPTIONS_FILE)
    if listed.returncode != 0:
        raise ValueError("the base cannot be read")
    if not listed.stdout.strip():
        return {}
    shown = _git(root, "show", f"{base}:{EXEMPTIONS_FILE}")
    if shown.returncode != 0:
        raise ValueError("the file cannot be read")
    entries = json.loads(shown.stdout)
    if not isinstance(entries, dict):
        raise ValueError("not an object keyed by pull request number")
    for number, entry in entries.items():
        if not number.isdigit() or not isinstance(entry, dict) or not all(isinstance(entry.get(k), str) and entry[k].strip() for k in ("ruling", "reason")):
            raise ValueError(f"entry {number!r} needs a pull request number, a ruling and a reason")
    return entries


def pack_only(changed) -> bool:
    paths = [posixpath.normpath(c) for c in changed]
    return bool(paths) and all(p.startswith(PACK_ONLY_PREFIXES) for p in paths)


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    sub = ap.add_subparsers(dest="cmd", required=True)
    for name in ("snapshot", "verify", "pack-only", "scope"):
        s = sub.add_parser(name)
        s.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[2])
        if name == "snapshot":
            s.add_argument("--out", type=Path, required=True)
        if name == "verify":
            s.add_argument("--before", type=Path, required=True)
        if name in ("pack-only", "scope"):
            since = s.add_mutually_exclusive_group(required=True)
            since.add_argument("--base", help="the commit to compare with")
            since.add_argument("--base-branch", help="the live base branch: compare with its merge-base with the head (A1177)")
            s.add_argument("--head", default="HEAD")
        if name == "scope":
            s.add_argument("--pr", default="", help="the pull request's number, to look up an exemption on the base")
    args = ap.parse_args(argv)
    if args.cmd == "snapshot":
        snap = snapshot(args.root)
        args.out.write_text(json.dumps(snap, indent=1, sort_keys=True) + "\n", encoding="utf-8")
        print(f"core-frozen-diff: snapshot {snap['digest']} over {', '.join(snap['roots'])} ({len(snap['files'])} files)")
        return 0
    if args.cmd == "verify":
        try:
            before = json.loads(args.before.read_text(encoding="utf-8"))
            assert isinstance(before.get("files"), dict) and before.get("roots") == FROZEN_ROOTS
        except (OSError, ValueError, AssertionError):
            print("core-frozen-diff FAIL: the snapshot cannot be read (a missing snapshot is not a pass)")
            return 2
        after = snapshot(args.root, before["roots"])
        diff = differences(before, after)
        if diff:
            print(f"core-frozen-diff FAIL: the core is not byte-identical ({before['digest']} became {after['digest']}); {len(diff)} files differ:")
            for d in diff:
                print("  " + d)
            return 1
        print(f"core-frozen-diff: the core is byte-identical ({after['digest']}, {len(after['files'])} files)")
        return 0
    if args.base_branch is not None:
        found = _git(args.root, "merge-base", args.base_branch, args.head)
        if found.returncode != 0:
            print("core-frozen-diff FAIL: no merge-base with the base branch can be found")
            return 2
        args.base = found.stdout.strip()
    out = subprocess.run(["git", "-C", str(args.root), "diff", "--name-only", "--no-renames", args.base, args.head], capture_output=True, text=True)
    if out.returncode != 0:
        print("core-frozen-diff FAIL: the changed files cannot be listed")
        return 2
    changed = out.stdout.split()
    if args.cmd == "scope":
        names = {n for n in map(_harness_name, map(posixpath.normpath, changed)) if n}
        harnesses = frozenset(n for n in names if is_test_harness(args.root, n, args.head, args.base))
        for n in sorted(names - harnesses):
            print(f"core-frozen-diff: {CONNECTOR_BASE}{n}/ is not a test harness (a file that is not a _test.go file, or an import from outside tests): it counts as a connector (A1169)")
        bad = scope_violations(changed, harnesses)
        try:
            exemption = load_exemptions(args.root, args.base).get(args.pr)
        except ValueError as error:
            print(f"core-frozen-diff FAIL: {EXEMPTIONS_FILE} on the base: {error}")
            return 2
        if bad and exemption:
            print(f"core-frozen-diff: exemption applied to #{args.pr} ({exemption['ruling']}): {exemption['reason']}. It skips the scope rule only, for these {len(bad)} files:")
            for b in bad:
                print("  " + b)
            return 0
        if bad:
            print(f"core-frozen-diff FAIL: a change to a pack or a connector may not touch the core, the model service or the contract schemas (A1053); {len(bad)} files:")
            for b in bad:
                print("  " + b)
            return 1
        print(f"core-frozen-diff: scope ok ({len(changed)} files; no pack or connector change touches the core, the model service or the contract schemas)")
        return 0
    print("core-frozen-diff: " + ("a pack-only change: zero diff under services/ and contracts/" if pack_only(changed) else f"not a pack-only change ({len(changed)} files)"))
    return 0


if __name__ == "__main__":
    sys.exit(main())
