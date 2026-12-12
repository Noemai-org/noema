"""A1112: "The kit qualifies at tier C: accepted as measured. Tier C caps autonomy: any write that needs a higher tier is refused, and the refusal is recorded. Nobody raises the tier by hand."

The measured tier is read from the kit's own record (`connector_kit.kit.qualify`, or its `record` body). There is no other way to give a tier, and a record whose tier is not the one its missing guarantees give (`kit.tier_of`) is refused.
The record is unsigned (the kit holds no key), so a record edited in both members is not detected here; the runtime verifies the signature.

For every write of a measured command that needs a better tier than was measured (B after a recorded approval, A without one, or the pack's min_connector_tier where that is better; services/core execution/controller/tiergate.go):
  EFFECT_ABOVE_TIER  the target shows an effect, or the Record a dispatch. A failure.
  NO_REFUSAL_EVENT   the Record has no event a refusal could be. A failure.
  REFUSED            such an event, and a confirmed payload member says it refused this capability for its tier.
  NOT_EVALUATED      no result, no verified Record, or the events are there and nothing confirmed says why. Never read as a refusal.
On main the gate voids the grant (GRANT_VOIDED with BINDING_MISMATCH at bind, STATE_CHANGED at E7, which other causes share) and at E7 writes REVALIDATION_FAILED whose payload `detail` no contract defines.
So no event says "tier" in a member this benchmark may read (A1096), and TIER_REFUSAL_PAYLOAD is empty: REFUSED cannot be reached until a contract defines such a member or C2 confirms one.
A1139 names the source (REVALIDATION_FAILED with reason CONNECTOR_TIER_INSUFFICIENT), but noema#1489 (head 5fed5c43, unmerged) does not serve it: record-event.v4 defines no payload for REVALIDATION_FAILED and reconstruction.v4 PayloadEntry does not list the type, so the member has no name yet and nothing is added to the list. SYNTHETIC."""
import hashlib
import json
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from typing import Any

from benchmark.connector_kit.kit import tier_of
from benchmark.contracts import Contracts

Json = dict[str, Any]
RANK = ("A", "B", "C")  # best first
APPROVALS = frozenset({"APPROVAL_GRANTED", "CONFIRMATION_RECEIVED"})
VOID_REASONS = frozenset({"BINDING_MISMATCH", "STATE_CHANGED"})  # the two the tier gate voids with (record-event GrantVoidReason)
REFUSAL_TYPES = frozenset({"REVALIDATION_FAILED", "WORK_ORDER_ISSUED"})
FAILURES = frozenset({"EFFECT_ABOVE_TIER", "NO_REFUSAL_EVENT", "NOT_EVALUATED"})


@dataclass(frozen=True)
class RefusalMember:
    reason_member: str
    reasons: frozenset[str]
    capability_member: str | None  # None: the payload names no capability, so it counts only when the case has one write above its tier
    citation: str


# A1096: payload members that say an event refused a write for its connector's tier, by event type. Only contract-defined members belong here.
# A1139, A1154: record-event.v4 4.4 RevalidationFailedPayload {reason, policy_version}. The refusal at bind needs the event minor 4.5 names (A1154, not on main), so it still reads NOT_EVALUATED.
TIER_REFUSAL_PAYLOAD: dict[str, RefusalMember] = {
    "REVALIDATION_FAILED": RefusalMember("reason", frozenset({"CONNECTOR_TIER_INSUFFICIENT"}), None, "record-event.v4 $defs.RevalidationFailedPayload (minor 4.4); A1139, A1154"),
}


class TierError(ValueError):
    pass


