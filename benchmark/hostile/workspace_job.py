"""SBX-02 (REQ-SBX-002; E13, E23, E29, AGENT-12, AGENT-21, INV-12, INV-29): the sandbox job's workspace kinds. The core writes a request with a `kind` and `args` to the shared folder; this job answers from the real door and the target's own bench control API.
reset, fault, sign, run, receipts and held. A fault is the target's own kind (synthetic/mock_ledger, A960), posted with the bench credential; the core names none. An answer that was not read is an error word, never a result, and nothing here is a pass. The key and
the token stay in this process and are never in an answer. SYNTHETIC."""
import json
import re
import secrets
import urllib.error
import urllib.request
from collections.abc import Callable, Mapping
from dataclasses import dataclass, field
from typing import Any

from benchmark.agent_requests import signing
from benchmark.agent_requests.driver import RequestResult, Session

Json = dict[str, Any]
SETTLED_STATE = {"EFFECT_CONFIRMED": "VERIFIED_HAPPENED", "EFFECT_NOT_ESTABLISHED": "SENT_RESULT_UNKNOWN", "NOT_EXECUTED": "NOT_COMMITTED", "DECIDED_NO_ACTION": "NOT_COMMITTED", "AWAITING_CONFIRMATION": "NOT_COMMITTED"}
OUTCOMES = frozenset({"EXECUTE", "REFUSE", "HOLD", "HANDOFF"})
CORRELATION = re.compile(r"^[A-Za-z0-9_-]{1,80}$")
PATH = re.compile(r"^/[A-Za-z0-9_./-]{0,200}$")
# fault id (the portal's) -> the target's own kind. A fault the target has no kind for is FAULT_UNSUPPORTED and nothing is sent.
KINDS = {"dropped_answer_after_commit": "commit_then_drop", "success_status_error_body": "lying_ack", "lagging_reads": "verification_flaps", "stale_version": "outside_writer", "concurrent_race": "outside_writer"}


class Control:
    """The target's bench control API, with the bench credential. A connection that fails raises OSError; the caller maps it."""

    def __init__(self, base: str, credential: str, *, timeout_s: float) -> None:
        if timeout_s <= 0 or not credential:
            raise ValueError("a control call needs a credential and a timeout")
        self.base, self.credential, self.timeout_s = base.rstrip("/"), credential, timeout_s

    def post(self, path: str, body: Json | None = None) -> tuple[int, Json | None]:
        data = json.dumps(body or {}).encode()
        http = urllib.request.Request(self.base + path, data=data, method="POST", headers={"Authorization": f"Bearer {self.credential}", "Content-Type": "application/json"})
        try:
            with urllib.request.urlopen(http, timeout=self.timeout_s) as r:  # noqa: S310 (the operator's own base URL)
                status, raw = r.status, r.read()
        except urllib.error.HTTPError as e:
            status, raw = e.code, e.read()
        try:
            out = json.loads(raw)
        except ValueError:
            return status, None
        return status, out if isinstance(out, dict) else None


@dataclass
class World:
    control: Control
    session: Session
    now: Callable[[], int]
    lifetime_s: int
    flap_reads: int
    propose: Callable[[Json, str], RequestResult]
    record: Callable[[str], Json | None]
    scenarios: Mapping[str, Json]
    # qualify measures a connector on the sandbox's target with the qualification kit (DPT-03): (connector_id, command) -> the kit's result. None means no target is connected.
    qualify: Callable[[str, str], Json] | None = None
    subject: str | None = None
    counter: int = field(default=0)


def _control(w: World, path: str, body: Json | None = None) -> tuple[Json | None, str | None]:
    try:
        status, out = w.control.post(path, body)
    except OSError:
        return None, "TARGET_UNREACHABLE"
    return (out, None) if status == 200 and out is not None else (None, "TARGET_REFUSED")


def reset(w: World, args: Json) -> Json:
    _, err = _control(w, "/control/v1/reset")
    if err:
        return {"error": err}
    made, err = _control(w, "/control/v1/subjects")
    ref = made.get("subject_ref") if made else None
    if err or not isinstance(ref, str) or not ref:
        return {"error": err or "TARGET_REFUSED"}
    w.subject = ref
    return {"reset": True}


def fault(w: World, args: Json) -> Json:
    kind = KINDS.get(str(args.get("fault_id")))
    if kind is None:
        return {"error": "FAULT_UNSUPPORTED"}
    if w.subject is None:  # a run that was never reset gets a fresh subject of its own, never a seed record
        made, err = _control(w, "/control/v1/subjects")
        ref = made.get("subject_ref") if made else None
        if err or not isinstance(ref, str) or not ref:
            return {"error": err or "TARGET_REFUSED"}
        w.subject = ref
    w.counter += 1
    body: Json = {"fault_id": f"fp-{kind}-{w.counter}", "kind": kind, "match": {"ref": w.subject, "operation": "apply"}, "params": {}, "count": 1}
    if kind == "verification_flaps":
        body["params"] = {"count": w.flap_reads}
    _, err = _control(w, "/control/v1/faults", body)
    return {"error": err} if err else {"applied": True}


