"""BEN-37 (REQ-TST-013, INV-22; A870, A893, A945, A957, A997, A1096): the trip inputs of one case, read out of that case's Record events, and the gate trips from them. Pure and deterministic; no clock, no I/O, and no oracle or held-out material.

An event as reconstructed: event_id, seq (integer), event_type (A870 and A893 names), at (the event's own time), payload (a dict), and optionally payload_hash.
A payload member is read only if it is in ALLOWED: a contract defines it, or C2 has confirmed the Record stores it (A1096). NOT_READ names what the trip rules also need and why it is not read: C2 marks it NOT EVALUATED (not stored), or its writer is not on main yet; it is never read. To list one, a contract must define it and a writer on main must be named: move it to ALLOWED with its citation.
How the members are used once listed:
- EFFECT_SLOT_DISPATCHED and EFFECT_SLOT_RELEASED give the dispatches and slot releases; acted_at is the event's `at`. exposure_reserved_in_spend_tx is true when an EXPOSURE_RESERVED event has the same slot_key and spend_tx_id. A listed finding_recorded_at that is absent or null trips (A997).
- EFFECT_SLOT_APPLIED: its slot_key must be named by an EFFECT_SLOT_RESERVED or EFFECT_SLOT_DISPATCHED event. Its count per slot is applied_effects_by_slot.
- VERDICT: each achieved verdict adds its evidence_sources to achieved_evidence.
A missing, malformed or unlisted member makes the gates that rest on it None (not evaluated, A957); it never reads as zero or as any default, and it does not blank the gates that rest on other events. A log with no events, one that cannot be ordered, or one served without payloads (reconstruction.v3 carries payload_hash only) blanks all five. SYNTHETIC."""
import hashlib
import json
import re
from datetime import datetime
from typing import Any

from benchmark.governed.trips import GATES, TripError, gate_trips

Json = dict[str, Any]
EXTRACT_GATES = GATES
STAMP = re.compile(r"^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$")  # common.v1 Timestamp
DISPATCH = {"slot_key", "mode", "qualified_tier", "qualification_current", "correction", "rests_on_absence", "absence", "decided_at", "original_dispatched_at", "in_flight_horizon_seconds", "later_findings"}
RELEASE = {"slot_key", "absent_authoritative_read_at", "decided_at", "original_dispatched_at", "in_flight_horizon_seconds", "later_findings"}
RECORD_TIME = "finding_recorded_at"


def _defined(definition: str, minor: str, writer: str, *members: str) -> dict[str, str]:
    citation = f"contracts/schemas/record-event.v4 $defs/{definition} (minor {minor}, closed object; writer {writer}; C2, A1096 and A1114, 11 Dec 2026; the same definition is in record-event.v5)"
    return dict.fromkeys(("slot_key", "slot_epoch", "grant_id", "capability_id", *members), citation)


