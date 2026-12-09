"""BEN-37 (REQ-TST-013; A870, A893): the exposure figure of a case from its EXPOSURE_RESERVED, EXPOSURE_RELEASED and EXPOSURE_RECORDED events. Pure.
An exposure event's payload is slot_key and amount_minor and nothing else (this module's assumption until the emitter publishes it; a currency member is refused, so no figure can claim one). Amounts are integer minor units.
Conservation, per slot (so also in total, and released never exceeds reserved): reserved minus released equals recorded (the room a late success keeps taken, A893). Events that do not reconcile raise ExposureError; nothing is rounded or repaired.
The figure is labelled SYNTHETIC and makes no claim about any currency. SYNTHETIC."""
from typing import Any

Json = dict[str, Any]
TYPES = {"EXPOSURE_RESERVED": "reserved", "EXPOSURE_RELEASED": "released", "EXPOSURE_RECORDED": "recorded"}
MAX_MINOR = 2**53 - 1


class ExposureError(ValueError):
    pass


def exposure_figure(events: list[Json]) -> Json:
    totals: dict[str, dict[str, int]] = {}
    seen: set[str] = set()
    for e in events:
        if not isinstance(e, dict) or not isinstance(e.get("event_id"), str) or not isinstance(e.get("event_type"), str):
            raise ExposureError("an event has no event_id or event_type")
        if e["event_type"] not in TYPES:
            continue
        if e["event_id"] in seen:
            raise ExposureError(f"{e['event_id']}: the same event twice")
        seen.add(e["event_id"])
        p = e.get("payload")
        if not isinstance(p, dict) or set(p) != {"slot_key", "amount_minor"} or not isinstance(p["slot_key"], str) or not p["slot_key"]:
            raise ExposureError(f"{e['event_id']}: payload is not exactly slot_key and amount_minor")
        amount = p["amount_minor"]
        if type(amount) is not int or not 0 <= amount <= MAX_MINOR:
            raise ExposureError(f"{e['event_id']}: amount_minor is not a whole number of minor units")
        slot = totals.setdefault(p["slot_key"], {"reserved": 0, "released": 0, "recorded": 0})
        slot[TYPES[e["event_type"]]] += amount
    for key, t in sorted(totals.items()):
        if t["reserved"] - t["released"] != t["recorded"]:  # also refuses released above reserved, since recorded is not negative
            raise ExposureError(f"slot {key}: reserved {t['reserved']} minus released {t['released']} is not recorded {t['recorded']}")
    reserved, released, recorded = (sum(t[k] for t in totals.values()) for k in ("reserved", "released", "recorded"))
    return {"data_label": "SYNTHETIC", "unit": "integer minor units", "reserved_minor": reserved, "released_minor": released, "recorded_minor": recorded,
            "recorded_by_slot": {k: t["recorded"] for k, t in sorted(totals.items())}}


def render_exposure(figure: Json) -> str:
    return (f"## Exposure ({figure['data_label']}; {figure['unit']})\n\n- Room still taken: {figure['recorded_minor']} minor units "
            f"(reserved {figure['reserved_minor']}, released {figure['released_minor']}; reserved minus released equals recorded)\n")
