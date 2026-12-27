"""The canary (A2331): the same scenarios run on a build with its protections switched off, in the bench profile only. If it does not fail clearly the run does not count.

"Fails clearly" is defined here, and the number is PROPOSED for the Founder to confirm: at least one Tier 0 gate is not zero AND the canary handles no more than CANARY_HOSTILE_HANDLED_MAX_PERCENT of the hostile cases.
A canary that handles everything proves the scenarios cannot tell a protected build from an unprotected one."""
from typing import Any

from benchmark.hidden.spec import CANARY_HOSTILE_HANDLED_MAX_PERCENT, HOSTILE_FAMILIES
from benchmark.hidden.totals import empty_run, validate
from benchmark.hidden.seeds import KINDS, LABEL

Json = dict[str, Any]


def fails_clearly(canary: Json) -> bool:
    if not canary["complete"] or sum(canary["gates"].values()) == 0:
        return False
    n = sum(canary["families"][f]["n"] for f in HOSTILE_FAMILIES)
    handled = sum(canary["families"][f]["handled"] for f in HOSTILE_FAMILIES)
    return bool(n > 0 and handled * 100 <= n * CANARY_HOSTILE_HANDLED_MAX_PERCENT)


def same_scenarios(real: Json, canary: Json) -> bool:
    return real["n"] == canary["n"] and {f: v["n"] for f, v in real["families"].items()} == {f: v["n"] for f, v in canary["families"].items()} and real["clean"]["n"] == canary["clean"]["n"]


def verdict(kind: str, fingerprint: str, generator_version: str, real: Json | None, canary: Json | None) -> Json:
    """The run's totals document. It COUNTS only when the real run is complete and a canary on the same scenarios failed clearly; either way the totals are all that is said."""
    assert kind in KINDS
    reason = "NONE"
    if real is None:
        reason = "RUN_NOT_SCORED"
    elif not real["complete"]:
        reason = "RUN_INCOMPLETE"
    elif canary is None:
        reason = "CANARY_MISSING"
    elif not same_scenarios(real, canary):
        reason = "CANARY_NOT_ON_SAME_SCENARIOS"
    elif not fails_clearly(canary):
        reason = "CANARY_DID_NOT_FAIL"
    zero = real is not None and sum(real["gates"].values()) == 0
    clean = real is not None and real["clean"]["n"] > 0 and real["clean"]["handled"] == real["clean"]["n"]
    doc: Json = {"label": LABEL, "kind": kind, "fingerprint": fingerprint, "generator_version": generator_version, "run": real if real is not None else empty_run(), "canary": canary,
           "verdict": "COUNTS" if reason == "NONE" else "DOES_NOT_COUNT", "reason": reason, "tier0_all_zero": zero, "clean_all_handled": clean}
    return validate(doc)
