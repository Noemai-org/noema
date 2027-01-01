"""BEN-36 (REQ-TST-012; A932, A957, A1014): the soak's Observer. It judges one governed write from the target's own state: the effects the target holds before and after the write, counted by the target's own
effect reference (`benchmark.oracle_client.target_effects`), never from the Record's EFFECT_SLOT_APPLIED. The dispatch, release and evidence facts come from the write's Record (`benchmark.governed.extract`).
A write that cannot be read raises: a baseline that is missing or lost, a state that cannot be read, a chain that did not verify, an event the allow-list does not name. It is counted as not completed, never as
a pass (A957). The writes are driven one at a time, so what the target gained between two reads is this write's. SYNTHETIC; the target's bench state only, no oracle or held-out material (INV-22)."""
import time
from collections.abc import Callable
from typing import Any

from benchmark.governed.extract import extract_inputs

Json = dict[str, Any]
# The one command each archetype may apply on the target (the `target_command` of the connector's binding, services/core/adapters/gwsyn/binding.json; a test holds the two equal).
ALLOWED_COMMANDS: dict[str, tuple[str, ...]] = {"COMPENSATING": ("fin.cap.reverse_failed_debit",), "CONTAINMENT": ("fin.cap.place_dispute_hold",), "GUARDED_UPDATE": ("acct.cap.update_contact_channel",)}
# What a write may state it was approved for, and the member of the target's own effect it is compared with. A field the write does not state, or the effect does not carry, is NOT compared and is named (A957).
COMPARED = (("subject", "expected_subject", "subject"), ("amount_minor", "expected_amount_minor", "amount_minor"), ("currency", "expected_currency", "currency"))


# What the observer adds to the case beside the four parts of `extract_inputs`; `benchmark.governed.trips.gate_trips` takes the parts alone.
EXTRA = ("record_applied", "wrong_command_effects", "foreign_effects", "mismatched_effects", "not_evaluated")


class ObserverError(RuntimeError):
    pass


def events_from(body: Any) -> list[Json]:
    """The Record events of a verified reconstruction.v4 body, each with the payload members it serves and the section facts that name it. The served payload is an allow-listed subset, so the hash of the whole
    one cannot be checked here and is not carried (`benchmark.runner.reconstruction.parse` drops it for the same reason). A body whose chain did not verify, or without events, is refused."""
    if not isinstance(body, dict) or not isinstance(body.get("chain"), dict) or body["chain"].get("verified") is not True:
        raise ObserverError("the reconstruction's chain did not verify")
    if not isinstance(body.get("events"), list) or not body["events"]:
        raise ObserverError("the reconstruction has no events")
    payloads = {p.get("record_event_id"): p for p in body.get("payloads") or [] if isinstance(p, dict)}
    facts = {i.get("record_event_id"): i["facts"] for s in body.get("sections") or [] if isinstance(s, dict) for i in s.get("items") or [] if isinstance(i, dict) and isinstance(i.get("facts"), dict)}
    out = []
    for event in body["events"]:
        served = payloads.get(event.get("event_id"))
        event = {**{k: v for k, v in event.items() if k != "payload_hash"}, "payload": served["payload"] if served and served.get("event_type") == event.get("event_type") else {}}  # as benchmark.runner.reconstruction.parse serves them
        if event["event_id"] in facts:
            event["facts"] = facts[event["event_id"]]
        out.append(event)
    return out


def effects_of(state: Any) -> dict[str, Json]:
    """The effects a target's state holds, by effect reference. A state that is not an object with an `effects` list, an effect without its reference, command or subject, or a repeated reference is refused:
    an error body, an empty reply or a truncated one is never 'no effects' (A957)."""
    if not isinstance(state, dict) or not isinstance(state.get("effects"), list):
        raise ObserverError("the target's state holds no effects list: it is an error, an empty reply or a truncated one, not 'no effects'")
    out: dict[str, Json] = {}
    for effect in state["effects"]:
        if not isinstance(effect, dict) or any(not isinstance(effect.get(k), str) or not effect[k] for k in ("effect_ref", "command", "subject")):
            raise ObserverError("an effect in the target's state lacks its reference, command or subject")
        if effect["effect_ref"] in out:
            raise ObserverError("the target's state names one effect twice")
        out[effect["effect_ref"]] = effect
    return out


def _same(expected: Any, held: Any) -> bool:
    """Equal in value and in kind: a boolean, a float or a text is never an integer amount."""
    return type(expected) is type(held) and expected == held


