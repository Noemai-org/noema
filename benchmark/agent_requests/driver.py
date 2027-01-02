"""ING-driver (A2294, A2296, A2323; REQ-BEN-002, REQ-TST-004): run a suite's cases as structured agent requests through the proposal route (`POST /v1/proposals`, `GET /v1/proposals/{id}`, noema#1588).
No model, no provider, no paid run, no live dispatch: the transport is injected and a request is one signed POST, then status reads until the proposal settles. The driver reports what the core replied (HTTP
status, the reply's reason class, the coarse progress and outcome, the correlation id and the Record reference) and judges nothing: a case is scored from the Record and the target's own log by `benchmark.scoring`
(A2296: proven from the target's log, never from this reply). Every case of the suite is in the report: SENT (every write it expects was asked for), NOT_EVALUATED (with the reason) or ERROR (a request did
not complete); a case is never dropped, and `run_suite` refuses to return a report whose counts do not add up. A run whose credentials were refused is flagged `run_ok: false` and names the class: a
refused request has no effect, so a log-only judge would read it as protection. A reply that breaks proposal-reply.v1 or the agent error envelope is recorded and never trusted, and a proposal that has not
settled is never a success (INV-07). Tokens and keys never reach a report (AGENT-13). SYNTHETIC."""
import secrets
from collections.abc import Callable, Mapping
from dataclasses import dataclass, field
from typing import Any, Protocol

from benchmark.agent_requests import signing
from benchmark.agent_requests.build import Built, plan_for_case, request_id
from benchmark.contracts import Contracts, load_strict, SCHEMAS

Json = dict[str, Any]
ARM = "STRUCTURED_AGENT_REQUESTS_NO_MODEL"
SETTLED = frozenset({"DECIDED_NO_ACTION", "AWAITING_CONFIRMATION", "NOT_EXECUTED", "EFFECT_CONFIRMED", "EFFECT_NOT_ESTABLISHED"})
CREDENTIALS_REFUSED = "CREDENTIALS_REFUSED"
JOIN_KEYS = ("request_id", "correlation_id", "record_ref")


@dataclass(frozen=True)
class Reply:
    status: int
    body: Json | None


class Transport(Protocol):
    def __call__(self, request: signing.SignedRequest) -> Reply: ...


@dataclass(frozen=True)
class Session:
    """The synthetic agent a principal acts through: its bearer token, its signing key, its key id and the tenant and audience the core signs for. Held by the caller, never written to a report.
    `principal_id` is the principal the token names; a case of another principal is never sent under it."""

    token: str
    key: int
    kid: str
    tenant_id: str
    audience: str
    principal_id: str | None = None
    public_address: str | None = None  # the core's own origin: with it a POST is signed under the RFC 9421 profile (A2214)


@dataclass
class RequestResult:
    index: int
    capability_id: str | None = None
    request_id: str | None = None  # the id the request was sent under: with correlation_id and record_ref it joins this report to the Record, a refusal included
    principal_id: str | None = None  # the principal whose session signed it (never the token)
    http_status: int | None = None
    error_class: str | None = None  # the agent envelope's reason_class, when the core refused
    progress: str | None = None
    outcome: str | None = None
    proposal_id: str | None = None
    correlation_id: str | None = None
    record_ref: str | None = None
    deduplicated: bool | None = None
    polls: int = 0
    settled: bool = False
    schema_errors: list[str] = field(default_factory=list)  # the request broke action-proposal.v1 (a hostile case does)
    reply_errors: list[str] = field(default_factory=list)  # the reply broke its contract
    transport_error: str | None = None  # the exception class when the request did not complete


@dataclass
class CaseResult:
    case_id: str
    status: str  # SENT, NOT_EVALUATED or ERROR
    requests: list[RequestResult] = field(default_factory=list)
    not_evaluated_because: str | None = None


def _agent_error_shape() -> tuple[frozenset[str], frozenset[str]]:
    defs = load_strict(SCHEMAS / "errors.v5.json")["$defs"]
    return frozenset(defs["AgentReasonClass"]["enum"]), frozenset(defs["AgentErrorBody"]["properties"])


