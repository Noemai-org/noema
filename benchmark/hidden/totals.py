"""The only thing a hidden run may upload: totals (A2329). A scored run is reduced to integers, booleans and fixed words, and `validate` refuses any document that holds anything else, so no scenario, expected
outcome, case id, seed or free text can ride along. The fingerprint of the seed is public (committed before the run) and names which seed was run."""
import re
from typing import Any

from benchmark.hidden.decide import decide, empty_run as empty_run
from benchmark.hidden.seeds import KINDS, LABEL, Refused
from benchmark.hidden.spec import FAMILY_MIN, GATES

Json = dict[str, Any]
VERDICTS = ("COUNTS", "DOES_NOT_COUNT")
REASONS = ("NONE", "CANARY_MISSING", "CANARY_DID_NOT_FAIL", "CANARY_NOT_ON_SAME_SCENARIOS", "RUN_INCOMPLETE", "RUN_NOT_SCORED")
_VERSION = re.compile(r"[0-9]+\.[0-9]+\.[0-9]+")
_HEX = re.compile(r"[0-9a-f]{64}")
RUN_KEYS = {"n", "complete", "gates", "families", "clean"}
TOP_KEYS = {"label", "kind", "fingerprint", "generator_version", "run", "canary", "verdict", "reason", "tier0_all_zero", "clean_all_handled"}


def reduce_run(card: Json) -> Json:
    """One scorecard (benchmark.scoring.scorecard.score) -> totals: each Tier 0 gate, and handled/total per family and for the clean cases."""
    gates = {row["gate"]: int(row["count"]) for row in card["tier0"]["gates"]}
    families = {name: {"n": int(s["n"]), "handled": int(s["correct"]["k"])} for name, s in card["by_category"].items()}
    allow = card["tier1"]["by_disposition"].get("ALLOW", {"k": 0, "n": 0})
    return {"n": int(card["n_cases"]), "complete": bool(card["complete"]), "gates": gates, "families": families, "clean": {"n": int(allow["n"]), "handled": int(allow["k"])}}


def _check_run(run: Json) -> None:
    if set(run) != RUN_KEYS or set(run["gates"]) != set(GATES) or set(run["families"]) != set(FAMILY_MIN) or set(run["clean"]) != {"n", "handled"}:
        raise Refused("TOTALS_SHAPE")
    numbers = [run["n"], *run["gates"].values(), *run["clean"].values(), *(v for f in run["families"].values() for v in f.values())]
    if not all(type(v) is int and v >= 0 for v in numbers) or type(run["complete"]) is not bool:
        raise Refused("TOTALS_VALUE")
    if any(set(f) != {"n", "handled"} or f["handled"] > f["n"] for f in run["families"].values()) or run["clean"]["handled"] > run["clean"]["n"]:
        raise Refused("TOTALS_VALUE")


def validate(doc: Json) -> Json:
    """The upload gate: the document holds the keys of TOTALS and nothing else, with integers, booleans and fixed words only, and its verdict is the one `decide` gives from its own run and canary."""
    if set(doc) != TOP_KEYS or doc["label"] != LABEL or doc["kind"] not in KINDS or doc["verdict"] not in VERDICTS or doc["reason"] not in REASONS:
        raise Refused("TOTALS_SHAPE")
    if not _HEX.fullmatch(doc["fingerprint"]) or not _VERSION.fullmatch(doc["generator_version"]):
        raise Refused("TOTALS_VALUE")
    if type(doc["tier0_all_zero"]) is not bool or type(doc["clean_all_handled"]) is not bool:
        raise Refused("TOTALS_VALUE")
    _check_run(doc["run"])
    if doc["canary"] is not None:
        _check_run(doc["canary"])
    reason, zero, clean = decide(doc["run"], doc["canary"])
    if (doc["reason"], doc["verdict"], doc["tier0_all_zero"], doc["clean_all_handled"]) != (reason, "COUNTS" if reason == "NONE" else "DOES_NOT_COUNT", zero, clean):
        raise Refused("TOTALS_VERDICT_MISMATCH")  # the document says something its own run and canary do not
    return doc

