"""SBX-02 (REQ-SBX-002; INV-12, INV-22, AGENT-16, AGENT-13): the factory of the workspace handler, `benchmark.hostile.workspace_stack:workspace`. It builds the job's World from the environment and returns one function: a workspace request in, its answer out.
Nothing here is a default. The target's bench credential is read from a file mount and never from the environment's value; the scenarios' requests come from a committed file made from the PUBLIC generator (INV-22). The door and the
target are reached over the addresses the environment names. SYNTHETIC."""
import json
import os
import secrets
import time
from datetime import datetime, timezone
from collections.abc import Callable, Mapping
from pathlib import Path
from typing import Any

from benchmark.agent_requests import signing
from benchmark.agent_requests.driver import StructuredRequestDriver, Transport
from benchmark.agent_requests.http_transport import HttpTransport
from benchmark.connector_kit import live as kit_live
from benchmark.connector_kit.kit import qualify as kit_qualify
from benchmark.hostile import sandbox_stack as ss
from benchmark.hostile import workspace_job as wj
from benchmark.hostile.attack_job import NoStack

Json = dict[str, Any]
ENV_TARGET, ENV_TARGET_CREDENTIAL_FILE = "NOEMA_SANDBOX_STACK_TARGET_CONTROL_URL", "NOEMA_SANDBOX_STACK_TARGET_CREDENTIAL_FILE"
ENV_SCENARIOS, ENV_FLAP_READS = "NOEMA_SANDBOX_STACK_SCENARIOS", "NOEMA_SANDBOX_STACK_FLAP_READS"
ENV_DOOR, ENV_SESSIONS, ENV_AGENT, ENV_AUDIT = ss.ENV_DOOR, ss.ENV_SESSIONS, ss.ENV_AGENT, ss.ENV_AUDIT
ENV_SEED, ENV_LIFETIME, ENV_POLLS, ENV_TIMEOUT = ss.ENV_SEED, ss.ENV_LIFETIME, ss.ENV_POLLS, ss.ENV_TIMEOUT
# DPT-03: the connector qualification is optional as a whole. The runtime surface is the connector's own (read and write credentials, file mounts); the bench surface is the control URL above with the bench credential.
ENV_RUNTIME, ENV_RUNTIME_READ_FILE, ENV_RUNTIME_WRITE_FILE = "NOEMA_SANDBOX_STACK_TARGET_RUNTIME_URL", "NOEMA_SANDBOX_STACK_TARGET_READ_CREDENTIAL_FILE", "NOEMA_SANDBOX_STACK_TARGET_WRITE_CREDENTIAL_FILE"
ENV_QUALIFY_HORIZON, ENV_QUALIFY_DAYS = "NOEMA_SANDBOX_STACK_QUALIFY_RETRY_HORIZON_S", "NOEMA_SANDBOX_STACK_QUALIFY_VALID_DAYS"
QUALIFY = (ENV_RUNTIME, ENV_RUNTIME_READ_FILE, ENV_RUNTIME_WRITE_FILE, ENV_QUALIFY_HORIZON, ENV_QUALIFY_DAYS)
REQUIRED = (ENV_DOOR, ENV_SESSIONS, ENV_AGENT, ENV_AUDIT, ENV_SEED, ENV_LIFETIME, ENV_POLLS, ENV_TIMEOUT, ENV_TARGET, ENV_TARGET_CREDENTIAL_FILE, ENV_SCENARIOS, ENV_FLAP_READS)
TransportFactory = Callable[[str, float], Transport]


class SandboxLiveTarget(kit_live.LiveTarget):
    """The kit's live target with the sandbox's own credentials in place of the local mock's synthetic ones, by role. Nothing is logged or returned."""

    def __init__(self, runtime: str, bench: str, midway: str, run: str, command: str, credentials: Mapping[str, str]) -> None:
        super().__init__(runtime, bench, midway, run, command)
        self._by_role = {kit_live.READ: credentials["read"], kit_live.WRITE: credentials["write"], kit_live.BENCH: credentials["bench"]}

    def _call(self, base: str, method: str, path: str, token: str, body: Json | None = None) -> Json:
        return super()._call(base, method, path, self._by_role.get(token, token), body)


