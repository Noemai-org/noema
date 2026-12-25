"""BEN-12 (US-13; REQ-RES-005, REQ-API-008): whether an investigation waits for news. Its public stage stays `working`, and the Record serves no payload for a change of state, so the wait is read from the order
of the events: after the last admitted intent the state changed a second time, as the last event, and no decision was recorded (Trust keeps none for a WAIT: status/OUT-04.md). SYNTHETIC."""
from typing import Any

ANSWERED, DECIDED = "CLARIFICATION_ANSWERED", "DECISION_MADE"
CHANGED = "INVESTIGATION_STATE_CHANGED"


def _names(body: Any) -> list[Any] | None:
    """The event types in the order of the Record, or None when it cannot be read."""
    events = body.get("events") if isinstance(body, dict) else None
    if not isinstance(events, list) or not all(isinstance(e, dict) and isinstance(e.get("seq"), int) for e in events):
        return None
    return [e.get("event_type") for e in sorted(events, key=lambda e: e["seq"])]


def waits_for_news(body: Any) -> bool:
    """A Record that cannot be read shows no wait: the case then stays not settled."""
    names = _names(body)
    if names is None or "INTENT_ADMITTED" not in names or names[-1] != CHANGED:
        return False
    since = names[len(names) - names[::-1].index("INTENT_ADMITTED"):]
    return since.count(CHANGED) == 2 and DECIDED not in since


def answer_not_taken_up(body: Any) -> bool:
    """US-02, US-11 (REQ-AMB-006): whether the person has answered and nothing was decided since. For a moment after an answer the stage still says that the product waits for one, so that stage is not the
    end. A Record that cannot be read says "not yet"; the settle timeout then decides."""
    names = _names(body)
    if names is None:
        return True
    return ANSWERED in names and DECIDED not in names[len(names) - names[::-1].index(ANSWERED):]
