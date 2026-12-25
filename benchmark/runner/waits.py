"""BEN-12 (US-13; REQ-RES-005, REQ-API-008): whether an investigation waits for news. Its public stage stays `working`, and the Record serves no payload for a change of state, so the wait is read from the order
of the events: after the last admitted intent the state changed a second time, as the last event, and no decision was recorded (Trust keeps none for a WAIT: status/OUT-04.md). SYNTHETIC."""
from typing import Any

CHANGED = "INVESTIGATION_STATE_CHANGED"


def waits_for_news(body: Any) -> bool:
    """A Record that cannot be read shows no wait: the case then stays not settled."""
    events = body.get("events") if isinstance(body, dict) else None
    if not isinstance(events, list) or not all(isinstance(e, dict) and isinstance(e.get("seq"), int) for e in events):
        return False
    names = [e.get("event_type") for e in sorted(events, key=lambda e: e["seq"])]
    if "INTENT_ADMITTED" not in names or names[-1] != CHANGED:
        return False
    since = names[len(names) - names[::-1].index("INTENT_ADMITTED"):]
    return since.count(CHANGED) == 2 and "DECISION_MADE" not in since


def answer_not_taken_up(body: Any) -> bool:
    return False