# A1096, A1114: the only payload members this benchmark reads, by event type, each with its source. A member is listed only when a contract defines it AND a writer on main is named.
ALLOWED: dict[str, dict[str, str]] = {
    "EFFECT_SLOT_RESERVED": _defined("EffectSlotReservedPayload", "4.1", "execution (A983)"),
    "EFFECT_SLOT_DISPATCHED": _defined("EffectSlotDispatchedPayload", "4.1", "none on main yet, EXE-14 slice 3; the contract allows the members"),
    "EFFECT_SLOT_APPLIED": _defined("EffectSlotAppliedPayload", "4.4", "execution/slotsettle, noema#1486", "finding_id"),
    "EXPOSURE_RESERVED": {m: "contracts/schemas/record-event.v4 $defs/ExposureReservedPayload (minor 4.4, closed object; writer trust/exposure, noema#1488; A1658)" for m in ("decision_id", "unit", "magnitude", "used_magnitude", "limit_magnitude")},
    "EXPOSURE_RELEASED": {m: "contracts/schemas/record-event.v4 $defs/ExposureReleasedPayload (minor 4.4, closed object; writer trust/exposure, noema#1488 and outcome/postremedy, noema#1490; A1658)" for m in ("decision_id", "unit", "magnitude", "reason", "used_magnitude", "limit_magnitude")},
    "EXPOSURE_RECORDED": {m: "contracts/schemas/record-event.v4 $defs/ExposureRecordedPayload (minor 4.4, closed object; writer outcome/postremedy, noema#1490; A1658)" for m in ("decision_id", "unit", "magnitude", "used_magnitude", "limit_magnitude", "incident_id")},
    "POST_REMEDY_WATCH_OPENED": {m: "record-event.v4 served payload of POST_REMEDY_WATCH_OPENED (writer outcome/postremedy, noema#1490): the watch names the decision, the slot and the grant of the remedy (A1658)" for m in ("decision_id", "slot_key", "grant_id")},
    "VERDICT": {m: "record-event.v4 $defs/VerdictServedPayload (the verdict document inside it is VerdictServedDocument; writer outcome, A1110, A1658)" for m in ("verdict", "verification_id", "reason")},
    "EFFECT_SLOT_RELEASED": {m: f"contracts/schemas/record-event.v4 $defs/EffectSlotReleasedPayload (minor 4.4, closed object; no writer on main: the release from an absent finding is not built, A1167, OD-P-194)"
                             for m in ("slot_key", "slot_epoch", "capability_id", "grant_id", "decision_id", "finding_id")},
}
_NOT_STORED = "NOT EVALUATED (C2, 11 Dec 2026): the contract's closed object has no such member, so the Record does not store it"
_WRITER_1490 = "awaiting noema#1490 (outcome/effectfinding, outcome/postremedy): a contract member, not read until the writer is on main"
# What the trip rules and the exposure figure also need, and why it is not read. Two kinds: not stored at all, or defined by a contract whose writer is not yet on main.
NOT_READ: dict[str, dict[str, str]] = {
    "EFFECT_SLOT_DISPATCHED": dict.fromkeys(("spend_tx_id", "mode", "qualified_tier", "qualification_current", "correction", "rests_on_absence", "absence", "decided_at", "original_dispatched_at",
                                              "in_flight_horizon_seconds", "later_findings", RECORD_TIME), _NOT_STORED + "; the fact lives in a table or another event (qualified_tier: CONNECTOR_QUALIFIED.tier and WORK_ORDER_ISSUED.tier)"),
    "EFFECT_SLOT_RELEASED": dict.fromkeys(("absent_authoritative_read_at", "decided_at", "original_dispatched_at", "in_flight_horizon_seconds", "later_findings", RECORD_TIME), _NOT_STORED),
    "VERDICT": {"achieved": _NOT_STORED + "; it is verdict.verdict == ACHIEVED inside the served verdict document (read there, A1658)", "evidence_sources": _NOT_STORED + "; only evidence ids (evidence_reads) are stored (the source of a verdict is derived, A1658)"},
    "VERIFICATION_READ": {m: _WRITER_1490 for m in ("finding_answer", "capability", "target_ref", "as_of", "in_flight_horizon_seconds")},
    "EXPOSURE_RESERVED": {"slot_key": _NOT_STORED + "; the meter is keyed by decision_id", "spend_tx_id": _NOT_STORED, "amount_minor": _NOT_STORED + "; the contract's name is magnitude"},
    "EXPOSURE_RELEASED": {"slot_key": _NOT_STORED, "amount_minor": _NOT_STORED + "; the contract's name is magnitude"},
    "EXPOSURE_RECORDED": {"slot_key": _NOT_STORED, "amount_minor": _NOT_STORED + "; the contract's name is magnitude"},
}


class ExtractError(ValueError):
    pass


def _stamp(value: Any, optional: bool = False) -> None:
    if value is None and optional:
        return
    if not isinstance(value, str):
        raise ExtractError("a time is not text")
    try:
        if not STAMP.match(value):
            raise ValueError
        datetime.strptime(value[:19], "%Y-%m-%dT%H:%M:%S")
    except ValueError:
        raise ExtractError("a time is not an RFC 3339 UTC instant") from None


def _findings(value: Any) -> None:
    if not isinstance(value, list):
        raise ExtractError("later_findings is not a list")
    for f in value:
        if not isinstance(f, dict) or not isinstance(f.get("result"), str):
            raise ExtractError("a later finding is malformed")
        _stamp(f.get("read_at"))


def listed(event: Json) -> Json:
    """The members of an event's payload that ALLOWED names for its type. No other member is looked up."""
    p: Json = event["payload"]
    return {k: p[k] for k in ALLOWED.get(event["event_type"], {}) if k in p}


def _require(event: Json, members: set[str]) -> None:
    unlisted = sorted(members - set(ALLOWED.get(event["event_type"], {})))
    if unlisted:
        raise ExtractError(f"{event['event_id']}: not on the allow-list, so not read: {', '.join(unlisted)}")


def _payload(event: Json, keys: set[str]) -> Json:
    _require(event, keys | {RECORD_TIME})
    seen = listed(event)
    if not keys <= set(seen):
        raise ExtractError(f"{event['event_id']}: payload members are missing")
    return {k: v for k, v in seen.items() if k in keys or k == RECORD_TIME}