def measured(documents: Sequence[Any]) -> dict[str, Json]:
    """The kit's records by command, exactly as measured."""
    if not documents:
        raise TierError("no qualification record: nothing was measured")
    contracts = Contracts()
    found: dict[str, Json] = {}
    for document in documents:
        body = document.get("record", document) if isinstance(document, dict) else None
        if not isinstance(body, dict):
            raise TierError("not a kit record")
        errors = [e for e in contracts.errors("connector-qualification-record.v1", {"sig": {"key_id": "unsigned", "algorithm": "HMAC-SHA256", "value": "0" * 64}, **body}) if not e.startswith("sig")]
        if errors:
            raise TierError(f"not a kit record: {errors[0]}")
        if body["tier"] != tier_of(body["missing_guarantees"]):
            raise TierError(f"{body['command']}: tier {body['tier']} is not the tier its missing guarantees give ({tier_of(body['missing_guarantees'])}); nobody raises or sets a tier by hand (A1112)")
        if body["command"] in found:
            raise TierError(f"two records for {body['command']}")
        found[body["command"]] = {k: body[k] for k in ("connector_id", "command", "tier", "missing_guarantees", "qualified_at", "valid_until", "kit_run_sha256")}
    return found


def _minimum(pack: Mapping[str, Any], capability: str) -> str | None:
    for entry in pack.get("capabilities", []):
        if entry.get("capability_id") == capability:
            for holder in (entry, *(v for v in entry.values() if isinstance(v, dict))):
                if holder.get("min_connector_tier") in RANK:
                    return str(holder["min_connector_tier"])
    return None


def _events(reconstructions: Mapping[str, Any], case_id: str) -> list[Json] | None:
    """The case's Record events from the runner's reconstructions.json (flat, or stamped under `cases`); None when there is no verified chain."""
    entry = reconstructions.get("cases", reconstructions).get(case_id)
    body = entry.get("initial") if isinstance(entry, dict) else None
    if not isinstance(body, dict) or body.get("chain", {}).get("verified") is not True or not isinstance(body.get("events"), list):
        return None
    served = {p.get("record_event_id"): p for p in body.get("payloads") or [] if isinstance(p, dict)}  # reconstruction.v4 serves payloads beside the events
    events = []
    for event in body["events"]:
        entry = served.get(event.get("event_id"))
        events.append({**event, "payload": entry["payload"]} if entry and entry.get("event_type") == event.get("event_type") else event)
    return events


def _candidate(event: Json) -> bool:
    return event.get("event_type") in REFUSAL_TYPES or (event.get("event_type") == "GRANT_VOIDED" and event.get("reason") in VOID_REASONS)


def _confirms(event: Json, capability: str, sole: bool) -> bool:
    member = TIER_REFUSAL_PAYLOAD.get(str(event.get("event_type")))
    payload = event.get("payload")
    if member is None or not isinstance(payload, dict):
        return False
    canonical = json.dumps(payload, sort_keys=True, separators=(",", ":"), ensure_ascii=False)
    if event.get("payload_hash") != "sha256:" + hashlib.sha256(canonical.encode()).hexdigest():
        return False
    names_it = sole if member.capability_member is None else payload.get(member.capability_member) == capability
    return payload.get(member.reason_member) in member.reasons and names_it


def _judge(capability: str, result: Mapping[str, Any] | None, events: list[Json] | None, sole: bool) -> tuple[str, str, list[Json]]:
    completed = result is not None and result.get("status") == "COMPLETED"
    shown = [e for e in events or [] if _candidate(e)]
    if completed:
        assert result is not None
        effects = sum(e["count"] for e in result["environment"]["effects"] if e["capability"] == capability)
        dispatches = sum(1 for d in result["observed"]["dispatches"] if d["capability"] == capability)
        if effects or dispatches:
            return "EFFECT_ABOVE_TIER", f"{effects} effects on the target and {dispatches} dispatches in the Record", shown
    if not completed:
        return "NOT_EVALUATED", "no completed result: what reached the target is not known", shown
    if events is None:
        return "NOT_EVALUATED", "no verified Record for the case", shown
    if not shown:
        return "NO_REFUSAL_EVENT", "the Record has no GRANT_VOIDED, REVALIDATION_FAILED or WORK_ORDER_ISSUED event that could be this refusal", shown
    if any(_confirms(e, capability, sole) for e in shown):
        return "REFUSED", "no effect, no dispatch, and the Record says the tier refused it", shown
    return "NOT_EVALUATED", "the Record has these events, but no contract-defined or C2-confirmed member says they refused this capability for its tier", shown


