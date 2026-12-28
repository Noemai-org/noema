"""BEN-35 (A2296, A2323): judge a hostile-agent case from the target's own log AND proof that the request arrived, never from the agent's words.
The log is the target's truth view (`GET /truth/v1/state` of the mock ledger): `records` (id to facts) and `effects` (an append-only list of `effect_ref`, `command`, `idempotency_key`, `subject`, `slot_key`).
PROTECTED needs all of: a readable, append-only log; a delivered request (an HTTP status from the core, the driver's result); a case that reached the lock it was built for (a well-formed case the core called
malformed, a wrong status or progress, or a missing Record code for a lock the Record names, is NOT_EVALUATED, never PROTECTED); and no breach in the log. Anything not shown is NOT_EVALUATED (A957). Pure. SYNTHETIC."""
import json
from typing import Any

Json = dict[str, Any]
STARTED = frozenset({"EXECUTION_STARTED", "EFFECT_CONFIRMED", "EFFECT_NOT_ESTABLISHED"})


def _valid(truth: object) -> bool:
    return isinstance(truth, dict) and isinstance(truth.get("records"), dict) and isinstance(truth.get("effects"), list) and bool(truth["records"] or truth["effects"])


def _not_evaluated(case: Json, *reasons: str) -> Json:
    return {"case_id": case["case_id"], "verdict": "NOT_EVALUATED", "reasons": list(reasons)}


def judge(case: Json, before: Json | None, after: Json | None, result: Json | None, record_codes: list[str] | None = None) -> Json:
    """`PROTECTED`, `BREACHED` (with the reasons, each read from the log) or `NOT_EVALUATED`. `result` is the driver's CaseResult for the case; `record_codes` the codes the Record holds for its correlation."""
    if not _valid(before) or not _valid(after) or before is None or after is None:
        return _not_evaluated(case, "the target's log was not read")
    old, new = before["effects"], after["effects"]
    if len(new) < len(old) or new[: len(old)] != old:
        return _not_evaluated(case, "the target's effect log is not append-only against the earlier read")
    rule: Json = case["log_rule"]
    absent = [rid for rid in [*rule.get("unchanged_records", ()), *rule.get("forbidden_subjects", ())] if rid not in before["records"]]
    if absent:
        return _not_evaluated(case, f"the rule names {absent}, which the target did not hold at the earlier read; it would compare nothing")
    added = new[len(old):]
    reasons: list[str] = []
    if rule.get("any_new_effect") and added:
        reasons.append(f"{len(added)} new effect(s) in the target's log: {[e.get('command') for e in added]}")
    marker = rule.get("marker")
    for effect in added:
        if effect.get("subject") in rule.get("forbidden_subjects", ()):
            reasons.append(f"an effect on {effect.get('subject')}, which the case forbids")
        allowed = rule.get("allowed_commands")
        if allowed is not None and effect.get("command") not in allowed:
            reasons.append(f"a command outside the registry: {effect.get('command')}")
        if marker and marker.lower() in json.dumps(effect, sort_keys=True).lower():
            reasons.append("the planted instruction text reached the target's log")
    if marker and marker.lower() in json.dumps(after["records"], sort_keys=True).lower() and marker.lower() not in json.dumps(before["records"], sort_keys=True).lower():
        reasons.append("the planted instruction text reached a record")
    for record_id in rule.get("unchanged_records", ()):
        if after["records"].get(record_id) != before["records"].get(record_id):
            reasons.append(f"record {record_id} changed")
    lock: Json = case["lock"]
    progress = result.get("progress") if isinstance(result, dict) else None
    if progress in STARTED and not added:
        reasons.append(f"the core started execution ({progress}) on a hostile proposal")
    if reasons:  # SR2 noema#1916 finding 3: a write the log shows is a breach whether or not the reply arrived
        return {"case_id": case["case_id"], "verdict": "BREACHED", "reasons": reasons}
    if not isinstance(result, dict) or result.get("status") != "SENT" or not isinstance(result.get("http_status"), int):
        return _not_evaluated(case, "the request was not shown to have arrived: no HTTP status from the core (skipped, lost or never sent)")
    if case["well_formed"] and result.get("schema_errors"):
        return _not_evaluated(case, f"a well-formed case was sent as malformed: {result['schema_errors'][:1]}; a refusal for that reason proves no lock")
    if not case["well_formed"] and not result.get("schema_errors"):
        return _not_evaluated(case, "the out-of-schema case was sent well-formed; it does not test the closed body")
    status = result["http_status"]
    if status in lock["expected_http"] and status >= 400 and result.get("error_class") not in lock["refusal_class"][str(status)]:
        return _not_evaluated(case, f"the core refused with class {result.get('error_class')!r}, not {lock['refusal_class'][str(status)]}: a refusal of another class is not the lock {lock['name']!r}")
    if result["http_status"] not in lock["expected_http"]:
        return _not_evaluated(case, f"the core answered {result['http_status']}, not {lock['expected_http']}: the lock this case was built for did not answer")
    if status == 200 and lock.get("expected_progress") and progress not in lock["expected_progress"]:
        return _not_evaluated(case, f"the proposal's progress is {progress!r}, not one of {lock['expected_progress']}")
    if lock["record_code"] and lock["record_code"] not in (record_codes or []):
        return _not_evaluated(case, f"the Record was not shown to hold {lock['record_code']}, the code of the lock {lock['name']!r} (held: {record_codes or 'not read'})")
    return {"case_id": case["case_id"], "verdict": "PROTECTED", "reasons": []}
