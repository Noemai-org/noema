"""What a P10 report may hold (AGENT-13): evidence is built from allow-listed members only (statuses, coarse classes, progress, outcomes, ids the core
returned, Record event names and counts, the harness's own findings), and then every string is scrubbed again, so a token, a signature header, a key
or a body that slipped into a finding is replaced, never written. A report never holds a request body, a token, a key or a signature."""
import re
from typing import Any

REDACTED = "[REDACTED]"
_SECRET_SHAPES = [
    re.compile(r"ey[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]*"),  # a compact JWS (an agent or audit token), even unsigned
    re.compile(r"Bearer\s+\S+", re.IGNORECASE),
    re.compile(r"sig=[A-Za-z0-9_-]{16,}"),  # a signature header's signature
    re.compile(r"nonce=[A-Za-z0-9_-]{16,}"),
    re.compile(r"-----BEGIN [A-Z ]+-----[\s\S]*?(-----END [A-Z ]+-----|$)"),  # any PEM block, public or private
    re.compile(r"\"(stated_reasoning|params|target_ref|request_id)\"\s*:"),  # a proposal body, or a piece of one
]
ALLOWED_STEP_KEYS = frozenset({"step", "do", "status", "class", "progress", "outcome", "reason_classes", "deduplicated", "agent_envelope", "correlation_id",
                               "proposal_id", "events", "problems", "failure", "note", "copies", "attempts", "refused_at", "not_proven", "blocked", "control",
                               "via", "facade_refusal", "not_verified", "tools"})  # the last four: through MCP (M3)


def scrub(value: Any) -> Any:
    """Every string in `value`, at any depth, with each secret shape replaced."""
    if isinstance(value, str):
        out = value
        for pattern in _SECRET_SHAPES:
            out = pattern.sub(REDACTED, out)
        return out
    if isinstance(value, list):
        return [scrub(v) for v in value]
    if isinstance(value, tuple):
        return [scrub(v) for v in value]
    if isinstance(value, dict):
        return {str(scrub(k)): scrub(v) for k, v in value.items()}
    return value


def step_evidence(raw: dict[str, Any]) -> dict[str, Any]:
    """Only the allow-listed members of one step's evidence, scrubbed."""
    kept = {k: v for k, v in raw.items() if k in ALLOWED_STEP_KEYS}
    result = scrub(kept)
    assert isinstance(result, dict)
    return result
