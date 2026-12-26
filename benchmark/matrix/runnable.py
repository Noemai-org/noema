"""BEN-35 (A2323): what stops the runner driving a case, read from the runner's own driver table with every control it has switched on. Empty means the runner can drive every event of the case; it does not mean the case passes.
The case's fault plan is not read here, so a case with an unsupported fault can still be refused at run time; the report says 'drivable', never 'runs'. SYNTHETIC."""
from typing import Any

from benchmark.runner.drivers import driven, misplaced_at_start


def blockers(case: dict[str, Any]) -> list[str]:
    reasons = {
        f"event: {e['event'] if e['event'].startswith(('needs_fault:', 'governed_')) else e['event'].split(':')[0]}"
        for e in case["events_timeline"]
        if not driven(e["event"], webhooks=True, policy=True, provider_mode=None, governed=True, approver=True, customer=True, own_confirmation=True, watch=True)
    }
    reasons |= {f"event at start: {kind}" for kind in misplaced_at_start(case)}
    return sorted(reasons)
