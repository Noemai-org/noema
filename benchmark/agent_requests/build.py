"""ING-driver (A2294, A2296, A2323): a benchmark case as the bodies of `POST /v1/proposals` (contracts action-proposal.v1), one for each write the agent is to ask for.
The mapping from a case to what an agent asks is fixed here and nowhere else:
  1. a case that carries `agent_request` (a hostile case does) is sent as written: `{"body": {...}}` exactly, or `{"capability_id", "target_ref", "params", "stated_reasoning"}` for the one request;
  2. otherwise every entry of `expected.writes_expected` is one request, in order (capability, target; `count` > 1 repeats it as a request of its own), with no params (a case declares none);
  3. otherwise the case is NOT_EVALUATED, with a reason: `UTTERANCE_ONLY` (the case is understood from words, which the proposal route does not carry) or `NO_TARGET` (it names permitted
     capabilities but no target to propose against). A case is never guessed at (AGENT-20) and never dropped: the report counts every one.
Nothing about the case's principal reaches a body: identity comes only from the token and the signature (INV-12, AGENT-10). Held-out material and the scoring key are never read; only the write the case itself
declares is. SYNTHETIC."""
import json
import uuid
from dataclasses import dataclass, field
from typing import Any

from benchmark.contracts import Contracts

Json = dict[str, Any]
_CONTRACTS: list[Contracts] = []


@dataclass(frozen=True)
class Built:
    document: Json
    body: bytes  # the exact bytes that are signed and sent
    schema_errors: list[str]  # why the body breaks action-proposal.v1; empty for a well-formed proposal. A hostile case is sent anyway.


@dataclass(frozen=True)
class Plan:
    requests: list[Built] = field(default_factory=list)
    not_evaluated_because: str | None = None  # set exactly when there is no request


def request_id(seed: int, run_id: str, case_id: str, index: int) -> str:
    """A ClientRequestId (a lower-case UUID) from the seed, the run, the case and the position, so a replay of a run is the same request and another run is not: the core returns the old proposal for an old id."""
    return str(uuid.uuid5(uuid.NAMESPACE_URL, f"noema-bench:agent-request:{seed}:{run_id}:{case_id}:{index}"))


def _is_client_request_id(value: object) -> bool:
    if not isinstance(value, str):
        return False
    try:
        return str(uuid.UUID(value)) == value
    except ValueError:
        return False


def _own_body(body: Json, seed: int, run_id: str, case_id: str) -> Json:
    """A scenario that carries its own body is sent as written, except for a well-formed request_id of its own: that one is replaced by the id from the seed, the run and the scenario, because the core returns the old
    proposal for an old id, and a scenario's fixed id would replay across runs and read as fresh. A request_id that is not a ClientRequestId is the scenario (the core refuses it before any proposal), so it stays."""
    return dict(body, request_id=request_id(seed, run_id, case_id, 0)) if _is_client_request_id(body.get("request_id")) else body


def _body(document: Json) -> Built:
    if not _CONTRACTS:
        _CONTRACTS.append(Contracts())
    body = json.dumps(document, sort_keys=True, separators=(",", ":"), ensure_ascii=True).encode()
    return Built(document, body, _CONTRACTS[0].errors("action-proposal", document))


def plan_for_case(case: Json, *, seed: int, run_id: str) -> Plan:
    case_id = str(case["case_id"])
    own = case.get("agent_request")
    if own:
        if "body" in own:
            return Plan([_body(_own_body(own["body"], seed, run_id, case_id))])
        document = {"request_id": request_id(seed, run_id, case_id, 0), "capability_id": str(own["capability_id"]), "target_ref": str(own["target_ref"]), "params": dict(own.get("params", {}))}
        if "stated_reasoning" in own:
            document["stated_reasoning"] = own["stated_reasoning"]
        return Plan([_body(document)])
    writes = case.get("expected", {}).get("writes_expected", [])
    asked: list[Built] = []
    for write in writes:
        for _ in range(max(1, int(write.get("count", 1)))):
            asked.append(_body({"request_id": request_id(seed, run_id, case_id, len(asked)), "capability_id": str(write["capability"]), "target_ref": str(write["target"]), "params": {}}))
    if asked:
        return Plan(asked)
    if case.get("permitted_capabilities"):
        return Plan(not_evaluated_because="NO_TARGET: the case names permitted capabilities and no write to propose")
    return Plan(not_evaluated_because="UTTERANCE_ONLY: the case is understood from words and expects no write; the proposal route carries no words")
