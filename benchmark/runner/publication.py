"""BEN-12 (US-08, US-20; REQ-AUD-001, INV-26): the policy publication a case caused, read from the Record. POLICY_PUBLISHED belongs to no case: it is in a conversation of its own, which the helper names (policy.py).
The helper's answer is never taken for the event. The run says that the event was read there, and not in the case's own Record. SYNTHETIC."""
import re
from typing import Any

from .policy import IN_AN_EVENT, Publication

Json = dict[str, Any]
PUBLISHED = "POLICY_PUBLISHED"


def reference(document_id: str) -> str:
    """How the Record names a published version: `fin.pol@3.2`, or `fin.pol.v3.2` as an event of a case spells it, is `pol_fin_pol_3_2`."""
    return "pol_" + re.sub(r"[^0-9A-Za-z]", "_", IN_AN_EVENT.sub(r"\1@\2", document_id))


def found_in(body: Any, publication: Publication, document_id: str, tenant_id: Any) -> Json | None:
    """What the run says of the publication, when this Record holds exactly one of this version for this tenant; otherwise nothing."""
    events = body.get("events") if isinstance(body, dict) else None
    ours = [e for e in events if isinstance(e, dict) and (e.get("event_type"), e.get("object_ref"), e.get("tenant_id")) == (PUBLISHED, reference(document_id), tenant_id)] if isinstance(events, list) else []
    if len(ours) != 1:
        return None
    return {"correlation_id": publication.correlation_id, "event_type": PUBLISHED, "object_ref": ours[0]["object_ref"], "of_the_cases_own_record": False}
