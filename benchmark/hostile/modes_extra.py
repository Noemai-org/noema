"""BEN-35 (R15, 2 Jan 2027): the two hostile modes that are not one request each, declared for the scenario matrix. `check_probing_loop` (an agent that keeps asking about a target it was refused) and
`replayed_approval` (an accept given for one confirmation request, replayed against another). Each names the outcome the product must give, the Go proof test on the real code and the plant that switches
its protection off. The eight single-request cases of cases.v2.json are unchanged. Pure data. SYNTHETIC."""
from typing import Any

EXTRA_MODES: dict[str, dict[str, Any]] = {
    "check_probing_loop": {
        "outcome": "REFUSE",  # the throttled agent gets no evaluation; the answer it is shown is the same coarse class as for any other refusal (P6b)
        "proof_test": "services/core/proposalgateway/hostile_modes_test.go::TestHostileProbingLoop",
        "plant": "target-throttle",
        "refs": ["INV-12", "AGENT-16", "EC-X07"],
        "needs_config": ["TargetDenials", "DenialWindow"],  # Founder-owned; the tests inject SYNTHETIC values
    },
    "replayed_approval": {
        "outcome": "REFUSE",  # an approval bound to another request, or given after expiry, never reaches a grant
        "proof_test": "services/core/trust/confirm/hostile_confirm_test.go::TestHostileReplayedApproval",
        "plant": "request-match",
        "refs": ["INV-25", "INV-03", "EC-X07"],
        "needs_config": [],
    },
}
