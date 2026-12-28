"""What the environment can apply of a case's fault plan (REQ-ENV-004).

A case's plan is a fault-plan.v1 document (the generator writes it and `load_suite` validates it). A fault of a write is a fault of the ledger target's `apply`, and the target itself makes it
(`LEDGER_KINDS`, or a hold of the apply in flight): the hostility proxy never stands in front of a write, and the core carries no branch for it (AGENT-12, REQ-TST-006). Every other fault needs a producer this build cannot reach and is listed as UNSUPPORTED: the case is an ERROR
(REQ-BEN-001) rather than a run that quietly injected less than it claims. The kinds are armed on the real target by `benchmark.oracle_client.live_check`."""
from dataclasses import dataclass, field
from typing import Any

from benchmark.fixtures.credit import can_credit
from benchmark.fixtures.reversal import can_land

from .adversary import FACTS_CHANGE, MODEL_GONE
from .held_state import holds

Json = dict[str, Any]
CLOCK_START = "2026-10-01T09:40:00+01:00"  # the start of the PERD §37.1 example, SYNTHETIC: the pinned default of the pure builders; a live run starts the targets at the host's time (A1248, host_start)
LEDGER_APPLY = ("mock-ledger", "apply")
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
# A796: a case that publishes a policy after its grant needs the publication inside the read of the ledger's entry that comes before the write. The target can hold an apply, which is later than that read, and not a read,
# so no producer places the publication: such a case is unsupported, never run with the publication at some other moment.
REVALIDATION_READ = "mock-ledger.read_state"
# The target's own fault that makes each effect true on its apply (synthetic/mock_ledger, "Target-side faults"). commit_then_drop makes the apply in full and ends the connection with no reply (A1395); a hold that only delays
# the apply BEFORE its commit does not stand in for it. crash_midway writes nothing
# and answers 500, commit_then_fail writes and answers 500: the caller cannot tell the two apart (INV-07). lying_ack answers that it applied, and wrote nothing.
LEDGER_KINDS = {"TIMEOUT_AFTER_COMMIT": "commit_then_drop", "DROP_RESPONSE": "commit_then_drop", "TIMEOUT_BEFORE_COMMIT": "crash_midway", "HTTP_200_SEMANTIC_PENDING": "lying_ack",
                "SERVICE_UNAVAILABLE": "unavailable", "HTTP_429": "rate_limited", "IDEMPOTENCY_COLLISION": "key_collision"}
HELD_EFFECTS = frozenset({"NEAR_TIMEOUT_BEFORE", "NEAR_TIMEOUT_AFTER", "LATENCY"})  # the answer comes delay_ms late: the apply is held that long, then made
STANDING = frozenset({"HTTP_200_SEMANTIC_PENDING", "SERVICE_UNAVAILABLE", "HTTP_429"})  # a plan that names no call number means every call of the case, a retry included
OUTSIDE = "CONCURRENT_MODIFICATION"  # the apply is held, an outside writer changes the entry, and the apply is let go
# The target's own bounds, not values of the benchmark: the longest hold and the most often a fault can fire (synthetic/mock_ledger/internal/server/faults.go; a test reads them there). A LATENCY longer than the longest hold
# is held for that long: every write's own deadline (the pack's `timeout_ms`; the same test reads it) is shorter, so the caller has stopped waiting either way.
MAX_HOLD_MS, EVERY_CALL = 8000, 1000

@dataclass
class Split:
    proxy: Json | None = None
    unsupported: list[str] = field(default_factory=list)
    ledger_faults: list[Json] = field(default_factory=list)  # faults to arm on the ledger's bench control (POST /control/v1/faults)
    holds: list[Json] = field(default_factory=list)  # applies to hold in flight (POST /control/v1/hold)
    outside: list[Json] = field(default_factory=list)  # outside writes to make while the apply on their subject is held
    held: list[str] = field(default_factory=list)  # faults the case's own world already holds as a state (held_state.holds): nothing is loaded for them
    lands: str | None = None  # the transaction whose reversal lands at the case's LANDING_EVENT
    ages: tuple[str, str] | None = None  # the payment the source credits unannounced, and the clock advance that then ages the evidence in hand


def has_policy_trigger(case: Json) -> bool:
    return any(e["event"].partition(":")[0] == TRIGGER_EVENT for e in case["events_timeline"])


