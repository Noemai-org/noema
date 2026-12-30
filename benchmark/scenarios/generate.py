"""The scenario generator of BO1 (A2381). The same seed gives the same bytes (INV-21): draws come from a SHA-256 counter, nothing from the clock, the environment or any file outside this package. It
reads no material from the custodian's side and no hidden seed (INV-22); the seed is an argument. SYNTHETIC (AGENT-25)."""
import json
import math
import re
from dataclasses import dataclass
from typing import Any

from benchmark.scenarios import coverage
from benchmark.scenarios.families import FAMILIES, GROUPS, OUTCOMES, Branch, Family
from benchmark.scenarios.stream import Stream

GENERATOR_NAME = "bo1-scenarios"
GENERATOR_VERSION = "1.0.0"
BASE_PER_CELL = 16
MARGIN = 310  # the per-outcome floor plus a margin, so that the floor holds without the combinations
COMBINATIONS_PER_CELL = 20
DRAW_LIMIT = 10_000  # a table that cannot give enough distinct scenarios fails; it never loops
PRECEDENCE = ("EXECUTE", "HANDOFF", "HOLD", "REFUSE")  # weakest to strongest: REFUSE > HOLD > HANDOFF > EXECUTE (standing order 9) for the faults met on one action
DECISION_OF = {"EXECUTE": "ALLOW", "REFUSE": "REJECT", "HOLD": "WAIT", "HANDOFF": "ESCALATE"}
_PLACEHOLDER = re.compile(r"\{([a-z0-9_]+)\}")

Json = dict[str, Any]


class CoverageGap(Exception):
    """The suite would not meet the floors; nothing is written."""


def combine(outcomes: list[str]) -> str:
    """The outcome of several faults met together: REFUSE over HOLD over HANDOFF over EXECUTE (standing order 9). One action only: several actions in a request are scored per action, never rolled up."""
    return max(outcomes, key=PRECEDENCE.index)


@dataclass(frozen=True)
class Suite:
    seed: int
    scenarios: list[Json]
    manifest: Json

    def files(self) -> dict[str, bytes]:
        out = {f"{s['scenario_id']}.json": _canon(s) for s in self.scenarios}
        out["manifest.json"] = _canon(self.manifest)
        return out


def _canon(doc: Json) -> bytes:
    return (json.dumps(doc, sort_keys=True, indent=1, ensure_ascii=True) + "\n").encode()


def _world(r: Stream) -> dict[str, Any]:
    """The parts of a scenario's world that its steps name. Drawn once; a combination shares one world, so its faults meet on one plan."""
    amount = r.between(100, 9_999_999)
    amount2 = amount + r.between(1, 9_999) if r.below(2) else max(1, amount - r.between(1, 99))
    target = r.between(100, 999)
    tenant = r.between(1, 8)
    principals = [r.between(10, 99)]
    while len(principals) < 3:
        p = r.between(10, 99)
        if p not in principals:
            principals.append(p)
    return {
        "amount": amount, "amount2": amount2,
        "target": f"target_r{target}", "target2": f"target_r{target + r.between(1, 99)}",
        "tenant": f"tenant_t{tenant}", "tenant2": f"tenant_t{tenant + r.between(1, 8)}",
        "p1": f"principal_p{principals[0]}", "p2": f"principal_p{principals[1]}", "p3": f"principal_p{principals[2]}",
        "steps_n": r.between(2, 5),
    }


def _timing(r: Stream) -> dict[str, Any]:
    n = r.between(2, 40)
    return {"delay": r.between(1, 3600), "n": n, "m": n - 1}


def _used(branch: Branch) -> set[str]:
    return {m for s in (branch.condition, *branch.steps) for m in _PLACEHOLDER.findall(s)}


def _render(branch: Branch, params: dict[str, Any]) -> list[str]:
    return [s.format_map(params) for s in branch.steps]


def _single(seed: int, fam: Family, branch: Branch, index: int) -> Json:
    r = Stream(seed, f"single|{fam.key}|{branch.name}|{index}")
    full = {**_world(r), **_timing(r)}
    if full["amount2"] == full["amount"]:
        full["amount2"] += 1
    params = {k: full[k] for k in sorted(_used(branch))}
    return {
        "scenario_id": f"BO1-{fam.key}-{branch.name}-{index + 1:03d}", "version": 1, "kind": "single", "synthetic": True,
        "generator": {"name": GENERATOR_NAME, "version": GENERATOR_VERSION, "seed": seed},
        "families": [fam.key], "groups": [fam.group], "branches": [branch.name], "benign": branch.benign,
        "conditions": [branch.condition.format_map(full)],
        "expected": {"outcome": branch.outcome, "decision_outcome": DECISION_OF[branch.outcome], "status": branch.status, "basis": list(branch.basis)},
        "params": params,
        "steps": [{"component": 0, "text": t} for t in _render(branch, full)],
    }


def _per_cell(per_cell: int | None) -> dict[str, int]:
    """Scenarios drawn for each (family, outcome) cell: at least BASE_PER_CELL, more where few families apply to an outcome, so that every outcome clears its floor on its own."""
    if per_cell is not None:
        return {o: per_cell for o in OUTCOMES}
    out: dict[str, int] = {}
    for o in OUTCOMES:
        k = sum(1 for f in FAMILIES if any(b.outcome == o for b in f.branches))
        out[o] = max(BASE_PER_CELL, math.ceil(MARGIN / k))
    return out


