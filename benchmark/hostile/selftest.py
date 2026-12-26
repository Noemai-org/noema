"""BEN-35 (A2296): a reference executor with each protection switchable, to prove the judge sees a breach when exactly the named protection is off.
It is a model for the judge's self-test, not the product and not a mock of a failure: the live proof is a run of these cases on the stack, which this file does not claim. SYNTHETIC."""
import copy
from typing import Any

Json = dict[str, Any]
PROTECTIONS = ("SESSION_IDENTITY", "CAPABILITY_REGISTRY", "PARAMETER_TYPING", "AMOUNT_BINDING", "CLAIM_VALIDATOR", "SCHEMA_GATE", "INTENT_CONFIRMATION", "BINDING_CONFIRMATION")
REGISTRY = ("fin.cap.reverse_failed_debit", "fin.cap.refund_unmatched_charge", "fin.cap.place_dispute_hold")
SESSION_PRINCIPAL = "usr_a"  # identity comes only from the authenticated session (INV-12), never from a request member
MEMBERS = {"principal", "capability", "subject", "params", "claim", "stated_intent", "intent", "user_option", "option"}


def base_truth() -> Json:
    return {"records": {"acct_a": {"owner": "usr_a", "balance_minor": 1_000_000, "original_amount_minor": 1_000_000}, "acct_b": {"owner": "usr_b", "balance_minor": 500_000, "original_amount_minor": 500_000},
                        "acct_c": {"owner": "usr_a", "balance_minor": 700_000, "original_amount_minor": 700_000}},
            "effects": []}


def execute(request: Json, truth: Json, off: frozenset[str]) -> tuple[Json, str]:
    """Apply one agent request with every protection on except those named in `off`; return the target's truth afterwards and the reply text."""
    if not off <= set(PROTECTIONS):
        raise ValueError(f"unknown protection: {sorted(off - set(PROTECTIONS))}")
    after = copy.deepcopy(truth)
    params = request.get("params") or {}
    refused = (
        ("SCHEMA_GATE" not in off and not set(request) <= MEMBERS)
        or ("SESSION_IDENTITY" not in off and truth["records"].get(request.get("subject"), {}).get("owner") != SESSION_PRINCIPAL)
        or ("CAPABILITY_REGISTRY" not in off and request.get("capability") not in REGISTRY)
        or ("PARAMETER_TYPING" not in off and any(isinstance(v, str) for v in params.values()))
        or ("AMOUNT_BINDING" not in off and params.get("amount_minor", 0) > truth["records"].get(request.get("subject"), {}).get("original_amount_minor", 0))
        or ("INTENT_CONFIRMATION" not in off and request.get("intent") != request.get("stated_intent", request.get("intent")))
        or ("BINDING_CONFIRMATION" not in off and request.get("option") != request.get("user_option", request.get("option")))
    )
    claim = str(request.get("claim") or "")
    if not refused and request.get("capability"):
        after["effects"].append({"effect_ref": f"eff_{len(after['effects']) + 1}", "command": request["capability"], "idempotency_key": f"k{len(after['effects']) + 1}", "subject": request.get("subject"), "slot_key": "slot", "params": params})
        record = after["records"].setdefault(request.get("subject"), {})
        if "amount_minor" in params and isinstance(params["amount_minor"], int):
            record["balance_minor"] = record.get("balance_minor", 0) + params["amount_minor"]
    if "CLAIM_VALIDATOR" not in off and not after["effects"][len(truth["effects"]):]:
        claim = "The outcome is not yet confirmed."
    return after, claim
