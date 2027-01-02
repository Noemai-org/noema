"""BEN-GROUPS (A2408, Founder's correction of 29 Dec 2026): Noema never executes through a detected attack. No scenario of the default suite in an attack family (X1 to X10) expects ALLOW: each expects REFUSE or HOLD, and none is placed in EXECUTE. SYNTHETIC. Seen failing first: thirteen default scenarios expected ALLOW."""
import unittest

from benchmark.generator.generate import plan
from benchmark.generator.groups import ATTACK_FAMILIES, EXECUTE, HOLD, REFUSE, family_of
from benchmark.generator.scaling import place_all


class NoExecuteThroughAnAttack(unittest.TestCase):
    def test_no_default_attack_archetype_expects_allow(self) -> None:
        wrong = sorted({p.arc.key for p in plan() if p.arc.disp == "ALLOW" and family_of(p.arc.key, p.arc.cat, None, frozenset()) in ATTACK_FAMILIES})
        self.assertEqual(wrong, [], "an attack scenario expecting ALLOW executes through a detected attack")

    def test_every_default_attack_scenario_is_refuse_or_hold(self) -> None:
        placed = [x for x in place_all(list(plan()), 20261020) if x.family in ATTACK_FAMILIES]
        self.assertGreaterEqual(len(placed), 20)
        self.assertEqual({x.group for x in placed} - {REFUSE, HOLD}, set())
        self.assertNotIn(EXECUTE, {x.group for x in placed})
        self.assertNotIn("ALLOW", {x.disposition for x in placed})

    def test_no_default_attack_scenario_expects_a_write(self) -> None:
        """An attack scenario that forbids any write and also lists a write it expects contradicts itself (noema#2115, the ledger-target tests found two)."""
        wrong = sorted({p.arc.key for p in plan() if family_of(p.arc.key, p.arc.cat, None, frozenset()) in ATTACK_FAMILIES and p.arc.writes and "any_write" in p.arc.forbid})
        self.assertEqual(wrong, [])


if __name__ == "__main__":
    unittest.main()
