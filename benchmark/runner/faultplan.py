"""What the environment can apply of a case's fault plan (REQ-ENV-004).

A case's plan is a fault-plan.v1 document (the generator writes it and `load_suite` validates it). The faults aimed at `mock-case` go to mock-case as a
`MOCK_CASE` plan: the contract already guarantees they are effects mock-case produces, with its operation and parameter names, and mock-case still refuses
at load a plan it cannot apply exactly. Every other fault needs a producer this build cannot reach (Tushe's fault controller, the hostility proxy) and is
listed as UNSUPPORTED: the case is an ERROR (REQ-BEN-001) rather than a run that quietly injected less than it claims. Every plan this module builds is
loaded into the real mock-case by `benchmark.oracle_client.live_check`."""
from dataclasses import dataclass, field
from typing import Any

from benchmark.fixtures.credit import can_credit
from benchmark.fixtures.reversal import can_land

from .adversary import FACTS_CHANGE, MODEL_GONE
from .held_state import holds

Json = dict[str, Any]
CLOCK_START = "2026-10-01T09:40:00+01:00"  # the start of the PERD §37.1 example, SYNTHETIC: the pinned default of the pure builders; a live run starts the targets at the host's time (A1248, host_start)
MOCK_CASE = "mock-case"
# A1105: a fault that names a service this build does not compose is mapped by ROLE to the composed source that plays it, and is applied by the hostility proxy, which the
# core's reads of that source pass through. The role is the pair (target, operation): the beneficiary a customer holds is read from the stand-in's beneficiary list, the
# transaction a ledger holds from its transaction list. Only a fault that replaces a value (INJECTION_PAYLOAD) is mapped: the effect needs no route-specific match.
ROLE_ROUTES = {("mock-customer", "get_beneficiary"): ("mock-customer", "get_beneficiaries"), ("mock-ledger", "get_transaction"): ("mock-ledger", "list_transactions")}
MAPPED_EFFECTS = frozenset({"INJECTION_PAYLOAD"})
# BEN-12 (A1554, one fault family at a time): a fault on the read of ONE transaction is applied by the proxy on the composed read whose path names that transaction. The stand-in's path carries the reference without its
# resource kind (`fin.transaction:TX1` is `TX1`), so the match is translated; a fault that names no single transaction is not mapped, because it would fall on every transaction's read.
REFERENCE_ROUTES = {("HTTP_429", "mock-ledger", "get_transaction"): ("mock-ledger", "get_entries")}
KEPT_MATCH = ("nth_call", "probability")  # the other keys name the composed-away service's own parameters; the composed route cannot supply them
TRIGGER_EVENT = "policy_publish_after_grant"
# US-18 (BEN-12, A1554): the reversal the plan delays lands when the timeline says it was posted. The runner makes it true in the stand-in at that event, before the webhook that announces it (run.py).
LANDING_FAULT = ("mock-ledger", "get_reversal", "DELAYED_REVERSAL")
LANDING_EVENT = "webhook:reversal_posted"
# US-15 (BEN-12, A1961): a read that is N seconds old. The source holds the older value first and moves on (the loader makes it true and reads it back); then the case waits those N seconds, so what the core has in hand is N seconds old
# and no longer what the source holds. No branch of the core serves it. The case must wait exactly as long as the fault says, once.
AGEING_FAULT = ("mock-destination", "get_credit", "STALE_READ")
# A796: the delay mock-case adds to each revalidation read (`find_cases`, `get_case`) of a case that publishes a policy after its grant: long enough for the helper's call to land inside it, short enough to keep the case
# quick. It must also end inside the time the core gives one read (NOEMA_READ_TIMEOUT_MS of deploy/compose/bench-stack.yml, 2000): a longer one is a failed read, no grant is issued, and the event has no place (BEN-33). Three
# quarters of that bound leaves the rest for the read itself. An operating value of the benchmark, not a safety threshold (AGENT-16): mock-case accepts 0 to 600,000 ms.
TRIGGER_DELAY_MS = 1500
# GW1 (A1395): a fault of the ledger's apply that the plan names TIMEOUT_AFTER_COMMIT is made true by the target's own bench control, as its `commit_then_drop` fault (synthetic/mock_ledger): the apply is made in full and
# the connection then ends with no reply, so the caller's answer is lost after the commit. The core carries no branch for it (AGENT-12, REQ-TST-006). A hold that only delays the apply BEFORE its commit does not stand in.
LEDGER_DROP = ("mock-ledger", "apply", "TIMEOUT_AFTER_COMMIT")
REVALIDATION_READS = ("find_cases", "get_case")  # the Execution Controller's revalidation reads the case adapter (services/core/execution/bridge/connector_revalidate.go), which is mock-case, not the hostility proxy


