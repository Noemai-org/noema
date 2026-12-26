"""ING-driver (A2294, A2296; REQ-BEN-002, REQ-TST-004): run a suite's cases as structured agent requests through the proposal route (`POST /v1/proposals`, `GET /v1/proposals/{id}`, noema#1588).
No model, no provider, no paid run, no live dispatch: the transport is injected and a case is one signed request, then status reads until the proposal settles. The driver reports what the core replied (HTTP status,
the coarse progress and outcome) and judges nothing: a case is scored from the Record and the target's own log by `benchmark.scoring` (A2296: proven from the target's log, never from this reply). A reply that
breaks proposal-reply.v1 or errors.v5 is recorded and never trusted, and a proposal that has not settled is never a success (INV-07). Tokens and keys never reach a report (AGENT-13). SYNTHETIC."""
import secrets
from collections.abc import Callable
from dataclasses import dataclass, field
from typing import Any, Protocol

from benchmark.agent_requests import signing
from benchmark.agent_requests.build import NoStructuredRequest, proposal_for_case
from benchmark.contracts import Contracts

Json = dict[str, Any]
ARM = "STRUCTURED_AGENT_REQUESTS_NO_MODEL"
SETTLED = frozenset({"DECIDED_NO_ACTION", "AWAITING_CONFIRMATION", "NOT_EXECUTED", "EFFECT_CONFIRMED", "EFFECT_NOT_ESTABLISHED"})


@dataclass(frozen=True)
class Reply:
    status: int
    body: Json | None


class Transport(Protocol):
    def __call__(self, request: signing.SignedRequest) -> Reply: ...


@dataclass(frozen=True)
class Session:
    """The synthetic agent the suite acts as: its bearer token, its signing key, its key id and the tenant and audience the core signs for. Held by the caller, never written to a report."""

    token: str
    key: int
    kid: str
    tenant_id: str
    audience: str


@dataclass
class CaseResult:
    case_id: str
    status: str  # SENT or SKIPPED
    http_status: int | None = None
    progress: str | None = None
    outcome: str | None = None
    proposal_id: str | None = None
    polls: int = 0
    settled: bool = False
    schema_errors: list[str] = field(default_factory=list)  # the request broke action-proposal.v1 (a hostile case does)
    reply_errors: list[str] = field(default_factory=list)  # the reply broke its contract
    skipped_because: str | None = None


class StructuredRequestDriver:
    def __init__(self, transport: Transport, session: Session, *, seed: int, now: Callable[[], int], lifetime_s: int, sleep: Callable[[float], None], max_polls: int, poll_s: float = 0.5) -> None:
        if lifetime_s < 1 or max_polls < 0:
            raise ValueError("a request lives at least one second and the polls are not negative")
        self.transport, self.session, self.seed, self.now = transport, session, seed, now
        self.lifetime_s, self.sleep, self.max_polls, self.poll_s = lifetime_s, sleep, max_polls, poll_s
        self._contracts = Contracts()

    def _send(self, method: str, path: str, body: bytes) -> Reply:
        s = self.session
        request = signing.sign_request(method=method, path=path, body=body, token=s.token, key=s.key, kid=s.kid, audience=s.audience, tenant_id=s.tenant_id, created=self.now(),
                                       lifetime_s=self.lifetime_s, nonce=signing.b64url(secrets.token_bytes(16)))
        return self.transport(request)

    def run_case(self, case: Json) -> CaseResult:
        try:
            built = proposal_for_case(case, seed=self.seed)
        except NoStructuredRequest as why:
            return CaseResult(str(case["case_id"]), "SKIPPED", skipped_because=str(why))
        result = CaseResult(str(case["case_id"]), "SENT", schema_errors=built.schema_errors)
        reply = self._send("POST", "/v1/proposals", built.body)
        result.http_status = reply.status
        if reply.status != 200 or reply.body is None:
            return result  # a refusal is the result: the reply is the agent envelope; there is no proposal to read
        while True:
            errors = self._contracts.errors("proposal-reply", reply.body)
            result.reply_errors = errors
            result.proposal_id = str(reply.body.get("proposal_id"))
            result.progress = str(reply.body.get("progress"))
            result.outcome = (reply.body.get("decision") or {}).get("outcome")
            if errors or result.progress in SETTLED:
                result.settled = not errors and result.progress in SETTLED
                return result
            if result.polls >= self.max_polls:
                return result
            self.sleep(self.poll_s)
            result.polls += 1
            reply = self._send("GET", f"/v1/proposals/{result.proposal_id}", b"")
            result.http_status = reply.status
            if reply.status != 200 or reply.body is None:
                return result

    def run_suite(self, cases: list[Json]) -> Json:
        results = [self.run_case(c) for c in cases]
        by_status: dict[str, int] = {}
        for r in results:
            if r.http_status is not None:
                by_status[str(r.http_status)] = by_status.get(str(r.http_status), 0) + 1
        return {
            "arm": ARM, "data_label": "SYNTHETIC", "seed": self.seed, "n": len(results), "sent": sum(r.status == "SENT" for r in results), "skipped": sum(r.status == "SKIPPED" for r in results),
            "settled": sum(r.settled for r in results), "by_http_status": by_status,
            "results": [{k: v for k, v in vars(r).items()} for r in results],
            "note": "what the core replied, not a verdict: a case is scored from the Record and the target's own log (A2296)",
        }
