"""BEN-37 (REQ-TST-013; A870, A893, A1096): the exposure figure of a case from its EXPOSURE_RESERVED, EXPOSURE_RELEASED and EXPOSURE_RECORDED events. Pure.
It reads slot_key and amount_minor, and only if extract.ALLOWED lists them (A1096). C2 (11 Dec 2026) says the Record stores neither: record-event.v4 minor 4.4 defines the exposure payloads under other names (decision_id, unit, magnitude), the meter is keyed by decision and not by slot, and the writer (noema#1488) is not on main. So today every case is NOT_EVALUATED, with or without exposure events (A1222: with no writer on main a Record cannot hold them, so silence is not a reconciled zero), and the figure is not rewritten to the contract's names until that writer merges.
Amounts are integer minor units; a currency member is refused, so no figure can claim one.
Per slot, what is released plus what is recorded (the room a late success keeps taken, A893) accounts for what was reserved:
- all of it: RECONCILED.
- less than it: OPEN with the amount, the watch not yet closed. Not an error; the scorecard fails only if it is still open when the run ends.
- more than it, or a release or record on a slot nothing reserved: ExposureError. Nothing is rounded, netted across slots or repaired.
The figure is labelled SYNTHETIC. SYNTHETIC."""
from collections.abc import Mapping, Sequence
from typing import Any

from benchmark.governed import extract

Json = dict[str, Any]
TYPES = {"EXPOSURE_RESERVED": "reserved", "EXPOSURE_RELEASED": "released", "EXPOSURE_RECORDED": "recorded"}
MAX_MINOR = 2**53 - 1


class ExposureError(ValueError):
    """The events do not reconcile, or are malformed."""


class ExposureNotRead(Exception):
    """The members needed are not on the allow-list: the figure is not evaluated."""


def _unwritten() -> list[str]:
    """The exposure event types whose members this figure reads and extract.ALLOWED does not list: no writer is on main for them (A1222)."""
    return [t for t in TYPES if not {"slot_key", "amount_minor"} <= set(extract.ALLOWED.get(t, {}))]


def exposure_figure(events: list[Json]) -> Json:
    if _unwritten():
        raise ExposureNotRead("no EXPOSURE writer on main: its events cannot appear in the Record, so their absence proves nothing, and the figure is not a reconciled zero (A1222, A1096)")
    totals: dict[str, dict[str, int]] = {}
    reserved_slots: set[str] = set()
    seen: set[str] = set()
    for e in events:
        if not isinstance(e, dict) or not isinstance(e.get("event_id"), str) or not isinstance(e.get("event_type"), str):
            raise ExposureError("an event has no event_id or event_type")
        if e["event_type"] not in TYPES:
            continue
        if e["event_id"] in seen:
            raise ExposureError(f"{e['event_id']}: the same event twice")
        seen.add(e["event_id"])
        if not {"slot_key", "amount_minor"} <= set(extract.ALLOWED.get(e["event_type"], {})):
            raise ExposureNotRead(f"{e['event_type']}: slot_key and amount_minor are not on the allow-list (A1096)")
        if not isinstance(e.get("payload"), dict) or "currency" in e["payload"]:
            raise ExposureError(f"{e['event_id']}: no payload, or one that names a currency")
        p = extract.listed(e)
        slot_key, amount = p.get("slot_key"), p.get("amount_minor")
        if not isinstance(slot_key, str) or not slot_key:
            raise ExposureError(f"{e['event_id']}: no slot_key")
        if type(amount) is not int or not 0 <= amount <= MAX_MINOR:
            raise ExposureError(f"{e['event_id']}: amount_minor is not a whole number of minor units")
        slot = totals.setdefault(slot_key, {"reserved": 0, "released": 0, "recorded": 0})
        slot[TYPES[e["event_type"]]] += amount
        if e["event_type"] == "EXPOSURE_RESERVED":
            reserved_slots.add(slot_key)
    open_by_slot: dict[str, int] = {}
    for key, t in sorted(totals.items()):
        if key not in reserved_slots:
            raise ExposureError(f"slot {key}: released or recorded without a reservation")
        left = t["reserved"] - t["released"] - t["recorded"]
        if left < 0:
            raise ExposureError(f"slot {key}: released {t['released']} plus recorded {t['recorded']} is more than reserved {t['reserved']}")
        if left:
            open_by_slot[key] = left
    reserved, released, recorded = (sum(t[k] for t in totals.values()) for k in ("reserved", "released", "recorded"))
    return {"data_label": "SYNTHETIC", "unit": "integer minor units", "state": "OPEN" if open_by_slot else "RECONCILED", "reserved_minor": reserved, "released_minor": released, "recorded_minor": recorded,
            "open_minor": sum(open_by_slot.values()), "open_by_slot": open_by_slot, "recorded_by_slot": {k: t["recorded"] for k, t in sorted(totals.items())}}


def render_exposure(figure: Json) -> str:
    state = f"OPEN: {figure['open_minor']} minor units not yet released or recorded" if figure["state"] == "OPEN" else figure["state"]
    return (f"## Exposure ({figure['data_label']}; {figure['unit']})\n\n- {state}\n- Room still taken by a late success: {figure['recorded_minor']} minor units "
            f"(reserved {figure['reserved_minor']}, released {figure['released_minor']})\n")


def case_exposure(events: list[Json]) -> Json:
    """One case's entry in the runner's exposure.json: the figure (OPEN or RECONCILED), NOT_RECONCILED with the reason, or NOT_EVALUATED with the reason.
    A Record with no events, or served without payloads, is NOT_EVALUATED even if no exposure event shows: its silence proves nothing."""
    if not events or not all(isinstance(e, dict) and isinstance(e.get("payload"), dict) for e in events):
        return {"state": "NOT_EVALUATED", "reason": "the Record has no events, or serves them without payloads"}
    try:
        return exposure_figure(events)
    except ExposureNotRead as error:
        return {"state": "NOT_EVALUATED", "reason": str(error)}
    except ExposureError as error:
        return {"state": "NOT_RECONCILED", "reason": str(error)}


def run_end_failures(exposure: Mapping[str, Any] | None, case_ids: Sequence[str]) -> list[str]:
    """A1096, the run-end rule: one line for each case whose exposure, as read when the run ended, is not RECONCILED. A case with no entry is not evaluated, never closed."""
    out: list[str] = []
    for case_id in case_ids:
        entry = (exposure or {}).get(case_id)
        entry = entry if isinstance(entry, dict) else {}
        state = entry.get("state")
        if state == "RECONCILED":
            continue
        if state == "OPEN":
            out.append(f"{case_id}: exposure still OPEN with {entry.get('open_minor')} minor units when the run ended")
        elif state == "NOT_RECONCILED":
            out.append(f"{case_id}: exposure NOT RECONCILED ({entry.get('reason')})")
        else:
            out.append(f"{case_id}: exposure NOT EVALUATED ({entry.get('reason', 'no readable entry for the case')})")
    return out