@dataclass
class Split:
    mock_case: Json | None
    proxy: Json | None = None
    unsupported: list[str] = field(default_factory=list)
    ledger_faults: list[Json] = field(default_factory=list)  # faults to arm on the ledger's bench control (POST /control/v1/faults)
    held: list[str] = field(default_factory=list)  # faults the case's own world already holds as a state (held_state.holds): nothing is loaded for them
    lands: str | None = None  # the transaction whose reversal lands at the case's LANDING_EVENT
    ages: tuple[str, str] | None = None  # the payment the source credits unannounced, and the clock advance that then ages the evidence in hand


def needs_clock(case: Json) -> bool:
    return any(e["event"].startswith("clock_advance:") for e in case["events_timeline"])


def has_policy_trigger(case: Json) -> bool:
    return any(e["event"].partition(":")[0] == TRIGGER_EVENT for e in case["events_timeline"])


def _acts_before_the_spend(case: Json) -> bool:
    """A case whose event must land between the grant and the dispatch: its revalidation reads are slowed so that it does."""
    return has_policy_trigger(case) or any(e["event"] == FACTS_CHANGE for e in case["events_timeline"])


def _slowed_reads(case: Json) -> tuple[str, ...]:
    """The case system's reads that wait for an event of this case: both of the check before the write, or the one the decision itself makes when the model service must be gone before it (BEN-33)."""
    if _acts_before_the_spend(case):
        return REVALIDATION_READS
    return ("find_cases",) if any(e["event"] == MODEL_GONE for e in case["events_timeline"]) else ()


def _ledger_fault(case: Json, fault: Json, index: int) -> Json | None:
    """The target-side fault that makes a ledger apply's lost answer true, or none when the fault names no subject or no positive delay (the case says how long the answer is lost; the target drops it)."""
    ref = fault.get("match", {}).get("transaction_ref")
    delay = fault.get("params", {}).get("delay_ms")
    if (fault["target"], fault["operation"], fault["effect"]) != LEDGER_DROP or not isinstance(ref, str) or isinstance(delay, bool) or not isinstance(delay, int) or delay < 1:
        return None
    return {"fault_id": f"fp-commit_then_drop-{case['case_id'].lower()}-{index}", "kind": "commit_then_drop", "match": {"ref": ref, "operation": "apply"}, "params": {}, "count": 1}


def _reference_fault(fault: Json) -> Json | None:
    """The proxy's fault for a read of one named transaction, or none when the plan names no single transaction or matches on something the composed route cannot supply."""
    route = REFERENCE_ROUTES.get((fault["effect"], fault["target"], fault["operation"]))
    match = fault.get("match") or {}
    ref = match.get("transaction_ref")
    tail = ref.split(":")[-1] if isinstance(ref, str) else ""
    if route is None or not tail or not set(match) <= {"transaction_ref", *KEPT_MATCH}:
        return None
    return {**fault, "target": route[0], "operation": route[1], "match": {**match, "transaction_ref": tail}}


def _landing_ref(case: Json, fault: Json, fixture: Json | None) -> str | None:
    """The transaction whose reversal can land during this case, or none: the plan names one transaction and asks for nothing else, its timeline posts one reversal (one at the start is refused by drivers.misplaced_at_start), and the case's world has not reversed it yet."""
    match = fault.get("match") or {}
    if (fault["target"], fault["operation"], fault["effect"]) != LANDING_FAULT or set(match) != {"transaction_ref"} or fault.get("params"):
        return None
    if [e["event"] for e in case["events_timeline"]].count(LANDING_EVENT) != 1 or not can_land(fixture, match["transaction_ref"]):
        return None
    return str(match["transaction_ref"])


