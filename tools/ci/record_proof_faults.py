"""Planted faults for the G3 Record proof (REC-07, REC-08; A2323: every check proves it can fail).

Each fault is one exact text change to the real Record path (the Go verifier, the anchor publisher and checker, the database trigger of migration 0072), applied to the CI checkout only, never to a
committed file. Run the required tests with the fault in, and the proof must go RED on the tests the fault targets; with the fault out it is green. A fault whose text has moved is an error, never a
silent no-op, and a run that did not build or ran nothing is NOT_EVALUATED, never a red (a check that cannot start is not a check that caught something).
Usage: python3 -I tools/ci/record_proof_faults.py list | apply <repo-root> <name> | judge <name> --log <go test -v output>   (judge exits 0 caught, 1 NOT caught, 3 not evaluated)"""
import argparse
import re
import sys
from pathlib import Path
from typing import NamedTuple

sys.path.insert(0, str(Path(__file__).resolve().parent))
import record_proof as rp  # noqa: E402


class FaultError(Exception):
    pass


class Fault(NamedTuple):
    path: str  # relative to services/core
    old: str
    new: str
    expect: tuple[str, ...]  # the required tests that must fail when the fault is in


MIG = "migrations/0072_record_event_v6_signing_label.sql"
FAULTS: dict[str, Fault] = {
    "forged_signed_document_may_carry_sig_and_hash": Fault(
        MIG, "OR doc ? 'sig' OR doc ? 'hash' THEN", "THEN", ("TestAForgedEventIsRefusedBySignatureCheck",)),
    "forged_database_signature_check_off": Fault(
        MIG, "IF NOT noema_sig.verify('record-event', NEW.written_by, NEW.sig_key_id, msg, NEW.sig_value) THEN", "IF FALSE THEN",
        ("TestAForgedEventIsRefusedBySignatureCheck", "TestAForgedUnsignedRecordEventIsRefusedForEveryRuntimeCredential")),
    "forged_go_signature_check_off": Fault(
        "record/verify/signatures.go", "case len(pub) != ed25519.PublicKeySize || !signing.Verify(ed25519.PublicKey(pub), signing.RecordEventTagFor(version), signed, sigHex):",
        "case len(pub) != ed25519.PublicKeySize || (!signing.Verify(ed25519.PublicKey(pub), signing.RecordEventTagFor(version), signed, sigHex) && false):", ("TestEverySignatureFaultIsABreakAtTheEvent",)),
    "tail_drop_head_unchecked": Fault(
        "record/verify/verify.go", "f, err = checkHead(ctx, tx, tenantID, checked)", "f, err = nil, nil",
        ("TestEveryTamperingIsDetectedAlertedAndStopsThatTenantOnly", "TestAMissingOrStaleHeadStaysABreakWheneverTheTenantHasOrHadEvents")),
    "missing_head_row_is_not_a_break": Fault(
        "record/verify/verify.go", 'return mismatch("the chain head row is missing"), nil', "return nil, nil",
        ("TestAMissingOrStaleHeadStaysABreakWheneverTheTenantHasOrHadEvents",)),
    "chain_break_ignored": Fault(
        "record/verify/verify.go", "if errors.As(err, &be) {", "if errors.As(err, &be) && false {", ("TestEveryTamperingIsDetectedAlertedAndStopsThatTenantOnly",)),
    "truncation_finding_removed": Fault(
        "record/anchor/checker.go", "\t\tcase !ok:\n\t\t\tfinding(FindingTruncated, doc.Seq)\n", "\t\tcase !ok:\n",
        ("TestAnOfflineRewriteThatTheChainAloneCannotSeeIsDetectedAgainstTheAnchorsAlertedAndStopsTheTenant",)),
    "anchor_comparison_off": Fault(
        "record/anchor/checker.go", "case have != doc.HeadHash:", "case have != doc.HeadHash && false:", ("TestAnAnchorThatDisagreesWithTheChainIsAMismatchBreak",)),
    "publisher_anchors_nothing": Fault(
        "record/anchor/publisher.go", 'got, err := p.Publish(ctx, id, KindScheduled, "")', "_ = id; got, err := Published{}, ErrNoHead",
        ("TestTickAnchorsEveryTenantAndAMissedOneDoesNotStopTheOthers",)),
}
# A fault the first CI run showed NO required test catches (run 52027241269 on cb1e52487: the verifier tests stayed green with the fault in). It is NOT a proved check and is not in FAULTS or the workflow matrix.
# The reason: `tamper "another identity's key named"` swaps in a key whose signature cannot verify, so the next case (the signature check) breaks the event anyway and the identity case is never the one that decides.
# Catching it needs a test in record/verify (core Record test code, C2's) that signs an event with a different emitter's real private key, so only the identity check can refuse it.
UNPROVED: dict[str, Fault] = {
    "wrong_writer_identity_accepted": Fault(
        "record/verify/signatures.go", "case *identity != writtenBy:", "case false:", ("TestEverySignatureFaultIsABreakAtTheEvent",)),
}
_NOT_BUILT = re.compile(r"\[(?:build|setup) failed\]|^# ", re.M)


def apply(root: Path, name: str) -> None:
    if name not in FAULTS:
        raise FaultError(f"no such fault: {name}")
    f = FAULTS[name]
    path = Path(root) / "services/core" / f.path
    try:
        text = path.read_text(encoding="utf-8")
    except OSError as exc:
        raise FaultError(f"{name}: cannot read {f.path}: {exc}") from exc
    if text.count(f.old) != 1:
        raise FaultError(f"{name}: the text to change is in {f.path} {text.count(f.old)} times, want exactly 1: the fault has rotted, fix it")
    path.write_text(text.replace(f.old, f.new, 1), encoding="utf-8")


def judge(name: str, log: str) -> int:
    """0: the fault turned a test it targets red. 1: it did NOT (every targeted test passed, or only other tests failed): the check cannot fail. 3: not evaluated (did not build, or nothing ran)."""
    f = FAULTS[name]
    if _NOT_BUILT.search(log):
        return 3
    worst = rp.parse(log)
    if not any(t in worst for t in rp.REQUIRED):
        return 3
    return 0 if any(worst.get(t) == "FAIL" for t in f.expect) else 1


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("cmd", choices=("list", "apply", "judge"))
    ap.add_argument("arg", nargs="*")
    ap.add_argument("--log")
    args = ap.parse_args(argv)
    if args.cmd == "list":
        print("\n".join(FAULTS))
        return 0
    try:
        if args.cmd == "apply":
            if len(args.arg) != 2:
                print("usage: apply <repo-root> <name>", file=sys.stderr)
                return 2
            apply(Path(args.arg[0]), args.arg[1])
            print(f"planted {args.arg[1]}")
            return 0
        if len(args.arg) != 1 or not args.log or args.arg[0] not in FAULTS:
            print("usage: judge <name> --log <file>", file=sys.stderr)
            return 2
        code = judge(args.arg[0], Path(args.log).read_text(encoding="utf-8"))
    except (FaultError, OSError) as exc:
        print(f"record proof faults: {exc}", file=sys.stderr)
        return 2
    print({0: "CAUGHT: the planted fault turned a targeted test red", 1: "NOT CAUGHT: the check cannot fail on this fault", 3: "NOT EVALUATED: it did not build or nothing ran; that is never a red"}[code])
    return code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