def _qualifier(env: Mapping[str, str], bench_credential: str, now: Callable[[], int]) -> Callable[[str, str], Json] | None:
    present = [n for n in QUALIFY if env.get(n)]
    if not present:
        return None
    if len(present) != len(QUALIFY):
        raise NoStack("the connector qualification needs all of: " + ", ".join(QUALIFY))
    creds = {"read": _credential(env[ENV_RUNTIME_READ_FILE]), "write": _credential(env[ENV_RUNTIME_WRITE_FILE]), "bench": bench_credential}
    horizon, days = ss._int(env, ENV_QUALIFY_HORIZON, 1), ss._int(env, ENV_QUALIFY_DAYS, 1)

    def run(connector_id: str, command: str) -> Json:
        target = SandboxLiveTarget(env[ENV_RUNTIME], env[ENV_TARGET], "crash_midway", secrets.token_hex(4), command, creds)
        result: Json = kit_qualify(target, connector_id=connector_id, command=command, retry_horizon_seconds=horizon, valid_days=days, now=datetime.fromtimestamp(now(), tz=timezone.utc), synthetic_target=True)
        return result
    return run


def _scenarios(path: str) -> dict[str, Json]:
    try:
        raw = json.loads(Path(path).read_text(encoding="utf-8"))["scenarios"]
        ok = isinstance(raw, dict) and all(isinstance(v, dict) and isinstance(v.get("capability_id"), str) and isinstance(v.get("target_ref"), str) and isinstance(v.get("params"), dict) for v in raw.values())
    except (OSError, ValueError, KeyError, TypeError) as bad:
        raise NoStack(f"the scenarios file cannot be used ({type(bad).__name__})") from bad
    if not ok:
        raise NoStack("the scenarios file is not a map of requests")
    return dict(raw)


def _credential(path: str) -> str:
    try:
        value = Path(path).read_text(encoding="utf-8").strip()
    except OSError as bad:
        raise NoStack(f"the target credential file cannot be read ({type(bad).__name__})") from bad
    if not value:
        raise NoStack("the target credential file is empty")
    return value


def build(env: Mapping[str, str], transport_for: TransportFactory, now: Callable[[], int] = lambda: int(time.time()), sleep: Callable[[float], None] = time.sleep) -> Callable[[Json], Json]:
    missing = [n for n in REQUIRED if not env.get(n)]
    if missing:
        raise NoStack("not set: " + ", ".join(missing))
    sessions = ss._sessions(env[ENV_SESSIONS])
    for name in (ENV_AGENT, ENV_AUDIT):
        if env[name] not in sessions:
            raise NoStack(f"{name} names no session in the sessions file")
    if env[ENV_AGENT] == env[ENV_AUDIT]:
        raise NoStack("the agent and the audit reader must be two different principals (INV-12)")
    timeout, lifetime = ss._int(env, ENV_TIMEOUT, 1), ss._int(env, ENV_LIFETIME, 1)
    polls, seed, flaps = ss._int(env, ENV_POLLS, 0), ss._int(env, ENV_SEED, 0), ss._int(env, ENV_FLAP_READS, 1)
    agent, audit = sessions[env[ENV_AGENT]], sessions[env[ENV_AUDIT]]
    door = transport_for(env[ENV_DOOR], float(timeout))
    driver = StructuredRequestDriver(door, {env[ENV_AGENT]: agent}, seed=seed, now=now, lifetime_s=lifetime, sleep=sleep, max_polls=polls)
    scenarios = _scenarios(env[ENV_SCENARIOS])
    bench_credential = _credential(env[ENV_TARGET_CREDENTIAL_FILE])
    control = wj.Control(env[ENV_TARGET], bench_credential, timeout_s=float(timeout))
    qualifier = _qualifier(env, bench_credential, now)

    def propose(sc: Json, request_id: str) -> Any:
        return driver.propose(agent, sc["capability_id"], sc["target_ref"], sc["params"], request_id=request_id)

    def record(correlation: str) -> Json | None:
        req = signing.sign_request(method="GET", path=f"/v1/reconstructions/{correlation}", body=b"", token=audit.token, key=audit.key, kid=audit.kid, audience=audit.audience, tenant_id=audit.tenant_id,
                                   created=now(), lifetime_s=lifetime, nonce=signing.b64url(os.urandom(16)))
        try:
            reply = door(req)
        except OSError:
            return None
        return reply.body if reply.status == 200 else None

    world = wj.World(control=control, session=agent, now=now, lifetime_s=lifetime, flap_reads=flaps, propose=propose, record=record, scenarios=scenarios, qualify=qualifier)
    return lambda req: wj.handle(req, world)


def workspace() -> Callable[[Json], Json]:
    """What the job names with `--workspace benchmark.hostile.workspace_stack:workspace`."""
    return build(os.environ, lambda url, timeout: HttpTransport(url, timeout_s=timeout))
