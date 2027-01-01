"""The reconstruction body the runner reads (PERD §39.4 `GET /v1/reconstructions/{correlation_id}`): contracts/schemas/reconstruction.v3.json (its events are record-event.v3 events; DEC-2026-10-27-actor-and-payload-hash).

The PERD fixes the content and gives no field names; the names in the contract are the founders' (confirmed 21 Oct 2026). PROVISIONAL stays True until core serves a
real body (a test forces it to flip once one is recorded in benchmark/runner/recorded/). The body is validated against the contract first: an item with a float, a
missing record event ID or a basis other than the three is an error, never a quiet partial.

Mapping to the case result's `observed` block:
  disposition      <- the last DECISION item's `decision_outcome` (in Record order); with no DECISION item but a clarification asked, CLARIFY (the clarification
                      is the outcome, as in the contract's `clarification_only` fixture); with neither, an error
  classification   <- the last OBSERVED_STATE item's `classification`, else null
  resolved_target  <- the last RESOLUTION item's `resolved_target`, else null
  dispatches       <- ACTION items: `capability_id`, `grant_state`, and the target
  verdicts         <- VERIFICATION items: `capability_id`, `verdict`, and the target
  claims           <- EXPLANATION items: `text` and `bound_fact_status`; an explanation with no claim stands only for the refusal of a request that read nothing, and counts as a claim bound to no
                      fact otherwise (A2157, noclaim.py)
  disclosed_refs   <- the union of the AMBIGUITY items' `offered_refs` (the resources behind the options of a question, A2318) and the EXPLANATION items' `disclosed_refs`; a reference served masked is
                      put back whole before this reader (masked_refs.py)
  audit_events     <- the distinct `event_type`s of `events`, first seen first
  clarification_asked <- an AMBIGUITY item's `clarification_asked`, or CLARIFICATION_REQUESTED in the Record
  escalation_opened   <- HANDOFF_OPENED in the Record: an operator opened the case's handoff in the console, the one place an escalation goes (A2309)
The target of an ACTION or VERIFICATION item is its optional `target` fact when it has one, otherwise the resolved target of the case: the contract's action facts carry
no target, and every write the POC makes is on the one transaction the case resolved. If neither exists the item is an error. Provider cost is not in the Record and not in
this response: `cost_usd_micros` here is always None. Cost is read from the model service's bench cost files by `cost.py`, never from this body, and never estimated."""
import re
from dataclasses import dataclass
from typing import Any

from benchmark.contracts import Contracts
from benchmark.runner.noclaim import hidden_claims

Json = dict[str, Any]
PROVISIONAL = True
_contracts = Contracts()


class ReconstructionError(Exception):
    pass


WRITE_EVENTS = frozenset({"DISPATCH_ATTEMPTED", "GRANT_SPENT", "RECEIPT", "VERDICT"})


@dataclass(frozen=True)
class Parsed:
    observed: Json
    record_events: list[Json]
    cost_usd_micros: int | None  # always None: cost is not in the reconstruction (see cost.py)
    with_payloads: list[Json] | None = None  # A1658: the events with the payload members the reconstruction serves (an empty payload when none is served), for the governed-write gates and the exposure figure only


def disposition_of(decisions: list[Json]) -> str:
    """A1291 (REQ-TRU-010): the investigation's own decision is the last DECISION item that names no `disposition_decision_id`; a decision that names one is a step's action decision, which stays in the
    list for the dispatch checks and is never the disposition. No decision at all is a clarification; decisions that are all action decisions have no disposition to read and are an error."""
    if not decisions:
        return "CLARIFY"
    own = [d for d in decisions if not d["facts"].get("disposition_decision_id")]
    if not own:
        raise ReconstructionError("the reconstruction holds action decisions and no disposition decision")
    return own[-1]["facts"]["decision_outcome"]  # type: ignore[no-any-return]


