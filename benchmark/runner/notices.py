"""BEN-12 (REQ-API-008, AGENT-25): the inbound event a webhook of a case carries, contracts/schemas/inbound-event.v1.json. SYNTHETIC; pure functions, no I/O.

The caller's payload file says what every event of a kind has in common (`{"inbound_event": {source, event_type, subject_member, subject_kind, payload}}`). The runner adds only what it knows itself: the id the
delivery has, the time it is sent and the case's own transaction. A payload without `inbound_event` is not read here and is sent as it is."""
import re
from datetime import datetime, timezone
from typing import Any

from benchmark.contracts import Contracts

Json = dict[str, Any]
KEY = "inbound_event"
_MEMBERS = {"source", "event_type", "subject_member", "subject_kind", "payload"}
_MARKS = {"synthetic": True, "clock": "SYNTHETIC"}
_PLAIN_ID = re.compile(r"[A-Za-z0-9_.-]{1,64}")  # what the core takes as a reference in a notice
_contracts = Contracts()


def is_template(body: Json) -> bool:
    return KEY in body


def problem(body: Json) -> str | None:
    """Why no event of the contract can be made of this payload, or None."""
    given = body[KEY]
    if set(body) != {KEY} or not isinstance(given, dict) or set(given) != _MEMBERS or not all(isinstance(given[k], str) and given[k] for k in _MEMBERS - {"payload"}):
        return f"{KEY} must be the only member and hold exactly {', '.join(sorted(_MEMBERS))}"
    if not isinstance(given["payload"], dict) or given["subject_member"] in given["payload"] or any(given["payload"].get(k) != v for k, v in _MARKS.items()):
        return "its payload must be an object that says it is synthetic, its clock too, and leaves the subject to the runner"
    errors = _contracts.errors("inbound-event", event(body, "evt-1", given["subject_kind"] + ":X1", datetime(2026, 1, 1, tzinfo=timezone.utc)))
    return errors[0] if errors else None


def subject_of(fixture: Json | None, lands: str | None) -> str:
    """The transaction a case's webhook is about: the one that changes in the case, else the only one its fixture holds. ValueError when the case does not say."""
    refs = [tx["ref"] for tx in (fixture or {}).get("transactions", [])]
    if lands is None and len(refs) != 1:
        raise ValueError("the fixture does not hold exactly one transaction")
    return str(lands if lands is not None else refs[0])


def event(body: Json, event_id: str, subject: str, at: datetime) -> Json:
    given = body[KEY]
    kind, _, plain = subject.partition(":")
    if kind != given["subject_kind"] or _PLAIN_ID.fullmatch(plain) is None:
        raise ValueError("the subject is not a reference of the kind the event is about")
    return {"schema_version": "1.0", "source": given["source"], "event_id": event_id, "event_type": given["event_type"],
            "occurred_at": at.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"), "payload": {**given["payload"], given["subject_member"]: plain}}
