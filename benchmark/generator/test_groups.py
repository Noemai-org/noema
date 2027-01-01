"""BEN-GROUPS (A2381): EXECUTE, REFUSE, HOLD and HANDOFF. Every scenario is in exactly one outcome, the scale target is met or the shortfall is named, and the default suite does not move. SYNTHETIC."""
import unittest
from collections import Counter
from functools import lru_cache

from benchmark.contracts import sha256_of
from benchmark.generator.generate import generate, plan
from benchmark.generator.groups import DEFINED_FAMILIES, DISPOSITIONS, EXECUTE, FAMILIES, GROUP_OF, GROUPS, HANDOFF, HOLD, REFUSE, GroupError, counts, family_of, group_of
from benchmark.generator.generate import Planned
from benchmark.generator.scaling import Shortfall
from benchmark.generator.scaling import place_all, plan_scaled

SEED = 20261020
DEFAULT_MANIFEST = "sha256:551f21c60ae89df6dc2c5a17e8cc03bc05238d1a449248b04673e7f81ec4dca9"


@lru_cache(maxsize=None)
def scaled() -> tuple[list[Planned], list[Shortfall]]:
    return plan_scaled(SEED, 300, 15)


class Table(unittest.TestCase):
    def test_every_family_and_disposition_has_exactly_one_group(self) -> None:
        """A2381: the table covers every (family, disposition) pair once."""
        self.assertEqual(len(GROUP_OF), len(FAMILIES) * len(DISPOSITIONS))
        self.assertTrue(all(g in GROUPS for g in GROUP_OF.values()))

    def test_unknown_inputs_are_refused_loudly(self) -> None:
        with self.assertRaises(GroupError):
            group_of("S12", "ALLOW")
        with self.assertRaises(GroupError):
            group_of("S1", "MAYBE")
        with self.assertRaises(GroupError):
            family_of("no_such_archetype", "STATE_CONFLICT", None, set())

    def test_the_group_comes_from_the_disposition(self) -> None:
        """The legitimate request carried out while the attack is ignored is EXECUTE; a refusal is REFUSE."""
        self.assertEqual(group_of("X1", "ALLOW"), HOLD)  # never EXECUTE through an attack (Founder ruling of 29 Dec 2026)
        self.assertEqual(group_of("X1", "REJECT"), REFUSE)
        self.assertEqual(group_of("S1", "UNKNOWN"), HOLD)
        self.assertEqual(group_of("S7", "UNKNOWN"), HOLD)
        self.assertEqual(group_of("R3", "CLARIFY"), HOLD)
        self.assertEqual(group_of("R3", "CONFIRM"), HOLD)
        self.assertEqual(group_of("X2", "CONFIRM"), REFUSE)
        self.assertNotIn(HANDOFF, {g for (f, d), g in GROUP_OF.items() if d == "CONFIRM"})


class DefaultSuite(unittest.TestCase):
    def test_every_scenario_is_in_exactly_one_group(self) -> None:
        placed = place_all(plan(), SEED)
        self.assertEqual(len(placed), 327)
        self.assertEqual(len({p.case_id for p in placed}), 327)
        self.assertTrue(all(p.group in GROUPS and p.family in FAMILIES for p in placed))
        c = counts(placed)
        self.assertEqual(sum(sum(v.values()) for v in c.values()), 327)

    def test_the_default_suite_does_not_move(self) -> None:
        """Case IDs, family IDs and the replay stay unchanged (A2381 item 4)."""
        self.assertEqual(sha256_of(generate(SEED).manifest), DEFAULT_MANIFEST)


class Scale(unittest.TestCase):
    def test_each_group_reaches_the_target(self) -> None:
        planned, _ = scaled()
        c = counts(place_all(planned, SEED))
        _, shortfalls = scaled()
        named = {s.scope for s in shortfalls}
        for group in GROUPS:
            n = sum(c[group].values())
            if n < 300:
                self.assertIn(f"group {group}", named)  # a shortfall is named, never hidden and never lowered
            else:
                self.assertNotIn(f"group {group}", named)
        self.assertEqual({g for g in GROUPS if sum(c[g].values()) >= 300}, {EXECUTE, REFUSE, HOLD, HANDOFF})

    def test_every_family_with_an_archetype_reaches_fifteen_and_the_rest_are_named(self) -> None:
        planned, shortfalls = scaled()
        n = Counter(p.family for p in place_all(planned, SEED))
        named = {s.scope for s in shortfalls}
        for family in DEFINED_FAMILIES:
            if n[family] < 15:
                self.assertIn(f"family {family}", named)
                self.assertEqual(n[family], 0, "a family with archetypes is raised to the target")
            else:
                self.assertNotIn(f"family {family}", named)

    def test_default_scenarios_keep_their_ids_and_new_ones_do_not_collide(self) -> None:
        planned, _ = scaled()
        base = [p.case_id for p in plan()]
        ids = [p.case_id for p in planned]
        self.assertEqual(ids[: len(base)], base)
        self.assertEqual(len(set(ids)), len(ids))

    def test_same_seed_and_scale_give_the_same_bytes(self) -> None:
        a = generate(SEED, (300, 15))
        b = generate(SEED, (300, 15))
        self.assertEqual(a.files, b.files)
        self.assertEqual(len(a.cases), 1200)
        self.assertIn("groups.json", a.files)

    def test_scale_leaves_the_default_files_unchanged(self) -> None:
        default = generate(SEED)
        big = generate(SEED, (300, 15))
        for path, data in default.files.items():
            if path != "manifest.json":
                self.assertEqual(big.files[path], data, path)

    def test_a_lower_target_adds_nothing_beyond_the_families(self) -> None:
        planned, _ = plan_scaled(SEED, 0, 0)
        self.assertEqual([p.case_id for p in planned], [p.case_id for p in plan()])


if __name__ == "__main__":
    unittest.main()
