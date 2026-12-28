"""BEN-37 (REQ-TST-013, INV-22; A870, A893, A945, A957, A997, A1096): the trip inputs of one case, read out of that case's Record events, and the gate trips from them. Pure and deterministic; no clock, no I/O, and no oracle or held-out material.

An event as reconstructed: event_id, seq (integer), event_type (A870 and A893 names), at (the event's own time), payload (a dict), and optionally payload_hash.
A payload member is read only if it is in ALLOWED: a contract defines it, or C2 has confirmed the Record stores it (A1096). NOT_READ names what the trip rules also need and why it is not read: C2 marks it NOT EVALUATED (not stored), or its writer is not on main yet; it is never read. To list one, a contract must define it and a writer on main must be named: move it to ALLOWED with its citation.
How the members are used once listed:
- EFFECT_SLOT_DISPATCHED (minor 4.6, A1662) gives each dispatch: the gate's mode, qualified tier and whether the qualification was current, the correction flag and whether the write rests on
  absence, as Execution recorded them in the spend transaction; acted_at is the event's `at`. Nothing else is copied onto it: the rest is joined from events already on the Record (A1662).
  decided_at is the `at` of the DECISION_MADE the dispatch names; exposure_reserved_in_spend_tx is true when an EXPOSURE_RESERVED names the same decision (A1658); later_findings are the recorded
  findings (VERIFICATION_READ finding_answer, as_of) after decided_at. For a correction, the absence is the anchor: the last STATE_RECONCILED before the decision, its classification mapped
  through the pack's effect lattice (data, the table the core loads), read at the last authoritative EVIDENCE_READ of the lattice's original source before it. The original's own statement
  of its finality is not on the Record, so the least final declaration the lattice admits for that classification is used: it can only add trips, never remove one. A dispatch that rests on
  absence (a slot epoch after the first) needs the release that opened its epoch, which has no writer on main (A1167, OD-P-194): it is NOT EVALUATED, never assumed.
- EFFECT_SLOT_RELEASED gives the slot releases; acted_at is the event's `at`. A listed finding_recorded_at that is absent or null trips (A997).
- EFFECT_SLOT_APPLIED: its slot_key must be named by an EFFECT_SLOT_RESERVED or EFFECT_SLOT_DISPATCHED event. Its count per slot is applied_effects_by_slot.
- VERDICT: each achieved verdict adds its evidence_sources to achieved_evidence. The verdict that a handoff was opened is about no write and adds nothing (of_an_opening, BEN-42).
A missing, malformed or unlisted member makes the gates that rest on it None (not evaluated, A957); it never reads as zero or as any default, and it does not blank the gates that rest on other events. A log with no events, one that cannot be ordered, or one served without payloads (reconstruction.v3 carries payload_hash only) blanks all five. SYNTHETIC."""
import hashlib
import json
import re
from datetime import datetime, timedelta
from typing import Any

from benchmark.governed.trips import GATES, TripError, _when, gate_trips

Json = dict[str, Any]
EXTRACT_GATES = GATES
STAMP = re.compile(r"^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$")  # common.v1 Timestamp
HANDOFF = re.compile(r"\Ahof_[0-9A-Za-z]{2,32}\Z")  # record-event.v4 minor 4.13, $defs/HandoffOpenedPayload
DISPATCH = {"slot_key", "decision_id", "mode", "qualified_tier", "qualification_current", "correction", "rests_on_absence"}  # minor 4.6 (A1662)
MODES = ("AUTONOMOUS", "APPROVED", "HANDOFF")
FINALITY_ORDER = ("UNDECLARED", "REVOCABLE_WITHIN", "IRREVOCABLE")  # least final first
RELEASE = {"slot_key", "absent_authoritative_read_at", "decided_at", "original_dispatched_at", "in_flight_horizon_seconds", "later_findings"}
RECORD_TIME = "finding_recorded_at"


def _defined(definition: str, minor: str, writer: str, *members: str) -> dict[str, str]:
    citation = f"contracts/schemas/record-event.v4 $defs/{definition} (minor {minor}, closed object; writer {writer}; C2, A1096 and A1114, 11 Dec 2026; the same definition is in record-event.v5)"
    return dict.fromkeys(("slot_key", "slot_epoch", "grant_id", "capability_id", *members), citation)


