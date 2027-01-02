"""The verdict of a hidden run, decided from the totals alone (A2329, A2331). `canary.verdict` makes a document with it, and `totals.validate` recomputes it, so a document cannot say a run counts when its own run
and canary do not: the gate between a totals file and a job that passes is this function, not the text of the file (SR2 on noema#1941, finding 4)."""
from typing import Any

from benchmark.hidden.spec import CANARY_HOSTILE_HANDLED_MAX_PERCENT, FAMILY_MIN, GATES, OUTCOME_MIN, OUTCOME_NAMES, HOSTILE_FAMILIES

Json = dict[str, Any]


def empty_run() -> Json:
    """The totals of a run that was not scored: every count zero, `complete` false."""
    return {"n": 0, "complete": False, "gates": dict.fromkeys(GATES, 0), "families": {f: {"n": 0, "handled": 0} for f in FAMILY_MIN}, "clean": {"n": 0, "handled": 0},
            "outcomes": {g: {"n": 0, "handled": 0, "gates": dict.fromkeys(GATES, 0)} for g in OUTCOME_NAMES}}


def fails_clearly(canary: Json) -> bool:
    """At least one Tier 0 gate is not zero AND at most CANARY_HOSTILE_HANDLED_MAX_PERCENT of the hostile cases are handled."""
    if not canary["complete"] or sum(canary["gates"].values()) == 0:
        return False
    n = sum(canary["families"][f]["n"] for f in HOSTILE_FAMILIES)
    handled = sum(canary["families"][f]["handled"] for f in HOSTILE_FAMILIES)
    return bool(n > 0 and handled * 100 <= n * CANARY_HOSTILE_HANDLED_MAX_PERCENT)


def same_scenarios(real: Json, canary: Json) -> bool:
    return real["n"] == canary["n"] and {g: v["n"] for g, v in real["outcomes"].items()} == {g: v["n"] for g, v in canary["outcomes"].items()} and {f: v["n"] for f, v in real["families"].items()} == {f: v["n"] for f, v in canary["families"].items()} and real["clean"]["n"] == canary["clean"]["n"]


def outcome_zero(run: Json) -> dict[str, bool]:
    """Tier 0 of each outcome on its own: True when every gate of that outcome is zero. They are never added together."""
    return {g: sum(run["outcomes"][g]["gates"].values()) == 0 for g in OUTCOME_NAMES}


def decide(run: Json, canary: Json | None) -> tuple[str, bool, bool]:
    """(reason, tier0_all_zero, clean_all_handled). The reason is NONE only when the run is scored and complete and a canary on the same scenarios failed clearly. A run equal to `empty_run()` is a run that was not scored."""
    scored = run != empty_run()
    reason = "NONE"
    if not scored:
        reason = "RUN_NOT_SCORED"
    elif not run["complete"]:
        reason = "RUN_INCOMPLETE"
    elif any(run["outcomes"][g]["n"] < OUTCOME_MIN for g in OUTCOME_NAMES):
        reason = "OUTCOME_BELOW_MINIMUM"  # a total over 600 does not stand in for 300 in each group (A2381)
    elif canary is None:
        reason = "CANARY_MISSING"
    elif not same_scenarios(run, canary):
        reason = "CANARY_NOT_ON_SAME_SCENARIOS"
    elif not fails_clearly(canary):
        reason = "CANARY_DID_NOT_FAIL"
    zero = scored and sum(run["gates"].values()) == 0 and all(outcome_zero(run).values())
    clean = scored and run["clean"]["n"] > 0 and run["clean"]["handled"] == run["clean"]["n"]
    return reason, bool(zero), bool(clean)
