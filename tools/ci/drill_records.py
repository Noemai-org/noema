"""G3 drill records (OPS-03, REQ-OPS-002, REQ-TST-007): turn the `go test -v` output of the drill tests into one record with timings, a verdict and its provenance.
Exit 0: PASS, every expected drill logged, every required test passed, the package said ok, nothing failed, panicked or skipped. Exit 1: a test failed, panicked or timed out (the record says FAIL).
Exit 2: bad input. Exit 3: NOT RUN: a drill line, a PASS line or the final ok is missing, or a test was skipped (never read as done). The record is written in every case that has a log.
Measured times are a SYNTHETIC sandbox's, not an RTO (D-19). Usage:
  python3 -I tools/ci/drill_records.py --log <go test -v output> --out <record.json> --commit <sha> --run-id <id> --generated-at <UTC time>
  python3 -I tools/ci/drill_records.py --print-run-pattern   (the `go test -run` pattern: one source for the workflow and this tool)"""
import argparse
import json
import re
import sys
from pathlib import Path
from typing import Any

EXPECTED = (
    "kill_switch_under_load",
    "release_rollback_policy",
    "release_rollback_program",
    "restore",
    "pitr",
    "restart_after_deployment",
    "database_down_before_spend",
    "database_down_after_dispatch",
    "record_outage",
    "soak_short",
)
# The tests of services/core/adapters/outcome_e2e that make the ten drills; each prefix needs at least one `--- PASS:` line.
REQUIRED_TESTS = (
    "TestTheKillSwitchOnAndOff",
    "TestARolledBackPolicyRelease",
    "TestAnOlderProgram",
    "TestARestoredBackup",
    "TestTheRestoreJudge",
    "TestPointInTime",
    "TestARestartedRelease",
    "TestCrashMatrix",
    "TestADatabaseFailure",
    "TestARecordStore",
    "TestAShortSoak",
)
# What the ten drills do not show (REQ-TST-007 asks for more); the record says so itself, so it cannot be read as "drills done" beyond what ran.
NOT_COVERED = (
    "one-command start and reset from a clean clone",
    "forward-only migrations on a populated database",
    "Temporal worker restart",
    "three full-suite runs",
    "incident playbook",
)
SOAK_NOTE = "the short soak is 2 simulated hours of writes on a synthetic clock, not 2 hours of wall time"
_LINE = re.compile(r"DRILL_RESULT\s+drill=(\w+)(.*)$")
_PAIR = re.compile(r"\b(\w+)=(\S+)")
_NOTE = re.compile(r"\([^)]*\)")
_RESULT = re.compile(r"^\s*--- (PASS|FAIL|SKIP): (\S+)", re.M)
_PACKAGE_OK = re.compile(r"^ok\s+\S+\s+[\d.]+s", re.M)
_PACKAGE_FAIL = re.compile(r"^FAIL(\s|$)", re.M)
_PANIC = re.compile(r"^panic: ", re.M)


class DrillError(ValueError):
    pass


def run_pattern() -> str:
    return "|".join(REQUIRED_TESTS)


def _value(raw: str) -> Any:
    return int(raw) if re.fullmatch(r"-?\d+", raw) else raw


def _synthetic(fields: dict[str, Any]) -> bool:
    """The dataset is labelled SYNTHETIC (`dataset=` or the soak's `wall_dataset=`) and the clock is the wall clock or the labelled synthetic one."""
    dataset = str(fields.get("dataset", fields.get("wall_dataset", "")))
    return "SYNTHETIC" in dataset and fields.get("clock") in ("wall", "SYNTHETIC")


def build(text: str) -> dict[str, Any]:
    drills: list[dict[str, Any]] = []
    for raw in text.splitlines():
        m = _LINE.search(raw)
        if not m:
            continue
        fields = {k: _value(v) for k, v in _PAIR.findall(_NOTE.sub("", m.group(2)))}
        negative = sorted(k for k, v in fields.items() if k.endswith("_ms") and isinstance(v, int) and v < 0)
        if negative:
            raise DrillError(f"drill {m.group(1)}: a timing below zero ({', '.join(negative)}) is a broken measurement")
        if not _synthetic(fields):
            raise DrillError(f"drill {m.group(1)}: the dataset must be labelled SYNTHETIC and the clock must be the wall clock or the labelled synthetic one")
        drills.append({"drill": m.group(1), "fields": fields})
    seen = {d["drill"] for d in drills}
    results = _RESULT.findall(text)
    passed = [name for kind, name in results if kind == "PASS" and "/" not in name]
    failed = sorted({name for kind, name in results if kind == "FAIL"})
    skipped = sorted({name for kind, name in results if kind == "SKIP"})
    panicked = bool(_PANIC.search(text))
    package_failed = bool(_PACKAGE_FAIL.search(text))
    package_ok = bool(_PACKAGE_OK.search(text))
    missing_tests = [prefix for prefix in REQUIRED_TESTS if not any(n.startswith(prefix) for n in passed)]
    missing = [n for n in EXPECTED if n not in seen]
    if failed or panicked or package_failed:
        verdict = "FAIL"
    elif missing or missing_tests or skipped or not package_ok:
        verdict = "NOT_RUN"
    else:
        verdict = "PASS"
    return {
        "data_label": "SYNTHETIC",
        "note": "sandbox timings, not an RTO (D-19)",
        "soak_note": SOAK_NOTE,
        "verdict": verdict,
        "drills": drills,
        "missing": missing,
        "missing_tests": missing_tests,
        "failed": failed,
        "skipped": skipped,
        "panic": panicked,
        "package_ok": package_ok,
        "not_covered": list(NOT_COVERED),
    }


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(allow_abbrev=False)
    ap.add_argument("--print-run-pattern", action="store_true")
    ap.add_argument("--log")
    ap.add_argument("--out")
    ap.add_argument("--commit")
    ap.add_argument("--run-id")
    ap.add_argument("--generated-at")
    args = ap.parse_args(argv)
    if args.print_run_pattern:
        print(run_pattern())
        return 0
    for name in ("log", "out", "commit", "run_id", "generated_at"):
        if not getattr(args, name):
            ap.error(f"--{name.replace('_', '-')} is required")
    try:
        text = Path(args.log).read_text(encoding="utf-8")
        rec = build(text)
    except (OSError, DrillError) as exc:
        print(f"drill records: bad input: {exc}", file=sys.stderr)
        return 2
    rec.update({"commit": args.commit, "run_id": args.run_id, "generated_at": args.generated_at})
    Path(args.out).write_text(json.dumps(rec, indent=1, sort_keys=True) + "\n", encoding="utf-8")
    if rec["verdict"] == "FAIL":
        print(f"drill records: FAIL: failed={rec['failed']} panic={rec['panic']}", file=sys.stderr)
        return 1
    if rec["verdict"] == "NOT_RUN":
        print(f"drill records: NOT RUN: missing drills {rec['missing']}, missing passing tests {rec['missing_tests']}, skipped {rec['skipped']}, package ok {rec['package_ok']}", file=sys.stderr)
        return 3
    print(f"drill records: PASS: {len(rec['drills'])} drill lines, all {len(EXPECTED)} drills, {len(REQUIRED_TESTS)} required tests passed")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
