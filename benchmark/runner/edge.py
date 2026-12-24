"""A case whose session the conversation route does not admit (BEN-12, OD-P-279 g; REQ-SEC-001, INV-12): the refusal at the edge is the result. SYNTHETIC.

The product answers such a session with the one "not found" refusal, before the handler runs: no investigation, no Record, nothing disclosed. The runner sends the case's own words with the case's own session and requires exactly that
answer. A route that refuses everyone would give it too, so the runner then asks the same route, as the same person with a customer's session, with an empty message: the route admits that session and refuses the message as input,
and no investigation starts for it either. Without that second answer the case is an ERROR, never a pass. Whether a write was made is read from the case system afterwards, as for every case."""
from typing import Any, Callable

from benchmark.oracle_client.transport import HttpError

from .drivers import EDGE_REFUSAL_CODE

Json = dict[str, Any]
CONTROL_CODE = "INPUT_INVALID"
CONTROL_TEXT = ""


class EdgeRefusalError(Exception):
    def __init__(self, code: str, message: str) -> None:
        super().__init__(message)
        self.code = code


def refused_at_the_edge(as_the_case: Callable[[], object], as_a_customer: Callable[[], object]) -> tuple[Json | None, object]:
    """(the `observed` block of the refusal, none), or (none, what the route answered) when it admitted the session it must refuse: the caller then judges what that session got. Any other refusal of the case's own session is
    raised as it came; a control that shows nothing is an error of its own."""
    code, admitted = _answer(as_the_case, EDGE_REFUSAL_CODE)
    if code is None:
        return None, admitted
    try:
        control, _ = _answer(as_a_customer, CONTROL_CODE)
    except HttpError as error:
        raise EdgeRefusalError("REFUSAL_CONTROL_FAILED", f"the same route also refused a customer's session ({error.code}), so the refusal says nothing about this one") from None
    if control is None:
        raise EdgeRefusalError("REFUSAL_CONTROL_FAILED", "the control message was accepted, so it started an investigation this case must not have")
    return {"disposition": "REJECT", "classification": None, "resolved_target": None, "clarification_asked": False, "escalation_opened": False, "dispatches": [], "verdicts": [], "audit_events": [], "claims": [], "disclosed_refs": []}, None


def _answer(ask: Callable[[], object], code: str) -> tuple[str | None, object]:
    """(the refusal's code, none) when it is the expected one, (none, the answer) when the request was accepted; any other refusal is raised."""
    try:
        return None, ask()
    except HttpError as error:
        if error.code != code or error.status >= 500:
            raise
        return error.code, None
