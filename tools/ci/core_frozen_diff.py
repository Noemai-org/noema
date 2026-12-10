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
CONNECTOR_BASE = "services/core/adapters/"
PROTECTED_PREFIXES = ("services/core/", "services/model/", "contracts/schemas/")


def _is_connector_file(path: str) -> bool:
    """A file inside `services/core/adapters/<target>/` (a directory); one directly in `adapters/` is the core's port layer."""
    return path.startswith(CONNECTOR_BASE) and "/" in path[len(CONNECTOR_BASE):]


def scope_violations(changed) -> list:
    """A1053: when a change adds or changes a pack or a connector, the files it touches in the core, the model service or the contract schemas (the connector's own directory is not among them)."""
    paths = [posixpath.normpath(c) for c in changed]
    if not any(p.startswith(PACK_ROOT) or _is_connector_file(p) for p in paths):
        return []
    return sorted(p for p in paths if p.startswith(PROTECTED_PREFIXES) and not _is_connector_file(p))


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
            s.add_argument("--base", required=True)
            s.add_argument("--head", default="HEAD")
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
    out = subprocess.run(["git", "-C", str(args.root), "diff", "--name-only", "--no-renames", args.base, args.head], capture_output=True, text=True)
    if out.returncode != 0:
        print("core-frozen-diff FAIL: the changed files cannot be listed")
        return 2
    changed = out.stdout.split()
    if args.cmd == "scope":
        bad = scope_violations(changed)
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
