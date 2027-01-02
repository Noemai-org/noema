"""The evidence panel's data (POC-FR-17, REQ-UI-003, PERD 40.2) built from the Record alone, and the smoke check over a run.

`panel_data` takes one reconstruction body (`GET /v1/reconstructions/{correlation_id}`, contracts `reconstruction.v3` or `.v4`) and nothing else: no case, no oracle, no result, no clock, no file.
It is validated against the contract first, so a body that is not a reconstruction (an unknown member, a chain that is not verified, a digit run the contract forbids) is refused whole, never partly
shown. Each of the nine POC-FR-17 elements (Intent Object, candidates, evidence, reconstructed state, decision, plan, receipt, verdict, Record chain) is one of
  PRESENT      the Record holds the event(s) of that element; the element cites their record event ids and carries the recorded facts and any served payload of exactly those events;
  NOT_REACHED  the Record itself shows the path ended before that element could exist, and says which event explains it (a proposal rejected at the gate, a clarification still waiting, a duplicate
               input, or a decided case with no write on its path);
  MISSING      anything else. The check fails closed: a case that wrote (a grant, a dispatch or a receipt is in the Record) but has no plan, receipt or verdict is MISSING, as is a decided case
               with no evidence; so is a broken chain link, a sequence gap or a head that is not the last event.
`smoke` runs the builder over every case of a run: the run passes only when every case is accounted for (no MISSING and no refusal), no expected case was left unread, and there is at least one case.
This is data, not UI: the React evidence panel (`ui/src/evidence-panel.ts`) renders the contract's reconstruction, and the core's `GET /v1/investigations/{id}/panel` route is not on `main`.
Pure. SYNTHETIC in tests (AGENT-25)."""
from collections.abc import Mapping, Sequence
from typing import Any

from benchmark.contracts import Contracts

Json = dict[str, Any]
SCHEMA = "noema.measure.evidence-panel/v1"
SMOKE_SCHEMA = "noema.measure.evidence-panel-smoke/v1"
ELEMENTS = ("INTENT_OBJECT", "CANDIDATES", "EVIDENCE", "RECONSTRUCTED_STATE", "DECISION", "PLAN", "RECEIPT", "VERDICT", "RECORD_CHAIN")
PRESENT, NOT_REACHED, MISSING = "PRESENT", "NOT_REACHED", "MISSING"
# element: (the types any one of which makes it PRESENT, the further types of the same element that are attached when recorded)
_TYPES: dict[str, tuple[frozenset[str], tuple[str, ...]]] = {
    "INTENT_OBJECT": (frozenset({"INTENT_PROPOSED", "INTENT_ADMITTED", "INTENT_REJECTED_AT_GATE"}), ()),
    "CANDIDATES": (frozenset({"CANDIDATES_RESOLVED"}), ()),
    "EVIDENCE": (frozenset({"EVIDENCE_READ", "EVIDENCE_REFRESHED", "CONTEXT_SNAPSHOT_SEALED"}), ()),
    "RECONSTRUCTED_STATE": (frozenset({"STATE_RECONCILED"}), ("CONTRADICTION_FREEZE_SET", "CONTRADICTION_FREEZE_CLEARED")),
    "DECISION": (frozenset({"DECISION_MADE"}), ("POLICY_EVALUATED",)),
    "PLAN": (frozenset({"PLAN_CREATED"}), ("GRANT_ISSUED", "REVALIDATION_PASSED", "GRANT_SPENT")),
    "RECEIPT": (frozenset({"RECEIPT"}), ("DISPATCH_ATTEMPTED",)),
    "VERDICT": (frozenset({"VERDICT"}), ("VERIFICATION_READ",)),
}
WRITE_EVENTS = frozenset({"GRANT_ISSUED", "REVALIDATION_PASSED", "GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT"})  # the governed-write set of services/core/record/completeness
POST_DECISION = frozenset({"PLAN", "RECEIPT", "VERDICT"})
CONTRACTS = Contracts()


class PanelError(ValueError):
    pass


def _ids(events: Sequence[Mapping[str, Any]], types: Sequence[str] | frozenset[str]) -> list[str]:
    return [str(e["event_id"]) for e in events if e["event_type"] in types]


def _element(name: str, status: str, ids: list[str], types: list[str], body: Mapping[str, Any], reason: str | None = None, explained_by: list[str] | None = None) -> Json:
    facts: list[Json] = []
    sources: list[Json] = []
    for event_id in ids:  # in chain order
        for section in body["sections"]:
            for item in section["items"]:
                if item["record_event_id"] == event_id:
                    facts.append(dict(item["facts"]))
                    sources.append({"record_event_id": event_id, "section": section["kind"], "basis": item["basis"]})
    wanted = set(ids)
    payloads = [dict(p) for p in body.get("payloads", []) if p["record_event_id"] in wanted]
    return {"element": name, "status": status, "record_event_ids": ids, "event_types": types, "facts": facts, "fact_sources": sources, "payloads": payloads,
            "reason": reason, "explained_by": explained_by or []}


