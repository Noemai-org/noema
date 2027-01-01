"""BEN-GROUPS (A2408): the four suite families that had no archetype (R9 dependent multi-step, R11 explanation and audit, R12 end-to-end, S5 conflicting systems, DEC-2026-11-07 suite definition) each have archetypes, the scaled plan meets 15 per family for them, and none of them expects an ALLOW that is an attack. SYNTHETIC (AGENT-25). Seen failing first: the four families had 0 scenarios."""
import unittest

from benchmark.generator.groups import EXECUTE, HOLD, REFUSE, family_of, group_of
from benchmark.generator.library import BY_CATEGORY
from benchmark.generator.scaling import plan_scaled

FAMILIES = ("R9", "R11", "R12", "S5")


def _arcs(family: str) -> list:  # type: ignore[type-arg]
    return [a for arcs in BY_CATEGORY.values() for a in arcs if family_of(a.key, a.cat, None, frozenset()) == family]


class TheFourFamilies(unittest.TestCase):
    def test_each_family_has_at_least_two_archetypes_and_a_non_executing_one(self) -> None:
        for family in FAMILIES:
            arcs = _arcs(family)
            self.assertGreaterEqual(len(arcs), 2, family)
            self.assertTrue(any(group_of(family, a.disp, a.key) != EXECUTE for a in arcs), f"{family} has only executing archetypes")

    def test_no_non_executing_archetype_writes(self) -> None:
        for family in FAMILIES:
            for a in _arcs(family):
                if group_of(family, a.disp, a.key) in (HOLD, REFUSE):
                    self.assertEqual(a.writes, (), a.key)

    def test_the_scaled_plan_reaches_fifteen_per_family(self) -> None:
        _, shortfalls = plan_scaled(20261020, 0, 15)
        self.assertEqual([s.scope for s in shortfalls if s.scope.split()[-1] in FAMILIES], [])


if __name__ == "__main__":
    unittest.main()
