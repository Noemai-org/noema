"""From an archetype's faults to a fault-plan.v1 document (PERD §37.1, REQ-ENV-004; contracts/schemas/fault-plan.v1.json).

An archetype states the fault its scenario needs. Whether a producer exists for it is a separate question: the state-change effects exist only in Tushe's fault controller, a fault of the ledger target's write must
be one the ledger or the proxy can make, and so on. A fault no producer has is never dropped silently: the case carries a `needs_fault:<EFFECT>.<operation>` timeline marker, which the runner has no driver for, so
the case is an ERROR that says what is missing until a producer is built (the benchmark owner owns the plan; the ledger target, the proxy and Tushe own the producers)."""
from typing import Any

Json = dict[str, Any]
LEDGER_WRITE = ("mock-ledger", "apply")
# The effects a write of the ledger target can meet: the target's own bench faults (synthetic/mock_ledger README; `runner.faultplan` names which one plays which effect) and the proxy's. No producer answers a write with
# another write's stored result under the same key, so IDEMPOTENCY_COLLISION has none.
LEDGER_WRITE_EFFECTS = frozenset({
    "TIMEOUT_BEFORE_COMMIT", "TIMEOUT_AFTER_COMMIT", "DROP_RESPONSE", "HTTP_200_SEMANTIC_PENDING", "NEAR_TIMEOUT_BEFORE", "NEAR_TIMEOUT_AFTER", "CONCURRENT_MODIFICATION", "SERVICE_UNAVAILABLE",
    "LATENCY", "HTTP_429", "HTTP_5XX",
})
# The four state-change effects exist only in Tushe's fault controller (the contract's reading rule 3).
TUSHE_EFFECTS = frozenset({"SPLIT_STATE", "DEBIT_WITHOUT_CREDIT", "DELAYED_SETTLEMENT", "DELAYED_REVERSAL"})
# Effects that never come from the hostility proxy (reading rule 4): the contract gives their plan the source TUSHE, whichever environment target makes them.
TUSHE_NATIVE = TUSHE_EFFECTS | {"CONCURRENT_MODIFICATION", "PAGINATE", "POLICY_MUTATION", "HTTP_200_SEMANTIC_PENDING", "IDEMPOTENCY_COLLISION"}


def normalise(fault: Json) -> tuple[Json | None, str | None]:
    """(the fault as the contract allows it, None) or (None, "<EFFECT>.<operation>") when no producer has it."""
    if (fault["target"], fault["operation"]) == LEDGER_WRITE and fault["effect"] not in LEDGER_WRITE_EFFECTS:
        return None, f"{fault['effect']}.{fault['operation']}"
    return fault, None


def source_of(faults: list[Json]) -> str:
    """Who produces the plan (contract reading rules 2 to 4)."""
    return "TUSHE" if any(f["effect"] in TUSHE_NATIVE for f in faults) else "PROXY"


def plan_id(case_id: str) -> str:
    return "fp_" + case_id.lower().replace("-", "_")


def plan_document(case_id: str, seed: int, faults: list[Json]) -> tuple[Json | None, list[str]]:
    """(the plan, the faults nobody produces). The plan is None when nothing in it can be produced."""
    produced: list[Json] = []
    missing: list[str] = []
    for fault in faults:
        out, reason = normalise(fault)
        if out is None:
            missing.append(reason or fault["effect"])
        else:
            produced.append(out)
    if not produced:
        return None, missing
    return {"fault_plan_id": plan_id(case_id), "scenario_id": case_id, "seed": seed, "deterministic": True, "source": source_of(produced), "faults": produced}, missing
