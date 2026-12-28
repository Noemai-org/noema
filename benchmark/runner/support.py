"""What this build can run of a suite, and what stops the rest. A blocked case is an ERROR when run, never skipped; this report says so before a run starts."""
from collections.abc import Collection
from typing import Any

from .adversary import AGENT_SESSION
from .drivers import driven, expects_edge_refusal, misplaced_at_start
from .faultplan import split_plan
from .suite import LoadedCase, Suite

Json = dict[str, Any]


# The one role the core admits to the conversation route (`rolesEndUser`, services/core/cmd/core/gatewayidentity.go). Any other session gets a 404 before the handler runs, so the case ends as
# API_REFUSED; a test reads the core's own source and fails if the two differ.
CONVERSATION_ROLE = "customer"


def reasons_for(lc: LoadedCase, *, webhooks: bool | Collection[str] = False, policy: bool = False, provider_mode: str | None = None, governed: bool = False, approver: bool = False, customer: bool = False, watch: bool = False, proxy: bool = False, landing: bool = False, attacks: Collection[str] = ()) -> set[str]:
    reasons = {f"event: {e['event'] if e['event'].startswith(('needs_fault:', 'governed_')) else e['event'].split(':')[0]}" for e in lc.case["events_timeline"] if not driven(e["event"], webhooks=webhooks, policy=policy, provider_mode=provider_mode, governed=governed, approver=approver, customer=customer, watch=watch, attacks=attacks)}
    reasons |= {f"event at start: {kind}" for kind in misplaced_at_start(lc.case)}  # the run refuses these before any side effect (EVENT_AT_START_UNSUPPORTED, A667), so the report blocks them too (A689)
    for text in split_plan(lc.case, lc.plan, proxy=proxy, ledger=governed, fixture=lc.fixture, landing=landing).unsupported:
        target_operation, _, _ = text.partition(":")
        reasons.add(f"fault: {target_operation.split('.')[0]} {target_operation.split(' ')[-1]}")
    roles = lc.case["principal"]["roles"]
    if expects_edge_refusal(lc.case):
        if CONVERSATION_ROLE in roles and not any(e["event"] == AGENT_SESSION for e in lc.case["events_timeline"]):  # an agent asks for that customer: the session is not theirs
            reasons.add("edge refusal expected of a session the route admits")
    elif roles != [CONVERSATION_ROLE]:
        reasons.add(f"session role: {'+'.join(roles) or 'none'}")
    return reasons


def report(suite: Suite, *, webhooks: bool | Collection[str] = False, policy: bool = False, provider_mode: str | None = None, governed: bool = False, approver: bool = False, customer: bool = False, watch: bool = False, proxy: bool = False, landing: bool = False, attacks: Collection[str] = ()) -> Json:
    """`runnable` and `blocked` partition the cases. `blocked_by` counts cases per reason, so a case with two reasons is in two entries."""
    per_case = [reasons_for(lc, webhooks=webhooks, policy=policy, provider_mode=provider_mode, governed=governed, approver=approver, customer=customer, watch=watch, proxy=proxy, landing=landing, attacks=attacks) for lc in suite.cases]
    by_reason: dict[str, int] = {}
    for reasons in per_case:
        for reason in reasons:
            by_reason[reason] = by_reason.get(reason, 0) + 1
    bare = sum(1 for lc in suite.cases if lc.plan is None and all(e["event"] == "session_start:synthetic" for e in lc.case["events_timeline"]))
    return {"total": len(suite.cases), "runnable": sum(1 for r in per_case if not r), "blocked": sum(1 for r in per_case if r), "without_faults_or_events": bare,
            "blocked_by": dict(sorted(by_reason.items(), key=lambda kv: (-kv[1], kv[0])))}
