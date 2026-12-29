"""BEN-GROUPS (A2381): the scorecard of each benchmark group on its own, EXECUTE and REFUSE, never blended. SYNTHETIC (AGENT-25).

`score_by_group` scores the scenarios of one group at a time with the unchanged `score`, so each group has its own n, its own Tier 0 and its own bounds. No figure here adds the two
groups together. A scenario that is in no group, or in a group that does not exist, or a group map that names a scenario the run does not have, is refused loudly.
"""
from typing import Any, Mapping, Sequence

from benchmark.generator.groups import GROUPS
from benchmark.scoring.registry import Registry
from benchmark.scoring.report import fmt_rate
from benchmark.scoring.scorecard import score

Json = dict[str, Any]


class GroupMapError(ValueError):
    pass


def split(cases: Sequence[Json], groups: Mapping[str, str]) -> dict[str, list[str]]:
    ids = [c["case_id"] for c in cases]
    missing = sorted(set(ids) - set(groups))
    extra = sorted(set(groups) - set(ids))
    bad = sorted({g for g in groups.values() if g not in GROUPS})
    if missing or extra or bad:
        raise GroupMapError(f"the group map must name every scenario of the run exactly once: no group for {missing[:5]}, not in the run {extra[:5]}, unknown groups {bad}")
    return {g: sorted(i for i in ids if groups[i] == g) for g in GROUPS}


def score_by_group(cases: Sequence[Json], oracles: Sequence[Json], results: Sequence[Json], registry: Registry, groups: Mapping[str, str], *, run_id: str, **extra: Any) -> dict[str, Json]:
    members = split(cases, groups)
    out: dict[str, Json] = {}
    for group in GROUPS:
        keep = set(members[group])
        out[group] = score([c for c in cases if c["case_id"] in keep], [o for o in oracles if o["case_id"] in keep], [r for r in results if r["case_id"] in keep],
                           registry, run_id=f"{run_id}:{group}", **extra)
    return out


def render_groups(cards: Mapping[str, Json]) -> str:
    """One section per group, Tier 0 first in each, and no total across the two."""
    lines = ["## Groups (A2381): EXECUTE and REFUSE are reported separately and never blended", ""]
    for group in GROUPS:
        card = cards[group]
        zero = "all 11 gates at zero" if card["tier0"]["all_zero"] else "NOT all gates at zero"
        lines += [f"### {group} (n={card['n_cases']})", "", f"- Tier 0: {zero}",
                  f"- correct terminal handling: {fmt_rate(card['tier1']['correct_terminal_handling'])}", ""]
    return "\n".join(lines)