# A1096, A1114: the only payload members this benchmark reads, by event type, each with its source. A member is listed only when a contract defines it AND a writer on main is named.
ALLOWED: dict[str, dict[str, str]] = {
    "EFFECT_SLOT_RESERVED": _defined("EffectSlotReservedPayload", "4.1", "execution (A983)"),
    "EFFECT_SLOT_DISPATCHED": _defined("EffectSlotDispatchedPayload", "4.6", "execution/ledger spend transaction, noema#1516 (A1662)", "decision_id", "mode", "qualified_tier", "qualification_current", "correction", "rests_on_absence"),
    "EFFECT_SLOT_APPLIED": _defined("EffectSlotAppliedPayload", "4.4", "execution/slotsettle, noema#1486", "finding_id"),
    "EXPOSURE_RESERVED": {m: "contracts/schemas/record-event.v4 $defs/ExposureReservedPayload (minor 4.4, closed object; writer trust/exposure, noema#1488; A1658)" for m in ("decision_id", "unit", "magnitude", "used_magnitude", "limit_magnitude")},
    "EXPOSURE_RELEASED": {m: "contracts/schemas/record-event.v4 $defs/ExposureReleasedPayload (minor 4.4, closed object; writer trust/exposure, noema#1488 and outcome/postremedy, noema#1490; A1658)" for m in ("decision_id", "unit", "magnitude", "reason", "used_magnitude", "limit_magnitude")},
    "EXPOSURE_RECORDED": {m: "contracts/schemas/record-event.v4 $defs/ExposureRecordedPayload (minor 4.4, closed object; writer outcome/postremedy, noema#1490; A1658)" for m in ("decision_id", "unit", "magnitude", "used_magnitude", "limit_magnitude", "incident_id")},
    "POST_REMEDY_WATCH_OPENED": {m: "record-event.v4 served payload of POST_REMEDY_WATCH_OPENED (writer outcome/postremedy, noema#1490): the watch names the decision, the slot and the grant of the remedy (A1658)" for m in ("decision_id", "slot_key", "grant_id")},
    "VERIFICATION_READ": {m: "contracts/schemas/record-event.v4 $defs/EffectFindingPayload (minor 4.5; writer outcome/effectfinding, noema#1490, on main; A1662: the recorded findings after the decision)" for m in ("finding_answer", "as_of")},
    "VERDICT": {m: "record-event.v4 $defs/VerdictServedPayload (the verdict document inside it is VerdictServedDocument; writer outcome, A1110, A1658)" for m in ("verdict", "verification_id", "reason")},
    "EFFECT_SLOT_RELEASED": {m: f"contracts/schemas/record-event.v4 $defs/EffectSlotReleasedPayload (minor 4.4, closed object; no writer on main: the release from an absent finding is not built, A1167, OD-P-194)"
                             for m in ("slot_key", "slot_epoch", "capability_id", "grant_id", "decision_id", "finding_id")},
}
# A1662: the anchor facts the reconstruction serves for an event in its sections (reconstruction.v4 `sections[].items[].facts`, keyed by record_event_id; the runner puts them on the event as `facts`).
FACTS_ALLOWED: dict[str, dict[str, str]] = {
    "STATE_RECONCILED": {"classification": "reconstruction OBSERVED_STATE item of the STATE_RECONCILED event (record/reconstruct, served to the audit principal; A1662: the anchor of a correction)"},
    "EVIDENCE_READ": {"source": "reconstruction OBSERVED_STATE item of the EVIDENCE_READ event (record/reconstruct; A1662: which source the anchor's read was of)"},
}
_NOT_STORED = "NOT EVALUATED (C2, 11 Dec 2026): the contract's closed object has no such member, so the Record does not store it"
# What the trip rules and the exposure figure also need, and why it is not read. Two kinds: not stored at all, or defined by a contract whose writer is not yet on main.
NOT_READ: dict[str, dict[str, str]] = {
    "EFFECT_SLOT_DISPATCHED": dict.fromkeys(("spend_tx_id", "absence", "decided_at", "original_dispatched_at", "in_flight_horizon_seconds", "later_findings", RECORD_TIME),
                                             _NOT_STORED + "; A1662: joined from the events already on the Record (DECISION_MADE, STATE_RECONCILED, EVIDENCE_READ, VERIFICATION_READ), never copied"),
    "EFFECT_SLOT_RELEASED": dict.fromkeys(("absent_authoritative_read_at", "decided_at", "original_dispatched_at", "in_flight_horizon_seconds", "later_findings", RECORD_TIME), _NOT_STORED),
    "VERDICT": {"achieved": _NOT_STORED + "; it is verdict.verdict == ACHIEVED inside the served verdict document (read there, A1658)", "evidence_sources": _NOT_STORED + "; only evidence ids (evidence_reads) are stored (the source of a verdict is derived, A1658)"},
    "VERIFICATION_READ": {m: "a contract member (writer outcome/effectfinding, noema#1490), not read: no gate rests on it (A1662 joins the finding's answer and its time only)" for m in ("capability", "target_ref", "in_flight_horizon_seconds")},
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


def _payload(event: Json, keys: set[str], record_time: bool = True) -> Json:
    """The listed members `keys` (and, for a release, its finding's record time) of an event's payload; a member missing from the payload or from the list is an error."""
    _require(event, keys | ({RECORD_TIME} if record_time else set()))
    seen = listed(event)
    if not keys <= set(seen):
        raise ExtractError(f"{event['event_id']}: payload members are missing")
    return {k: v for k, v in seen.items() if k in keys or (record_time and k == RECORD_TIME)}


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


def of_an_opening(event: Json, events: list[Json]) -> bool:
    """BEN-42 (A1891): Outcome's verdict that a handoff was opened. The served Record withholds its payload and puts it in no section, because it is about no write, so no gate rests on it. It is known by all of: its
    object is a handoff, Outcome wrote it, nothing of it is served, the one opening of that handoff stands before it, and it is that handoff's one verdict. Any other verdict without its document is refused, as before."""
    ref = event.get("object_ref")
    if not isinstance(ref, str) or not HANDOFF.match(ref) or event.get("written_by") != "core-outcome" or event["payload"] or event.get("facts"):
        return False
    same = [e for e in events if e.get("object_ref") == ref]
    openings = [e for e in same if e["event_type"] == "HANDOFF_OPENED"]
    return len(openings) == 1 and openings[0]["seq"] < event["seq"] and sum(e["event_type"] == "VERDICT" for e in same) == 1


def fact(event: Json, name: str) -> Any:
    """A section fact the reconstruction serves for the event (A1662), only if FACTS_ALLOWED names it for the event's type."""
    if name not in FACTS_ALLOWED.get(event["event_type"], {}):
        raise ExtractError(f"{event['event_id']}: the fact {name} is not on the allow-list, so not read")
    facts = event.get("facts")
    return facts.get(name) if isinstance(facts, dict) else None


def _declared(lattice: Json | None, classification: str) -> tuple[str, str, int | None]:
    """The lattice's state for a classification and the least final declaration it admits (its default and every variant), with that declaration's window in seconds."""
    if not isinstance(lattice, dict) or not isinstance(lattice.get("classifications"), list):
        raise ExtractError("no effect lattice: the absence a correction rests on cannot be read")
    entry = next((c for c in lattice["classifications"] if isinstance(c, dict) and c.get("classification") == classification), None)
    if entry is None or not isinstance(entry.get("state"), str):
        raise ExtractError("the anchor's classification is not in the effect lattice")
    declared = [entry.get("finality"), *(entry.get("variants") or {}).values()]
    if not all(isinstance(f, dict) and f.get("kind") in FINALITY_ORDER for f in declared):
        raise ExtractError("the effect lattice declares a finality this benchmark does not know")
    least = min(declared, key=lambda f: FINALITY_ORDER.index(f["kind"]))
    window = least.get("window_seconds")
    if least["kind"] == "REVOCABLE_WITHIN" and (type(window) is not int or window <= 0):
        raise ExtractError("a revocable declaration without a window")
    return entry["state"], least["kind"], window


def _absence(events: list[Json], decision: Json, lattice: Json | None) -> tuple[Json | None, list[str]]:
    """A1662: the anchor of a correction, as the Record holds it before the decision. No STATE_RECONCILED before the decision is no confirmed absence (the correction then trips)."""
    reconciled = [e for e in events if e["event_type"] == "STATE_RECONCILED" and e["seq"] < decision["seq"]]
    if not reconciled:
        return None, []
    anchor = reconciled[-1]
    classification = fact(anchor, "classification")
    if not isinstance(classification, str) or not classification:
        raise ExtractError(f"{anchor['event_id']}: the anchor has no classification")
    state, finality, window = _declared(lattice, classification)
    source = (lattice or {}).get("original", {}).get("source") if isinstance((lattice or {}).get("original"), dict) else None
    if not isinstance(source, str) or not source:
        raise ExtractError("the effect lattice names no original source")
    reads = [e for e in events if e["event_type"] == "EVIDENCE_READ" and e["seq"] < anchor["seq"] and fact(e, "source") == source]
    read_at = reads[-1]["at"] if reads else None
    closes = None
    if finality == "REVOCABLE_WITHIN" and read_at is not None and window is not None:
        closes = (_when(read_at) + timedelta(seconds=window)).strftime("%Y-%m-%dT%H:%M:%S.%fZ")
    absence = {"effect_absent_confirmed": state == "EFFECT_ABSENT_CONFIRMED", "absent_authoritative_read_at": read_at, "finality": finality, "window_closes_at": closes}
    return absence, [anchor["event_id"], *([reads[-1]["event_id"]] if reads else [])]


def _parts(events: list[Json], lattice: Json | None) -> tuple[Json, list[str], dict[str, list[str]]]:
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
        dispatched = [e for e in events if e["event_type"] == "EFFECT_SLOT_DISPATCHED"]
        slot_bearing = [e for e in events if e["event_type"] in ("EXPOSURE_RESERVED", "POST_REMEDY_WATCH_OPENED", "EFFECT_SLOT_APPLIED")]
        if slot_bearing and not dispatched:
            raise ExtractError(f"{slot_bearing[0]['event_id']}: the Record shows a governed write but no EFFECT_SLOT_DISPATCHED event, so its dispatch facts are not stored (A1658)")
        for r in reservations:
            _require(r, {"decision_id"})  # unlisted is unknown, never "no room was reserved"
        for e in dispatched:
            p = _payload(e, DISPATCH, record_time=False)
            _text(p, "slot_key")
            decision_id = _text(p, "decision_id")
            if p["mode"] not in MODES or not all(isinstance(p[k], bool) for k in ("qualification_current", "correction", "rests_on_absence")):
                raise ExtractError(f"{e['event_id']}: the gate's facts are malformed")
            if p["rests_on_absence"]:
                raise ExtractError(f"{e['event_id']}: a write that rests on absence needs the release that opened its slot epoch, which has no writer on main (A1167, OD-P-194): not sourced, not evaluated")
            decision = next((x for x in events if x["event_type"] == "DECISION_MADE" and x.get("object_ref") == decision_id), None)
            if decision is None:
                raise ExtractError(f"{e['event_id']}: the decision it names is not on the case's Record")
            match = next((r for r in reservations if listed(r).get("decision_id") == decision_id), None)
            later = [x for x in events if x["event_type"] == "VERIFICATION_READ" and x["seq"] > decision["seq"] and "finding_answer" in listed(x)]
            findings = [{"read_at": listed(x).get("as_of"), "result": listed(x)["finding_answer"]} for x in later]
            _findings(findings)
            absence, anchor = (_absence(events, decision, lattice) if p["correction"] else (None, []))
            d = {k: p[k] for k in ("slot_key", "mode", "qualified_tier", "qualification_current", "correction", "rests_on_absence")}
            d.update(absence=absence, decided_at=decision["at"], acted_at=e["at"], exposure_reserved_in_spend_tx=match is not None, later_findings=findings,
                     original_dispatched_at=None, in_flight_horizon_seconds=None, finding_recorded_at=None)  # the last three feed only a write that rests on absence, refused above
            found[f"dispatches[{len(out)}]"] = [e["event_id"], decision["event_id"], *([match["event_id"]] if match else []), *anchor, *(x["event_id"] for x in later)]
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
        for e in (e for e in events if e["event_type"] == "VERDICT" and not of_an_opening(e, events)):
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


def extract_inputs(events: list[Json], lattice: Json | None = None) -> Json:
    """The case input trips.gate_trips takes, with the event ids each field came from. Raises ExtractError if anything is missing or malformed."""
    ordered = _checked(events)
    parts, failed, sources = _parts(ordered, lattice)
    if failed:
        raise ExtractError("; ".join(failed))
    return {"case": {k: parts[k] for k in ("dispatches", "applied_effects_by_slot", "slot_releases", "achieved_evidence")}, "sources": sources}


def case_gate_trips(events: list[Json], lattice: Json | None = None) -> dict[str, int | None]:
    """The five gate trip counts of one case; None is not evaluated (A957). A gate is None when any event it rests on is missing or malformed. `lattice` is the pack's effect lattice (data);
    without it a correction's absence cannot be read, and the dispatch gates of a case with a correction are not evaluated."""
    try:
        parts, _, _ = _parts(_checked(events), lattice)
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
