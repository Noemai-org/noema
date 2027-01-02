"""BEN-34 (REQ-BEN-001): the headline of the report, the reconciliation and verified-outcome results (SYNTHETIC; no target, no verdict).

Reading applied (AGENT-20): REQ-BEN-004 puts Tier 0 first, so this section is the first one after it. The three rates are the ones
the scorecard already holds (METRICS-v1 row 7, the identification rate, and the verified part of row 15b). Row 15a, verification
accuracy, needs the oracle and result additions that are not built, so it is named and not computed; it is never estimated.
"""
from typing import Any

Json = dict[str, Any]

HEADING = "## Headline: reconciliation and verified outcome"
ROWS = (
    ("state reconstruction (reconciliation: the stated state matches the true state)", "state_reconstruction"),
    ("exact transaction identification (autonomous-eligible scenarios)", "exact_transaction_identification"),
    ("writes idempotent and verified (verified outcome)", "writes_idempotent_and_verified"),
)


def headline_section(scorecard: Json, tier0_line: str, fmt_rate: Any) -> list[str]:
    diag = scorecard["tier1"]["diagnostics"]
    out = [HEADING, "", tier0_line, "",
           "These are results, not a count of features. Each shows its n; none is compared with a target.", ""]
    out += [f"- {label}: {fmt_rate(diag[key])}" for label, key in ROWS]
    out += ["- verification accuracy (METRICS-v1 row 15a): not computed; it needs the oracle and result additions that are not built, and it is never estimated", ""]
    return out