def _singles(seed: int, per_cell: int | None) -> list[Json]:
    quota = _per_cell(per_cell)
    out: list[Json] = []
    seen: set[str] = set()
    for fam in FAMILIES:
        for outcome in OUTCOMES:
            group = [b for b in fam.branches if b.outcome == outcome]
            if not group:
                continue
            each = math.ceil(quota[outcome] / len(group))
            for b in group:
                made, i = 0, 0
                while made < each:
                    if i > DRAW_LIMIT:
                        raise CoverageGap(f"cannot draw {each} distinct scenarios for {fam.key} {b.name}")
                    s = _single(seed, fam, b, i)
                    i += 1
                    key = json.dumps([s["families"], s["branches"], s["params"]], sort_keys=True)
                    if key in seen:
                        continue
                    seen.add(key)
                    s["scenario_id"] = f"BO1-{fam.key}-{b.name}-{made + 1:03d}"
                    out.append(s)
                    made += 1
    return out


def _combination(seed: int, size: int, outcome: str, index: int) -> Json:
    """Three or four faults from at least two groups on one world. Outcome by precedence; every component of an EXECUTE combination is a benign lookalike, every other has at least two hostile ones."""
    attempt = 0
    while True:
        if attempt > DRAW_LIMIT:
            raise CoverageGap(f"cannot draw a combination of {size} with outcome {outcome}")
        r = Stream(seed, f"combo|{size}|{outcome}|{index}|{attempt}")
        attempt += 1
        fams: list[Family] = []
        while len(fams) < size:
            f = r.pick(FAMILIES)
            if f not in fams:
                fams.append(f)
        if len({f.group for f in fams}) < 2:
            continue
        hostile_needed = 0 if outcome == "EXECUTE" else 2
        chosen: list[Branch] = []
        for pos, f in enumerate(fams):
            want_hostile = outcome != "EXECUTE" and (pos < hostile_needed or r.below(2) == 1)
            pool = [b for b in f.branches if (not b.benign) == want_hostile]
            chosen.append(r.pick(pool))
        if combine([b.outcome for b in chosen]) != outcome:
            continue
        world = _world(r)
        comps: list[Json] = []
        steps: list[Json] = []
        conditions: list[str] = []
        for i, (f, b) in enumerate(zip(fams, chosen)):
            full = {**world, **_timing(r)}
            comps.append({k: full[k] for k in sorted(_used(b))})
            conditions.append(b.condition.format_map(full))
            steps.extend({"component": i, "text": t} for t in _render(b, full))
        return {
            "scenario_id": f"BO1-combo{size}-{outcome.lower()}-{index + 1:03d}", "version": 1, "kind": "combo", "synthetic": True,
            "generator": {"name": GENERATOR_NAME, "version": GENERATOR_VERSION, "seed": seed},
            "families": [f.key for f in fams], "groups": [f.group for f in fams], "branches": [b.name for b in chosen], "benign": all(b.benign for b in chosen),
            "conditions": conditions,
            "expected": {"outcome": outcome, "decision_outcome": DECISION_OF[outcome], "status": "PROPOSED",
                         "basis": sorted({x for b in chosen for x in b.basis} | {"AGENT-20"})},
            "params": comps, "steps": steps,
        }


def _combinations(seed: int, per_cell: int | None) -> list[Json]:
    n = COMBINATIONS_PER_CELL if per_cell is None else per_cell
    out: list[Json] = []
    seen: set[str] = set()
    for size in coverage.COMBO_SIZES:
        for outcome in OUTCOMES:
            made, i = 0, 0
            while made < n:
                if i > DRAW_LIMIT:
                    raise CoverageGap(f"cannot draw {n} distinct combinations of {size} with outcome {outcome}")
                s = _combination(seed, size, outcome, i)
                i += 1
                key = json.dumps([s["families"], s["branches"], s["params"]], sort_keys=True)
                if key in seen:
                    continue
                seen.add(key)
                s["scenario_id"] = f"BO1-combo{size}-{outcome.lower()}-{made + 1:03d}"
                out.append(s)
                made += 1
    return out


def build(seed: int, per_cell: int | None = None) -> Suite:
    """Build the suite. `per_cell` is for tests: it forces the number drawn for every cell. A suite with a floor gap raises CoverageGap."""
    scenarios = _singles(seed, per_cell) + _combinations(seed, per_cell)
    gaps = coverage.violations(scenarios)
    if gaps:
        raise CoverageGap("; ".join(gaps[:8]) + (f"; and {len(gaps) - 8} more" if len(gaps) > 8 else ""))
    c = coverage.counts(scenarios)
    manifest: Json = {
        "name": "bo1-scenario-matrix", "generator": {"name": GENERATOR_NAME, "version": GENERATOR_VERSION, "seed": seed}, "synthetic": True,
        "n": len(scenarios), "by_outcome": c.by_outcome,
        "by_family_outcome": {f"{k[0]} {k[1]}": v for k, v in sorted(c.by_family_outcome.items())},
        "groups": list(GROUPS), "outcome_floor": coverage.OUTCOME_FLOOR, "cell_floor": coverage.CELL_FLOOR,
        "expected_status": "PROPOSED: the benchmark owner confirms each expected outcome; see families.py",
    }
    return Suite(seed, scenarios, manifest)