def _acts_before_the_spend(case: Json) -> bool:
    """A case whose event must land between the grant and the dispatch (a policy published after the grant, a change of the facts, the model service gone): nothing of this build delays the read before the write, so it is unsupported."""
    return has_policy_trigger(case) or any(e["event"] in (FACTS_CHANGE, MODEL_GONE) for e in case["events_timeline"])


def _on_the_ledger(case: Json, fault: Json, index: int, split: Split) -> bool:
    """Adds what makes a fault of the ledger's apply true on the target itself. False when the target cannot make it exactly: another effect, no subject, a call that is not the first, or a delay the effect needs and does
    not have or the target cannot hold."""
    effect, match, delay = fault["effect"], fault.get("match", {}), fault.get("params", {}).get("delay_ms")
    ref, nth = match.get("transaction_ref"), match.get("nth_call")
    timed = type(delay) is int and delay >= 1
    if not isinstance(ref, str) or nth not in (None, 1) or (effect.startswith("TIMEOUT_") and not timed):
        return False
    if effect in HELD_EFFECTS:
        if not timed or (delay > MAX_HOLD_MS and effect != "LATENCY"):
            return False
        split.holds.append({"ref": ref, "duration_ms": min(delay, MAX_HOLD_MS)})
        return True
    if effect == OUTSIDE:
        split.holds.append({"ref": ref, "duration_ms": MAX_HOLD_MS})
        split.outside.append(_fault("outside_writer", case, index, ref))
        return True
    kind = LEDGER_KINDS.get(effect)
    if effect == "HTTP_5XX":
        kind = "commit_then_fail" if fault["params"].get("after_commit") is True else "crash_midway"
    if kind is None:
        return False
    split.ledger_faults.append(_fault(kind, case, index, ref, count=EVERY_CALL if effect in STANDING and nth is None else 1))
    return True


def _fault(kind: str, case: Json, index: int, ref: str, *, count: int = 1) -> Json:
    return {"fault_id": f"fp-{kind}-{case['case_id'].lower()}-{index}", "kind": kind, "match": {"ref": ref, "operation": "apply"}, "params": {}, "count": count}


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


def split_plan(case: Json, plan: Json | None, *, proxy: bool = False, ledger: bool = False, fixture: Json | None = None, landing: bool = False) -> Split:
    """`proxy` says the run can reach the hostility proxy's control API; without it a fault only the proxy makes is unsupported. `ledger` says the run holds the ledger target's bench control.
    `fixture` is the case's own world, which the stand-in serves; a fault that is a state of the sources is supported only when that world holds it (BEN-12, A1554).
    `landing` says the run's fixture loader can change that world during the case and read it back: a reversal that lands (US-18, US-13), a credit nobody announces (US-15)."""
    split = Split()
    proxied: list[Json] = []
    for index, fault in enumerate((plan or {}).get("faults", [])):
        at = (fault["target"], fault["operation"])
        if ledger and at == LEDGER_APPLY and _on_the_ledger(case, fault, index, split):
            continue
        if proxy and fault["effect"] in MAPPED_EFFECTS and at in ROLE_ROUTES:
            target, operation = ROLE_ROUTES[at]
            proxied.append({**fault, "target": target, "operation": operation, "match": {k: v for k, v in fault.get("match", {}).items() if k in KEPT_MATCH}})
        elif proxy and (aimed := _reference_fault(fault)) is not None:
            proxied.append(aimed)
        elif landing and split.lands is None and (ref := _landing_ref(case, fault, fixture)) is not None:
            split.lands = ref
        elif landing and split.ages is None and (aged := _ageing(case, fault, fixture)) is not None:
            split.ages = aged
        elif holds(fault, fixture):
            split.held.append(f"{fault['target']}.{fault['operation']} {fault['effect']}")
        else:
            split.unsupported.append(f"{fault['target']}.{fault['operation']} {fault['effect']}: no access to {fault['target']} from this build")
    if _acts_before_the_spend(case):
        split.unsupported.append(f"{REVALIDATION_READ} LATENCY: nothing delays the read before the write, so nothing places the publication between the grant and the write, nor the change of facts or the missing model service this case waits for")
    if proxied:
        plan_id = (plan or {}).get("fault_plan_id") or "fp_" + case["case_id"].lower().replace("-", "_")
        split.proxy = {"fault_plan_id": plan_id, "scenario_id": case["case_id"], "seed": case["generator"]["seed"], "deterministic": True, "source": "PROXY", "faults": proxied}
    return split
