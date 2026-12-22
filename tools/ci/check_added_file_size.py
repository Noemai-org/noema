#!/usr/bin/env python3
"""No change adds a file over 1 MB (A1106; AGENTS.md section 15, the lesson of 2026-11-20; noema#721, noema#823, noema#1292). A stray `go build` leaves a binary that a `git add -A` commits.

Compares the head with the point where it left the base. Every added file is checked, and a rename or a copy counts as added. A file already on the base may be edited. A file added and removed again inside
the change passes here but stays in the branch's history: A1106 squash-merges such a pull request.

Usage: check_added_file_size.py <base-sha> <head-sha> [repo_root]. A base or head that cannot be read fails."""
import subprocess
import sys
from pathlib import Path

LIMIT_BYTES = 1_000_000


def git(repo: Path, *args: str) -> bytes:
    return subprocess.run(["git", "-C", str(repo), *args], check=True, capture_output=True).stdout


def violations(repo: Path, base: str, head: str) -> list[str]:
    out = git(repo, "diff", "--raw", "-z", "--no-renames", "--no-abbrev", "--diff-filter=A", f"{base}...{head}", "--")
    fields = [f for f in out.decode("utf-8", "surrogateescape").split("\0") if f]
    found = []
    # each entry is two fields: ":<old mode> <new mode> <old blob> <new blob> A", then the path
    for meta, path in zip(fields[::2], fields[1::2]):
        _, mode, _, blob, _ = meta.split(" ")
        if mode == "160000":  # a submodule pointer holds no file
            continue
        size = int(git(repo, "cat-file", "-s", blob))
        if size > LIMIT_BYTES:
            found.append(f"{path}: added at {size} bytes, over the limit of {LIMIT_BYTES} (A1106). Remove it from the change; build with `go build -o /dev/null` or `go vet`.")
    return found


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
        print(f"added-file-size OK: {argv[1]}...{argv[2]} adds no file over {LIMIT_BYTES} bytes")
    return 1 if problems else 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
