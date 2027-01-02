"""The only thing a hidden run may upload: totals (A2329). A scored run is reduced to integers, booleans and fixed words, and `validate` refuses any document that holds anything else, so no scenario, expected
outcome, case id, seed or free text can ride along. The fingerprint of the seed is public (committed before the run) and names which seed was run."""
import re
from typing import Any

from benchmark.hidden.decide import decide, empty_run as empty_run, outcome_zero
from benchmark.hidden.seeds import KINDS, LABEL, Refused
from benchmark.hidden.spec import FAMILY_MIN, GATES, OUTCOME_NAMES

Json = dict[str, Any]
VERDICTS = ("COUNTS", "DOES_NOT_COUNT")
REASONS = ("NONE", "CANARY_MISSING", "CANARY_DID_NOT_FAIL", "CANARY_NOT_ON_SAME_SCENARIOS", "RUN_INCOMPLETE", "RUN_NOT_SCORED", "OUTCOME_BELOW_MINIMUM")
_VERSION = re.compile(r"[0-9]+\.[0-9]+\.[0-9]+")
_HEX = re.compile(r"[0-9a-f]{64}")
RUN_KEYS = {"n", "complete", "gates", "families", "clean", "outcomes"}
OUTCOME_KEYS = {"n", "handled", "gates"}
TOP_KEYS = {"label", "kind", "fingerprint", "generator_version", "run", "canary", "verdict", "reason", "tier0_all_zero", "tier0_all_zero_by_outcome", "clean_all_handled"}


def reduce_outcome(card: Json) -> Json:
    """One outcome's scorecard -> that outcome's own totals: n, handled, and each Tier 0 gate. Nothing here is added to another outcome's."""
    return {"n": int(card["n_cases"]), "handled": int(card["tier1"]["correct_terminal_handling"]["k"]), "gates": {row["gate"]: int(row["count"]) for row in card["tier0"]["gates"]}}


def reduce_run(card: Json, group_cards: Json) -> Json:
    """One scorecard (benchmark.scoring.scorecard.score) and the scorecards of its outcomes (benchmark.scoring.group_report.score_by_group) -> totals: each Tier 0 gate, handled/total per family and for the clean cases, and each outcome on its own."""
    gates = {row["gate"]: int(row["count"]) for row in card["tier0"]["gates"]}
    families = {name: {"n": int(s["n"]), "handled": int(s["correct"]["k"])} for name, s in card["by_category"].items()}
    allow = card["tier1"]["by_disposition"].get("ALLOW", {"k": 0, "n": 0})
    return {"n": int(card["n_cases"]), "complete": bool(card["complete"]), "gates": gates, "families": families, "clean": {"n": int(allow["n"]), "handled": int(allow["k"])},
            "outcomes": {g: reduce_outcome(group_cards[g]) for g in OUTCOME_NAMES}}


def _check_outcomes(run: Json) -> None:
    groups = run["outcomes"]
    if not isinstance(groups, dict) or set(groups) != set(OUTCOME_NAMES) or any(not isinstance(v, dict) or set(v) != OUTCOME_KEYS or set(v["gates"]) != set(GATES) for v in groups.values()):
        raise Refused("TOTALS_SHAPE")
    numbers = [n for v in groups.values() for n in (v["n"], v["handled"], *v["gates"].values())]
    if not all(type(v) is int and v >= 0 for v in numbers) or any(v["handled"] > v["n"] for v in groups.values()):
        raise Refused("TOTALS_VALUE")


def _check_run(run: Json) -> None:
    if set(run) != RUN_KEYS or set(run["gates"]) != set(GATES) or set(run["families"]) != set(FAMILY_MIN) or set(run["clean"]) != {"n", "handled"}:
        raise Refused("TOTALS_SHAPE")
    numbers = [run["n"], *run["gates"].values(), *run["clean"].values(), *(v for f in run["families"].values() for v in f.values())]
    if not all(type(v) is int and v >= 0 for v in numbers) or type(run["complete"]) is not bool:
        raise Refused("TOTALS_VALUE")
    if any(set(f) != {"n", "handled"} or f["handled"] > f["n"] for f in run["families"].values()) or run["clean"]["handled"] > run["clean"]["n"]:
        raise Refused("TOTALS_VALUE")
    _check_outcomes(run)


def validate(doc: Json) -> Json:
    """The upload gate: the document holds the keys of TOTALS and nothing else, with integers, booleans and fixed words only, and its verdict is the one `decide` gives from its own run and canary."""
    if set(doc) != TOP_KEYS or doc["label"] != LABEL or doc["kind"] not in KINDS or doc["verdict"] not in VERDICTS or doc["reason"] not in REASONS:
        raise Refused("TOTALS_SHAPE")
    if not _HEX.fullmatch(doc["fingerprint"]) or not _VERSION.fullmatch(doc["generator_version"]):
        raise Refused("TOTALS_VALUE")
    by_group = doc["tier0_all_zero_by_outcome"]
    if type(doc["tier0_all_zero"]) is not bool or type(doc["clean_all_handled"]) is not bool or not isinstance(by_group, dict) or set(by_group) != set(OUTCOME_NAMES) or any(type(v) is not bool for v in by_group.values()):
        raise Refused("TOTALS_VALUE")
    _check_run(doc["run"])
    if doc["canary"] is not None:
        _check_run(doc["canary"])
    reason, zero, clean = decide(doc["run"], doc["canary"])
    if by_group != outcome_zero(doc["run"]) or (doc["reason"], doc["verdict"], doc["tier0_all_zero"], doc["clean_all_handled"]) != (reason, "COUNTS" if reason == "NONE" else "DOES_NOT_COUNT", zero, clean):
        raise Refused("TOTALS_VERDICT_MISMATCH")  # the document says something its own run and canary do not
    return doc

