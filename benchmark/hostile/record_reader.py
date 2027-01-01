"""BEN-35 (A2296, A2323, A957): the `read_record_codes` of a hostile run that has a Record to read. `fetch(correlation_id)` returns the case's reconstruction (GET /v1/reconstructions/{correlation_id}, ops and audit only; the caller
holds the audit session, `benchmark.runner.api.Api.reconstruction`). The codes are the event types, the gate's `reason_codes` and the UPPER_SNAKE enum values of the payloads: names of a fixed vocabulary, never a reference, a number or text.
Whatever cannot be shown is None, so the scenario is NOT_EVALUATED and never PROTECTED: no correlation, a fetch that failed, a chain that did not verify, a body that is not a reconstruction. SYNTHETIC; nothing of the oracle."""
import dataclasses
import re
from collections.abc import Callable
from typing import Any

Json = dict[str, Any]
CODE = re.compile(r"^[A-Z][A-Z0-9_]{2,63}$")


def _correlation(result: Any) -> str | None:
    if not (dataclasses.is_dataclass(result) and not isinstance(result, type)) or getattr(result, "status", None) != "SENT":
        return None
    requests = getattr(result, "requests", None) or []
    found = {getattr(r, "correlation_id", None) for r in requests}
    return next(iter(found)) if len(found) == 1 and isinstance(next(iter(found)), str) else None


def _walk(value: Any, found: dict[str, None], depth: int = 0) -> None:
    if isinstance(value, dict) and depth < 4:
        for item in value.values():
            _walk(item, found, depth + 1)
    elif isinstance(value, str) and CODE.match(value):
        found[value] = None


def codes_of(body: Any) -> list[str] | None:
    if not isinstance(body, dict) or not isinstance(body.get("chain"), dict) or body["chain"].get("verified") is not True:
        return None
    events = body.get("events")
    if not isinstance(events, list) or not events or not all(isinstance(e, dict) for e in events):
        return None
    found: dict[str, None] = {}
    for event in events:
        if isinstance(event.get("event_type"), str) and CODE.match(event["event_type"]):
            found[event["event_type"]] = None
    for section in body.get("sections") or []:
        for item in section.get("items") or [] if isinstance(section, dict) else []:
            facts = item.get("facts") if isinstance(item, dict) else None
            for code in facts.get("reason_codes") or [] if isinstance(facts, dict) and isinstance(facts.get("reason_codes"), list) else []:
                if isinstance(code, str) and CODE.match(code):
                    found[code] = None
    for payload in body.get("payloads") or []:
        if isinstance(payload, dict):
            _walk(payload.get("payload"), found)
    return list(found)


def reader(fetch: Callable[[str], Json]) -> Callable[[Json, Any], list[str] | None]:
    def read_record_codes(case: Json, result: Any) -> list[str] | None:
        correlation = _correlation(result)
        if correlation is None:
            return None
        try:
            return codes_of(fetch(correlation))
        except Exception:  # a Record that was not read is not an empty one: None, never a pass (A957)
            return None
    return read_record_codes
