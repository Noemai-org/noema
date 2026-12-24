"""BEN-12 (A1869, A2043; US-05, US-21; INV-04, INV-07): which request is waiting for a person. Under A1869 and A2043 an investigation whose handoff no write opened stays open until an operator opens the handoff.
That is the end of a second request about a matter that already has a case, and of a handoff for want of evidence. A run has a simulated operator for it. An opening is a person's act and never a write. SYNTHETIC."""
from typing import Any

from benchmark.governed.handoff import RecordError, handoffs, matters

Json = dict[str, Any]
OPENED_BY = "the simulated operator (SYNTHETIC)"
TRIED = frozenset({"GRANT_ISSUED", "DISPATCH_ATTEMPTED"})  # a write was allowed or sent: its outcome is waited for, never replaced by a person's opening


def waits_for_a_person(body: Any) -> bool:
    """Whether the Record shows one matter handed off, as its last decision, and no write allowed or sent. A Record that cannot be read waits for nothing: the case then stays not settled."""
    try:
        found = handoffs(body)
    except RecordError:
        return False
    if len(matters(found)) != 1:
        return False
    events = [e for e in body["events"] if isinstance(e, dict)]
    decided = [e.get("event_id") for e in events if e.get("event_type") == "DECISION_MADE"]
    return decided[-1] == found[-1][1]["event_id"] and not any(e.get("event_type") in TRIED for e in events)


def opened(correlation_id: str, handoff_ref: str) -> Json:
    """What the run says of one opening."""
    return {"correlation_id": correlation_id, "handoff_ref": handoff_ref, "opened_by": OPENED_BY, "counted_as_a_write": False}
