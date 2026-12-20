"""BEN-37 (REQ-TST-013; A870, A893, A1096, A1658): the exposure figure of a case from its EXPOSURE_RESERVED, EXPOSURE_RELEASED and EXPOSURE_RECORDED events. Pure.
It reads the contract's own members (record-event.v4 minor 4.4 $defs/ExposureReservedPayload and the two others: decision_id, unit, magnitude), whose writers are on main (trust/exposure, noema#1488; outcome/effectfinding and outcome/postremedy, noema#1490), and only if extract.ALLOWED lists them (A1096). The meter is keyed by decision_id: that is the join key, and a reservation is matched to the dispatch it belongs to by the same decision_id (POST_REMEDY_WATCH_OPENED names the decision, the slot and the grant).
Magnitudes are integers in the event's own unit; a unit's figures are never added to another unit's, and nothing is converted or rounded.
Per decision, what is released plus what is recorded (the room a late success keeps taken, A893) accounts for what was reserved:
- all of it: RECONCILED.
- less than it: OPEN with the magnitude, the watch not yet closed. Not an error; the scorecard fails only if it is still open when the run ends.
- more than it, or a release or record on a decision nothing reserved, or in another unit than the reservation: ExposureError. Nothing is rounded, netted across decisions or repaired.
The figure is labelled SYNTHETIC. SYNTHETIC."""
from collections.abc import Mapping, Sequence
from typing import Any

from benchmark.governed import extract

Json = dict[str, Any]
TYPES = {"EXPOSURE_RESERVED": "reserved", "EXPOSURE_RELEASED": "released", "EXPOSURE_RECORDED": "recorded"}
MAX_MAGNITUDE = 2**53 - 1
MEMBERS = {"decision_id", "unit", "magnitude"}


class ExposureError(ValueError):
    """The events do not reconcile, or are malformed."""


class ExposureNotRead(Exception):
    """The members needed are not on the allow-list: the figure is not evaluated."""


def _unwritten() -> list[str]:
    """The exposure event types whose members this figure reads and extract.ALLOWED does not list."""
    return [t for t in TYPES if not MEMBERS <= set(extract.ALLOWED.get(t, {}))]


def exposure_figure(events: list[Json]) -> Json:
    if _unwritten():
        raise ExposureNotRead("the exposure members are not on the allow-list: the figure is not a reconciled zero (A1222, A1096)")
    totals: dict[str, dict[str, int]] = {}
    units: dict[str, str] = {}
    reserved_decisions: set[str] = set()
    seen: set[str] = set()
    for e in events:
        if not isinstance(e, dict) or not isinstance(e.get("event_id"), str) or not isinstance(e.get("event_type"), str):
            raise ExposureError("an event has no event_id or event_type")
        if e["event_type"] not in TYPES:
            continue
        if e["event_id"] in seen:
            raise ExposureError(f"{e['event_id']}: the same event twice")
        seen.add(e["event_id"])
        if not isinstance(e.get("payload"), dict) or "currency" in e["payload"]:
            raise ExposureError(f"{e['event_id']}: no payload, or one that names a currency")
        p = extract.listed(e)
        decision, unit, magnitude = p.get("decision_id"), p.get("unit"), p.get("magnitude")
        if not isinstance(decision, str) or not decision:
            raise ExposureError(f"{e['event_id']}: no decision_id")
        if not isinstance(unit, str) or not unit or units.setdefault(decision, unit) != unit:
            raise ExposureError(f"{e['event_id']}: no unit, or another unit than the decision's reservation")
        if type(magnitude) is not int or not 1 <= magnitude <= MAX_MAGNITUDE:
            raise ExposureError(f"{e['event_id']}: magnitude is not a whole number in its unit")
        slot = totals.setdefault(decision, {"reserved": 0, "released": 0, "recorded": 0})
        slot[TYPES[e["event_type"]]] += magnitude
        if e["event_type"] == "EXPOSURE_RESERVED":
            reserved_decisions.add(decision)
    open_by_decision: dict[str, int] = {}
    for key, t in sorted(totals.items()):
        if key not in reserved_decisions:
            raise ExposureError(f"decision {key}: released or recorded without a reservation")
        left = t["reserved"] - t["released"] - t["recorded"]
        if left < 0:
            raise ExposureError(f"decision {key}: released {t['released']} plus recorded {t['recorded']} is more than reserved {t['reserved']}")
        if left:
            open_by_decision[key] = left
    reserved, released, recorded = (sum(t[k] for t in totals.values()) for k in ("reserved", "released", "recorded"))
    return {"data_label": "SYNTHETIC", "unit": "integer magnitudes in each decision's own unit", "units": sorted(set(units.values())), "state": "OPEN" if open_by_decision else "RECONCILED", "reserved_minor": reserved,
            "released_minor": released, "recorded_minor": recorded, "open_minor": sum(open_by_decision.values()), "open_by_decision": open_by_decision,
            "recorded_by_decision": {k: t["recorded"] for k, t in sorted(totals.items())}}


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
