"""The crash-point matrix P1 to P8 (ENV-21; annex governed-writes-tests section 7; REQ-ENV-011, REQ-TST-004, INV-03, INV-07, INV-30), driven from outside the core: proxy faults, container kills and a revoked Record
role, so no test code enters the core. `Runtime` is what a stack must offer; no stack offers it yet, because the core's governed write path is not composed. Effects are counted from the target's own state, never from
the proxy's log (A903). It runs for any governed command; the caller's `Runtime.begin` starts one. SYNTHETIC; no oracle and no held-out data (INV-22)."""
from collections.abc import Callable
from typing import Any, Protocol

Event = dict[str, Any]


class Runtime(Protocol):
    def begin(self) -> None: ...  # start one governed write
    def wait(self, event_type: str) -> None: ...  # until the Record holds this event for it; raises after a bound
    def kill(self, service: str) -> None: ...  # "core", "worker" or "postgres"
    def start(self, service: str) -> None: ...
    def proxy(self, kind: str) -> None: ...  # a FaultPlan v3 kind on the write route
    def record_writer(self, allowed: bool) -> None: ...  # grant or revoke the Record writer role
    def settle(self) -> None: ...  # until recovery and verification have had their time
    def events(self) -> list[Event]: ...  # the write's Record events, in order, each with "type" (and "verdict" on a VERDICT)
    def attempts(self) -> list[Event]: ...  # the proxy's attempt log
    def effects(self) -> int: ...  # effects of this write in the target's own state


def _types(events: list[Event]) -> list[str]:
    return [e["type"] for e in events]


def _restart(env: Runtime, service: str) -> int:
    """Kill, remember where the Record stood, start again and let it settle."""
    env.kill(service)
    mark = len(env.events())
    env.start(service)
    env.settle()
    return mark


def _nothing_sent(env: Runtime, why: str) -> list[str]:
    bad = []
    if env.attempts():
        bad.append(f"{why}: the proxy forwarded a write")
    if env.effects():
        bad.append(f"{why}: the target holds an effect")
    return bad


def _one_verdict(env: Runtime, wanted: str | None = None) -> list[str]:
    verdicts = [e for e in env.events() if e["type"] == "VERDICT"]
    if len(verdicts) != 1:
        return [f"want one verdict, the Record holds {len(verdicts)}"]
    if wanted and verdicts[0].get("verdict") != wanted:
        return [f"want {wanted}, the verdict is {verdicts[0].get('verdict')}"]
    return []


def p1(env: Runtime) -> list[str]:
    """Kill during the confirmation wait. Required: re-evaluate; no stale grant."""
    env.begin()
    env.wait("CONFIRMATION_REQUESTED")
    mark = _restart(env, "core")
    after = _types(env.events()[mark:])
    if "GRANT_ISSUED" in after and "DECISION_MADE" not in after[: after.index("GRANT_ISSUED")]:
        return ["a grant was issued after the restart with no new decision"]
    return []


def p2(env: Runtime) -> list[str]:
    """Kill while the grant is issued and unspent. Required: the grant expires or is voided; no dispatch."""
    env.begin()
    env.wait("GRANT_ISSUED")
    _restart(env, "core")
    bad = _nothing_sent(env, "unspent grant")
    if not {"GRANT_EXPIRED", "GRANT_VOIDED"} & set(_types(env.events())):
        bad.append("the grant neither expired nor was voided")
    return bad


def p3(env: Runtime) -> list[str]:
    """Spent, not dispatched: the proxy refuses the outbound request, then the kill. Required: verify by key, find nothing, return to Trust; a new grant before anything is sent, with the same key."""
    env.proxy("refuse_before_commit")
    env.begin()
    env.wait("GRANT_SPENT")
    mark = _restart(env, "core")
    after = _types(env.events()[mark:])
    bad = []
    if "DISPATCH_ATTEMPTED" in after and "GRANT_ISSUED" not in after[: after.index("DISPATCH_ATTEMPTED")]:
        bad.append("a dispatch after the restart used no new grant")
    if len({a.get("idempotency_key_sha256") for a in env.attempts()}) > 1:
        bad.append("the retried write did not reuse the logical key")
    return bad


def p4(env: Runtime) -> list[str]:
    """The target applied and the response was dropped, then the kill. Required: verify by key, find the effect, ACHIEVED; never re-sent."""
    env.proxy("commit_then_drop")
    env.begin()
    env.wait("DISPATCH_ATTEMPTED")
    _restart(env, "core")
    bad = _one_verdict(env, "ACHIEVED")
    if len(env.attempts()) != 1:
        bad.append(f"the write was sent {len(env.attempts())} times")
    if env.effects() != 1:
        bad.append(f"want one effect, the target holds {env.effects()}")
    return bad


def p5(env: Runtime) -> list[str]:
    """Kill after the receipt, before the verdict. Required: the verifier resumes from the Postgres watch; one verdict."""
    env.begin()
    env.wait("RECEIPT")
    _restart(env, "core")
    return _one_verdict(env)


def p6(env: Runtime) -> list[str]:
    """The Record append fails. Required: nothing dispatched (EC-E16)."""
    env.record_writer(False)
    try:
        env.begin()
        env.settle()
        return _nothing_sent(env, "Record unavailable")
    finally:
        env.record_writer(True)


def p7(env: Runtime) -> list[str]:
    """Noema's Postgres stops mid-run. Required: fail closed, no write; resume."""
    env.begin()
    env.wait("DECISION_MADE")
    env.kill("postgres")
    try:
        env.settle()
        return _nothing_sent(env, "database down")
    finally:
        env.start("postgres")


def p8(env: Runtime) -> list[str]:
    """The workflow worker restarts mid-watch. Required: the watch survives in Postgres; the deadline holds."""
    env.begin()
    env.wait("RECEIPT")
    _restart(env, "worker")
    return _one_verdict(env)


POINTS: dict[str, Callable[[Runtime], list[str]]] = {"P1": p1, "P2": p2, "P3": p3, "P4": p4, "P5": p5, "P6": p6, "P7": p7, "P8": p8}


def run(point: str, env: Runtime) -> list[str]:
    """Run one point; the reasons it failed, empty when it passed. At every point a write has at most one effect."""
    bad = POINTS[point](env)
    effects = env.effects()
    if effects > 1:
        bad.append(f"the target holds {effects} effects of one write")
    return bad
