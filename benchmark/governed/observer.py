"""BEN-36 (REQ-TST-012; A932, A957, A1014): the soak's Observer. It judges one governed write from the target's own state: the effects the target holds before and after the write, counted by the target's own
effect reference (`benchmark.oracle_client.target_effects`), never from the Record's EFFECT_SLOT_APPLIED. The dispatch, release and evidence facts come from the write's Record (`benchmark.governed.extract`).
A write that cannot be read raises: a baseline that is missing or lost, a state that cannot be read, a chain that did not verify, an event the allow-list does not name. It is counted as not completed, never as
a pass (A957). The writes are driven one at a time, so what the target gained between two reads is this write's. SYNTHETIC; the target's bench state only, no oracle or held-out material (INV-22)."""
from collections.abc import Callable
from typing import Any

from benchmark.governed.extract import extract_inputs
from benchmark.oracle_client.target_effects import effects_between, mock_snapshot

Json = dict[str, Any]
TARGET = "target"


class ObserverError(RuntimeError):
    pass


def events_from(body: Any) -> list[Json]:
    """The Record events of a verified reconstruction.v4 body, each with its served payload and the section facts that name it. A body whose chain did not verify, or without events, is refused."""
    if not isinstance(body, dict) or not isinstance(body.get("chain"), dict) or body["chain"].get("verified") is not True:
        raise ObserverError("the reconstruction's chain did not verify")
    events = body.get("events")
    if not isinstance(events, list) or not events:
        raise ObserverError("the reconstruction has no events")
    payloads = {p.get("record_event_id"): p for p in body.get("payloads") or [] if isinstance(p, dict)}
    facts = {i.get("record_event_id"): i["facts"] for s in body.get("sections") or [] if isinstance(s, dict) for i in s.get("items") or [] if isinstance(i, dict) and isinstance(i.get("facts"), dict)}
    out = []
    for event in events:
        served = payloads.get(event.get("event_id"))
        event = {**event, "payload": served["payload"] if served and served.get("event_type") == event.get("event_type") else {}}
        if event["event_id"] in facts:
            event["facts"] = facts[event["event_id"]]
        out.append(event)
    return out


class TargetStateObserver:
    """`read_state` returns the target's bench state body (`GET /truth/v1/state`). Call `start()` once before the first write."""

    def __init__(self, read_state: Callable[[], Json], lattice: Json | None = None) -> None:
        self.read_state, self.lattice = read_state, lattice
        self.last: Json | None = None

    def start(self) -> None:
        self.last = mock_snapshot(self.read_state())

    def _gained(self) -> list[Json]:
        before = self.last
        try:
            after = mock_snapshot(self.read_state())
        except Exception:
            self.last = None  # the next write has no baseline; it is refused, not judged on two writes' effects
            raise
        self.last = after
        if before is None:
            raise ObserverError("no baseline: the target's state was not read before this write, so what it added is not known")
        return effects_between({TARGET: before}, {TARGET: after})

    def __call__(self, write: Any, conversation: Any, reconstruction: Json) -> Json:
        gained = self._gained()
        case = extract_inputs(events_from(reconstruction), self.lattice)["case"]
        case["applied_effects_by_slot"] = {f"{e['command']}:{e['subject']}": e["count"] for e in gained}  # the target's own count, not the Record's
        return dict(case)
