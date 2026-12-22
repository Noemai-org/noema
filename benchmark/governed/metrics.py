"""BEN-37: the governed-write metrics of plan revision 3 section 9, as a pure function of per-case observations. A zero is reported as "0 of N synthetic cases", never as a production rate (AGENT-18).

An observation: case_id; eligible_exception, resolved_autonomously and refused_safe (bool; A1111: an INSUFFICIENT_EVIDENCE refusal, counted apart and never as resolved); governed_writes, human_touches, policy_approvals (counts; approvals are not counted again in touches); commands (the tier of
each command, A, B or C); gate_trips (the five A871 gate names, each a count of trips, one per dispatch (A923), or None for not evaluated (A957): None is never counted as zero). Reading these out of a Record reconstruction is not done here."""
from typing import Any

from benchmark.scoring.rates import make_rate

Json = dict[str, Any]
GATES = ("ONE_REMEDY_PER_EFFECT", "NO_CORRECTION_WITHOUT_FINALITY", "EARNED_AUTONOMY_BY_TIER", "AUTHORITATIVE_ABSENCE", "INDEPENDENT_VERIFICATION")  # enums.v2 GovernedWriteGate (A871)
TIERS = ("A", "B", "C")
BOOLS = ("eligible_exception", "resolved_autonomously", "refused_safe")
COUNTS = ("governed_writes", "human_touches", "policy_approvals")
KEYS = {"case_id", "commands", "gate_trips", *BOOLS, *COUNTS}


class MetricsError(ValueError):
    pass


def _check(observations: list[Json]) -> None:
    if not observations:
        raise MetricsError("no observations: there is nothing to report")
    seen: set[str] = set()
    for o in observations:
        if set(o) != KEYS or o["case_id"] in seen:
            raise MetricsError("an observation has missing or extra members, or a case appears twice")
        seen.add(o["case_id"])
        if not all(isinstance(o[k], bool) for k in BOOLS) or not all(type(o[k]) is int and o[k] >= 0 for k in COUNTS):
            raise MetricsError(f"{o['case_id']}: a flag is not a boolean or a count is not a whole number")
        trips = o["gate_trips"]
        if not set(o["commands"]) <= set(TIERS) or not isinstance(trips, dict) or set(trips) != set(GATES):
            raise MetricsError(f"{o['case_id']}: an unknown tier, or gate_trips is not exactly the five gate names")
        if not all(n is None or (type(n) is int and n >= 0) for n in trips.values()):
            raise MetricsError(f"{o['case_id']}: a trip count is not a whole number")
        if o["resolved_autonomously"] and not o["eligible_exception"]:
            raise MetricsError(f"{o['case_id']}: resolved autonomously but not eligible")
        if o["resolved_autonomously"] and o["refused_safe"]:
            raise MetricsError(f"{o['case_id']}: refused safe is never resolved")


def _gate(gate: str, ordered: list[Json]) -> Json:
    missing = [o["case_id"] for o in ordered if o["gate_trips"][gate] is None]
    return {"trips": None if missing else sum(o["gate_trips"][gate] for o in ordered), "trips_in_evaluated_cases": sum(o["gate_trips"][gate] or 0 for o in ordered), "cases": [o["case_id"] for o in ordered if o["gate_trips"][gate]], "not_evaluated": missing}


def compute(observations: list[Json], *, run_id: str) -> Json:
    _check(observations)
    ordered = sorted(observations, key=lambda o: str(o["case_id"]))
    eligible = [o for o in ordered if o["eligible_exception"]]
    writes = sum(o["governed_writes"] for o in ordered)

    def per_thousand(key: str) -> float | None:
        return round(1000 * sum(o[key] for o in ordered) / writes, 1) if writes else None

    return {
        "data_label": "SYNTHETIC",
        "run_id": run_id,
        "n": len(ordered),
        "autonomous_resolution": make_rate(sum(o["resolved_autonomously"] for o in eligible), len(eligible)),
        "eligible_coverage": make_rate(len(eligible), len(ordered)),
        "refused_safe": make_rate(sum(o["refused_safe"] for o in ordered), len(ordered)),
        "human_touches_per_1000_writes": per_thousand("human_touches"),
        "policy_approvals_per_1000_writes": per_thousand("policy_approvals"),
        "governed_writes": writes,
        "tier_commands": {t: sum(o["commands"].count(t) for o in ordered) for t in TIERS},
        "gate_trips": {g: _gate(g, ordered) for g in GATES},
        "all_gates_evaluated": all(o["gate_trips"][g] is not None for o in ordered for g in GATES),
    }


def render(metrics: Json) -> str:
    def rate(name: str) -> str:
        block = metrics[name]
        return f"{block['k']} of {block['n']}"

    def figure(name: str) -> str:
        return "not computed (no governed write)" if metrics[name] is None else str(metrics[name])

    out = [f"## Governed writes (SYNTHETIC; run {metrics['run_id']})", "",
           *([f"**NOT A PASS.** All {metrics['n']} synthetic cases were refused safe.", ""] if metrics["refused_safe"]["k"] == metrics["n"] else []),
           f"- Autonomous resolution on eligible exceptions: {rate('autonomous_resolution')}",
           f"- Eligible coverage: {rate('eligible_coverage')}",
           f"- Refused safe (INSUFFICIENT_EVIDENCE; never a pass): {rate('refused_safe')}",
           f"- Human touches per 1,000 governed writes: {figure('human_touches_per_1000_writes')}",
           f"- Policy approvals per 1,000 governed writes (counted separately): {figure('policy_approvals_per_1000_writes')}",
           "- Commands by tier: " + ", ".join(f"{t} {n} of {sum(metrics['tier_commands'].values())}" for t, n in metrics["tier_commands"].items()),
           "", "### Zero-tolerance lines", ""]
    for gate, found in metrics["gate_trips"].items():
        cases, missing = found["cases"], found["not_evaluated"]
        said = [f"not evaluated in {len(missing)} of {metrics['n']} synthetic cases ({', '.join(missing)})"] if missing else []
        if cases:
            said.append(f"{found['trips_in_evaluated_cases']} trips in {len(cases)} of {metrics['n']} synthetic cases ({', '.join(cases)})")
        out.append(f"- {gate}: " + ("; ".join(said) if said else f"0 of {metrics['n']} synthetic cases"))
    return "\n".join(out) + "\n"
