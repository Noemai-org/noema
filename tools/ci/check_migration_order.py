#!/usr/bin/env python3
"""A new migration sorts after every migration on its base (A2237; PLT-02; REQ-DATA-001, REQ-TST-005; INV-11).

`Migrate` applies the files of services/core/migrations in the order of their names and accepts a gap. A file that is merged with a number below one that is already merged is applied
after it on a database that ran the higher one first, and before it on a fresh database: the two databases end in a different order. So every migration file that a change adds must have a
number above the highest on its base. The base is the live tip of the branch the change merges into; for a merge group it is the group's base commit, which holds the pull requests queued
ahead, so the check reads the real merge result.

A file counts as new when the head has it and the merge base (of the base and the head) does not. A changed or removed merged file is the checksum's business, not this check's. A new `.sql`
file in the directory that is not named NNNN_name.sql is refused, as `Migrate` refuses it. Two new files with one number are refused: their order would be an accident of their names.

Usage: check_migration_order.py <base-rev> <head-sha> [repo_root]. An unreadable base or head fails."""
import re
import subprocess
import sys
from pathlib import Path

DIRECTORY = "services/core/migrations"
NAME = re.compile(r"^(\d{4})_[a-z0-9_]+\.sql$")
NUMBERED = re.compile(r"^(\d{4})_")
# main holds two pairs of files with one number each (merged apart; the files are never edited, A2237). They are the only duplicates the check allows, and a pair is two files, never three.
KNOWN_PAIRS = frozenset({230, 232})


def duplicates(repo: Path, head: str, named: set[int]) -> list[str]:
    """Every number that two or more migration files of the head hold, except a known pair of exactly two and a number the per-file rules already named."""
    names = git(repo, "ls-tree", "--name-only", "-z", f"{head}:{DIRECTORY}").split("\0") if _has_directory(repo, head) else []
    by_number: dict[int, list[str]] = {}
    for name in names:
        match = NAME.match(name)
        if match:
            by_number.setdefault(int(match[1]), []).append(name)
    return [f"{', '.join(sorted(files))}: number {number:04d} is held by {len(files)} files; only the known pairs {', '.join(f'{n:04d}' for n in sorted(KNOWN_PAIRS))} may repeat, and each only once (A2237)"
            for number, files in sorted(by_number.items()) if len(files) > 1 and number not in named and not (number in KNOWN_PAIRS and len(files) == 2)]


def git(repo: Path, *args: str) -> str:
    return subprocess.run(["git", "-C", str(repo), *args], check=True, capture_output=True).stdout.decode("utf-8", "surrogateescape")


def base_numbers(repo: Path, base: str) -> dict[int, str]:
    """The number of every migration file on the base, with its name; no directory means none."""
    names = git(repo, "ls-tree", "--name-only", "-z", f"{base}:{DIRECTORY}").split("\0") if _has_directory(repo, base) else []
    found = {}
    for name in names:
        match = NAME.match(name)
        if match:
            found[int(match[1])] = name
    return found


def _has_directory(repo: Path, rev: str) -> bool:
    return subprocess.run(["git", "-C", str(repo), "cat-file", "-e", f"{rev}:{DIRECTORY}"], capture_output=True).returncode == 0


def violations(repo: Path, base: str, head: str) -> list[str]:
    git(repo, "rev-parse", "--verify", "--quiet", f"{base}^{{commit}}")
    git(repo, "rev-parse", "--verify", "--quiet", f"{head}^{{commit}}")
    fork = git(repo, "merge-base", base, head).strip()
    on_base = base_numbers(repo, base)
    highest = max(on_base) if on_base else -1
    top = f"{highest:04d} ({on_base[highest]})" if on_base else "none"
    added = [path for path in git(repo, "diff", "--no-renames", "--diff-filter=A", "--name-only", "-z", fork, head, "--", DIRECTORY).split("\0") if path]
    found: list[str] = []
    seen: dict[int, str] = {}
    for path in sorted(added):
        name = path.rsplit("/", 1)[-1]
        if not name.endswith(".sql"):
            continue
        match = NAME.match(name)
        if not match:
            found.append(f"{name}: not named NNNN_name.sql (lower-case letters, digits and underscores), which Migrate refuses (A2237)")
            continue
        number = int(match[1])
        if number <= highest:
            found.append(f"{name}: number {number:04d} is not above {top}, the highest migration on the base; take {highest + 1:04d} or a later number (A2237)")
        elif number in seen:
            found.append(f"{name}: number {number:04d} is also taken by {seen[number]}, another new migration of this change; two files with one number have no fixed order (A2237)")
        seen.setdefault(number, name)
    found.extend(duplicates(repo, head, {int(NAME.match(p.rsplit('/', 1)[-1])[1]) for p in added if NAME.match(p.rsplit('/', 1)[-1])}))
    return found


def main(argv: list[str]) -> int:
    if len(argv) not in (3, 4) or not argv[1].strip("0 ") or not argv[2].strip():
        print("migration-order FAIL: needs a base and a head")
        return 1
    repo = Path(argv[3]) if len(argv) == 4 else Path(__file__).resolve().parents[2]
    try:
        problems = violations(repo, argv[1], argv[2])
    except subprocess.CalledProcessError as error:
        print("migration-order FAIL: git could not read the change: " + (error.stderr or b"").decode("utf-8", "replace").strip())
        return 1
    for item in problems:
        print("migration-order FAIL: " + item)
    if not problems:
        print(f"migration-order OK: {argv[1]}...{argv[2]} adds no migration at or below the highest on its base")
    return 1 if problems else 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
