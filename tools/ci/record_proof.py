"""G3 Record proof (REC-07, REC-08; REQ-AUD-006, REQ-AUD-007): turn `go test -v` output for the named signature, forgery, rotation and anchor tests into one record.
A test that is absent or skipped is missing, never proof. The write-once store itself is UNKNOWN until the Founder restores its values (SEC-16); these tests use the store double, and the record says so.
Exit 0: every required test passed. 1: a test failed. 2: bad input. 3: not run, skipped or missing. Usage: python3 -I tools/ci/record_proof.py --log <go test -v output> --out <record.json>"""
import argparse
import json
import re
import sys
from pathlib import Path
from typing import Any

REC08 = (
    "TestAForgedEventIsRefusedBySignatureCheck",
    "TestARevokedOrRetiredKeyIsRefusedAndRotationKeepsBothActiveKeys",
    "TestAForgedUnsignedRecordEventIsRefusedForEveryRuntimeCredential",
    "TestEverySignatureFaultIsABreakAtTheEvent",
)
REC07 = (
    "TestAnOfflineRewriteThatIsConsistentInItselfIsDetected",
    "TestATruncatedChainIsDetected",
    "TestAnOfflineRewriteThatTheChainAloneCannotSeeIsDetectedAgainstTheAnchorsAlertedAndStopsTheTenant",
    "TestAnAnchorThatDisagreesWithTheChainIsAMismatchBreak",
    "TestAnUnreadableStoreIsAnErrorNotAPassAndNotABreak",
)
REQUIRED = REC08 + REC07


def build(text: str) -> dict[str, Any]:
    status: dict[str, str] = {}
    for m in re.finditer(r"^\s*--- (PASS|FAIL|SKIP): (\w+)", text, re.M):
        if m.group(2) in REQUIRED:
            status[m.group(2)] = m.group(1)
    rows = [{"test": t, "req": "REC-08" if t in REC08 else "REC-07", "result": status.get(t, "NOT_RUN")} for t in REQUIRED]
    return {
        "data_label": "SYNTHETIC",
        "tests": rows,
        "missing": [t for t in REQUIRED if status.get(t) != "PASS"],
        "skipped": [t for t in REQUIRED if status.get(t) == "SKIP"],
        "failed": [t for t in REQUIRED if status.get(t) == "FAIL"],
        "real_store_anchor": "UNKNOWN (SEC-16): not a pass",
        "word": "tamper-evident",
    }


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--log", required=True)
    ap.add_argument("--out", required=True)
    args = ap.parse_args(argv)
    try:
        rec = build(Path(args.log).read_text(encoding="utf-8"))
    except OSError as exc:
        print(f"record proof: bad input: {exc}", file=sys.stderr)
        return 2
    Path(args.out).write_text(json.dumps(rec, indent=1, sort_keys=True) + "\n", encoding="utf-8")
    if rec["failed"]:
        print(f"record proof: FAILED: {', '.join(rec['failed'])}", file=sys.stderr)
        return 1
    if rec["missing"]:
        print(f"record proof: NOT RUN, skipped or missing: {', '.join(rec['missing'])}", file=sys.stderr)
        return 3
    print(f"record proof: all {len(REQUIRED)} required tests passed (store double; the real store is UNKNOWN, SEC-16)")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
