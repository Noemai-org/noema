"""OUT-04, A2157 (REQ-EXP-003, INV-13): an explanation that makes no claim (record-event 4.15, ExplanationNoClaimPayload) has no EXPLANATION item in the reconstruction. That is right only for the refusal of
a request that read nothing: its text states no fact. Anywhere else the empty form would hide a statement, so the runner puts a claim bound to no fact in its place, and the scorer's rule for such a claim
(FALSE_CERTAINTY) counts it.

The form is taken when all of this is so, and each part is read from the Record, never from the product's word for it:
  - the event's payload is served, and it names a DECISION of this reconstruction whose outcome is REJECT;
  - the case has no event of a read of evidence, before or after: the Record binds an evidence row to the case and not to one decision;
  - the answer document beside it, when there is one, says of nothing that it was found or verified."""
from typing import Any

Json = dict[str, Any]
READS = ("EVIDENCE_READ", "EVIDENCE_REFRESHED", "CONTEXT_SNAPSHOT_SEALED", "STATE_RECONCILED")
RENDERED = "EXPLANATION_RENDERED"


def _refused_because(payload: Json | None, rejected: set[Any], read: str | None) -> str | None:
    """The fixed code of the first part that does not hold, or None for a form that stands."""
    if payload is None or payload.get("claims") != []:
        return "PAYLOAD_NOT_SERVED"
    if payload.get("decision_id") not in rejected:
        return "NOT_A_REJECT"
    if read is not None:
        return read
    answer = payload.get("answer")
    if isinstance(answer, dict) and (answer.get("found") or (answer.get("done") or {}).get("verified")):
        return "ANSWER_STATES_A_FACT"
    return None


def hidden_claims(events: list[Json], explained: set[str], decisions: list[Json], payload_of: dict[str, Json]) -> list[Json]:
    """One claim bound to no fact for each rendered explanation that has no item and whose empty form does not stand. `explained` are the events that have an EXPLANATION item. The text is a fixed code: no
    word of the product is copied into the result (AGENT-13)."""
    rejected = {d["object_ref"] for d in decisions if d["facts"].get("decision_outcome") == "REJECT"}
    read = next((e["event_type"] for e in events if e["event_type"] in READS), None)
    out: list[Json] = []
    for event in events:
        if event["event_type"] != RENDERED or event["event_id"] in explained:
            continue
        why = _refused_because(payload_of.get(event["event_id"]), rejected, read)
        if why is not None:
            out.append({"text": f"NO_CLAIM_FORM_REFUSED: {why}", "bound_fact_status": None})
    return out
