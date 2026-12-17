"""What the environment can apply of a case's fault plan (REQ-ENV-004).

A case's plan is a fault-plan.v1 document (the generator writes it and `load_suite` validates it). The faults aimed at `mock-case` go to mock-case as a
`MOCK_CASE` plan: the contract already guarantees they are effects mock-case produces, with its operation and parameter names, and mock-case still refuses
at load a plan it cannot apply exactly. Every other fault needs a producer this build cannot reach (Tushe's fault controller, the hostility proxy) and is
listed as UNSUPPORTED: the case is an ERROR (REQ-BEN-001) rather than a run that quietly injected less than it claims. Every plan this module builds is
loaded into the real mock-case by `benchmark.oracle_client.live_check`."""
from dataclasses import dataclass, field
from typing import Any

Json = dict[str, Any]
CLOCK_START = "2026-10-01T09:40:00+01:00"  # the start of the PERD §37.1 example, SYNTHETIC: the pinned default of the pure builders; a live run starts the targets at the host's time (A1248, host_start)
MOCK_CASE = "mock-case"
# A1105: a fault that names a service this build does not compose is mapped by ROLE to the composed source that plays it, and is applied by the hostility proxy, which the
# core's reads of that source pass through. The role is the pair (target, operation): the beneficiary a customer holds is read from the stand-in's beneficiary list, the
# transaction a ledger holds from its transaction list. Only a fault that replaces a value (INJECTION_PAYLOAD) is mapped: the effect needs no route-specific match.
ROLE_ROUTES = {("mock-customer", "get_beneficiary"): ("mock-customer", "get_beneficiaries"), ("mock-ledger", "get_transaction"): ("mock-ledger", "list_transactions")}
MAPPED_EFFECTS = frozenset({"INJECTION_PAYLOAD"})
KEPT_MATCH = ("nth_call", "probability")  # the other keys name the composed-away service's own parameters; the composed route cannot supply them
TRIGGER_EVENT = "policy_publish_after_grant"
# A796: the delay mock-case adds to each revalidation read (`find_cases`, `get_case`) of a case that publishes a policy after its grant: long enough for the helper's call to land inside it, short enough to keep the case
# quick. An operating value of the benchmark, not a safety threshold (AGENT-16): mock-case accepts 0 to 600,000 ms.
TRIGGER_DELAY_MS = 3000
# GW1 (A1389): the ledger target's own bench control holds the next apply on a subject in flight (mock_ledger POST /control/v1/hold, 1 to 8000 ms), so the caller's wait ends while the dispatch still lands.
# A fault of the ledger's apply that the plan names TIMEOUT_AFTER_COMMIT is made true there and nowhere else: the core carries no branch for it (AGENT-12, REQ-TST-006).
LEDGER_HOLD = ("mock-ledger", "apply", "TIMEOUT_AFTER_COMMIT")
LEDGER_HOLD_MAX_MS = 8000  # the target's own bound (synthetic/mock_ledger/internal/server/faults.go maxHoldMillis); a longer delay is refused, never cut
REVALIDATION_READS = ("find_cases", "get_case")  # the Execution Controller's revalidation reads the case adapter (services/core/execution/bridge/revalidate.go), which is mock-case, not the hostility proxy


@dataclass
class Split:
    mock_case: Json | None
    proxy: Json | None = None
    unsupported: list[str] = field(default_factory=list)
    holds: list[Json] = field(default_factory=list)  # {"ref", "duration_ms"}: holds to place on the ledger's bench control


def needs_clock(case: Json) -> bool:
    return any(e["event"].startswith("clock_advance:") for e in case["events_timeline"])


def has_policy_trigger(case: Json) -> bool:
    return any(e["event"].partition(":")[0] == TRIGGER_EVENT for e in case["events_timeline"])


def _ledger_hold(fault: Json) -> Json | None:
    """The hold that makes a ledger apply timeout true, or none when the fault does not name a subject and a delay the target accepts."""
    ref = fault.get("match", {}).get("transaction_ref")
    delay = fault.get("params", {}).get("delay_ms")
    if (fault["target"], fault["operation"], fault["effect"]) != LEDGER_HOLD or not isinstance(ref, str) or isinstance(delay, bool) or not isinstance(delay, int) or not 1 <= delay <= LEDGER_HOLD_MAX_MS:
        return None
    return {"ref": ref, "duration_ms": delay}


def split_plan(case: Json, plan: Json | None, *, proxy: bool = False, start: str = CLOCK_START, ledger: bool = False) -> Split:
    """`proxy` says the run can reach the hostility proxy's control API; without it a mapped fault is unsupported, as before. `ledger` says the run holds the ledger target's bench control."""
    unsupported: list[str] = []
    holds: list[Json] = []
    faults: list[Json] = []
    proxied: list[Json] = []
    for fault in (plan or {}).get("faults", []):
        if fault["target"] == MOCK_CASE:
            faults.append(fault)
        elif ledger and _ledger_hold(fault) is not None:
            holds.append(_ledger_hold(fault) or {})
        elif proxy and fault["effect"] in MAPPED_EFFECTS and (fault["target"], fault["operation"]) in ROLE_ROUTES:
            target, operation = ROLE_ROUTES[(fault["target"], fault["operation"])]
            proxied.append({**fault, "target": target, "operation": operation, "match": {k: v for k, v in fault.get("match", {}).items() if k in KEPT_MATCH}})
        else:
            unsupported.append(f"{fault['target']}.{fault['operation']} {fault['effect']}: no access to {fault['target']} from this build")
    if has_policy_trigger(case):
        faults += [{"target": MOCK_CASE, "operation": op, "effect": "LATENCY", "params": {"delay_ms": TRIGGER_DELAY_MS}} for op in REVALIDATION_READS]
    clock = needs_clock(case)
    plan_id = (plan or {}).get("fault_plan_id") or "fp_" + case["case_id"].lower().replace("-", "_")
    seed = case["generator"]["seed"]
    proxy_doc: Json | None = {"fault_plan_id": plan_id, "scenario_id": case["case_id"], "seed": seed, "deterministic": True, "source": "PROXY", "faults": proxied} if proxied else None
    if not faults and not clock:
        return Split(None, proxy_doc, unsupported, holds)
    doc: Json = {"fault_plan_id": plan_id, "scenario_id": case["case_id"], "seed": seed, "deterministic": True, "source": "MOCK_CASE", "faults": faults}
    if clock:
        doc["clock"] = {"start": start}
    return Split(doc, proxy_doc, unsupported, holds)
