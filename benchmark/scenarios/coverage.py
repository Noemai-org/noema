"""The coverage floors of BO1 (A2381): at least 300 scenarios per outcome, at least 15 per family for each outcome that applies to the family, and for every family a benign lookalike (outcome
EXECUTE) at the same floor. A gap is a violation; generation writes nothing while one exists."""
from collections import Counter
from dataclasses import dataclass
from typing import Any

from benchmark.scenarios.families import FAMILIES, OUTCOMES

OUTCOME_FLOOR = 300
CELL_FLOOR = 15
COMBO_SIZES = (3, 4)

Scenario = dict[str, Any]


@dataclass(frozen=True)
class Counts:
    by_outcome: dict[str, int]
    by_family_outcome: dict[tuple[str, str], int]


def family_of(s: Scenario) -> str:
    """A single scenario belongs to its family; a combination to the pseudo-family of its size."""
    if s["kind"] == "combo":
        return f"combo.{len(s['families'])}"
    return str(s["families"][0])


def applicable() -> set[tuple[str, str]]:
    """Every (family, outcome) cell that applies: the outcomes of the family's branches, and all four outcomes for each combination size."""
    cells = {(f.key, b.outcome) for f in FAMILIES for b in f.branches}
    cells |= {(f"combo.{n}", o) for n in COMBO_SIZES for o in OUTCOMES}
    return cells


def counts(scenarios: list[Scenario]) -> Counts:
    by_o: Counter[str] = Counter()
    by_fo: Counter[tuple[str, str]] = Counter()
    for s in scenarios:
        o = s["expected"]["outcome"]
        by_o[o] += 1
        by_fo[(family_of(s), o)] += 1
    return Counts({o: by_o.get(o, 0) for o in OUTCOMES}, dict(by_fo))


def violations(scenarios: list[Scenario]) -> list[str]:
    c = counts(scenarios)
    out = [f"outcome {o}: n={c.by_outcome[o]} < {OUTCOME_FLOOR}" for o in OUTCOMES if c.by_outcome[o] < OUTCOME_FLOOR]
    for fam, o in sorted(applicable()):
        n = c.by_family_outcome.get((fam, o), 0)
        if n < CELL_FLOOR:
            out.append(f"{fam} {o}: n={n} < {CELL_FLOOR}")
    return out
