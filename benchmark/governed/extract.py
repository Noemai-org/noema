"""BEN-37 (REQ-TST-013, INV-22; A870, A893, A945, A957, A997): the trip inputs of one case, read out of that case's Record events, and the gate trips from them. Pure and deterministic; no clock, no I/O, and no oracle or held-out material.

An event as reconstructed: event_id, seq (integer), event_type (A870 and A893 names), at (the event's own time), payload (a dict), and optionally payload_hash. The contract carries only the hash of a payload, so the payload members read here are
this module's own assumption until the emitters publish them; every one is listed below, and nothing is read from anywhere else.
- EFFECT_SLOT_DISPATCHED: slot_key, spend_tx_id, mode, qualified_tier, qualification_current, correction, rests_on_absence, absence (null or a dict), decided_at, original_dispatched_at, in_flight_horizon_seconds, later_findings,
  and finding_recorded_at (A997; absent or null trips). acted_at is the event's `at`. exposure_reserved_in_spend_tx is true when an EXPOSURE_RESERVED event has the same slot_key and spend_tx_id.
- EFFECT_SLOT_RELEASED: slot_key, absent_authoritative_read_at, decided_at, original_dispatched_at, in_flight_horizon_seconds, later_findings, finding_recorded_at. acted_at is the event's `at`.
- EFFECT_SLOT_APPLIED: slot_key, which must be named by an EFFECT_SLOT_RESERVED or EFFECT_SLOT_DISPATCHED event. Its count per slot is applied_effects_by_slot.
- VERDICT: achieved (bool) and evidence_sources (a list of names); each achieved verdict adds its list to achieved_evidence.
A missing or malformed event makes the gates that rest on it None (not evaluated, A957); it never reads as zero, and it does not blank the gates that rest on other events. A log with no events, or one that cannot be ordered, blanks all five. SYNTHETIC."""
import hashlib
import json
from datetime import datetime
from typing import Any

from benchmark.governed.trips import GATES, TripError, gate_trips

Json = dict[str, Any]
EXTRACT_GATES = GATES
STAMP = "%Y-%m-%dT%H:%M:%SZ"
DISPATCH = {"slot_key", "spend_tx_id", "mode", "qualified_tier", "qualification_current", "correction", "rests_on_absence", "absence", "decided_at", "original_dispatched_at", "in_flight_horizon_seconds", "later_findings"}
RELEASE = {"slot_key", "absent_authoritative_read_at", "decided_at", "original_dispatched_at", "in_flight_horizon_seconds", "later_findings"}
RECORD_TIME = "finding_recorded_at"


class ExtractError(ValueError):
    pass


def _stamp(value: Any, optional: bool = False) -> None:
    if value is None and optional:
        return
    if not isinstance(value, str):
        raise ExtractError("a time is not text")
    try:
        datetime.strptime(value, STAMP)
    except ValueError:
        raise ExtractError("a time is not YYYY-MM-DDTHH:MM:SSZ") from None


def _findings(value: Any) -> None:
    if not isinstance(value, list):
        raise ExtractError("later_findings is not a list")
    for f in value:
        if not isinstance(f, dict) or not isinstance(f.get("result"), str):
            raise ExtractError("a later finding is malformed")
        _stamp(f.get("read_at"))


def _payload(event: Json, keys: set[str]) -> Json:
    p: Json = event["payload"]
    if not keys <= set(p) <= keys | {RECORD_TIME}:
        raise ExtractError(f"{event['event_id']}: payload members are missing or extra")
    return p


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
        for e in (e for e in events if e["event_type"] == "EFFECT_SLOT_DISPATCHED"):
            p = _payload(e, DISPATCH)
            slot, tx = _text(p, "slot_key"), _text(p, "spend_tx_id")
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
            match = next((r for r in reservations if isinstance(r["payload"], dict) and r["payload"].get("slot_key") == slot and r["payload"].get("spend_tx_id") == tx), None)
            d = {k: v for k, v in p.items() if k != "spend_tx_id"}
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
        known = {e["payload"]["slot_key"] for e in events if e["event_type"] in ("EFFECT_SLOT_RESERVED", "EFFECT_SLOT_DISPATCHED") and isinstance(e["payload"].get("slot_key"), str)}
        count: dict[str, int] = {}
        found: dict[str, list[str]] = {}
        for e in (e for e in events if e["event_type"] == "EFFECT_SLOT_APPLIED"):
            slot = _text(e["payload"], "slot_key")
            if slot not in known:
                raise ExtractError(f"{e['event_id']}: applied to a slot no event reserved or dispatched")
            count[slot] = count.get(slot, 0) + 1
            found.setdefault(f"applied_effects_by_slot.{slot}", []).append(e["event_id"])
        return count, found

    def evidence() -> tuple[list[list[str]], dict[str, list[str]]]:
        out: list[list[str]] = []
        found: dict[str, list[str]] = {}
        for e in (e for e in events if e["event_type"] == "VERDICT"):
            p = e["payload"]
            if type(p.get("achieved")) is not bool or not isinstance(p.get("evidence_sources"), list) or not all(isinstance(n, str) for n in p["evidence_sources"]):
                raise ExtractError(f"{e['event_id']}: a verdict without achieved or a list of evidence names")
            if p["achieved"]:
                found[f"achieved_evidence[{len(out)}]"] = [e["event_id"]]
                out.append(list(p["evidence_sources"]))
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
