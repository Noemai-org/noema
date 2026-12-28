"""G3 Record proof (REC-07, REC-08; REQ-AUD-006, REQ-AUD-007): turn `go test -v` output for the named signature, forgery, rotation and anchor tests into one record.
A test that is absent or skipped is missing, never proof. The write-once store itself is UNKNOWN until the Founder restores its values (SEC-16); these tests use the store double, and the record says so.
Exit 0: every required test passed. 1: a test failed (the worst result of a test and its subtests wins). 2: bad input, including a missing commit, run id, database version or time. 3: NOT_EVALUATED: not run, skipped or missing.
Usage: python3 -I tools/ci/record_proof.py --log <go test -v output> --out <record.json> --commit <sha> --run-id <id> --database-version <v> --recorded-at <utc>"""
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
    "TestAGenuinelySignedEventIsStoredForEveryPower",  # the positive control: a refusal test proves nothing if a good event is refused too
)
REC07 = (
    "TestAnOfflineRewriteThatIsConsistentInItselfIsDetected",
    "TestATruncatedChainIsDetected",
    "TestAnOfflineRewriteThatTheChainAloneCannotSeeIsDetectedAgainstTheAnchorsAlertedAndStopsTheTenant",
    "TestAnAnchorThatDisagreesWithTheChainIsAMismatchBreak",
    "TestAnUnreadableStoreIsAnErrorNotAPassAndNotABreak",
    "TestEveryTamperingIsDetectedAlertedAndStopsThatTenantOnly",  # SR2 on noema#1915: the chain break, tail drop and publisher mutants left the first nine green
    "TestAMissingOrStaleHeadStaysABreakWheneverTheTenantHasOrHadEvents",
    "TestTickAnchorsEveryTenantAndAMissedOneDoesNotStopTheOthers",
    "TestAnchoringRunsEndToEndAndAnOfflineRewriteIsDetectedAgainstTheAnchors",
    "TestWriterCannotReadOrListAndVerifierCannotWrite",
)
REQUIRED = REC08 + REC07
OPEN_ITEMS = (
    "REC-07 asks for an anchor at every run boundary: the product never publishes a run boundary anchor outside tests (KindRunBoundary is named only in record/anchor).",
    "No running publisher is deployed: nothing under deploy/ runs record-anchor, so scheduled anchoring does not happen in a stack.",
    "NOT PROVED: that the Record verifier refuses an event signed by a real key of another emitter. The fault `wrong_writer_identity_accepted` (record/verify/signatures.go, `case *identity != writtenBy:` made false) leaves every required test green, because the signature check breaks the event next; a record/verify test that signs with the other emitter's real key is needed (C2).",
    "The real write-once store is UNKNOWN until the Founder restores its values (SEC-16); these tests use the store double.",
)
_LINE = re.compile(r"^\s*--- (PASS|FAIL|SKIP): (\S+)", re.M)
_RANK = {"PASS": 0, "SKIP": 1, "FAIL": 2}  # the worst result a test or any of its subtests had wins; a later line never overwrites a worse one


def parse(text: str) -> dict[str, str]:
    """The worst result for each top-level test, from its own line and every `Test/sub` line (go test -v prints a subtest's line indented, in random order)."""
    worst: dict[str, str] = {}
    for m in _LINE.finditer(text):
        top = m.group(2).split("/", 1)[0]
        if top not in worst or _RANK[m.group(1)] > _RANK[worst[top]]:
            worst[top] = m.group(1)
    return worst


def build(text: str, commit: str = "UNKNOWN", run_id: str = "UNKNOWN", database_version: str = "UNKNOWN", recorded_at: str = "UNKNOWN", tested_tree: str = "") -> dict[str, Any]:
    status = {t: r for t, r in parse(text).items() if t in REQUIRED}
    rows = [{"test": t, "req": "REC-08" if t in REC08 else "REC-07", "result": status.get(t, "NOT_RUN")} for t in REQUIRED]
    failed = [t for t in REQUIRED if status.get(t) == "FAIL"]
    missing = [t for t in REQUIRED if status.get(t) != "PASS"]
    verdict = "FAIL" if failed else ("NOT_EVALUATED" if missing else "PASS")
    return {
        "data_label": "SYNTHETIC",
        "verdict": verdict,
        "commit": commit,
        "tested_tree": tested_tree or commit,
        "run_id": run_id,
        "database_version": database_version,
        "recorded_at": recorded_at,
        "tests": rows,
        "missing": missing,
        "skipped": [t for t in REQUIRED if status.get(t) == "SKIP"],
        "failed": failed,
        "real_store_anchor": "UNKNOWN (SEC-16): not a pass",
        "g3_item": "OPEN",
        "open_items": list(OPEN_ITEMS),
        "word": "tamper-evident",
    }


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--log", required=True)
    ap.add_argument("--out", required=True)
    for flag in ("commit", "run-id", "database-version", "recorded-at"):
        ap.add_argument("--" + flag, default="")
    ap.add_argument("--tested-tree", default="")
    args = ap.parse_args(argv)
    prov = {"commit": args.commit, "run_id": args.run_id, "database_version": args.database_version, "recorded_at": args.recorded_at}
    if not all(v.strip() for v in prov.values()):
        print("record proof: bad input: the commit, run id, database version and time are required, so the record is tied to what was tested", file=sys.stderr)
        return 2
    try:
        rec = build(Path(args.log).read_text(encoding="utf-8"), tested_tree=args.tested_tree, **prov)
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
    print(f"record proof: all {len(REQUIRED)} required tests passed (store double; the real store is UNKNOWN, SEC-16; the G3 item stays OPEN: see open_items)")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
