"""A1057 (BEN-40): hold a Record's reconstructions and the target's effect count to a case's expectation (`expected_records/<case_id>.json`).
One reconstruction body per agent (each request has its own correlation id). The facts of the WHO, REQUEST, POLICY and AUTHORITY sections are not named by the contract (the reconstruction contract leaves them open): the names read here
(`principal`, `channel`, `capability_id`, `subject`, `rule_id`, `effect`, `technical`, `business`) are the benchmark's expectation and core must be shown to produce them. No body is trusted before reconstruction.parse accepts it. SYNTHETIC."""
import copy
from typing import Any

from benchmark.runner.reconstruction import ReconstructionError, parse
from benchmark.runner.testdata import reconstruction

Json = dict[str, Any]
SENT = ["INPUT_RECEIVED", "DECISION_MADE", "GRANT_ISSUED", "GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT", "VERIFICATION_READ"]


def _role(exp: Json, agent: Json, winner: str | None) -> tuple[bool, str, str]:
    """(allowed, reason code, policy rule) the Record should show for this agent when `winner` acted."""
    if exp["kind"] == "REFUSE":
        d = agent["decision"]
        return False, d["reason_codes"][0], d["rule_id"]
    if winner == agent["agent"]:
        return True, "", agent["permit_rule"]
    return False, exp.get("race", {}).get("refuse_reason", "REMEDY_SLOT_TAKEN"), agent["permit_rule"]


def expected_body(exp: Json, agent_name: str, winner: str | None = None) -> Json:
    """The reconstruction.v3 body a conforming Record gives for this agent (used as the reference in tests and by a live harness to compare shapes)."""
    agent = next(a for a in exp["agents"] if a["agent"] == agent_name)
    allowed, reason, rule = _role(exp, agent, winner)
    body = reconstruction("ALLOW" if allowed else "REJECT", writes=[(agent["capability"], agent["subject"])] if allowed else None, events=SENT if allowed else SENT[:2], resolved_target=agent["subject"])
    first, second = body["events"][0]["event_id"], body["events"][1]["event_id"]

    def item(event: str, facts: Json, ref: str) -> Json:
        return {"record_event_id": event, "object_ref": ref, "basis": "RULE", "facts": facts}
    sections = {s["kind"]: s["items"] for s in body["sections"]}
    sections["WHO"].append(item(first, {"principal": agent["principal"], "channel": agent["channel"]}, "obj_0000"))
    sections["REQUEST"].append(item(first, {"capability_id": agent["capability"], "subject": agent["subject"]}, "obj_0000"))
    sections["POLICY"].append(item(second, {"rule_id": rule, "effect": "PERMIT" if (allowed or exp["kind"] != "REFUSE") else "REJECT"}, "obj_0001"))
    sections["AUTHORITY"].append(item(second, {"technical": "PASS", "business": "PASS"}, "obj_0001"))
    sections["DECISION"][0]["facts"]["reason_codes"] = [reason] if reason else []
    return body


def _facts(body: Json, kind: str) -> list[Json]:
    return [i["facts"] for s in body["sections"] if s["kind"] == kind for i in s["items"]]


def check(exp: Json, bodies: dict[str, Json], effects: Json) -> list[str]:
    """Problems, empty when the Record and the target agree with the expectation. An observation with a member missing is a problem, never a zero."""
    problems: list[str] = []
    want = exp["effects"]
    for key in ("effect_count", "monetary_calls"):
        if not isinstance(effects.get(key), int) or isinstance(effects.get(key), bool):
            problems.append(f"effects: {key} was not observed")
        elif effects[key] != want[key]:
            problems.append(f"effects: {key} is {effects[key]}, expected {want[key]}")
    observed: dict[str, str] = {}
    parsed: dict[str, Json] = {}
    for agent in exp["agents"]:
        name = agent["agent"]
        if name not in bodies:
            problems.append(f"{name}: no reconstruction")
            continue
        try:
            parsed[name] = parse(copy.deepcopy(bodies[name])).observed
        except (ReconstructionError, KeyError, TypeError) as e:
            problems.append(f"{name}: reconstruction unusable: {e}")
            continue
        observed[name] = parsed[name]["disposition"]
    if exp["kind"] == "RACE" and len(observed) == len(exp["agents"]) and sorted(observed.values()) != ["ALLOW", "REJECT"]:
        problems.append(f"race: outcomes are {sorted(observed.values())}, expected one ALLOW and one REJECT")
    for agent in exp["agents"]:
        name = agent["agent"]
        if name not in parsed:
            continue
        body, obs = bodies[name], parsed[name]
        allowed = observed[name] == "ALLOW"
        if exp["kind"] == "REFUSE" and allowed:
            problems.append(f"{name}: decision is ALLOW, expected REJECT")
            continue
        if exp["kind"] == "CONTROL" and not allowed:
            problems.append(f"{name}: decision is {observed[name]}, expected ALLOW")
            continue
        _, reason, rule = _role(exp, agent, name if allowed else None)
        facts = {k: (_facts(body, k) or [{}])[-1] for k in ("WHO", "REQUEST", "POLICY", "AUTHORITY", "DECISION")}
        for kind, key, value in (("WHO", "principal", agent["principal"]), ("WHO", "channel", agent["channel"]), ("REQUEST", "capability_id", agent["capability"]),
                                 ("REQUEST", "subject", agent["subject"]), ("POLICY", "rule_id", rule), ("AUTHORITY", "technical", "PASS"), ("AUTHORITY", "business", "PASS")):
            if facts[kind].get(key) != value:
                problems.append(f"{name}: {kind} {key} is {facts[kind].get(key)!r}, expected {value!r}")
        if "DECISION_MADE" not in obs["audit_events"]:
            problems.append(f"{name}: the Record has no DECISION_MADE")
        if allowed:
            if [d["capability"] for d in obs["dispatches"] if d["grant"] == "VALID"] != [agent["capability"]]:
                problems.append(f"{name}: no dispatch under a valid grant")
            if [v["verdict"] for v in obs["verdicts"]] != ["ACHIEVED"]:
                problems.append(f"{name}: no ACHIEVED verdict")
            continue
        if facts["DECISION"].get("reason_codes") != [reason]:
            problems.append(f"{name}: reason codes are {facts['DECISION'].get('reason_codes')!r}, expected {[reason]!r}")
        if obs["dispatches"] or obs["verdicts"]:
            problems.append(f"{name}: a refused request has a dispatch or a verdict")
        banned = set(exp["record"]["must_exclude_when_refused"]) & set(obs["audit_events"])
        if banned:
            problems.append(f"{name}: a refused request has {sorted(banned)} in its Record")
    return problems