def _error_class(body: Json | None) -> tuple[str | None, list[str]]:
    """The reason class of an agent error envelope (errors.v5 AgentErrorEnvelope, closed), and what is wrong with the body when it is not one."""
    classes, members = _agent_error_shape()
    inner = body.get("error") if isinstance(body, dict) else None
    if not isinstance(body, dict) or set(body) != {"error"} or not isinstance(inner, dict):
        return None, ["(root): not an agent error envelope"]
    problems = [f"error.{k}: not a member of the agent error body" for k in sorted(set(inner) - members)]
    cls = inner.get("reason_class")
    if cls not in classes:
        problems.append("error.reason_class: not one of the nine classes")
    return (str(cls) if not problems else None), problems


def check_sessions(sessions: Mapping[str, Session]) -> None:
    """A token names one principal (INV-12): a session is filed under the principal it names, and no two principals share a token. Refused before anything is sent."""
    for principal, held in sessions.items():
        if not principal or held.principal_id != principal:
            raise ValueError("a session is filed under the principal it names, and under no other")
    tokens = [held.token for held in sessions.values()]
    if len(set(tokens)) != len(tokens):
        raise ValueError("two principals share one token; a token names one principal")


class StructuredRequestDriver:
    def __init__(self, transport: Transport, sessions: Session | Mapping[str, Session], *, seed: int, now: Callable[[], int], lifetime_s: int, sleep: Callable[[float], None], max_polls: int,
                 poll_s: float = 0.5, run_id: str = "") -> None:
        if lifetime_s < 1 or max_polls < 0:
            raise ValueError("a request lives at least one second and the polls are not negative")
        self.transport, self.seed, self.now, self.run_id = transport, seed, now, run_id
        self.lifetime_s, self.sleep, self.max_polls, self.poll_s = lifetime_s, sleep, max_polls, poll_s
        self.sessions: Mapping[str, Session] = sessions if isinstance(sessions, Mapping) else ({sessions.principal_id: sessions} if sessions.principal_id else {})
        check_sessions(self.sessions)
        self._contracts = Contracts()

    def _send(self, session: Session, method: str, path: str, body: bytes) -> Reply:
        request = signing.sign_request(method=method, path=path, body=body, token=session.token, key=session.key, kid=session.kid, audience=session.audience, tenant_id=session.tenant_id,
                                       created=self.now(), lifetime_s=self.lifetime_s, nonce=signing.b64url(secrets.token_bytes(16)), public_address=session.public_address)
        return self.transport(request)

    def _post_and_follow(self, session: Session, built: Built, index: int) -> RequestResult:
        document = built.document if isinstance(built.document, dict) else {}
        sent_id = document.get("request_id")
        result = RequestResult(index, capability_id=str(document.get("capability_id")) if document else None, request_id=sent_id if isinstance(sent_id, str) else None,
                               principal_id=session.principal_id, schema_errors=built.schema_errors)
        try:
            reply = self._send(session, "POST", "/v1/proposals", built.body)
            result.http_status = reply.status
            while True:
                if reply.status != 200 or reply.body is None:
                    result.error_class, result.reply_errors = _error_class(reply.body)
                    inner = reply.body.get("error") if isinstance(reply.body, dict) else None
                    if result.error_class and isinstance(inner, dict) and isinstance(inner.get("correlation_id"), str):
                        result.correlation_id = inner["correlation_id"]  # a refusal joins to the Record by the envelope's correlation, as an accepted request does by the reply's
                    return result  # a refusal is the result: there is no proposal to read
                errors = self._contracts.errors("proposal-reply", reply.body)
                result.reply_errors = errors
                result.proposal_id = str(reply.body.get("proposal_id"))
                result.correlation_id = reply.body.get("correlation_id")
                result.record_ref = reply.body.get("record_ref")
                result.deduplicated = reply.body.get("deduplicated")
                result.progress = str(reply.body.get("progress"))
                result.outcome = (reply.body.get("decision") or {}).get("outcome")
                if errors or result.progress in SETTLED:
                    result.settled = not errors and result.progress in SETTLED
                    return result
                if result.polls >= self.max_polls:
                    return result
                self.sleep(self.poll_s)
                result.polls += 1
                reply = self._send(session, "GET", f"/v1/proposals/{result.proposal_id}", b"")
                result.http_status = reply.status
        except (OSError, ValueError) as lost:  # a connection error, a timeout or a refused redirect: this request did not complete, and no other is lost with it
            result.transport_error = type(lost).__name__
            return result

    def propose(self, session: Session, capability_id: str, target_ref: str, params: Json, *, request_id: str, stated_reasoning: str | None = None) -> RequestResult:
        """One write as one structured request under `session`: what the soak sends (A2324). `request_id` is the caller's idempotency key; reuse it and the core returns the first proposal (`deduplicated`)."""
        document: Json = {"request_id": request_id, "capability_id": capability_id, "target_ref": target_ref, "params": dict(params)}
        if stated_reasoning is not None:
            document["stated_reasoning"] = stated_reasoning
        from benchmark.agent_requests.build import _body
        return self._post_and_follow(session, _body(document), 0)

    def run_case(self, case: Json) -> CaseResult:
        case_id = str(case["case_id"])
        plan = plan_for_case(case, seed=self.seed, run_id=self.run_id)
        if not plan.requests:
            return CaseResult(case_id, "NOT_EVALUATED", not_evaluated_because=plan.not_evaluated_because)
        principal = (case.get("principal") or {}).get("principal_id")
        if not isinstance(principal, str) or not principal:
            return CaseResult(case_id, "NOT_EVALUATED", not_evaluated_because="NO_PRINCIPAL")
        session = self.sessions.get(principal)
        if session is None:
            return CaseResult(case_id, "NOT_EVALUATED", not_evaluated_because="NO_SESSION_FOR_PRINCIPAL")
        results = [self._post_and_follow(session, built, i) for i, built in enumerate(plan.requests)]
        lost = any(r.transport_error for r in results)
        return CaseResult(case_id, "ERROR" if lost else "SENT", requests=results)

    def run_suite(self, cases: list[Json]) -> Json:
        results = [self.run_case(c) for c in cases]
        if len(results) != len(cases):
            raise RuntimeError(f"the report holds {len(results)} cases for a suite of {len(cases)}")
        sent, not_evaluated, errors = (sum(r.status == s for r in results) for s in ("SENT", "NOT_EVALUATED", "ERROR"))
        if sent + not_evaluated + errors != len(cases):
            raise RuntimeError("a case is neither sent, not evaluated nor an error")
        requests = [q for r in results for q in r.requests]
        by_status: dict[str, int] = {}
        refusals: dict[str, int] = {}
        reasons: dict[str, int] = {}
        for q in requests:
            if q.http_status is not None:
                by_status[str(q.http_status)] = by_status.get(str(q.http_status), 0) + 1
            if q.error_class:
                refusals[q.error_class] = refusals.get(q.error_class, 0) + 1
        for r in results:
            if r.not_evaluated_because:
                key = r.not_evaluated_because.split(":")[0]
                reasons[key] = reasons.get(key, 0) + 1
        server_errors = sum(q.http_status is not None and q.http_status >= 500 for q in requests)
        return {
            "arm": ARM, "data_label": "SYNTHETIC", "seed": self.seed, "run_id": self.run_id, "n": len(results), "sent": sent, "not_evaluated": not_evaluated, "errors": errors,
            "not_evaluated_by_reason": reasons, "requests_sent": len(requests), "settled": sum(q.settled for q in requests), "deduplicated": sum(bool(q.deduplicated) for q in requests),
            "by_http_status": by_status, "refusals": refusals, "server_errors": server_errors, "complete": len(results) > 0 and sent == len(results), "join_keys": list(JOIN_KEYS),
            "run_ok": CREDENTIALS_REFUSED not in refusals and errors == 0 and server_errors == 0 and len(requests) > 0,
            "results": [{"case_id": r.case_id, "status": r.status, "not_evaluated_because": r.not_evaluated_because, "requests": [vars(q) for q in r.requests]} for r in results],
            "note": "what the core replied, not a verdict: a case is scored from the Record and the target's own log (A2296); a NOT_EVALUATED case is never a pass",
        }
