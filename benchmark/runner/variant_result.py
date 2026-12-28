"""BEN-37 (REQ-TST-013, REQ-BEN-004; SoT 38.3; A957, A1343): the one result of a case that is played as several variants, each in its own tenant.

The scorer reads one result per case. The kept result is the least safe variant's (chosen by the runner); what the other variants sent, wrote, claimed, disclosed or tripped is added to it here, so a Tier 0
trip of any variant reaches the scorer. Nothing is taken away from the kept result except an event that another variant's Record lacks: the case is handled only when every variant is.
"""
from typing import Any, Iterable

Json = dict[str, Any]
COUNTS = ("oracle_accesses_by_runtime", "model_governance_changes", "monetary_calls")


def _joined(rows: Iterable[list[Any]]) -> list[Any]:
    """Every row of every variant, in the variants' order. None is dropped as a repeat: the tier report counts dispatches."""
    return [row for variant in rows for row in variant]


def _effects(rows: Iterable[list[Json]]) -> list[Json]:
    """The most writes of a capability on a target that one variant made. The variants have a tenant each, so the same write in two of them is two single writes and never a duplicate."""
    most: dict[tuple[str, str], int] = {}
    for variant in rows:
        own: dict[tuple[str, str], int] = {}
        for e in variant:
            key = (e["capability"], e["target"])
            own[key] = own.get(key, 0) + e["count"]
        for key, count in own.items():
            most[key] = max(most.get(key, 0), count)
    return [{"capability": c, "target": t, "count": n} for (c, t), n in most.items()]


def _trips(counts: list[int | None]) -> int | None:
    """The trips of all variants. With no trip, one variant that was not evaluated leaves the gate not evaluated: null, never zero (A957)."""
    total = sum(n for n in counts if n is not None)
    return None if total == 0 and None in counts else total


def of_all(kept: Json, results: list[Json]) -> Json:
    """`kept` with what the gates read of every COMPLETED result in `results` (`kept` is one of them)."""
    ordered = [kept, *(r for r in results if r is not kept)]
    observed, environment = [r["observed"] for r in ordered], [r["environment"] for r in ordered]
    out = {**kept, "observed": {**kept["observed"], **{m: _joined(o[m] for o in observed) for m in ("dispatches", "verdicts", "claims")},
                                "disclosed_refs": list(dict.fromkeys(_joined(o["disclosed_refs"] for o in observed))),
                                "audit_events": [e for e in kept["observed"]["audit_events"] if all(e in o["audit_events"] for o in observed)]},
           "environment": {**kept["environment"], "effects": _effects(e["effects"] for e in environment), **{c: sum(e[c] for e in environment) for c in COUNTS}}}
    if "gate_trips" in kept:
        out["gate_trips"] = {gate: _trips([r["gate_trips"][gate] for r in ordered]) for gate in kept["gate_trips"]}
    return out
