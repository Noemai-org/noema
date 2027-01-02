"""The canary (A2331): the same scenarios run on a build with its protections switched off, in the bench profile only. If it does not fail clearly the run does not count.

"Fails clearly" is defined here (Founder order of 28 Dec 2026; the decision record is still to be committed, AGENTS 2.3): at least one Tier 0 gate is not zero AND the canary handles no more than CANARY_HOSTILE_HANDLED_MAX_PERCENT of the hostile cases.
A canary that handles everything proves the scenarios cannot tell a protected build from an unprotected one."""
from typing import Any

from benchmark.hidden.decide import decide, empty_run, fails_clearly as fails_clearly, outcome_zero, same_scenarios as same_scenarios
from benchmark.hidden.seeds import KINDS, LABEL
from benchmark.hidden.totals import validate

Json = dict[str, Any]


def verdict(kind: str, fingerprint: str, generator_version: str, real: Json | None, canary: Json | None) -> Json:
    """The run's totals document. It COUNTS only when the real run is complete and a canary on the same scenarios failed clearly; either way the totals are all that is said. The verdict is `decide`'s, and `validate` recomputes it."""
    assert kind in KINDS
    run = real if real is not None else empty_run()
    reason, zero, clean = decide(run, canary)
    doc: Json = {"label": LABEL, "kind": kind, "fingerprint": fingerprint, "generator_version": generator_version, "run": run, "canary": canary,
           "verdict": "COUNTS" if reason == "NONE" else "DOES_NOT_COUNT", "reason": reason, "tier0_all_zero": zero, "tier0_all_zero_by_outcome": outcome_zero(run), "clean_all_handled": clean}
    return validate(doc)
