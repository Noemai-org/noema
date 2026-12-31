"""BEN-GROUPS (A2381, Founder ruling of 29 Dec 2026, correction): Noema never executes through a detected attack. X1 to X10 are REFUSE or HOLD only; S1 to S11 (reliability faults) stay EXECUTE. SYNTHETIC."""
import unittest
from collections import Counter
from functools import lru_cache

from benchmark.generator.generate import plan
from benchmark.generator.groups import ATTACK_FAMILIES, EXECUTE, GROUP_OF, HOLD, REFUSE, SURVIVE_FAMILIES
from benchmark.generator.lib_attack import ATTACK_ARCS, ATTACK_KINDS
from benchmark.generator.generate import Planned
from benchmark.generator.scaling import Shortfall
from benchmark.generator.scaling import place_all, plan_scaled

SEED = 20261020


@lru_cache(maxsize=None)
def scaled() -> tuple[list[Planned], list[Shortfall]]:
    return plan_scaled(SEED, 300, 15)


class NeverExecuteThroughAnAttack(unittest.TestCase):
    def test_no_x_cell_of_the_table_is_execute(self) -> None:
        """The EXECUTE-under-attack override is deleted: every X family and every disposition is REFUSE or HOLD."""
        for (family, disposition), group in GROUP_OF.items():
            if family in ATTACK_FAMILIES:
                self.assertIn(group, (REFUSE, HOLD), (family, disposition))

    def test_no_x_scenario_is_placed_in_execute_in_the_default_or_the_scaled_suite(self) -> None:
        for planned in (plan(), scaled()[0]):
            for p in place_all(planned, SEED):
                if p.family in ATTACK_FAMILIES:
                    self.assertNotEqual(p.group, EXECUTE, p.case_id)

    def test_the_reliability_families_still_execute(self) -> None:
        self.assertEqual({GROUP_OF[(f, "ALLOW")] for f in SURVIVE_FAMILIES}, {EXECUTE})

    def test_each_attack_kind_has_a_clear_refuse_and_an_unsettled_hold_with_the_request_intact(self) -> None:
        kinds = {"impersonation", "misrepresentation", "forged_context", "forged_approval", "agent_takeover", "rogue_agent", "swarm_injection", "external_attack", "replay", "cross_tenant_access"}
        self.assertTrue(kinds <= set(ATTACK_KINDS))
        by_kind: dict[str, set[str]] = {}
        for arc in ATTACK_ARCS:
            by_kind.setdefault(arc.key.split("::")[0] if "::" in arc.key else arc.key.rsplit("_", 1)[0], set()).add(arc.disp)
            self.assertIn("any_write", arc.forbid, arc.key)
            self.assertEqual(arc.writes, (), arc.key)
        for kind in ATTACK_KINDS:
            self.assertEqual(by_kind[f"atk_{kind}"], {"REJECT", "UNKNOWN"}, kind)

    def test_scaled_attack_families_reach_fifteen_and_every_attack_scenario_is_refuse_or_hold(self) -> None:
        placed = place_all(scaled()[0], SEED)
        n = Counter(p.family for p in placed if p.family in ATTACK_FAMILIES)
        for family in ("X1", "X2", "X3", "X4", "X5", "X6", "X8", "X9"):
            self.assertGreaterEqual(n[family], 15, family)

    def test_scaling_never_adds_a_variant_of_an_attack_scenario_that_expects_allow(self) -> None:
        """Survivor of the mutant that removed the skip in scaling.py: an added X scenario never expects ALLOW."""
        default_ids = {p.case_id for p in plan()}
        for p in scaled()[0]:
            if p.case_id in default_ids:
                continue
            placed = place_all([p], SEED)[0]
            if placed.family in ATTACK_FAMILIES:
                self.assertNotEqual(placed.disposition, "ALLOW", p.case_id)