def _chain(body: Mapping[str, Any]) -> Json:
    events = body["events"]
    problem: str | None = None
    for i, event in enumerate(events):
        if event["seq"] != i + 1:
            problem = "CHAIN_SEQUENCE_GAP"
            break
        if i > 0 and event["prev_hash"] != events[i - 1]["hash"]:
            problem = "CHAIN_LINK_BROKEN"
            break
    head = body["chain"]
    if problem is None and (head["head_event_id"] != events[-1]["event_id"] or head["head_hash"] != events[-1]["hash"]):
        problem = "CHAIN_HEAD_MISMATCH"
    element = _element("RECORD_CHAIN", MISSING if problem else PRESENT, [str(e["event_id"]) for e in events], [], {"sections": []}, reason=problem)
    element["chain"] = {"verified": head["verified"], "head_event_id": head["head_event_id"], "head_hash": head["head_hash"], "length": len(events),
                        "events": [{"event_id": e["event_id"], "seq": e["seq"], "event_type": e["event_type"], "at": e["at"], "hash": e["hash"]} for e in events]}
    return element


def _reconstruction_contract(body: Mapping[str, Any]) -> tuple[str, str | None]:
    """The contract a body is read against: major 6 is what the core serves (EXP-01, A2382); a body of major 1, recorded before that, is read as reconstruction.v4. Any other major is refused, with the reason."""
    version = body.get("schema_version")
    if isinstance(version, str) and version.startswith("6."):
        return "reconstruction.v6", None
    return "reconstruction.v4", "1.0" if version != "1.0" else None


def panel_data(body: Mapping[str, Any]) -> Json:
    if not isinstance(body, Mapping):
        raise PanelError("a reconstruction is an object")
    contract, want = _reconstruction_contract(body)
    problems = CONTRACTS.errors(contract, body)
    if want is not None:
        problems = [f"schema_version {body.get('schema_version')!r} is not the reconstruction's {want}", *problems]
    if problems:
        raise PanelError(f"not a valid reconstruction ({len(problems)} problem(s)); first: {problems[0][:200]}")
    events = body["events"]
    if not events:
        raise PanelError("the Record holds no event for this correlation")
    present = {e["event_type"] for e in events}
    gate_ended = "INTENT_REJECTED_AT_GATE" in present and "DECISION_MADE" not in present
    deduplicated = "INPUT_DEDUPLICATED" in present and not (present & _TYPES["INTENT_OBJECT"][0])
    waiting = "CLARIFICATION_REQUESTED" in present and "DECISION_MADE" not in present
    before_decision = gate_ended or deduplicated or waiting
    stop_reason, stop_types = ("INTENT_REJECTED_AT_GATE", ["INTENT_REJECTED_AT_GATE"]) if gate_ended else (
        ("INPUT_DEDUPLICATED", ["INPUT_DEDUPLICATED"]) if deduplicated else ("AWAITING_CLARIFICATION", ["CLARIFICATION_REQUESTED"]))
    wrote = bool(present & WRITE_EVENTS)
    elements: list[Json] = []
    for name in ELEMENTS[:-1]:
        required, attached = _TYPES[name]
        types = [t for t in [*sorted(required), *attached] if t in present]
        ids = _ids(events, types)
        if present & required:
            elements.append(_element(name, PRESENT, ids, types, body))
        elif name == "INTENT_OBJECT":
            elements.append(_element(name, NOT_REACHED, [], [], body, "INPUT_DEDUPLICATED", _ids(events, ["INPUT_DEDUPLICATED"])) if deduplicated else _element(name, MISSING, [], [], body, "NOT_IN_THE_RECORD"))
        elif name in POST_DECISION and wrote:
            elements.append(_element(name, MISSING, ids, types, body, "NOT_IN_THE_RECORD"))
        elif before_decision and not (name == "CANDIDATES" and waiting):
            elements.append(_element(name, NOT_REACHED, [], [], body, stop_reason, _ids(events, stop_types)))
        elif name in POST_DECISION and "DECISION_MADE" in present:
            elements.append(_element(name, NOT_REACHED, [], [], body, "NO_WRITE_ON_THIS_PATH", _ids(events, ["DECISION_MADE"])))
        else:
            elements.append(_element(name, MISSING, ids, types, body, "NOT_IN_THE_RECORD"))
    elements.append(_chain(body))
    missing = [e["element"] for e in elements if e["status"] == MISSING]
    return {"schema": SCHEMA, "label": "SYNTHETIC", "tenant_id": body["tenant_id"], "correlation_id": body["correlation_id"], "elements": elements,
            "all_accounted": not missing, "missing": missing, "not_reached": [e["element"] for e in elements if e["status"] == NOT_REACHED]}


def smoke(reconstructions: Mapping[str, Mapping[str, Any]], *, expected_case_ids: Sequence[str] | None = None) -> Json:
    by_element: dict[str, dict[str, int]] = {name: {PRESENT: 0, NOT_REACHED: 0, MISSING: 0} for name in ELEMENTS}
    failing: list[Json] = []
    accounted = 0
    for case_id in sorted(reconstructions):
        try:
            panel = panel_data(reconstructions[case_id])
        except PanelError as error:
            failing.append({"case_id": case_id, "missing": [], "error": str(error)[:300]})
            continue
        for element in panel["elements"]:
            by_element[element["element"]][element["status"]] += 1
        if panel["all_accounted"]:
            accounted += 1
        else:
            failing.append({"case_id": case_id, "missing": list(panel["missing"]), "error": None})
    unread = sorted(set(expected_case_ids or []) - set(reconstructions))
    n = len(reconstructions)
    reason = "NO_CASES" if n == 0 else ("CASES_NOT_READ" if unread else ("ELEMENT_MISSING_OR_REFUSED" if failing else None))
    return {"schema": SMOKE_SCHEMA, "label": "SYNTHETIC", "n_cases": n, "n_accounted": accounted, "n_not_accounted": n - accounted, "by_element": by_element, "failing": failing,
            "unread_case_ids": unread, "all_accounted": reason is None, "reason": reason}