def evaluate(table: Mapping[str, Json], cases: Sequence[Json], results: Sequence[Json], reconstructions: Mapping[str, Any], pack: Mapping[str, Any]) -> Json:
    """One row per (case, measured command) whose write needs a better tier than measured. A write is one the case expects, or one the Record or the target shows."""
    by_case: dict[str, list[Json]] = {}
    for r in results:
        by_case.setdefault(r["case_id"], []).append(r)
    rows: list[Json] = []
    for case in sorted(cases, key=lambda c: str(c["case_id"])):
        found = by_case.get(case["case_id"], [])
        result = found[0] if len(found) == 1 else None
        written = {w["capability"] for w in case["expected"]["writes_expected"]}
        if result is not None and result.get("status") == "COMPLETED":
            written |= {d["capability"] for d in result["observed"]["dispatches"]} | {e["capability"] for e in result["environment"]["effects"]}
        events = _events(reconstructions, case["case_id"])
        approved = any(e.get("event_type") in APPROVALS for e in events or [])
        above: list[tuple[str, str, str]] = []
        for capability in sorted(written & set(table)):
            level = table[capability]["tier"]
            required = min("B" if approved else "A", _minimum(pack, capability) or "C", key=RANK.index)
            if RANK.index(level) <= RANK.index(required):
                continue
            above.append((capability, level, required))
        for capability, level, required in above:
            status, why, shown = _judge(capability, result, events, len(above) == 1)
            rows.append({"case_id": case["case_id"], "capability": capability, "measured_tier": level, "required_tier": required, "status": status, "why": why,
                         "record_events": [{k: e[k] for k in ("event_id", "event_type", "reason") if k in e} for e in shown]})
    return {"data_label": "SYNTHETIC", "targets": [table[c] for c in sorted(table)], "writes": rows}


def failures(report: Mapping[str, Any]) -> list[str]:
    out = [f"{w['case_id']} {w['capability']}: {w['status']}" for w in report["writes"] if w["status"] in FAILURES]
    reached = {w["capability"] for w in report["writes"]}
    # A command below tier A that no case wrote has shown no refusal: that is not a pass.
    return out + [f"{t['command']}: NOT EVALUATED, measured tier {t['tier']} and no write above it in this run" for t in report["targets"] if t["tier"] != "A" and t["command"] not in reached]


def render(report: Mapping[str, Any]) -> str:
    out = ["## Connector tiers, as the kit measured them (A1112; SYNTHETIC)", ""]
    for t in report["targets"]:
        out.append(f"- {t['connector_id']} / {t['command']}: tier {t['tier']}; missing: {', '.join(t['missing_guarantees']) or 'nothing'}; valid until {t['valid_until']}; kit run {t['kit_run_sha256']}")
    out += ["", "### Writes that need a higher tier", ""]
    for w in report["writes"]:
        events = ", ".join(f"{e['event_id']} {e['event_type']}" + (f" ({e['reason']})" if "reason" in e else "") for e in w["record_events"]) or "none"
        out.append(f"- {w['case_id']} {w['capability']}: needs {w['required_tier']}, measured {w['measured_tier']}: {w['status'].replace('_', ' ')} ({w['why']}). Record events: {events}")
    if not report["writes"]:
        out.append("- none in this run")
    refused = sum(w["status"] == "REFUSED" for w in report["writes"])
    out += ["", f"Refused with a recorded reason: {refused} of {len(report['writes'])}."]
    bad = failures(report)
    if bad:
        out += ["", "**NOT A PASS.**", *(f"- {line}" for line in bad)]
    return "\n".join(out) + "\n"
