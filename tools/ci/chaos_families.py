#!/usr/bin/env python3
"""TST-06 (REQ-TST-009, REQ-TST-008; A2295, A2323): one explicit result per chaos fault family, and a family that did not run is NOT_RUN, never a pass.

Reads the `go test -v` logs of the chaos subset or of the nightly and prints one row per declared family with one of PASS, FAIL, SKIPPED, ERROR or NOT_RUN. Exit 0 only when every declared family is PASS.
  PASS     the family's own result line is there and nothing under it failed or was skipped
  FAIL     a result line of the family (or one of its seeded subtests) says FAIL, or the proxy's TEN_RESULT line says pass=false
  SKIPPED  a result line of the family says SKIP
  ERROR    the log shows the run itself broke (build or setup failed, a panic, a timeout, no test files, no tests to run) and the family has no result of its own
  NOT_RUN  the log is missing or empty, or has no result line for the family
Usage: chaos_families.py subset --log crash=PATH --log trust=PATH --log ten06=PATH
       chaos_families.py nightly --log nightly=PATH
The table is also appended to $GITHUB_STEP_SUMMARY when it is set. SYNTHETIC. No network, no secret."""
import os
import re
import sys
from collections.abc import Sequence
from pathlib import Path

SUBSET_POINTS = ("before_the_spend_commits", "after_the_spend_commits_and_before_dispatch", "after_dispatch,_before_the_response_is_classified", "the_target_commits_and_the_response_is_lost")
ALL_POINTS = SUBSET_POINTS + ("after_the_receipt_is_built,_before_its_transaction_starts", "inside_the_receipt_transaction,_after_its_writes_and_before_commit", "after_the_receipt_commits")
TRUST_TESTS = ("TestTEN02ReplayedScenariosGiveIdenticalTrustDecisions", "TestAnEarlyRejectIsRecordedWithTheBasisNullAndNoGrant", "TestAnEarlyEscalateIsRecordedWithTheBasisNullAndNoGrant",
               "TestAGrantTheRealWriterIssuedIsLoadedVerifiedAndExecutedByExecution")
VERDICT_TEST = "TestCrashAfterVerdictStored"
TEN06_TEST = "TestTEN06EveryHostilityFaultCanBeProducedOnDemand"
TEN06_FAMILIES = ("429", "pagination", "schema_drift", "near-timeout", "skew")
BROKEN = re.compile(r"\[build failed\]|\[setup failed\]|^panic:|\[no test files\]|no tests to run|test timed out|^FAIL\t", re.MULTILINE)
TEN_RESULT = re.compile(r"TEN_RESULT id=TEN-06 seed=[0-9]+ families=([0-9]+) pass=(true|false)$", re.MULTILINE)


def result_lines(text: str, prefix: str, loose: bool = False) -> dict[str, bool]:
    """Which of PASS, FAIL, SKIP appear for a name: a line `--- <WORD>: <prefix>` followed by a space (the name itself) or a slash (a subtest of it); `loose` takes any continuation (a family of subtests)."""
    found = {"PASS": False, "FAIL": False, "SKIP": False}
    for word in found:
        found[word] = re.search(rf"^\s*--- {word}: {re.escape(prefix)}" + ("" if loose else "[ /]"), text, re.MULTILINE) is not None
    return found


def classify(text: str | None, top: str, any_of: str | None = None) -> str:
    """The state of one family in one log. `top` is the family's own result line; `any_of` (for a family of several subtests) is a prefix of which any PASS line counts."""
    if not text or not text.strip():
        return "NOT_RUN"
    seen = result_lines(text, any_of or top, loose=any_of is not None)
    if seen["FAIL"]:
        return "FAIL"
    if seen["SKIP"]:
        return "SKIPPED"
    own = seen["PASS"] if any_of else re.search(rf"^\s*--- PASS: {re.escape(top)} \(", text, re.MULTILINE) is not None
    if own:
        return "PASS"
    return "ERROR" if BROKEN.search(text) else "NOT_RUN"


def read(path: str | None) -> str | None:
    if not path:
        return None
    p = Path(path)
    return p.read_text(encoding="utf-8", errors="replace") if p.is_file() else None


def ten06_rows(text: str | None) -> list[tuple[str, str]]:
    rows = [(f, classify(text, f"{TEN06_TEST}/{f}:", any_of=f"{TEN06_TEST}/{f}:")) for f in TEN06_FAMILIES]
    if text and TEN_RESULT.search(text) and TEN_RESULT.search(text).group(2) == "false":  # type: ignore[union-attr]
        rows = [(f, "FAIL" if s == "PASS" else s) for f, s in rows]
    return rows


def crash_rows(text: str | None, points: Sequence[str]) -> list[tuple[str, str]]:
    return [(p, classify(text, f"TestCrashMatrix/{p}")) for p in points]


def build(mode: str, logs: dict[str, str | None]) -> list[tuple[str, str]]:
    if mode == "subset":
        rows = crash_rows(logs.get("crash"), SUBSET_POINTS)
        rows += [(t, classify(logs.get("trust"), t)) for t in TRUST_TESTS]
        return rows + ten06_rows(logs.get("ten06"))
    text = logs.get("nightly")
    return crash_rows(text, ALL_POINTS) + [(VERDICT_TEST, classify(text, VERDICT_TEST))] + ten06_rows(text)


def render(rows: Sequence[tuple[str, str]]) -> str:
    return "\n".join(["### Chaos families (TST-06, SYNTHETIC)", "| family | result |", "|---|---|", *(f"| {n} | {s} |" for n, s in rows)])


def main(argv: Sequence[str]) -> int:
    if len(argv) < 2 or argv[1] not in ("subset", "nightly"):
        print(__doc__, file=sys.stderr)
        return 2
    logs: dict[str, str | None] = {}
    rest = list(argv[2:])
    while rest:
        if rest[0] != "--log" or len(rest) < 2 or "=" not in rest[1]:
            print(__doc__, file=sys.stderr)
            return 2
        key, path = rest[1].split("=", 1)
        logs[key] = read(path)
        rest = rest[2:]
    rows = build(argv[1], logs)
    table = render(rows)
    print(table)
    target = os.environ.get("GITHUB_STEP_SUMMARY")
    if target:
        with open(target, "a", encoding="utf-8") as handle:
            handle.write(table + "\n")
    bad = [n for n, s in rows if s != "PASS"]
    if bad:
        print(f"::error title=chaos families::{len(bad)} of {len(rows)} families are not PASS: {', '.join(bad)}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