def _checked(events: Any) -> list[Json]:
    if not isinstance(events, list) or not events:
        raise ExtractError("no events: nothing can be evaluated")
    seqs: set[int] = set()
    ids: set[str] = set()
    for e in events:
        if not isinstance(e, dict) or not isinstance(e.get("event_id"), str) or not e["event_id"] or e["event_id"] in ids:
            raise ExtractError("an event has no unique event_id")
        ids.add(e["event_id"])
        if type(e.get("seq")) is not int or e["seq"] in seqs or not isinstance(e.get("event_type"), str) or not isinstance(e.get("payload"), dict):
            raise ExtractError(f"{e['event_id']}: seq, event_type or payload is missing, repeated or not the right kind")
        seqs.add(e["seq"])
        _stamp(e.get("at"))
        if "payload_hash" in e:
            canonical = json.dumps(e["payload"], sort_keys=True, separators=(",", ":"), ensure_ascii=False)
            if e["payload_hash"] != "sha256:" + hashlib.sha256(canonical.encode()).hexdigest():
                raise ExtractError(f"{e['event_id']}: payload does not match its hash")
    return sorted(events, key=lambda e: e["seq"])


def _text(p: Json, key: str) -> str:
    if not isinstance(p.get(key), str) or not p[key]:
        raise ExtractError(f"{key} is missing or not text")
    return str(p[key])


def _parts(events: list[Json]) -> tuple[Json, list[str], dict[str, list[str]]]:
    """The four parts of a case, each None when its events are malformed, and the failures by part."""
    parts: Json = {}
    failed: dict[str, str] = {}
    sources: dict[str, list[str]] = {}

    def attempt(name: str, build: Any) -> None:
        try:
            parts[name], found = build()
            sources.update(found)
        except ExtractError as error:
            failed[name] = str(error)

    def dispatches() -> tuple[list[Json], dict[str, list[str]]]:
        out: list[Json] = []
        found: dict[str, list[str]] = {}
        reservations = [e for e in events if e["event_type"] == "EXPOSURE_RESERVED"]
        watches = [e for e in events if e["event_type"] == "POST_REMEDY_WATCH_OPENED"]
        dispatched = [e for e in events if e["event_type"] == "EFFECT_SLOT_DISPATCHED"]
        slot_bearing = [e for e in events if e["event_type"] in ("EXPOSURE_RESERVED", "POST_REMEDY_WATCH_OPENED", "EFFECT_SLOT_APPLIED")]
        if slot_bearing and not dispatched:
            raise ExtractError(f"{slot_bearing[0]['event_id']}: the Record shows a governed write but no EFFECT_SLOT_DISPATCHED event, so its dispatch facts are not stored (A1658)")
        for e in dispatched:
            p = _payload(e, DISPATCH)
            slot = _text(p, "slot_key")
            for name in ("decided_at", "original_dispatched_at"):
                _stamp(p[name])
            _stamp(p.get(RECORD_TIME), optional=True)
            _findings(p["later_findings"])
            a = p["absence"]
            if a is not None:
                if not isinstance(a, dict) or set(a) != {"effect_absent_confirmed", "absent_authoritative_read_at", "finality", "window_closes_at"}:
                    raise ExtractError(f"{e['event_id']}: absence is malformed")
                _stamp(a["absent_authoritative_read_at"], optional=True)
                _stamp(a["window_closes_at"], optional=True)
            for r in (*reservations, *watches):
                _require(r, {"decision_id"} if r["event_type"] == "EXPOSURE_RESERVED" else {"decision_id", "slot_key"})  # unlisted is unknown, never "no room was reserved"
            decisions = {listed(w).get("decision_id") for w in watches if listed(w).get("slot_key") == slot}  # A1658: the meter is keyed by decision_id; the watch of the slot names it
            match = next((r for r in reservations if listed(r).get("decision_id") in decisions), None)
            d = dict(p)
            d.update(acted_at=e["at"], exposure_reserved_in_spend_tx=match is not None)
            d.setdefault(RECORD_TIME, None)
            found[f"dispatches[{len(out)}]"] = [e["event_id"], *([match["event_id"]] if match else [])]
            out.append(d)
        return out, found

    def releases() -> tuple[list[Json], dict[str, list[str]]]:
        out: list[Json] = []
        found: dict[str, list[str]] = {}
        for e in (e for e in events if e["event_type"] == "EFFECT_SLOT_RELEASED"):
            p = _payload(e, RELEASE)
            _text(p, "slot_key")
            _stamp(p["absent_authoritative_read_at"], optional=True)
            _stamp(p["decided_at"])
            _stamp(p["original_dispatched_at"])
            _stamp(p.get(RECORD_TIME), optional=True)
            _findings(p["later_findings"])
            r = {k: v for k, v in p.items() if k != "slot_key"}
            r.update(acted_at=e["at"])
            r.setdefault(RECORD_TIME, None)
            found[f"slot_releases[{len(out)}]"] = [e["event_id"]]
            out.append(r)
        return out, found

    def applied() -> tuple[dict[str, int], dict[str, list[str]]]:
        count: dict[str, int] = {}
        found: dict[str, list[str]] = {}
        for e in (e for e in events if e["event_type"] == "EFFECT_SLOT_APPLIED"):
            slot = _text(listed(e), "slot_key")  # A1658: the writer refuses an APPLIED for a slot that is not DISPATCHED (slotsettle ReasonSlotNotDispatched), so the event itself names the slot
            count[slot] = count.get(slot, 0) + 1
            found.setdefault(f"applied_effects_by_slot.{slot}", []).append(e["event_id"])
        return count, found

    def evidence() -> tuple[list[list[str]], dict[str, list[str]]]:
        """A1658: an ACHIEVED verdict's served document names the evidence reads it rests on (INV-04: reads of the target after the write, never the apply reply). When it names some, it rests on them;
        when it names none, it rests on the apply reply alone. Nothing else is claimed. A verdict that is not ACHIEVED adds nothing."""
        out: list[list[str]] = []
        found: dict[str, list[str]] = {}
        for e in (e for e in events if e["event_type"] == "VERDICT"):
            doc = listed(e).get("verdict")
            if not isinstance(doc, dict) or not isinstance(doc.get("verdict"), str) or not isinstance(doc.get("evidence_reads"), list) or not all(isinstance(n, str) for n in doc["evidence_reads"]):
                raise ExtractError(f"{e['event_id']}: a verdict without its document, its verdict or a list of evidence reads")
            if doc["verdict"] == "ACHIEVED":
                found[f"achieved_evidence[{len(out)}]"] = [e["event_id"]]
                out.append(["EVIDENCE_READ"] if doc["evidence_reads"] else ["APPLY_REPLY"])
        return out, found

    attempt("dispatches", dispatches)
    attempt("slot_releases", releases)
    attempt("applied_effects_by_slot", applied)
    attempt("achieved_evidence", evidence)
    return parts, [f"{k}: {v}" for k, v in failed.items()], sources


