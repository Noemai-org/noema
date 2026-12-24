#!/usr/bin/env python3
"""No change adds a file over 1 MB (A1106; AGENTS.md section 15, the lesson of 2026-11-20; noema#721, noema#823, noema#1292). A stray `go build` leaves a binary that a `git add -A` commits.

Reads every commit of the change (those reachable from the head and not from the base), not only its end result (A1144): a file removed again by a later commit is still in the history that a merge
carries. A file counts when the change brings it in: it is not on the base where the change left it, and a commit adds it or writes it (a rename or a copy counts). A file already on the base may be edited.
A merge commit counts only what differs from every parent, so merging the base in brings none of its files into the change.

Usage: check_added_file_size.py <base-sha> <head-sha> [repo_root]. A base or head that cannot be read fails."""
import subprocess
import sys
from pathlib import Path

LIMIT_BYTES = 1_000_000


def git(repo: Path, *args: str) -> bytes:
    return subprocess.run(["git", "-C", str(repo), *args], check=True, capture_output=True).stdout


def entries(repo: Path, *revs: str) -> dict[tuple[str, str], str]:
    """(path, blob) -> status, for every file that `git diff-tree` of the revisions adds or writes."""
    out = git(repo, "diff-tree", "-r", "-z", "--no-renames", "--no-abbrev", "--no-commit-id", "--root", "--diff-filter=AMT", *revs, "--")
    fields = [f for f in out.decode("utf-8", "surrogateescape").split("\0") if f]
    found = {}
    # each entry is two fields: ":<old mode> <new mode> <old blob> <new blob> <status>", then the path
    for meta, path in zip(fields[::2], fields[1::2]):
        _, mode, _, blob, status = meta.split(" ")
        if mode != "160000":  # a submodule pointer holds no file
            found[(path, blob)] = status
    return found


def violations(repo: Path, base: str, head: str) -> list[str]:
    fork = git(repo, "merge-base", base, head).decode().strip()
    already = set(git(repo, "ls-tree", "-r", "-z", "--name-only", fork).decode("utf-8", "surrogateescape").split("\0"))
    sizes: dict[str, int] = {}
    found: dict[str, str] = {}
    for line in git(repo, "rev-list", "--reverse", "--topo-order", "--parents", f"{base}..{head}", "--").decode().split("\n"):
        if not line:
            continue
        commit, *parents = line.split(" ")
        if parents:
            per_parent = [entries(repo, parent, commit) for parent in parents]
            written = set(per_parent[0]).intersection(*per_parent[1:])
        else:
            written = set(entries(repo, commit))
        for path, blob in sorted(written):
            if path in already or path in found:
                continue
            if blob not in sizes:
                sizes[blob] = int(git(repo, "cat-file", "-s", blob))
            if sizes[blob] > LIMIT_BYTES:
                found[path] = f"{path}: {sizes[blob]} bytes in commit {commit[:12]}, over the limit of {LIMIT_BYTES} (A1106, A1144). Deleting it in a later commit is not enough: it stays in the history. Rebuild the branch without it."
    return list(found.values())


def main(argv: list[str]) -> int:
    if len(argv) not in (3, 4) or not argv[1].strip("0 ") or not argv[2].strip():
        print("added-file-size FAIL: needs a base commit and a head commit")
        return 1
    repo = Path(argv[3]) if len(argv) == 4 else Path(__file__).resolve().parents[2]
    try:
        problems = violations(repo, argv[1], argv[2])
    except subprocess.CalledProcessError as error:
        print("added-file-size FAIL: git could not read the change: " + error.stderr.decode("utf-8", "replace").strip())
        return 1
    for item in problems:
        print("added-file-size FAIL: " + item)
    if not problems:
        print(f"added-file-size OK: {argv[1]}...{argv[2]} brings in no file over {LIMIT_BYTES} bytes, in any commit")
    return 1 if problems else 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
