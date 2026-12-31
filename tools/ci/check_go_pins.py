#!/usr/bin/env python3
"""SEC-07 (REQ-SEC-003, AGENT-14): every place the Go toolchain is pinned says the same thing.

Reads every `go.mod` (its `go` and `toolchain` lines) and every `Dockerfile` (its `FROM golang:<version>-<base>@sha256:<digest>` line) under the root, skipping `node_modules`, `vendor`, `canaries`, `testdata` and
`.git`. They must all name ONE `go` directive, ONE toolchain, ONE image tag and ONE digest, the image version must be the toolchain's, and an image with no digest is refused (never an unpinned
tag). A tree that pins nothing is refused. Exit 0 when they agree, 1 with one line per problem. Standard library only."""
import re
import sys
from pathlib import Path

SKIP = {"node_modules", "vendor", ".git", "canaries", "testdata"}
GO = re.compile(r"^go\s+(\S+)\s*$", re.MULTILINE)
TOOLCHAIN = re.compile(r"^toolchain\s+(\S+)\s*$", re.MULTILINE)
IMAGE = re.compile(r"^FROM\s+golang:(?P<version>[0-9.]+)-(?P<base>\S+?)(?:@(?P<digest>sha256:[0-9a-f]{64}))?(?:\s|$)", re.MULTILINE)


def _files(root: Path, name: str) -> list[Path]:
    return sorted(p for p in root.rglob(name) if not SKIP & set(p.relative_to(root).parts))


def problems(root: Path) -> list[str]:
    found: list[str] = []
    seen: dict[str, dict[str, list[str]]] = {"go": {}, "toolchain": {}, "image": {}}
    toolchains: set[str] = set()
    mods, images = _files(root, "go.mod"), _files(root, "Dockerfile")
    for path in mods:
        rel = str(path.relative_to(root))
        text = path.read_text(encoding="utf-8")
        go, tool = GO.search(text), TOOLCHAIN.search(text)
        if go is None:
            found.append(f"{rel}: no go directive")
        else:
            seen["go"].setdefault(go.group(1), []).append(rel)
        if tool is None:
            found.append(f"{rel}: no toolchain line")
        else:
            seen["toolchain"].setdefault(tool.group(1), []).append(rel)
            toolchains.add(tool.group(1).removeprefix("go"))
    for path in images:
        rel = str(path.relative_to(root))
        for m in IMAGE.finditer(path.read_text(encoding="utf-8")):
            if m.group("digest") is None:
                found.append(f"{rel}: golang:{m.group('version')}-{m.group('base')} has no sha256 digest")
                continue
            seen["image"].setdefault(f"{m.group('version')}-{m.group('base')}@{m.group('digest')}", []).append(rel)
            if toolchains and {m.group("version")} != toolchains:
                found.append(f"{rel}: image version {m.group('version')} is not the toolchain {sorted(toolchains)}")
    if not mods and not images:
        found.append("no go.mod or golang Dockerfile found: nothing is pinned, which is not a pass")
    for kind, values in seen.items():
        if len(values) > 1:
            found.append(f"{kind} pins differ: " + "; ".join(f"{value} in {', '.join(files[:3])}{' ...' if len(files) > 3 else ''}" for value, files in sorted(values.items())))
    return found


def main(argv: list[str]) -> int:
    root = Path(argv[1]) if len(argv) > 1 else Path(__file__).resolve().parents[2]
    found = problems(root)
    for line in found:
        print(f"go-pins FAIL: {line}")
    if not found:
        print("go-pins OK: every go.mod and golang Dockerfile pins one toolchain, one image tag and one digest")
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
