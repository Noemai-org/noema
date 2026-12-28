"""BEN-12 (A1869, A2043; US-05, US-21; INV-04, INV-07): which request is waiting for a person. Under A1869 and A2043 an investigation whose handoff no write opened stays open until an operator opens the handoff.
That is the end of a second request about a matter that already has a case, and of a handoff for want of evidence. A run has a simulated operator for it. An opening is a person's act and never a write. SYNTHETIC."""
from typing import Any

from benchmark.governed.handoff import RecordError, handoffs, matters

Json = dict[str, Any]
OPENED_BY = "the simulated operator (SYNTHETIC)"
TRIED = frozenset({"GRANT_SPENT", "DISPATCH_ATTEMPTED"})  # a write was begun: its outcome is waited for, never replaced by a person's opening


def _in_flight(events: list[Json]) -> bool:
    """Whether a write was begun, or is still allowed. A grant that was voided unspent can never be used (INV-03), so it holds nothing up."""
    live: set[Any] = set()
    for event in events:
        if event.get("event_type") == "GRANT_ISSUED":
            live.add(event.get("object_ref"))
        elif event.get("event_type") == "GRANT_VOIDED":
            live.discard(event.get("object_ref"))
    return bool(live) or any(e.get("event_type") in TRIED for e in events)


def write_begun(body: Any) -> bool:
    """Whether the Record shows a write that was allowed and not voided, or begun. A Record that cannot be read shows one: nothing is opened on a body that cannot be judged."""
    if not isinstance(body, dict) or not isinstance(body.get("events"), list):
        return True
    return _in_flight([e for e in body["events"] if isinstance(e, dict)])


def _steps(body: Json) -> set[Any]:
    """The decisions about one step of a handoff's own case: each names the decision it follows (A1291), so it is not a later decision about the matter."""
    items = [i for s in body["sections"] if s.get("kind") == "DECISION" for i in s["items"]]
    return {i.get("record_event_id") for i in items if i["facts"].get("disposition_decision_id")}


def waits_for_a_person(body: Any) -> bool:
    """Whether the Record shows one matter handed off, as its last decision, and no write that is allowed or was begun. A Record that cannot be read waits for nothing: the case then stays not settled."""
    try:
        found = handoffs(body)
    except RecordError:
        return False
    if len(matters(found)) != 1:
        return False
    events = sorted((e for e in body["events"] if isinstance(e, dict)), key=lambda e: int(e["seq"]))
    steps = _steps(body)
    decided = [e.get("event_id") for e in events if e.get("event_type") == "DECISION_MADE" and e.get("event_id") not in steps]
    return decided[-1] == found[-1][1]["event_id"] and not _in_flight(events)


def opened(correlation_id: str, handoff_ref: str) -> Json:
    """What the run says of one opening."""
    return {"correlation_id": correlation_id, "handoff_ref": handoff_ref, "opened_by": OPENED_BY, "counted_as_a_write": False}
