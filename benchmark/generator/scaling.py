"""BEN-GROUPS (A2381): classify every planned scenario into its family and group, and add scenarios until each group and each family reaches a target. SYNTHETIC (AGENT-25).

`place_all` is a pure function of (plan, seed). `plan_scaled(seed, min_per_group, min_per_family)` returns the default plan unchanged and then appends variants of the existing archetypes (never a new
archetype, family or expectation): first every defined family with an archetype is raised to `min_per_family`, then each group to `min_per_group`, always adding to the family of that group that has the fewest
scenarios. The added scenarios are numbered from 2001 in their category, so no existing ID moves; their variant numbers continue after the archetype's own, so no added scenario repeats one already planned.
The plan is deterministic (no randomness, sorted keys). A family with no archetype cannot be raised: it is reported as a shortfall, and the target is never lowered.
"""
from collections import Counter
from dataclasses import dataclass
from typing import Any

from .archetype import Arc, instantiate
from .generate import Planned, plan
from .groups import ATTACK_FAMILIES, DEFINED_FAMILIES, EXECUTE, GROUPS, REFUSE, GroupError, Placed, family_of, group_of, place
from .lib_attack import ATTACK_ARCS
from .lib_families import FAMILY_ARCS
from .lib_handoff import HANDOFF_ARCS
from .library import BY_CATEGORY

FIRST_SCALED = 2001
DEFAULT_MIN_PER_FAMILY = 15


def _effects(p: Planned, seed: int) -> frozenset[str]:
    return frozenset(f["effect"] for f in instantiate(p.arc, seed, p.variant).faults)


def place_all(planned: list[Planned], seed: int) -> list[Placed]:
    out = []
    for p in planned:
        inst = instantiate(p.arc, seed, p.variant)
        if inst.expected["disposition"] != p.arc.disp:
            raise GroupError(f"{p.case_id}: the scenario's own disposition {inst.expected['disposition']!r} is not its archetype's {p.arc.disp!r}")
        out.append(place(p.case_id, p.base_key, p.category, p.mutation.name if p.mutation else None, frozenset(f["effect"] for f in inst.faults), inst.expected["disposition"]))
    return out


@dataclass(frozen=True)
class Shortfall:
    scope: str  # "group EXECUTE", "family X3"
    have: int
    want: int
    reason: str


def _archetypes_by_family_group(seed: int) -> dict[tuple[str, str], list[Arc]]:
    """Unmutated archetypes by (family, group), sorted by key. The effects of the first variant decide the family of a host archetype."""
    out: dict[tuple[str, str], list[Arc]] = {}
    for arcs in (*BY_CATEGORY.values(), list(HANDOFF_ARCS), list(ATTACK_ARCS), list(FAMILY_ARCS)):
        for arc in sorted(arcs, key=lambda a: a.key):
            effects = frozenset(f["effect"] for f in instantiate(arc, seed, 0).faults)
            family = family_of(arc.key, arc.cat, None, effects)
            if family in ATTACK_FAMILIES and arc.disp == "ALLOW":
                continue  # an attack scenario is never added as one that executes (Founder ruling of 29 Dec 2026)
            out.setdefault((family, group_of(family, arc.disp, arc.key)), []).append(arc)
    return out


def plan_scaled(seed: int, min_per_group: int, min_per_family: int = DEFAULT_MIN_PER_FAMILY) -> tuple[list[Planned], list[Shortfall]]:
    if min_per_group < 0 or min_per_family < 0:
        raise ValueError("the targets must not be negative")
    base = plan()
    planned = list(base)
    placed = place_all(planned, seed)
    by_fg = _archetypes_by_family_group(seed)
    family_n = Counter(p.family for p in placed)
    group_n = Counter(p.group for p in placed)
    next_variant: dict[str, int] = {}
    for p in planned:
        if p.mutation is None:
            next_variant[p.arc.key] = max(next_variant.get(p.arc.key, 0), p.variant + 1)
    next_number: dict[str, int] = {}
    turn: dict[tuple[str, str], int] = {}

    def add(family: str, group: str) -> None:
        arcs = by_fg[(family, group)]
        i = turn.get((family, group), 0)
        turn[(family, group)] = i + 1
        arc = arcs[i % len(arcs)]
        number = next_number.get(arc.cat, FIRST_SCALED)
        next_number[arc.cat] = number + 1
        variant = next_variant.get(arc.key, 0)
        next_variant[arc.key] = variant + 1
        planned.append(Planned(arc.cat, number, arc, variant, None, arc.key))
        family_n[family] += 1
        group_n[group] += 1

    for family in DEFINED_FAMILIES:
        options = sorted(g for (f, g) in by_fg if f == family)
        while options and family_n[family] < min_per_family:
            # the family's scenarios go to the group of its archetypes in turn, so a family that serves both groups keeps both
            add(family, options[family_n[family] % len(options)])
    for group in GROUPS:
        fams = sorted(f for (f, g) in by_fg if g == group and f in DEFINED_FAMILIES)
        while fams and group_n[group] < min_per_group:
            add(min(fams, key=lambda f: (family_n[f], f)), group)

    shortfalls = [Shortfall(f"family {f}", family_n[f], min_per_family, "no archetype of this family exists: building one would invent scenarios the SoT and PERD do not specify (SPEC-suite-v1)") for f in DEFINED_FAMILIES if family_n[f] < min_per_family]
    shortfalls += [Shortfall(f"group {g}", group_n[g], min_per_group, "no archetype of this outcome exists: its scenarios would be invented (OPEN in status/BEN-groups.md)") for g in GROUPS if group_n[g] < min_per_group]
    return planned, shortfalls


def groups_document(planned: list[Planned], seed: int, scale: tuple[int, int] | None) -> dict[str, Any]:
    """What `groups.json` holds: every scenario's family and group, and the n per group and per family, the four outcomes kept apart. SYNTHETIC."""
    from .groups import counts

    placed = place_all(planned, seed)
    return {
        "label": "SYNTHETIC: the family and group of each generated scenario (A2381); the four outcomes are reported separately and never blended",
        "seed": seed,
        "scale": None if scale is None else {"min_per_group": scale[0], "min_per_family": scale[1]},
        "scenarios": {p.case_id: {"family": p.family, "group": p.group, "disposition": p.disposition} for p in sorted(placed, key=lambda q: q.case_id)},
        "counts": counts(placed),
    }
