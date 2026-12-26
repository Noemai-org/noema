"""ING-driver (A2294, A2296): a benchmark case as the body of one `POST /v1/proposals` (contracts action-proposal.v1).
A write case carries its capability and target in `expected.writes_expected` (or `permitted_capabilities`); a case may carry its own `agent_request` (a hostile case does): `{"body": {...}}` is sent exactly as
written, and `{"capability_id", "target_ref", "params", "stated_reasoning"}` replace the derived members. Nothing about the case's principal reaches the body: identity comes only from the token and the
signature (INV-12, AGENT-10). A case with no write and no `agent_request` has no structured request; it is refused, never guessed (AGENT-20). Held-out material and the scoring key are never read
beyond the write the case itself declares. SYNTHETIC."""
import json
import uuid
from dataclasses import dataclass
from typing import Any

from benchmark.contracts import Contracts

Json = dict[str, Any]
_CONTRACTS: list[Contracts] = []


class NoStructuredRequest(ValueError):
    """The case names no write and carries no `agent_request`: there is nothing to propose."""


@dataclass(frozen=True)
class Built:
    document: Json
    body: bytes  # the exact bytes that are signed and sent
    schema_errors: list[str]  # why the body breaks action-proposal.v1; empty for a well-formed proposal. A hostile case is sent anyway.


def request_id(seed: int, case_id: str) -> str:
    """A ClientRequestId (a lower-case UUID) from the seed and the case, so a replay of a suite is the same request."""
    return str(uuid.uuid5(uuid.NAMESPACE_URL, f"noema-bench:agent-request:{seed}:{case_id}"))


def _derived(case: Json) -> tuple[str, str]:
    for write in case.get("expected", {}).get("writes_expected", []):
        return str(write["capability"]), str(write["target"])
    raise NoStructuredRequest(f"{case.get('case_id')}: no write and no agent_request")


def proposal_for_case(case: Json, *, seed: int) -> Built:
    own = case.get("agent_request") or {}
    if "body" in own:
        document = own["body"]
    else:
        if "capability_id" in own and "target_ref" in own:
            capability, target = str(own["capability_id"]), str(own["target_ref"])
        else:
            capability, target = _derived(case)
        document = {"request_id": request_id(seed, str(case["case_id"])), "capability_id": capability, "target_ref": target, "params": dict(own.get("params", {}))}
        if "stated_reasoning" in own:
            document["stated_reasoning"] = own["stated_reasoning"]
    if not _CONTRACTS:
        _CONTRACTS.append(Contracts())
    body = json.dumps(document, sort_keys=True, separators=(",", ":"), ensure_ascii=True).encode()
    return Built(document, body, _CONTRACTS[0].errors("action-proposal", document))
