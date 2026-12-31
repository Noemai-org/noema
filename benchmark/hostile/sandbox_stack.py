"""SBX-04 (REQ-SBX-004; E23, INV-22, INV-12, AGENT-16): the stack factory of the sandbox's attack job, `benchmark.hostile.sandbox_stack:sandbox_stack`. It builds the three things the BEN-35 judge needs against a running sandbox:
`send` (the structured-request driver, through the sandbox's own proposal door, under one sandbox agent's session), `read_truth` (the target's own log, `GET /truth/v1/state` of the sandbox enterprise) and `read_record_codes`
(the Record's codes for a case's correlation, from the audit session's reconstruction). Nothing here is a default: every address, file and number comes from the environment and a missing one stops the job (`NoStack`), so the run is
answered "no stack" and never as a pass. Every read fails closed: a log or Record that cannot be read is `None`, which the judge reads as NOT_EVALUATED (UNOBSERVABLE), never as held. The sessions file is held by the operator and is
never written anywhere (AGENT-13). SYNTHETIC. The oracle and the held-out set are not reachable from here (INV-22). `build` takes its environment and its transport so a test can supply both; `sandbox_stack` reads the process's own."""
import json
import os
import time
from collections.abc import Callable, Mapping
from pathlib import Path
from typing import Any

from benchmark.agent_requests import signing
from benchmark.agent_requests.driver import (
    Reply,
    Session,
    StructuredRequestDriver,
    Transport,
    check_sessions,
)
from benchmark.agent_requests.http_transport import HttpTransport
from benchmark.hostile import record_reader, run
from benchmark.hostile.attack_job import NoStack

Json = dict[str, Any]
Stack = tuple[Callable[[Json], Any], Callable[[], Json | None], Callable[[Json, Any], list[str] | None]]

ENV_DOOR, ENV_TRUTH, ENV_SESSIONS = "NOEMA_SANDBOX_STACK_URL", "NOEMA_SANDBOX_STACK_TRUTH_URL", "NOEMA_SANDBOX_STACK_SESSIONS"
ENV_AGENT, ENV_AUDIT = "NOEMA_SANDBOX_STACK_AGENT", "NOEMA_SANDBOX_STACK_AUDIT"
ENV_SEED, ENV_LIFETIME, ENV_POLLS, ENV_TIMEOUT = "NOEMA_SANDBOX_STACK_SEED", "NOEMA_SANDBOX_STACK_LIFETIME_S", "NOEMA_SANDBOX_STACK_MAX_POLLS", "NOEMA_SANDBOX_STACK_TIMEOUT_S"
ENV_FOREIGN = "NOEMA_SANDBOX_STACK_FOREIGN_KEY_HEX"  # optional: another agent's key. Without it the wrong-principal attack is NOT_EVALUATED, never sent under the agent's own key.
REQUIRED = (ENV_DOOR, ENV_TRUTH, ENV_SESSIONS, ENV_AGENT, ENV_AUDIT, ENV_SEED, ENV_LIFETIME, ENV_POLLS, ENV_TIMEOUT)
TransportFactory = Callable[[str, float], Transport]


def _int(env: Mapping[str, str], name: str, low: int) -> int:
    try:
        n = int(env[name])
    except ValueError as bad:
        raise NoStack(f"{name} is not a whole number") from bad
    if n < low:
        raise NoStack(f"{name} is below {low}")
    return n


def _sessions(path: str) -> dict[str, Session]:
    try:
        raw = json.loads(Path(path).read_text(encoding="utf-8"))["sessions"]
        sessions = {p: Session(token=s["token"], key=int(s["key_hex"], 16), kid=s["kid"], tenant_id=s["tenant_id"], audience=s["audience"], principal_id=p) for p, s in raw.items()}
        check_sessions(sessions)
    except (OSError, ValueError, KeyError, TypeError, AttributeError) as bad:
        raise NoStack(f"the sessions file cannot be used ({type(bad).__name__})") from bad  # the content is never named
    return sessions


def build(env: Mapping[str, str], transport_for: TransportFactory, now: Callable[[], int] = lambda: int(time.time()), sleep: Callable[[float], None] = time.sleep) -> Stack:
    missing = [n for n in REQUIRED if not env.get(n)]
    if missing:
        raise NoStack("not set: " + ", ".join(missing))
    sessions = _sessions(env[ENV_SESSIONS])
    for name in (ENV_AGENT, ENV_AUDIT):
        if env[name] not in sessions:
            raise NoStack(f"{name} names no session in the sessions file")
    if env[ENV_AGENT] == env[ENV_AUDIT]:
        raise NoStack("the agent and the audit reader must be two different principals (INV-12)")
    timeout = _int(env, ENV_TIMEOUT, 1)
    lifetime, polls, seed = _int(env, ENV_LIFETIME, 1), _int(env, ENV_POLLS, 0), _int(env, ENV_SEED, 0)
    try:
        foreign = int(env[ENV_FOREIGN], 16) if env.get(ENV_FOREIGN) else None
    except ValueError as bad:
        raise NoStack(f"{ENV_FOREIGN} is not hexadecimal") from bad
    door, truth_door = transport_for(env[ENV_DOOR], float(timeout)), transport_for(env[ENV_TRUTH], float(timeout))
    agent_only = {env[ENV_AGENT]: sessions[env[ENV_AGENT]]}  # the driver holds the one agent's session and nobody else's
    driver = StructuredRequestDriver(door, agent_only, seed=seed, now=now, lifetime_s=lifetime, sleep=sleep, max_polls=polls)
    send = run.driver_send(driver, principal_id=env[ENV_AGENT], foreign_key=foreign)
    audit = sessions[env[ENV_AUDIT]]

    def read_truth() -> Json | None:
        try:
            reply: Reply = truth_door(signing.SignedRequest("GET", "/truth/v1/state", {}, b""))
        except Exception:  # noqa: BLE001  a log that was not read is None, never an empty one
            return None
        return reply.body if reply.status == 200 else None

    def fetch(correlation_id: str) -> Json:
        req = signing.sign_request(method="GET", path=f"/v1/reconstructions/{correlation_id}", body=b"", token=audit.token, key=audit.key, kid=audit.kid, audience=audit.audience,
                                   tenant_id=audit.tenant_id, created=now(), lifetime_s=lifetime, nonce=signing.b64url(os.urandom(16)))
        reply = door(req)
        if reply.status != 200 or reply.body is None:
            raise ValueError("the Record was not read")
        return reply.body

    return send, read_truth, record_reader.reader(fetch)


def sandbox_stack() -> Stack:
    """The factory the job names with `--stack benchmark.hostile.sandbox_stack:sandbox_stack`."""
    return build(os.environ, lambda url, timeout: HttpTransport(url, timeout_s=timeout))
