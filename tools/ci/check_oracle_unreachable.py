"""The oracle and the held-out set are unreachable by symlink or by mount (INV-22, REQ-AGT-004; A2381). Standard library and PyYAML (already in the CI image), no network.

    python3 -I tools/ci/check_oracle_unreachable.py [TREE]

Two static rules. (1) Symlinks: no link in the tree resolves, through any chain of links, into a protected root or out of the tree, and no link sits inside a protected root. The tree is the file system (so an
untracked link counts), default the repository. (2) Mounts: no compose file bind-mounts a protected root, and the WHOLE bench output directory (it holds the generated suite and its oracle
documents) is mounted only by the oracle-side services named in WHOLE_OUT_ALLOWED; a subdirectory of it is not the whole output. The check opens no oracle or held-out file: it reads
link targets and compose files only. A bind of an ANCESTOR of a protected root (`.`, `./benchmark`) reports nothing in this version: noema#2148 flags it unless a tmpfs covers the hidden path (R40). A running container's real mounts are not inspected here (no container runtime in CI at this step); this is the static half."""
import os
import re
import sys
from dataclasses import dataclass
from pathlib import Path
from typing import Any

import yaml

PROTECTED = ("benchmark-heldout", "benchmark/hidden")
# The oracle side: the runner reads the whole output (the oracle documents are its own); gw1-qualification-post is the runner image run once to post the kit's records (it mounts the output and the repository read-only, and no core or model network).
WHOLE_OUT_ALLOWED: set[tuple[str, str]] = {("deploy/compose/bench-stack.yml", "bench-runner")}  # R40 (2 Jan 2027): gw1-qualification-post mounts its own directory, no longer the whole output
_VAR = re.compile(r"\$\{([A-Za-z_][A-Za-z0-9_]*)[^}]*\}")


@dataclass(frozen=True)
class Violation:
    path: str
    why: str


def _inside(path: str, root: str) -> bool:
    return path == root or path.startswith(root + "/")


def _norm(p: str) -> str:
    return os.path.normpath(p).lstrip("/") if p.startswith("/") else os.path.normpath(p)


def _real_inside(path: str, root: str) -> bool:
    return path == root or path.startswith(root.rstrip(os.sep) + os.sep)


def symlink_violations(tree: Path) -> list[Violation]:
    """Every link is resolved through every other link (`os.path.realpath`), and the result is compared with the realpath of each protected root, so a chain (`alias -> benchmark`, then `probe -> alias/hidden/x`)
    is found where the lexical target of `probe` alone looks harmless (SR on noema#2135)."""
    tree = tree.resolve()
    real_tree = os.path.realpath(tree)
    protected = {r: os.path.realpath(tree / r) for r in PROTECTED}
    out: list[Violation] = []
    for base, dirs, files in os.walk(tree):
        dirs[:] = [d for d in dirs if d != ".git"]
        for name in dirs + files:
            full = Path(base) / name
            if not full.is_symlink():
                continue
            rel = str(full.relative_to(tree))
            real = os.path.realpath(full)
            if not _real_inside(real, real_tree):
                out.append(Violation(rel, "a link that leaves the tree"))
                continue
            hit = next((r for r, p in protected.items() if _real_inside(real, p)), None)
            if hit is not None:
                out.append(Violation(rel, f"a link into {os.path.relpath(real, real_tree)}"))
            elif any(_real_inside(os.path.realpath(full.parent), p) for p in protected.values()) or any(_inside(rel, r) for r in PROTECTED):
                out.append(Violation(rel, "a link inside a protected root"))
    return sorted(out, key=lambda v: v.path)


def _source(v: Any) -> str | None:
    if isinstance(v, dict):
        return str(v["source"]) if v.get("type", "bind") == "bind" and "source" in v else None
    if not isinstance(v, str):
        return None
    flat = _VAR.sub(lambda m: "$" + m.group(1), v)
    return flat.split(":")[0]


def _tmpfs_targets(svc: dict[str, Any]) -> set[str]:
    out: set[str] = set()
    for t in svc.get("tmpfs", []) or []:
        out.add(os.path.normpath(str(t).split(":")[0]))
    for v in svc.get("volumes", []) or []:
        if isinstance(v, dict) and v.get("type") == "tmpfs" and "target" in v:
            out.add(os.path.normpath(str(v["target"])))
    return out


