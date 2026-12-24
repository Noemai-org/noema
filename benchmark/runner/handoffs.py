"""BEN-42 (REQ-TRU-010, REQ-UI-003, REQ-BEN-002; INV-04, INV-12; A1891, A2043): the runner opens a governed ESCALATE's handoff the way an operator does, through the operator route `handoff.open`, never by writing to a
database. Here are the steps around the call: which handoff is opened, once, and the wait until the Record holds Outcome's verdict on the opening. The client of the route is `operator_route.py`. SYNTHETIC."""
from collections.abc import Callable
from typing import Any, Protocol

from benchmark.governed.handoff import RecordError, handoffs, matters, mode_problem, stands

Json = dict[str, Any]


class RouteNotAvailable(Exception):
    """The run has no operator to open a handoff with: it does not start."""


class NotOpened(Exception):
    """The route did not say that the handoff is opened. Its text is fixed words and a status, never a token or an answer's own text."""


class Opener(Protocol):
    """One authenticated operator. `open` asks the route once for one handoff of the tenant, and raises on any answer that is not an opening. It returns the reference the route knows the handoff by, which is another one when the matter was decided
    more than once; the opening itself is read from the Record, never from the answer."""

    def open(self, tenant_id: str, handoff_ref: str) -> str: ...


def verified(body: Any, ref: str) -> bool:
    """Whether the Record holds a verdict about the handoff. Who wrote it and what it follows is the rule's to judge."""
    events = body.get("events") if isinstance(body, dict) else None
    return any(isinstance(e, dict) and e.get("event_type") == "VERDICT" and e.get("object_ref") == ref for e in events or [])


def open_one(via: Opener, tenant_id: str, read: Callable[[], Any], *, timeout_s: float, poll_s: float, sleep: Callable[[float], None], now: Callable[[], float]) -> str | None:
    """Opens the case's one handoff and waits, at most `timeout_s`, for Outcome's verdict on it. Returns the reference it is known by, which must be one of the case's own decisions, or None when there is nothing to open: no handoff, more than one, one served with a mode that hands nothing off, or a
    Record that cannot be read. The rule then fails the case by the same reading; nothing is decided here: a decision served with no mode is asked for, because the route reads the mode itself, and a verdict that does not come is the rule's to see as well."""
    try:
        found = handoffs(read())
    except RecordError:
        return None
    counted = matters(found)
    if len(counted) != 1 or all("mode" in facts and mode_problem(facts) for _, _, facts in counted[0]):
        return None
    ref = via.open(tenant_id, stands(counted[0])[0])
    if ref not in [own for own, _, _ in counted[0]]:
        raise NotOpened("the route opened a handoff that is not of the case's own decisions")
    until = now() + timeout_s
    while not verified(read(), ref) and now() < until:
        sleep(poll_s)
    return ref
