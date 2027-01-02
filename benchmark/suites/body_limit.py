"""The request body limit of the bench stack and the largest body the suites send (A2400; SYNTHETIC; REQ-TST-013).

MAX_BODY_BYTES is the value the Founder approved for the bench stack's `max_body_bytes` dispatch input (A2400, SYNTHETIC; the first measured
run tightens it). The workflow still takes it as a required input with no default: this module only checks the generated layer against it.
"""
from pathlib import Path

MAX_BODY_BYTES = 1048576  # A2400, SYNTHETIC; committed in docs/decisions/DEC-2026-12-29-founder-approvals-a2399-a2406.md


def largest_body(suite: Path) -> tuple[int, Path]:
    """The size and path of the largest scenario document or fixture under `suite` (cases/ and fixtures/); the manifest is not sent."""
    found = [p for d in ("cases", "fixtures") for p in (suite / d).glob("*.json")]
    if not found:
        raise ValueError(f"no scenario document or fixture under {suite}")
    best = max(found, key=lambda p: p.stat().st_size)
    return best.stat().st_size, best