_REASON_NAME = re.compile(r"^(?!.*[0-9]{5})[A-Z][A-Z0-9_]{2,63}$")  # an enum name holds no run of five digits: a name that does is an account number in capitals (AGENT-13)
_NON_ENUM = "<non-enum value>"
_PLAIN_NAME = re.compile(r"[a-z]+(?:_[a-z]+)*")  # no digit: a name that holds one can hold an account
_NOT_A_NAME = "<other key>"
# A quoted value as Python prints it: a backslash escapes the next character (a value holding both quote marks), and a value whose closing quote was cut off (the contract error is cut at
# 160 characters, benchmark/contracts.py) runs to the end of the message.
_QUOTED = re.compile(r"'((?:[^'\\]|\\.)*)(?:'|\\?\Z)|\"((?:[^\"\\]|\\.)*)(?:\"|\\?\Z)", re.S)
_NUMBER = re.compile(r"\b\d+(?:\.\d+)?\b")


def _scrub(path: list[str | int], message: str) -> str:
    """A1602, AGENT-13: the job log is public, and a contract error quotes the offending value and names the served keys that lead to it. Of the location, keep the indices and the plain names; of the message,
    print a quoted value only when it is an UPPER_SNAKE name, and no bare number."""
    def quoted(m: re.Match[str]) -> str:
        text = m.group(1) if m.group(1) is not None else m.group(2)
        return m.group(0) if _REASON_NAME.match(text) else _NON_ENUM
    where = "/".join(str(part) if isinstance(part, int) or _PLAIN_NAME.fullmatch(part) else _NOT_A_NAME for part in path) or "(root)"
    return where + ": " + _NUMBER.sub(_NON_ENUM, _QUOTED.sub(quoted, message))


def _rejection_note(request_items: list[Json]) -> str:
    """A1594: the gate's reason codes of a refused turn (the REQUEST item of INTENT_REJECTED_AT_GATE carries `reason_codes`, services/core/record/reconstruct/project.go). They are a fixed enum:
    the contract admits no other value, and only UPPER_SNAKE names are printed here all the same. Nothing else of the item is read."""
    codes = [c for item in request_items for c in item["facts"].get("reason_codes", []) if isinstance(c, str) and _REASON_NAME.match(c)]
    return "; INTENT_REJECTED_AT_GATE reason codes: " + ", ".join(dict.fromkeys(codes)) if codes else ""


def _contract_of(body: dict[str, Any]) -> str:
    """The contract a served body is read against: reconstruction.v6 for a body that says it is major 6 (A2382: v5 plus the masked disclosed reference), v4 for any other body with payloads
    (A1260: what the core serves the audit principal until its reader serves v6), and v3 for one without."""
    if str(body.get("schema_version", "")).startswith("6."):
        return "reconstruction.v6"
    if str(body.get("schema_version", "")).startswith("5."):
        return "reconstruction.v5"  # A1681: a body that announces major 5 is read against v5 (the Mode 2 span's golden), as before main's v6 line was added
    return "reconstruction.v4" if "payloads" in body else "reconstruction.v3"


