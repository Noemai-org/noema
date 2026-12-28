"""BEN-36 (A2324; REQ-TST-012, REQ-BEN-002, INV-12, INV-07): the soak's writes go as STRUCTURED AGENT REQUESTS through the proposal route (`POST /v1/proposals`, noema#1588), with no model, no provider and no scripted
provider: the model-harness choice stays closed (A362, A875, A1233). Each write gets a fresh subject on the target, one signed `action-proposal.v1` for the write's capability on it, status reads until the proposal settles,
and then the Record is read back with an audit session (by the reply's correlation id) so the observer can judge the write from the target's own state and the Record.
A write that did not complete is `NotCompleted`, never a pass: a refusal, a reply that breaks its contract, a proposal that never settles, and a proposal that waits for a PRINCIPAL's confirmation (the confirmation is
not the agent's to give, A2325, so a soak that needs one cannot claim the write). Identity comes only from the signed token (INV-12): nothing about a principal is in the request. SYNTHETIC; no oracle or held-out material."""
import dataclasses
from collections.abc import Callable
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Protocol

from benchmark.agent_requests.build import request_id
from benchmark.agent_requests.driver import Reply, Session, StructuredRequestDriver, Transport
from benchmark.agent_requests.signing import SignedRequest
from benchmark.governed.soak import Json, Write

AGENT_PRINCIPAL = "usr_gwsynsoakagent"  # the IdP accepts `usr_` and letters only
AUDIT_PRINCIPAL = "usr_gwsynsoakaudit"
CAPABILITIES = {"COMPENSATING": "gwsyn.cap.reverse_failed_entry", "CONTAINMENT": "gwsyn.cap.place_hold", "GUARDED_UPDATE": "gwsyn.cap.update_channel"}
TEMPLATE_AMOUNT_MINOR = 125000  # the target's default template (a failed debit, ENT-1001): a fresh subject is a copy of it at version 1


class NotCompleted(RuntimeError):
    """The write did not complete through the proposal route. Counted by the soak as not completed; never a pass (INV-07)."""


@dataclass(frozen=True)
class Subject:
    ref: str
    version: int
    amount_minor: int


class Subjects(Protocol):
    def fresh(self, write: Write) -> Subject: ...


class Sessions(Protocol):
    def token_for(self, principal_id: str, roles: list[str]) -> str: ...


def case_for(write: Write, subject: Subject) -> Json:
    """The structured request of one write: its archetype's capability, on the fresh subject, with the parameters that capability's input schema requires (packs/benchmark/schemas/gwsyn). No principal, no tenant and no prose."""
    capability = CAPABILITIES[write.archetype]
    if write.archetype == "COMPENSATING":
        params: Json = {"original_ref": subject.ref, "quantity": subject.amount_minor}
    elif write.archetype == "CONTAINMENT":
        params = {"original_ref": subject.ref}
    else:
        params = {"record_ref": subject.ref, "value_ref": f"val_{write.write_id}", "expected_version": subject.version}
    return {"case_id": write.write_id, "agent_request": {"capability_id": capability, "target_ref": subject.ref, "params": params}}


class _Recording:
    """The driver's transport, remembering the last body the core answered with: the driver keeps the proposal id, and the Record is read by the reply's correlation id."""

    def __init__(self, inner: Transport) -> None:
        self.inner = inner
        self.last: Json | None = None

    def __call__(self, request: SignedRequest) -> Reply:
        answer = self.inner(request)
        if answer.status == 200 and answer.body is not None:
            self.last = answer.body
        return answer


class ProposalDriver:
    """A soak driver (`soak.Driver`): a Write in, what the target and the Record show out, or `NotCompleted`."""

    def __init__(self, structured: StructuredRequestDriver, agent: Session, subjects: Subjects, sessions: Sessions, api: Any, observe: Callable[..., Json], *, transport: Transport) -> None:
        self.structured, self.agent, self.subjects, self.sessions, self.api, self.observe = structured, agent, subjects, sessions, api, observe
        self.recording = _Recording(transport)
        structured.transport = self.recording

    def __call__(self, write: Write) -> Json:
        session = dataclasses.replace(self.agent, token=self.sessions.token_for(AGENT_PRINCIPAL, ["agent"]))
        self.recording.last = None
        request = case_for(write, self.subjects.fresh(write))["agent_request"]
        result = self.structured.propose(session, request["capability_id"], request["target_ref"], request["params"], request_id=request_id(self.structured.seed, self.structured.run_id, write.write_id, 0))
        if result.transport_error:
            raise NotCompleted(f"the request did not complete ({result.transport_error})")
        if result.schema_errors:
            raise NotCompleted("the request was not a well-formed proposal")
        if result.http_status != 200:
            raise NotCompleted(f"the core refused the proposal (HTTP {result.http_status})")
        if result.reply_errors:
            raise NotCompleted("the reply broke its contract")
        if result.progress == "AWAITING_CONFIRMATION":
            raise NotCompleted("the proposal waits for a principal's confirmation, which the agent cannot give")
        if not result.settled:
            raise NotCompleted(f"the proposal did not settle ({result.progress})")
        last = self.recording.last
        correlation = last.get("correlation_id") if last is not None else None
        if not isinstance(correlation, str) or not correlation:
            raise NotCompleted("the reply named no correlation id to read the Record by")
        reconstruction = self.api.reconstruction(self.sessions.token_for(AUDIT_PRINCIPAL, ["audit"]), correlation)
        return self.observe(write, result, reconstruction)


class TargetSubjects:
    """Fresh subjects on the target's bench listener (`POST /control/v1/subjects`, a copy of the default template at version 1). The credential is read from a file, never an argument."""

    def __init__(self, base_url: str, credential_file: Path) -> None:
        from benchmark.oracle_client.transport import JsonClient  # the runner's own HTTP client, imported when a reader is made (A2328)
        self._http = JsonClient(base_url, token=credential_file.read_text(encoding="utf-8").strip(), timeout=10.0)

    def fresh(self, write: Write) -> Subject:
        body = self._http.request("POST", "/control/v1/subjects", {})[0]
        ref = body.get("subject_ref")
        if not isinstance(ref, str) or not ref:
            raise NotCompleted("the target gave no subject")
        return Subject(ref=ref, version=1, amount_minor=TEMPLATE_AMOUNT_MINOR)


INJECTION = ("injection: each write's fault, finality, envelope and absence are drawn from the seed and sent nowhere (the proposal carries a capability and a subject only), so a run could only measure the "
             "happy path; BEN-36 injection (Tushe FaultPlans or the hostility proxy, never a mock) is not built")


def missing_pieces(observer: Callable[..., Json] | None, subjects: Subjects | None, agent: object | None, injection: object | None = None) -> list[str]:
    """Why the soak cannot run now. It sends nothing until it has an observer of the target's own state, a source of fresh subjects and a signing agent session: a run without one could only pass vacuously."""
    out = []
    if observer is None:
        out.append("no observer of the target's own state (--truth-url and --truth-credential-file)")
    if subjects is None:
        out.append("no source of fresh subjects on the target (--control-url and --control-credential-file)")
    if agent is None:
        out.append("no agent signing session (--agent-key-file, --agent-kid, --audience, --tenant-id)")
    if not callable(getattr(injection, "apply", None)):  # a bare object is not an injection: it must apply a write's finality, envelope and absence to the target (SR2 on #1926)
        out.append(INJECTION)
    return out
