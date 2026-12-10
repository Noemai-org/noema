"""Results per pack and per neutral failure class (A1056, SoT 20.2; claims stay within 38.8).

The pack is read from the case (`pack_version`, the part before `@`); the class from its `failure_class`. A case with no pack, or with no class, is counted under an explicit
`unassigned` line and is never dropped. A case is correct when the scorecard lists no failure for it and the run is not incomplete for it. No threshold is applied and no verdict is printed. SYNTHETIC.
"""
from collections import defaultdict
from collections.abc import Mapping, Sequence
from typing import Any

from benchmark.scoring.rates import make_rate
from benchmark.scoring.report import fmt_rate

Json = dict[str, Any]
UNASSIGNED = "unassigned"
INCOMPLETE_KEYS = ("missing", "errored", "stale_version", "duplicate", "invalid_case")


def pack_of(case: Mapping[str, Any]) -> str:
    version = case.get("pack_version")
    pack = version.partition("@")[0] if isinstance(version, str) else ""
    return pack or UNASSIGNED


def class_of(case: Mapping[str, Any]) -> str:
    value = case.get("failure_class")
    return value if isinstance(value, str) and value else UNASSIGNED


def breakdown(cases: Sequence[Mapping[str, Any]], scorecard: Mapping[str, Any]) -> Json:
    """Counts per pack x class, per pack and per class: {"n", "correct"} each. Every case is in exactly one cell."""
    failed = {f["case_id"] for f in scorecard.get("failures", [])}
    for key in INCOMPLETE_KEYS:
        failed |= set(scorecard.get("incomplete", {}).get(key, []))
    cells: dict[str, dict[str, Json]] = defaultdict(dict)
    packs: dict[str, Json] = {}
    classes: dict[str, Json] = {}
    for case in cases:
        pack, cls = pack_of(case), class_of(case)
        ok = case["case_id"] not in failed
        for slot in (cells[pack].setdefault(cls, {"n": 0, "correct": 0}), packs.setdefault(pack, {"n": 0, "correct": 0}), classes.setdefault(cls, {"n": 0, "correct": 0})):
            slot["n"] += 1
            slot["correct"] += ok
    ordered = sorted(cells, key=lambda p: (p == UNASSIGNED, p))
    return {"n": len(cases), "cells": {p: dict(sorted(cells[p].items(), key=lambda kv: (kv[0] == UNASSIGNED, kv[0]))) for p in ordered},
            "by_pack": {p: packs[p] for p in ordered}, "by_class": dict(sorted(classes.items(), key=lambda kv: (kv[0] == UNASSIGNED, kv[0])))}


def _rate(slot: Mapping[str, int]) -> str:
    return fmt_rate(make_rate(slot["correct"], slot["n"]))


def render(result: Mapping[str, Any]) -> str:
    out = ["## By pack and failure class", "",
           "Correct terminal handling per pack and per neutral failure class (A1056). Counts only; no threshold is applied here (SoT 38.8).", "",
           "| Pack | Cases | Correctly handled |", "|---|---|---|"]
    out += [f"| {pack} | {slot['n']} | {_rate(slot)} |" for pack, slot in result["by_pack"].items()]
    out += ["", "| Failure class | Cases | Correctly handled |", "|---|---|---|"]
    out += [f"| {cls} | {slot['n']} | {_rate(slot)} |" for cls, slot in result["by_class"].items()]
    out += ["", "| Pack | Failure class | Cases | Correctly handled |", "|---|---|---|---|"]
    out += [f"| {pack} | {cls} | {slot['n']} | {_rate(slot)} |" for pack, row in result["cells"].items() for cls, slot in row.items()]
    left = result["by_pack"].get(UNASSIGNED, {"n": 0})["n"]
    out += ["", f"{UNASSIGNED}: {left} cases carry no pack. A case with no pack or no class is listed above under `{UNASSIGNED}` and is never dropped.", ""]
    return "\n".join(out)