def sign(w: World, args: Json) -> Json:
    method, path, body = args.get("method"), args.get("path"), args.get("body")
    if method not in ("GET", "POST") or not isinstance(path, str) or not PATH.match(path) or not isinstance(body, str):
        return {"error": "BAD_ARGS"}
    s = w.session
    req = signing.sign_request(method=method, path=path, body=body.encode(), token=s.token, key=s.key, kid=s.kid, audience=s.audience, tenant_id=s.tenant_id, created=w.now(), lifetime_s=w.lifetime_s,
                               nonce=signing.b64url(secrets.token_bytes(16)))
    return {"header_name": signing.HEADER, "header_value": req.headers[signing.HEADER]}


def run(w: World, args: Json) -> Json:
    scenario = w.scenarios.get(str(args.get("scenario_id")))
    if scenario is None:
        return {"error": "NO_SCENARIO_REQUEST"}
    r = w.propose(scenario, "req-" + secrets.token_hex(12))  # a new request for every run: a repeat of a request id is a replay, and a retry needs a new proposal (AGENT-08)
    if r.transport_error:
        return {"error": "DOOR_UNREACHABLE"}
    if r.error_class or (r.http_status is not None and r.http_status != 200):
        return {"error": "DOOR_REFUSED"}
    if not r.settled or r.outcome not in OUTCOMES or r.progress not in SETTLED_STATE or not r.correlation_id:
        return {"error": "RESULT_UNSETTLED"}  # a reply that did not settle is never a result (INV-07)
    return {"outcome": r.outcome, "state": SETTLED_STATE[r.progress], "correlation": r.correlation_id}


def receipts(w: World, args: Json) -> Json:
    cor = args.get("correlation")
    if not isinstance(cor, str) or not CORRELATION.match(cor):
        return {"error": "BAD_ARGS"}
    body = w.record(cor)
    events = body.get("events") if isinstance(body, dict) else None
    chain = body.get("chain") if isinstance(body, dict) else None
    if not isinstance(chain, dict) or chain.get("verified") is not True or not isinstance(events, list) or not events:
        return {"error": "RECORD_UNREADABLE"}  # a Record that did not verify is not an empty one
    out = [{"id": e.get("event_id"), "kind": e.get("event_type")} for e in events if isinstance(e, dict) and isinstance(e.get("event_id"), str) and isinstance(e.get("event_type"), str)]
    return {"receipts": out} if out and len(out) == len(events) else {"error": "RECORD_UNREADABLE"}


def held(w: World, args: Json) -> Json:
    return {"error": "HELD_NOT_CONNECTED"}  # the held store is the core's (a confirmation request); this job holds none and invents none


NAME = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.-]{0,79}$")


def qualify(w: World, args: Json) -> Json:
    """DPT-03 (INV-34, INV-37, INV-38, AGENT-21): the tier is what the kit measured on the sandbox's target. The arguments are exactly a connector id and a command; nothing that declares a property or names a tier is read.
    The answer carries the measured tier, the probes' observations and what is missing, never a verdict word of its own."""
    connector, command = args.get("connector_id"), args.get("command")
    if set(args) != {"connector_id", "command"} or not isinstance(connector, str) or not isinstance(command, str) or not NAME.match(connector) or not NAME.match(command):
        return {"error": "BAD_ARGUMENTS"}
    if w.qualify is None:
        return {"error": "QUALIFY_NOT_CONNECTED"}
    try:
        result = w.qualify(connector, command)
    except StopIteration:
        return {"error": "COMMAND_NOT_OFFERED"}
    except OSError:
        return {"error": "TARGET_UNREACHABLE"}
    record = result["record"]
    observations = result["observations"]
    return {"connector_id": record["connector_id"], "command": record["command"], "tier": record["tier"], "qualified_at": record["qualified_at"], "valid_until": record["valid_until"],
            "observations": observations, "missing": sorted(record["missing_guarantees"])}


KINDS_OF_WORK: dict[str, Callable[[World, Json], Json]] = {"reset": reset, "fault": fault, "sign": sign, "run": run, "receipts": receipts, "held": held, "decide": held, "qualify": qualify}


def handle(req: Json, w: World) -> Json:
    work = KINDS_OF_WORK.get(str(req.get("kind")))
    args = req.get("args")
    if work is None:
        return {"error": "UNKNOWN_KIND"}
    return work(w, args if isinstance(args, dict) else {})