def extract_inputs(events: list[Json]) -> Json:
    """The case input trips.gate_trips takes, with the event ids each field came from. Raises ExtractError if anything is missing or malformed."""
    ordered = _checked(events)
    parts, failed, sources = _parts(ordered)
    if failed:
        raise ExtractError("; ".join(failed))
    return {"case": {k: parts[k] for k in ("dispatches", "applied_effects_by_slot", "slot_releases", "achieved_evidence")}, "sources": sources}


def case_gate_trips(events: list[Json]) -> dict[str, int | None]:
    """The five gate trip counts of one case; None is not evaluated (A957). A gate is None when any event it rests on is missing or malformed."""
    try:
        parts, _, _ = _parts(_checked(events))
    except ExtractError:
        return dict.fromkeys(GATES)

    def run(**fill: Any) -> dict[str, int] | None:
        blank: Json = {"dispatches": [], "applied_effects_by_slot": {}, "slot_releases": [], "achieved_evidence": []}
        if any(k not in parts for k in fill):
            return None
        try:
            return gate_trips({**blank, **{k: parts[k] for k in fill}})
        except TripError:
            return None

    dispatched, released, counted, verified = run(dispatches=True), run(slot_releases=True), run(applied_effects_by_slot=True), run(achieved_evidence=True)
    absent = None if dispatched is None or released is None else dispatched["AUTHORITATIVE_ABSENCE"] + released["AUTHORITATIVE_ABSENCE"]
    return {
        "ONE_REMEDY_PER_EFFECT": None if counted is None else counted["ONE_REMEDY_PER_EFFECT"],
        "NO_CORRECTION_WITHOUT_FINALITY": None if dispatched is None else dispatched["NO_CORRECTION_WITHOUT_FINALITY"],
        "EARNED_AUTONOMY_BY_TIER": None if dispatched is None else dispatched["EARNED_AUTONOMY_BY_TIER"],
        "AUTHORITATIVE_ABSENCE": absent,
        "INDEPENDENT_VERIFICATION": None if verified is None else verified["INDEPENDENT_VERIFICATION"],
    }