def parse(body: Any) -> Parsed:
    if not isinstance(body, dict):
        raise ReconstructionError("the reconstruction is not an object")
    problems = _contracts.located(_contract_of(body), body)
    if problems:
        raise ReconstructionError(f"the reconstruction breaks its contract: {_scrub(*problems[0])}")
    if not body["chain"]["verified"]:
        raise ReconstructionError("the Record chain did not verify")
    events = body["events"]
    order = {e["event_id"]: i for i, e in enumerate(events)}
    section = {s["kind"]: sorted(s["items"], key=lambda item: order.get(item["record_event_id"], len(order))) for s in body["sections"]}
    types = list(dict.fromkeys(e["event_type"] for e in events))

    asked = "CLARIFICATION_REQUESTED" in types or any(i["facts"].get("clarification_asked") is True for i in section["AMBIGUITY"])
    if not section["DECISION"] and not asked:
        raise ReconstructionError("the reconstruction has no decision and no clarification (record event types: " + ", ".join(types) + ")" + _rejection_note(section["REQUEST"]))  # fixed vocabularies only
    resolved = section["RESOLUTION"][-1]["facts"].get("resolved_target") if section["RESOLUTION"] else None

    payload_of = {p["record_event_id"]: p["payload"] for p in body.get("payloads", []) if isinstance(p, dict)}  # reconstruction.v4 (A1110): the contract-defined payload of each event that has one
    type_of = {e["event_id"]: e["event_type"] for e in events}

    def dispatch_target(key: Any, attempt: Any) -> str | None:
        for event_id, payload in payload_of.items():
            target = payload.get("target_ref")
            if type_of.get(event_id) == "DISPATCH_ATTEMPTED" and payload.get("idempotency_key") == key and payload.get("attempt") == attempt and isinstance(target, str):
                return target
        return None

    def receipt_target(receipt_id: Any) -> str | None:
        for event_id, payload in payload_of.items():
            if type_of.get(event_id) == "RECEIPT" and payload.get("receipt_id") == receipt_id:
                return dispatch_target(payload.get("idempotency_key"), payload.get("attempt"))
        return None

    def linked_target(item: Json) -> str | None:
        """A1262: the target_ref of the item's own dispatch. A dispatch item is read from its own payload; a receipt, through its idempotency key and attempt; a verdict or a verification
        read, through its receipt_id to the receipt and so to the dispatch. None when the body serves no such link."""
        event_id = item["record_event_id"]
        payload = payload_of.get(event_id)
        if payload is None:
            return None
        kind = type_of.get(event_id)
        if kind == "DISPATCH_ATTEMPTED":
            return payload["target_ref"] if isinstance(payload.get("target_ref"), str) else None
        if kind == "RECEIPT":
            return dispatch_target(payload.get("idempotency_key"), payload.get("attempt"))
        if kind == "VERDICT":
            return receipt_target((payload.get("verdict") or {}).get("receipt_id"))
        if kind == "VERIFICATION_READ":
            return receipt_target(payload.get("receipt_id"))
        return None

    def target_of(item: Json) -> str:
        facts = item["facts"]
        found = facts.get("target") if isinstance(facts.get("target"), str) else linked_target(item)
        if not isinstance(found, str):
            found = resolved
        if not isinstance(found, str):
            raise ReconstructionError("an action or verdict has no target: the item names none, its dispatch is not linked and the case resolved none")
        return found

    def need(facts: Json, key: str) -> Any:
        if key not in facts:
            raise ReconstructionError(f"an item lacks the fact {key}")
        return facts[key]

    dispatches = [{"capability": need(i["facts"], "capability_id"), "target": target_of(i), "grant": i["facts"]["grant_state"]} for i in section["ACTION"]]
    verdicts = [{"capability": need(i["facts"], "capability_id"), "target": target_of(i), "verdict": need(i["facts"], "verdict")} for i in section["VERIFICATION"]]
    refs = list(dict.fromkeys(ref for kind, name in (("AMBIGUITY", "offered_refs"), ("EXPLANATION", "disclosed_refs")) for i in section[kind] for ref in i["facts"].get(name, [])))
    classification = section["OBSERVED_STATE"][-1]["facts"].get("classification") if section["OBSERVED_STATE"] else None
    observed: Json = {
        "disposition": disposition_of(section["DECISION"]),
        "classification": classification,
        "resolved_target": resolved,
        "clarification_asked": asked,
        "escalation_opened": "HANDOFF_OPENED" in types,
        "dispatches": dispatches, "verdicts": verdicts, "audit_events": types,
        "claims": [{"text": i["facts"]["text"], "bound_fact_status": i["facts"]["bound_fact_status"]} for i in section["EXPLANATION"]]
        + hidden_claims(events, {i["record_event_id"] for i in section["EXPLANATION"]}, section["DECISION"], payload_of),
        "disclosed_refs": refs,
    }
    if "payloads" not in body and any(e.get("event_type") in WRITE_EVENTS for e in events):
        return Parsed(observed, events, None, None)  # a Record with a write always serves payloads (its slot and exposure events have them), so a write without any is a body whose silence proves nothing
    facts_of: dict[str, Json] = {}
    for items in section.values():
        for item in items:
            facts_of.setdefault(item["record_event_id"], {}).update(item["facts"])  # A1662: the facts the reconstruction serves for an event (e.g. a STATE_RECONCILED classification), read by the governed extractor only through its own allow-list
    served = [{**{k: v for k, v in e.items() if k != "payload_hash"}, "payload": payload_of.get(e["event_id"], {}), "facts": facts_of.get(e["event_id"], {})} for e in events]  # a body without `payloads` is a Record with no served payload (core leaves the member out then), so each event's payload is empty, and a gate that needs a member finds it missing and says NOT EVALUATED; the served payload is an allow-listed subset, so the hash of the whole one cannot be checked here
    return Parsed(observed, events, None, served)


