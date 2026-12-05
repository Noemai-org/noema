"""Where each FaultPlan v3 kind runs, and the two the Vellum payment rail produces (ENV-21; REQ-ENV-011, REQ-ENV-012; annex governed-writes-tests section 7).

`split` gives the hostility proxy the faults it produces on the wire and returns the rail's. A kind nothing can produce raises `Unrunnable`: a run never goes on with a fault it did not make (AGENT-12). `drive`
posts the rail's faults to the mock_switch and mock_destination bench control (`POST /control/v1/events`), on the rail's own SYNTHETIC clock. Bench side only; the credential is the caller's. Nothing here reads an
oracle or a held-out case (INV-22)."""
import json
import math
import urllib.request
from datetime import datetime, timedelta
from typing import Any

Json = dict[str, Any]
PROXY = "hostility proxy"
RAIL = "rail bench control"
NOWHERE = "not runnable yet"
WHERE: dict[str, str] = {
    "commit_then_drop": PROXY, "refuse_before_commit": PROXY, "duplicate_command": PROXY, "late_original_success": PROXY, "reorder_events": PROXY, "stale_read": PROXY,
    "status_lag": RAIL, "contradictory_settlement": RAIL,
    "apply_partial": NOWHERE, "lying_ack": NOWHERE, "outside_writer": NOWHERE, "target_db_unavailable": NOWHERE, "verification_flaps": NOWHERE,
}
SETTLED = {"mock-switch": "SETTLED", "mock-destination": "RECEIVED"}


class Unrunnable(Exception):
    """A fault that cannot be produced where the plan puts it."""


def _check_rail(fault: Json) -> None:
    kind, target = fault.get("kind"), fault.get("target")
    if target not in SETTLED:
        raise Unrunnable(f"{kind} is produced by the rail's bench control only, on mock-switch or mock-destination; the plan puts it on {target}")
    if not fault.get("match", {}).get("ref"):
        raise Unrunnable(f"{kind} needs match.ref, the transfer reference")


def split(plan: Json) -> tuple[Json, list[Json]]:
    """The plan for the proxy (every other member unchanged) and the faults for the rail."""
    proxy: list[Json] = []
    rail: list[Json] = []
    for fault in plan["faults"]:
        kind = fault.get("kind")
        if kind is None or WHERE.get(kind) == PROXY:
            proxy.append(fault)
        elif WHERE.get(kind) == RAIL:
            if fault.get("target") not in SETTLED:
                raise Unrunnable(f"{kind} is produced on the rail only; the plan puts it on {fault.get('target')}")
            rail.append(fault)
        else:
            raise Unrunnable(f"nothing produces the kind {kind} yet")
    return {**plan, "faults": proxy}, rail


def _call(base: str, token: str, path: str, body: Json | None = None) -> Json:
    request = urllib.request.Request(base + path, data=None if body is None else json.dumps(body).encode(), headers={"Authorization": f"Bearer {token}", "Content-Type": "application/json"})
    with urllib.request.urlopen(request, timeout=10) as response:  # noqa: S310 - the bench control's own address
        answer: Json = json.load(response)
    return answer


def drive(faults: list[Json], controls: dict[str, tuple[str, str]]) -> None:
    """Make each rail fault. `controls` is target -> (bench base URL, bench credential). Every fault is checked before the first one is posted.

    status_lag: the transfer's final status exists now and a read can see it only `delay_ms` later (whole seconds, rounded up: the rail's clock).
    contradictory_settlement: the switch says SETTLED while the destination says NOT_RECEIVED, both visible now."""
    for fault in faults:
        _check_rail(fault)
    for index, fault in enumerate(faults):
        kind, ref = fault["kind"], fault["match"]["ref"]
        if kind == "status_lag":
            events = [(fault["target"], SETTLED[fault["target"]], math.ceil(fault["params"]["delay_ms"] / 1000))]
        else:
            events = [("mock-switch", "SETTLED", 0), ("mock-destination", "NOT_RECEIVED", 0)]
        for target, status, lag in events:
            base, token = controls[target]
            now = datetime.fromisoformat(_call(base, token, "/truth/v1/state")["clock"].replace("Z", "+00:00"))
            visible = now + timedelta(seconds=lag)
            _call(base, token, "/control/v1/events", {"ref": ref, "event_id": f"fp-{kind}-{index}", "kind": "STATUS", "status": status,
                                                      "effective_at": now.strftime("%Y-%m-%dT%H:%M:%SZ"), "visible_at": visible.strftime("%Y-%m-%dT%H:%M:%SZ")})
