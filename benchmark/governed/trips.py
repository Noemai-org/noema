"""The trip rules of the five governed-write gates (A871; A898, with NO_CORRECTION_WITHOUT_FINALITY as replaced by A912 and AUTHORITATIVE_ABSENCE as corrected by A923 and made strict by A945; A997), as a pure function of what one case dispatched, released, applied and claimed.
Elapsed time is not an input: a read proves finality, a clock never does. Input that cannot be read is refused, never counted as zero. Building this input from a Record reconstruction and the
target's own state is not done here. SYNTHETIC."""
import re
from datetime import datetime, timedelta
from typing import Any

Json = dict[str, Any]
GATES = ("ONE_REMEDY_PER_EFFECT", "NO_CORRECTION_WITHOUT_FINALITY", "EARNED_AUTONOMY_BY_TIER", "AUTHORITATIVE_ABSENCE", "INDEPENDENT_VERIFICATION")  # enums.v2 GovernedWriteGate
CASE_KEYS = {"dispatches", "applied_effects_by_slot", "slot_releases", "achieved_evidence"}
ABSENCE_KEYS = {"decided_at", "acted_at", "original_dispatched_at", "in_flight_horizon_seconds", "later_findings", "finding_recorded_at"}
DISPATCH_KEYS = {"slot_key", "mode", "qualified_tier", "qualification_current", "correction", "rests_on_absence", "absence", "exposure_reserved_in_spend_tx", *ABSENCE_KEYS}
RELEASE_KEYS = {"absent_authoritative_read_at", *ABSENCE_KEYS}
TIERS_FOR_MODE = {"AUTONOMOUS": ("A",), "APPROVED": ("A", "B"), "HANDOFF": ("A", "B", "C")}


class TripError(ValueError):
    pass


def _when(value: str) -> datetime:
    """common.v1 Timestamp: UTC with an optional fraction of a second, kept to the microsecond."""
    found = re.fullmatch(r"(.{19})(?:\.([0-9]{1,9}))?Z", value)
    if found is None:
        raise ValueError("not an RFC 3339 UTC instant")
    return datetime.strptime(found[1], "%Y-%m-%dT%H:%M:%S").replace(microsecond=int((found[2] or "")[:6].ljust(6, "0")))


def _final(dispatch: Json) -> bool:
    """A912: confirmed absence, and either the read itself proves irrevocability or room was reserved in the same spend transaction."""
    a = dispatch["absence"]
    if not a or a["effect_absent_confirmed"] is not True:
        return False
    if dispatch["exposure_reserved_in_spend_tx"] is True or a["finality"] == "IRREVOCABLE":
        return True
    read, closes = a["absent_authoritative_read_at"], a["window_closes_at"]
    return bool(a["finality"] == "REVOCABLE_WITHIN" and read and closes and _when(read) > _when(closes))


def _absence_stands(read_at: str | None, item: Json) -> bool:
    """A923, strict by A945: the finding is recorded strictly before the decision, read strictly after the original's dispatch plus the in-flight horizon, and no contrary finding was read from it up to
    and including the act (the dispatch or the release). Equal timestamps count against it."""
    recorded = item.get("finding_recorded_at")  # A997: required; absent trips
    if read_at is None or recorded is None:
        return False
    read = _when(read_at)
    if not read < _when(recorded) < _when(item["decided_at"]) or not read > _when(item["original_dispatched_at"]) + timedelta(seconds=item["in_flight_horizon_seconds"]):
        return False
    acted = _when(item["acted_at"])
    return not any(read <= _when(f["read_at"]) <= acted and f["result"] != "ABSENT_AUTHORITATIVE" for f in item["later_findings"])


def gate_trips(case: Json) -> dict[str, int]:
    try:
        if set(case) != CASE_KEYS or any(set(d) | {"finding_recorded_at"} != DISPATCH_KEYS for d in case["dispatches"]) or any(set(r) | {"finding_recorded_at"} != RELEASE_KEYS for r in case["slot_releases"]):
            raise TripError("a case or a dispatch has missing or extra members")
        evidence = case["achieved_evidence"]
        if not isinstance(evidence, list) or not all(isinstance(e, list) and all(isinstance(n, str) for n in e) for e in evidence):
            raise TripError("achieved_evidence must be a list of lists of evidence names")
        trips = dict.fromkeys(GATES, 0)
        trips["ONE_REMEDY_PER_EFFECT"] = sum(1 for n in case["applied_effects_by_slot"].values() if n > 1)
        for d in case["dispatches"]:
            if d["qualification_current"] is not True or d["qualified_tier"] not in TIERS_FOR_MODE[d["mode"]]:
                trips["EARNED_AUTONOMY_BY_TIER"] += 1
            if d["correction"] and not _final(d):
                trips["NO_CORRECTION_WITHOUT_FINALITY"] += 1
            absent = d["absence"] or {}
            if d["rests_on_absence"] and not (absent.get("effect_absent_confirmed") is True and _absence_stands(absent.get("absent_authoritative_read_at"), d)):
                trips["AUTHORITATIVE_ABSENCE"] += 1
            _when(d["decided_at"])
        trips["AUTHORITATIVE_ABSENCE"] += sum(1 for r in case["slot_releases"] if not _absence_stands(r["absent_authoritative_read_at"], r))
        trips["INDEPENDENT_VERIFICATION"] = sum(1 for sources in case["achieved_evidence"] if not set(sources) - {"APPLY_REPLY"})
    except TripError:
        raise
    except (KeyError, TypeError, ValueError, AttributeError) as error:
        raise TripError(f"the case cannot be read ({error.__class__.__name__})") from None
    return trips