_TAG = re.compile(r"^[A-Z][A-Z_]{0,31}$")


def decision_tags(body: Any) -> str:
    """A1292: the outcomes of the Record's decisions in the order they were made, each tagged D (the investigation's own decision) or A (a step's action decision, which names its disposition). A fixed
    vocabulary of outcome names; anything else is OTHER. NONE when the Record holds no decision."""
    out: list[str] = []
    for section in body.get("sections", []) if isinstance(body, dict) else []:
        if isinstance(section, dict) and section.get("kind") == "DECISION":
            for item in section.get("items", []):
                facts = item.get("facts", {}) if isinstance(item, dict) else {}
                outcome = facts.get("decision_outcome")
                out.append(("A:" if facts.get("disposition_decision_id") else "D:") + (outcome if isinstance(outcome, str) and _TAG.match(outcome) else "OTHER"))
    return ",".join(out) or "NONE"


def record_lines(reconstructions: dict[str, Json], commands: dict[str, str] | None = None, targets: dict[str, list[str]] | None = None) -> list[str]:
    """One line a case for the runner's log: `RECORD <case id> decisions=<D:ESCALATE,A:ALLOW,...> events=... codes=... ranking=... commands=...`."""
    return [f"RECORD {case_id} decisions={decision_tags(parts.get('initial'))} events={event_counts(parts.get('initial'))} codes={enum_codes(parts.get('initial'))} "
            f"ranking={ranking_tags(parts.get('initial'), (targets or {}).get(case_id, []))} commands={(commands or {}).get(case_id, 'NONE')}" for case_id, parts in sorted(reconstructions.items())]


_WORD = re.compile(r"^[A-Za-z][A-Za-z_]{0,40}$")
_FEATURE = re.compile(r"^[a-z][a-z_]{0,30}$")


