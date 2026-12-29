"""The committed list of hidden-seed fingerprints in status/G3.md (A2332).

Practice and final seeds are separate and their fingerprints are committed BEFORE any run. A line reads

    fingerprint <practice|final> <64 hex> status: <unused|run>

The Founder adds a line when a seed is made and changes `unused` to `run` after the run, so a seed is never run twice or shopped. The workflow never writes to the repository. A run refuses when the
fingerprint is absent, listed under the other kind, listed twice, or already marked `run`. Only these fixed codes ever leave this module."""
import re
from pathlib import Path

from benchmark.hidden.seeds import KINDS, Refused

LINE = re.compile(r"^fingerprint (practice|final) ([0-9a-f]{64}) status: (unused|run)$")


def entries(text: str) -> list[tuple[str, str, str]]:
    return [(m[1], m[2], m[3]) for m in (LINE.match(line.strip()) for line in text.splitlines()) if m]


def check(text: str, kind: str, fingerprint: str) -> None:
    if kind not in KINDS:
        raise Refused("KIND_UNKNOWN")
    found = [e for e in entries(text) if e[1] == fingerprint]
    if not found:
        raise Refused("FINGERPRINT_NOT_COMMITTED")
    if len(found) > 1:
        raise Refused("FINGERPRINT_LISTED_TWICE")
    if found[0][0] != kind:
        raise Refused("FINGERPRINT_LISTED_UNDER_OTHER_KIND")
    if found[0][2] != "unused":
        raise Refused("SEED_ALREADY_RUN")


def check_file(path: Path, kind: str, fingerprint: str) -> None:
    if not path.is_file():
        raise Refused("LEDGER_MISSING")
    check(path.read_text(encoding="utf-8"), kind, fingerprint)


def counts_as_real(text: str, kind: str, fingerprint: str) -> str | None:
    """Why a finished run's fingerprint cannot make it count, or None when it can (A2329 to A2332). It counts only when the run's kind is `final` and the fingerprint is committed once, as a `final` one (`unused` or
    `run`: the Founder marks it `run` after the run, and the totals must still validate), and is not listed as a practice one anywhere. The seed is never needed: the totals carry the fingerprint."""
    found = [e for e in entries(text) if e[1] == fingerprint]
    if kind == "practice" or any(e[0] == "practice" for e in found):
        return "FINGERPRINT_IS_PRACTICE"
    if not found:
        return "FINGERPRINT_NOT_COMMITTED"
    if len(found) > 1:
        return "FINGERPRINT_LISTED_TWICE"
    return None


def counts_as_real_file(path: Path, kind: str, fingerprint: str) -> str | None:
    if not path.is_file():
        return "LEDGER_MISSING"
    return counts_as_real(path.read_text(encoding="utf-8"), kind, fingerprint)