def _target(v: Any) -> str | None:
    if isinstance(v, dict):
        return str(v["target"]) if "target" in v else None
    parts = str(v).split(":")
    return parts[1] if len(parts) > 1 else None


def mount_violations(file: str, doc: dict[str, Any], *, whole_out_allowed: set[tuple[str, str]] | None = None, tree: Path | None = None) -> list[Violation]:
    """With `tree` (the repository root) the relative sources are resolved against the compose file's directory (R40): a bind of the repository root or of a directory above it is a violation for any
    service, and a bind of a parent of a protected root (for example `benchmark`) must be covered by a tmpfs at the protected root's place under the target, so the container sees an empty directory there."""
    allowed = WHOLE_OUT_ALLOWED if whole_out_allowed is None else whole_out_allowed
    out: list[Violation] = []
    for name, svc in sorted((doc.get("services") or {}).items()):
        svc = svc or {}
        empty = _tmpfs_targets(svc)
        for v in svc.get("volumes", []) or []:
            src = _source(v)
            if not src:
                continue
            flat = _VAR.sub(lambda m: "$" + m.group(1), src)
            norm = os.path.normpath(flat).replace("$", "")
            if any(r in norm for r in PROTECTED):
                out.append(Violation(f"{file}:{name}", f"mounts {src}"))
                continue
            if norm.rstrip("/").endswith("NOEMA_BENCH_OUT") and (file, name) not in allowed:
                out.append(Violation(f"{file}:{name}", "mounts the whole bench output; only the oracle side may"))
                continue
            if tree is None:
                continue
            if flat.startswith(("$", "/")) and not flat.startswith("$PWD"):
                continue
            root = tree.resolve()
            here = (root / os.path.dirname(file)).resolve()
            full = Path(os.path.normpath(root if flat.startswith("$PWD") else here / flat))
            if full == root or full in root.parents:
                out.append(Violation(f"{file}:{name}", f"mounts the repository root or a directory above it ({src})"))
                continue
            target = _target(v)
            for r in PROTECTED:
                prot = root / r
                if full in prot.parents and full != prot:
                    inner = os.path.normpath(os.path.join(target or "/", os.path.relpath(prot, full)))
                    if inner not in empty:
                        out.append(Violation(f"{file}:{name}", f"mounts {src}, a parent of {r}, with no tmpfs at {inner}"))
    return out


_ROOT_MOUNT = re.compile(r"""-v\s+["']?(\$PWD|\$\{PWD\}|\.)(/)?:""")


def workflow_violations(file: str, text: str) -> list[Violation]:
    """A `docker run` that mounts the repository root (`$PWD:`) must also put an empty tmpfs over /repo/benchmark/hidden (R40). Continued lines are one command."""
    out: list[Violation] = []
    for command in re.sub(r"\\\n\s*", " ", text).splitlines():
        if "docker run" in command and _ROOT_MOUNT.search(command) and "--tmpfs /repo/benchmark/hidden" not in command:
            out.append(Violation(file, "a docker run mounts the repository root with no tmpfs over /repo/benchmark/hidden"))
    return out


def main(argv: list[str]) -> int:
    tree = Path(argv[1]) if len(argv) > 1 else Path(__file__).resolve().parents[2]
    found = symlink_violations(tree)
    for f in sorted((tree / "deploy" / "compose").rglob("*.yml")):
        doc = yaml.safe_load(f.read_text(encoding="utf-8"))
        if isinstance(doc, dict):
            found += mount_violations(str(f.relative_to(tree)), doc, tree=tree)
    for w in sorted((tree / ".github" / "workflows").glob("*.yml")):
        found += workflow_violations(str(w.relative_to(tree)), w.read_text(encoding="utf-8"))
    for v in found:
        print(f"oracle-unreachable FAIL: {v.path}: {v.why}", file=sys.stderr)
    if found:
        return 1
    print("oracle-unreachable OK: no link reaches a protected root and no mount names one")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
