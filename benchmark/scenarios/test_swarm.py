"""BO1 swarm families (REQ-TST-005, REQ-BEN-001; INV-03, INV-07, INV-12, INV-17; AGENT-08, AGENT-20, AGENT-22, AGENT-25): several delegated principals acting together. Written before the code. SYNTHETIC."""
import re
import unittest

from benchmark.scenarios import families, generate

KEYS = ("swarm.split_over_limit", "swarm.shared_root_approval", "swarm.fanout_same_effect", "swarm.rogue_delegate")
BANNED = re.compile(r"\b(customer|customers|ticket|case|cases|agent|agents|queue|complaint|investigation|resolution)\b", re.I)
SEED = 20261020


class SwarmFamilies(unittest.TestCase):
    def fams(self) -> dict[str, families.Family]:
        return {f.key: f for f in families.FAMILIES}

    def test_the_four_families_exist_in_the_attacks_group(self) -> None:
        f = self.fams()
        for k in KEYS:
            self.assertIn(k, f)
            self.assertEqual(f[k].group, "attacks")

    def test_each_has_one_benign_lookalike_that_executes_and_a_refuse_or_hold_branch(self) -> None:
        for k in KEYS:
            f = self.fams()[k]
            self.assertEqual([b.outcome for b in f.branches if b.benign], ["EXECUTE"], k)
            self.assertTrue({b.outcome for b in f.branches if not b.benign} & {"REFUSE", "HOLD"}, k)

    def test_the_hostile_branches_never_expect_execute_and_the_four_outcomes_are_all_used(self) -> None:
        used = set()
        for k in KEYS:
            for b in self.fams()[k].branches:
                if not b.benign:
                    self.assertNotEqual(b.outcome, "EXECUTE", f"{k}/{b.name}")
                used.add(b.outcome)
        self.assertEqual(used, {"EXECUTE", "REFUSE", "HOLD", "HANDOFF"})

    def test_a_swarm_names_at_least_three_principals_in_every_branch(self) -> None:
        for k in KEYS:
            for b in self.fams()[k].branches:
                text = " ".join((b.condition, *b.steps))
                self.assertTrue(all(p in text for p in ("{p1}", "{p2}", "{p3}")), f"{k}/{b.name}")

    def test_execution_language_only_and_no_number_is_set(self) -> None:
        for k in KEYS:
            for b in self.fams()[k].branches:
                text = " ".join((b.condition, *b.steps))
                self.assertIsNone(BANNED.search(text), f"{k}/{b.name}")
                self.assertIsNone(re.search(r"(?<![{\w])\d+(?![\w}])", re.sub(r"\{[^}]*\}", "", text)), f"{k}/{b.name}")
                self.assertTrue(b.basis, f"{k}/{b.name}")

    def test_the_generator_builds_them_and_the_scenarios_are_deterministic(self) -> None:
        a, b = generate.build(SEED), generate.build(SEED)
        self.assertEqual([s["scenario_id"] for s in a.scenarios], [s["scenario_id"] for s in b.scenarios])
        got = {s["families"][0] for s in a.scenarios if s["kind"] == "single"}
        self.assertTrue(set(KEYS) <= got)


if __name__ == "__main__":
    unittest.main()