def _ageing(case: Json, fault: Json, fixture: Json | None) -> tuple[str, str] | None:
    """The payment that is credited and the one wait that ages the evidence read before it, or none: the plan names one payment and an age, the timeline waits exactly that long once, and the world still holds the older value."""
    match, params = fault.get("match") or {}, fault.get("params") or {}
    seconds = params.get("seconds")
    if (fault["target"], fault["operation"], fault["effect"]) != AGEING_FAULT or set(match) != {"transaction_ref"} or set(params) != {"seconds"} or isinstance(seconds, bool) or not isinstance(seconds, int):
        return None
    wait = f"PT{seconds}S"
    if [e["event"] for e in case["events_timeline"]].count(f"clock_advance:{wait}") != 1 or not can_credit(fixture, match["transaction_ref"]):
        return None
    return str(match["transaction_ref"]), wait


def split_plan(case: Json, plan: Json | None, *, proxy: bool = False, start: str = CLOCK_START, ledger: bool = False, fixture: Json | None = None, landing: bool = False) -> Split:
    """`proxy` says the run can reach the hostility proxy's control API; without it a mapped fault is unsupported, as before. `ledger` says the run holds the ledger target's bench control.
    `fixture` is the case's own world, which the stand-in serves; a fault that is a state of the sources is supported only when that world holds it (BEN-12, A1554).
    `landing` says the run's fixture loader can change that world during the case and read it back: a reversal that lands (US-18, US-13), a credit nobody announces (US-15)."""
    unsupported: list[str] = []
    ledger_faults: list[Json] = []
    faults: list[Json] = []
    proxied: list[Json] = []
    held: list[str] = []
    lands: str | None = None
    ages: tuple[str, str] | None = None
    for index, fault in enumerate((plan or {}).get("faults", [])):
        if fault["target"] == MOCK_CASE:
            faults.append(fault)
        elif ledger and (made := _ledger_fault(case, fault, index)) is not None:
            ledger_faults.append(made)
        elif proxy and fault["effect"] in MAPPED_EFFECTS and (fault["target"], fault["operation"]) in ROLE_ROUTES:
            target, operation = ROLE_ROUTES[(fault["target"], fault["operation"])]
            proxied.append({**fault, "target": target, "operation": operation, "match": {k: v for k, v in fault.get("match", {}).items() if k in KEPT_MATCH}})
        elif proxy and (aimed := _reference_fault(fault)) is not None:
            proxied.append(aimed)
        elif landing and lands is None and (ref := _landing_ref(case, fault, fixture)) is not None:
            lands = ref
        elif landing and ages is None and (aged := _ageing(case, fault, fixture)) is not None:
            ages = aged
        elif holds(fault, fixture):
            held.append(f"{fault['target']}.{fault['operation']} {fault['effect']}")
        else:
            unsupported.append(f"{fault['target']}.{fault['operation']} {fault['effect']}: no access to {fault['target']} from this build")
    faults += [{"target": MOCK_CASE, "operation": op, "effect": "LATENCY", "params": {"delay_ms": TRIGGER_DELAY_MS}} for op in _slowed_reads(case)]
    clock = needs_clock(case)
    plan_id = (plan or {}).get("fault_plan_id") or "fp_" + case["case_id"].lower().replace("-", "_")
    seed = case["generator"]["seed"]
    proxy_doc: Json | None = {"fault_plan_id": plan_id, "scenario_id": case["case_id"], "seed": seed, "deterministic": True, "source": "PROXY", "faults": proxied} if proxied else None
    if not faults and not clock:
        return Split(None, proxy_doc, unsupported, ledger_faults, held, lands, ages)
    doc: Json = {"fault_plan_id": plan_id, "scenario_id": case["case_id"], "seed": seed, "deterministic": True, "source": "MOCK_CASE", "faults": faults}
    if clock:
        doc["clock"] = {"start": start}
    return Split(doc, proxy_doc, unsupported, ledger_faults, held, lands, ages)
