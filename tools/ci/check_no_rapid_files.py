#!/usr/bin/env python3
"""No committed `testdata/rapid` counterexample file (A798; AGENTS.md section 15, the lesson of 2026-11-15, noema#592 and noema#600).

`rapid` writes a `*.fail` file under `testdata/rapid/` when a property test fails, and a `git add -A` after a red run or a mutant run commits it. Such a file holds a mutant's or a stub's failure,
not a defect of the code. This check fails when any tracked file sits under a `testdata/rapid/` directory and is not in BASELINE, the three that were committed before this check and are kept (each
belongs to a real defect with its regression test). A real new counterexample is committed only by adding its path to BASELINE in the same pull request, with the regression test, which a reviewer reads
(`tools/ci` is a Tier 1 path). The list only grows by that reviewed step.

Usage: check_no_rapid_files.py [repo_root]   (reads `git ls-files`; an unreadable list fails)."""
import subprocess
import sys
from pathlib import Path

BASELINE = frozenset({
    "services/core/execution/controller/testdata/rapid/TestINV03NoDispatchWithoutAValidUnexpiredUnusedMatchingGrant/TestINV03NoDispatchWithoutAValidUnexpiredUnusedMatchingGrant-20261105140333-1593.fail",
    "services/core/execution/controller/testdata/rapid/TestINV07ATimeoutAFiveXXOrSilenceNeverMapsToSuccessOrFailure/TestINV07ATimeoutAFiveXXOrSilenceNeverMapsToSuccessOrFailure-20261107121215-1917.fail",
    "services/core/understanding/testdata/rapid/TestNoPrincipalOrTenantInTheModelOutputEverSurvives/TestNoPrincipalOrTenantInTheModelOutputEverSurvives-20261114130127-1185.fail",
})


def violations(paths: list[str]) -> list[str]:
    found = []
    for path in paths:
        parts = path.split("/")
        # every adjacent pair, not the first index of each name (SR on noema#1108): `services/rapid/x/testdata/rapid/T/a.fail` has an earlier `rapid`
        if any(parts[i] == "testdata" and parts[i + 1] == "rapid" for i in range(len(parts) - 1)) and path not in BASELINE:
            found.append(f"{path}: a rapid counterexample file is committed (AGENTS.md section 15); keep it only for a real defect, with its regression test, by adding it to BASELINE in tools/ci/check_no_rapid_files.py")
    return found


def main(argv: list[str]) -> int:
    root = Path(argv[1]) if len(argv) > 1 else Path(__file__).resolve().parents[2]
    out = subprocess.run(["git", "-C", str(root), "ls-files", "-z"], capture_output=True)
    if out.returncode != 0:
        print("no-rapid-files FAIL: git ls-files failed")
        return 1
    problems = violations([p for p in out.stdout.decode("utf-8", "surrogateescape").split("\0") if p])
    for item in problems:
        print("no-rapid-files FAIL: " + item)
    if not problems:
        print("no-rapid-files OK")
    return 1 if problems else 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