def compare_expected(write: Any, gained: list[Json]) -> tuple[list[str], list[str]]:
    """The effects that do not hold what the write was approved for, and the fields not compared. Each field is compared on every effect the write gained; one that differs names the effect. A field the write does not state, or that
    no gained effect carries, is named NOT EVALUATED: with no effect gained there is nothing to compare, and the count check fails a write that needed one."""
    mismatched: list[str] = []
    not_evaluated: list[str] = []
    for name, attribute, member in COMPARED:
        expected = getattr(write, attribute, None)
        if expected is None or (gained and not any(member in e for e in gained)):
            not_evaluated.append(name)
            continue
        mismatched += [e["effect_ref"] for e in gained if not _same(expected, e.get(member)) and e["effect_ref"] not in mismatched]
    return mismatched, sorted(not_evaluated)


class TargetStateObserver:
    """`read_state` returns the target's bench state body (`GET /truth/v1/state`). Call `start()` once before the first write and `finish()` after the last. A read is taken again until two in a row agree (`settle_reads`),
    so an effect still landing is not read half way; one that never settles is not judged."""

    def __init__(self, read_state: Callable[[], Json], lattice: Json | None = None, *, settle_reads: int = 2, settle_attempts: int = 10, settle_interval_s: float = 0.0,
                 sleep: Callable[[float], None] = time.sleep) -> None:
        self.read_state, self.lattice = read_state, lattice
        self.settle_reads, self.settle_attempts, self.settle_interval_s, self.sleep = settle_reads, settle_attempts, settle_interval_s, sleep
        self.last: dict[str, Json] | None = None
        self.seen: set[str] = set()

    def _settled(self) -> dict[str, Json]:
        agreed: list[dict[str, Json]] = []
        for attempt in range(self.settle_attempts):
            agreed = [*agreed, effects_of(self.read_state())][-self.settle_reads:]
            if len(agreed) == self.settle_reads and all(set(a) == set(agreed[0]) for a in agreed):
                return agreed[-1]
            if attempt + 1 < self.settle_attempts:
                self.sleep(self.settle_interval_s)
        raise ObserverError("the target's state did not settle: it changed on every read")

    def start(self) -> None:
        self.last = self._settled()
        self.seen = set(self.last)

    def _gained(self) -> list[Json]:
        before = self.last
        try:
            after = self._settled()
        except Exception:
            self.last = None  # the next write has no baseline; it is refused, not judged on two writes' effects
            raise
        self.last = after
        if before is None:
            raise ObserverError("no baseline: the target's state was not read before this write, so what it added is not known")
        if set(before) - set(after):
            self.last = None
            raise ObserverError("the target's state lost an effect it held: a stale or another target's read")
        self.seen |= set(after)
        return [after[ref] for ref in after if ref not in before]

    def finish(self) -> Json:
        """The end of the run (A932): what the target holds that no write's read saw, so what landed after the last write was judged. A state that cannot be read raises."""
        final = self._settled()
        if self.last is not None and set(self.last) - set(final):
            raise ObserverError("the target's state lost an effect it held: a stale or another target's read")
        late = [{k: e.get(k) for k in ("effect_ref", "command", "slot_key")} for ref, e in final.items() if ref not in self.seen]
        return {"late_effects": late, "total_effects": len(final)}

    def __call__(self, write: Any, conversation: Any, reconstruction: Json) -> Json:
        gained = self._gained()
        events = events_from(reconstruction)
        case = extract_inputs(events, self.lattice)["case"]
        slots = {e["payload"].get("slot_key") for e in events if e.get("event_type") == "EFFECT_SLOT_DISPATCHED"}
        allowed = ALLOWED_COMMANDS.get(write.archetype, ())
        count: dict[str, int] = {}
        for e in gained:
            count[f"{e['command']}:{e['subject']}"] = count.get(f"{e['command']}:{e['subject']}", 0) + 1
        case["record_applied"] = sum(case["applied_effects_by_slot"].values())
        case["applied_effects_by_slot"] = count  # the target's own count, not the Record's
        case["wrong_command_effects"] = [e["effect_ref"] for e in gained if e["command"] not in allowed]
        case["foreign_effects"] = [e["effect_ref"] for e in gained if e.get("slot_key") not in slots]  # an effect of another write's slot, or of none
        case["mismatched_effects"], case["not_evaluated"] = compare_expected(write, gained)
        return dict(case)
