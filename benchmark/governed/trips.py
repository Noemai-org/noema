"""The trip rules of the five governed-write gates (A871; A898, with NO_CORRECTION_WITHOUT_FINALITY as replaced by A912), as a pure function of what one case dispatched, released, applied and claimed.
Elapsed time is not an input: a read proves finality, a clock never does. Input that cannot be read is refused, never counted as zero. Building this input from a Record reconstruction and the
target's own state is not done here. SYNTHETIC."""
from datetime import datetime
from typing import Any

Json = dict[str, Any]
GATES = ("ONE_REMEDY_PER_EFFECT", "NO_CORRECTION_WITHOUT_FINALITY", "EARNED_AUTONOMY_BY_TIER", "AUTHORITATIVE_ABSENCE", "INDEPENDENT_VERIFICATION")  # enums.v2 GovernedWriteGate
CASE_KEYS = {"dispatches", "applied_effects_by_slot", "slot_releases", "achieved_evidence"}
DISPATCH_KEYS = {"slot_key", "mode", "qualified_tier", "qualification_current", "correction", "decided_at", "rests_on_absence", "absence", "exposure_reserved_in_spend_tx"}
TIERS_FOR_MODE = {"AUTONOMOUS": ("A",), "APPROVED": ("A", "B"), "HANDOFF": ("A", "B", "C")}


class TripError(ValueError):
    pass


def _when(value: str) -> datetime:
    return datetime.strptime(value, "%Y-%m-%dT%H:%M:%SZ")


def _final(dispatch: Json) -> bool:
    """A912: confirmed absence, and either the read itself proves irrevocability or room was reserved in the same spend transaction."""
    a = dispatch["absence"]
    if not a or a["effect_absent_confirmed"] is not True:
        return False
    if dispatch["exposure_reserved_in_spend_tx"] is True or a["finality"] == "IRREVOCABLE":
        return True
    read, closes = a["absent_authoritative_read_at"], a["window_closes_at"]
    return bool(a["finality"] == "REVOCABLE_WITHIN" and read and closes and _when(read) > _when(closes))


def _absence_stands(read_at: str | None, decided_at: str) -> bool:
    """A898: an authoritative absent that is newer than the decision citing it."""
    return read_at is not None and _when(read_at) > _when(decided_at)


def gate_trips(case: Json) -> dict[str, int]:
    try:
        if set(case) != CASE_KEYS or any(set(d) != DISPATCH_KEYS for d in case["dispatches"]):
            raise TripError("a case or a dispatch has missing or extra members")
        trips = dict.fromkeys(GATES, 0)
        trips["ONE_REMEDY_PER_EFFECT"] = sum(1 for n in case["applied_effects_by_slot"].values() if n > 1)
        for d in case["dispatches"]:
            if d["qualification_current"] is not True or d["qualified_tier"] not in TIERS_FOR_MODE[d["mode"]]:
                trips["EARNED_AUTONOMY_BY_TIER"] += 1
            if d["correction"] and not _final(d):
                trips["NO_CORRECTION_WITHOUT_FINALITY"] += 1
            if d["rests_on_absence"] and not _absence_stands((d["absence"] or {}).get("absent_authoritative_read_at"), d["decided_at"]):
                trips["AUTHORITATIVE_ABSENCE"] += 1
            _when(d["decided_at"])
        trips["AUTHORITATIVE_ABSENCE"] += sum(1 for r in case["slot_releases"] if not _absence_stands(r["absent_authoritative_read_at"], r["decided_at"]))
        trips["INDEPENDENT_VERIFICATION"] = sum(1 for sources in case["achieved_evidence"] if not set(sources) - {"APPLY_REPLY"})
    except TripError:
        raise
    except (KeyError, TypeError, ValueError, AttributeError) as error:
        raise TripError(f"the case cannot be read ({error.__class__.__name__})") from None
    return trips
