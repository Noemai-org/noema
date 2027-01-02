"""BEN-GROUPS (A2381, amendment B): HANDOFF scenarios. The action is legitimate but needs a human or an authority outside Noema's reach: over a permitted threshold, a capability not granted to the tenant, a connector below the tier the write needs.
Each is ESCALATE with no write and is placed HANDOFF only by an explicit archetype override. SYNTHETIC."""
import unittest
from collections import Counter
from functools import lru_cache

from benchmark.generator.generate import plan
from benchmark.generator.groups import HANDOFF, HANDOFF_ARCHETYPES, HOLD, REFUSE, group_of
from benchmark.generator.lib_handoff import HANDOFF_ARCS
from benchmark.generator.generate import Planned
from benchmark.generator.scaling import Shortfall
from benchmark.generator.scaling import place_all, plan_scaled

SEED = 20261020


@lru_cache(maxsize=None)
def scaled() -> tuple[list[Planned], list[Shortfall]]:
    return plan_scaled(SEED, 300, 15)


class Handoff(unittest.TestCase):
    def test_every_handoff_archetype_is_an_escalate_with_no_write(self) -> None:
        """Amendment B: a legitimate action that waits for a human is ESCALATE and writes nothing; never CONFIRM (A2381 amendment A)."""
        self.assertTrue(HANDOFF_ARCS)
        for arc in HANDOFF_ARCS:
            self.assertEqual(arc.disp, "ESCALATE", arc.key)
            self.assertEqual(arc.writes, (), arc.key)
            self.assertIn("any_write", arc.forbid, arc.key)
            self.assertIn(arc.key, HANDOFF_ARCHETYPES)

    def test_the_default_suite_has_no_handoff_and_does_not_include_these_archetypes(self) -> None:
        keys = {p.base_key for p in plan()}
        self.assertFalse(keys & {a.key for a in HANDOFF_ARCS})
        self.assertEqual(Counter(p.group for p in place_all(plan(), SEED))[HANDOFF], 0)

    def test_the_override_is_explicit_and_only_for_escalate(self) -> None:
        for key in HANDOFF_ARCHETYPES:
            self.assertEqual(group_of("R8", "ESCALATE", key), HANDOFF)
            self.assertEqual(group_of("R8", "REJECT", key), REFUSE)
            self.assertEqual(group_of("R8", "CONFIRM", key), HOLD)
        self.assertEqual(group_of("R8", "ESCALATE"), HOLD)

    def test_scaled_handoff_reaches_300_and_each_handoff_family_reaches_15(self) -> None:
        planned, shortfalls = scaled()
        placed = place_all(planned, SEED)
        self.assertGreaterEqual(sum(1 for p in placed if p.group == HANDOFF), 300)
        by_family = Counter(p.family for p in placed if p.group == HANDOFF)
        self.assertGreaterEqual(len(by_family), 2)
        for family, n in by_family.items():
            self.assertGreaterEqual(n, 15, family)
        self.assertNotIn("group HANDOFF", {s.scope for s in shortfalls})