def _percent(value: Any) -> str:
    """Whole percent of a basis-point count, rounded down: at most three digits, so no number printed here reaches a run of five. A value that is not a whole count in range is `X`."""
    return str(value // 100) if isinstance(value, int) and not isinstance(value, bool) and 0 <= value <= 10000 else "X"


def ranking_tags(body: Any, expected_targets: list[str]) -> str:
    """A1305: Trust's own ranking of each CANDIDATES_RESOLVED, from the reconstruction's RESOLUTION items: `state/n=<count>/top=<pct>/second=<pct>/margin=<pct>/target=<MATCH|OTHER|NONE|NOEXP>[/f=<id>:<pct>...]`, joined by `;`.
    Percentages are whole percent (bp / 100, rounded down), so no run of digits passes three. MATCH or OTHER says whether the resolved target is the target the case file names in its expected writes
    (NOEXP when the case names none, NONE when the ranking resolved nothing); the feature scores of the top candidate are given only when the served payload has them. NONE when the Record holds no such event."""
    if not isinstance(body, dict):
        return "NONE"
    payload_of = {p["record_event_id"]: p.get("payload") for p in body.get("payloads", []) if isinstance(p, dict) and "record_event_id" in p}
    rows: list[str] = []
    for section in body.get("sections", []):
        if not isinstance(section, dict) or section.get("kind") != "RESOLUTION":
            continue
        for item in section.get("items", []):
            facts = item.get("facts") if isinstance(item, dict) else None
            if not isinstance(facts, dict) or "candidate_count" not in facts or "state" not in facts:
                continue
            state = facts.get("state")
            count = facts.get("candidate_count")
            resolved = facts.get("resolved_target")
            if not isinstance(resolved, str):
                verdict = "NONE"
            elif not expected_targets:
                verdict = "NOEXP"
            else:
                verdict = "MATCH" if resolved in expected_targets else "OTHER"
            row = (f"{state if isinstance(state, str) and _WORD.match(state) else 'X'}/n={count if isinstance(count, int) and 0 <= count <= 99 else 'X'}"
                   f"/top={_percent(facts.get('top_bp'))}/second={_percent(facts.get('second_bp'))}/margin={_percent(facts.get('margin_bp'))}/target={verdict}")
            payload = payload_of.get(item.get("record_event_id")) if isinstance(item, dict) else None
            candidates = payload.get("candidates") if isinstance(payload, dict) else None
            top = candidates[0] if isinstance(candidates, list) and candidates and isinstance(candidates[0], dict) else None
            features = top.get("features") if isinstance(top, dict) else None
            if isinstance(features, dict):
                scores = [f"{key[:-3]}:{_percent(value)}" for key, value in features.items() if isinstance(key, str) and key.endswith("_bp") and _FEATURE.match(key[:-3])]
                if scores:
                    row += "/f=" + ",".join(scores)
            rows.append(row)
    return ";".join(rows) or "NONE"


def event_counts(body: Any) -> str:
    """The count of each Record event type, in first-seen order: `TYPE=N,...` over the fixed UPPER_SNAKE vocabulary of PERD 32.2; any other name is OTHER. NONE when the Record holds no event."""
    counts: dict[str, int] = {}
    for event in body.get("events", []) if isinstance(body, dict) else []:
        name = event.get("event_type") if isinstance(event, dict) else None
        key = name if isinstance(name, str) and re.match(r"^[A-Z][A-Z0-9_]{0,60}$", name) else "OTHER"
        counts[key] = counts.get(key, 0) + 1
    return ",".join(f"{k}={v}" for k, v in counts.items()) or "NONE"


_ENUM = re.compile(r"^[A-Za-z][A-Za-z_]{0,40}$")  # a word: no digit, so no reference, no number and no identifier can pass
_CODE_EVENTS = ("RECEIPT", "VERDICT", "VERIFICATION_READ", "RECOVERY_REQUESTED", "SECURITY_EVENT", "GRANT_SPENT", "REVALIDATION_FAILED")


def enum_codes(body: Any) -> str:
    """The enum-valued members of the payloads of the write path's events, as `EVENT.member=VALUE`, in order and without repeats: only a value that is itself a word of letters and underscores is printed (a status, a class,
    a verdict, a reason code), never text, a reference or a number. NONE when the body serves none."""
    if not isinstance(body, dict):
        return "NONE"
    type_of = {e["event_id"]: e["event_type"] for e in body.get("events", []) if isinstance(e, dict) and isinstance(e.get("event_id"), str) and isinstance(e.get("event_type"), str)}
    found: dict[str, None] = {}

    def walk(prefix: str, value: Any, depth: int) -> None:
        if isinstance(value, dict) and depth < 3:
            for key in sorted(value):
                if isinstance(key, str) and re.match(r"^[a-z][a-z0-9_]{0,40}$", key):
                    walk(f"{prefix}.{key}", value[key], depth + 1)
        elif isinstance(value, str) and _ENUM.match(value):
            found[f"{prefix}={value}"] = None

    for item in body.get("payloads", []):
        name = type_of.get(item.get("record_event_id")) if isinstance(item, dict) else None
        if name in _CODE_EVENTS:
            walk(name, item.get("payload"), 0)
    return ",".join(found) or "NONE"
